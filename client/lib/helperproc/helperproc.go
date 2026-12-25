// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

// Package helperproc starts, finds again and stops the helper processes of a
// task (ADR-0015): ronin-logmon and ronin-executor. A helper is a separate
// program, so it continues to run when the agent restarts.
//
// The agent starts a helper with its name as argument 0, in its own session,
// with an empty environment. It writes the configuration of the helper as
// JSON to the standard input of the helper. The helper writes ReadyLine to
// its standard output when it is ready, and its log lines to its standard
// error. The agent sends each signal through a pidfd.
package helperproc

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/infrashift/openronin/helper/assert"
	"github.com/infrashift/openronin/helper/logging"
	"golang.org/x/sys/unix"
)

// ReadyLine is the line that a helper writes to its standard output when it
// is ready.
const ReadyLine = "ready"

const (
	// readyTimeout is the maximum time that Start waits for ReadyLine.
	readyTimeout = 10 * time.Second

	// stopTimeout is the maximum time that Stop waits after SIGTERM. Then
	// Stop sends SIGKILL.
	stopTimeout = 5 * time.Second

	// killTimeout is the maximum time that Stop waits after SIGKILL.
	killTimeout = time.Second
)

// State identifies a helper process. The agent keeps it in the state of the
// task, so that it can find the helper again after a restart.
type State struct {
	// Pid is the process ID of the helper.
	Pid int

	// StartTime is the start time of the helper process, in clock ticks
	// after the boot of the host (field 22 of /proc/<pid>/stat).
	StartTime uint64
}

// Process is a helper process of one task.
type Process struct {
	// name is the name of the helper program, and its argument 0.
	name string

	state State

	// pidfd refers to the helper process. A signal through pidfd cannot go
	// to a different process that has the same process ID later. The file
	// refuses each use after a close, so a stopped Process cannot use a
	// descriptor number that the kernel gave to a different file.
	pidfd *os.File

	logger *slog.Logger
}

// Path returns the path of the helper program name. A release installs it in
// the directory of the agent binary. If it is not there, Path returns the
// path of the agent binary. The agent binary then runs as the helper, because
// an init function in the agent runs the helper when argument 0 is name. That
// uses more memory.
func Path(name string, logger *slog.Logger) string {
	exe, err := os.Executable()
	if err != nil {
		logger.Warn("cannot find the agent binary", "error", err)
		return name
	}
	path := filepath.Join(filepath.Dir(exe), name)
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0 {
		return path
	}
	logger.Warn("the helper is not next to the agent binary; the agent binary runs as the helper", "path", path)
	return exe
}

// Start starts the program at path as the helper name, with cfg as its
// configuration. It returns when the helper writes ReadyLine.
func Start(path, name string, cfg any, logger *slog.Logger) (*Process, error) {
	assert.That(name != "", "Start needs a helper name")
	data, err := json.Marshal(cfg)
	if err != nil {
		return nil, fmt.Errorf("encode the configuration of %s: %w", name, err)
	}
	readyR, readyW, err := os.Pipe()
	if err != nil {
		return nil, fmt.Errorf("make the ready pipe: %w", err)
	}
	defer closeFile(readyR, logger)
	logR, logW, err := os.Pipe()
	if err != nil {
		closeFile(readyW, logger)
		return nil, fmt.Errorf("make the log pipe: %w", err)
	}

	cmd := &exec.Cmd{
		Path:        path,
		Args:        []string{name},
		Env:         []string{},
		Stdin:       bytes.NewReader(data),
		Stdout:      readyW,
		Stderr:      logW,
		SysProcAttr: &syscall.SysProcAttr{Setsid: true},
	}
	err = cmd.Start()
	// The helper has its own copies of the write ends now.
	closeFile(readyW, logger)
	closeFile(logW, logger)
	if err != nil {
		closeFile(logR, logger)
		return nil, fmt.Errorf("start the helper %s at %q: %w", name, path, err)
	}
	go forwardLogs(logR, logger)

	h, err := newProcess(name, cmd.Process.Pid, logger)
	// Reap the helper when it stops. newProcess must come first, because
	// after the reap the process ID can belong to a different process.
	go reap(cmd, logger)
	if err != nil {
		return nil, err
	}
	if err := waitReady(readyR, name); err != nil {
		if serr := h.Stop(); serr != nil {
			logger.Warn("failed to stop the helper", "helper", name, "error", serr)
		}
		return nil, err
	}
	return h, nil
}

// newProcess returns a Process for the child process pid.
func newProcess(name string, pid int, logger *slog.Logger) (*Process, error) {
	pidfd, err := unix.PidfdOpen(pid, 0)
	if err != nil {
		return nil, fmt.Errorf("open a pidfd for the helper %s: %w", name, err)
	}
	h := &Process{name: name, state: State{Pid: pid}, pidfd: os.NewFile(uintptr(pidfd), "pidfd"), logger: logger}
	if h.state.StartTime, err = processStartTime(pid); err != nil {
		h.closePidfd()
		return nil, err
	}
	return h, nil
}

// reap waits for the end of the helper process cmd.
func reap(cmd *exec.Cmd, logger *slog.Logger) {
	if err := cmd.Wait(); err != nil {
		logger.Debug("the helper stopped", "helper", cmd.Args[0], "error", err)
	}
}

// forwardLogs writes each log line of the helper to logger. A helper writes
// slog JSON lines, so each message keeps its level and attributes.
func forwardLogs(r *os.File, logger *slog.Logger) {
	defer closeFile(r, logger)
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		logging.WriteJSONLine(logger, scanner.Bytes())
	}
}

// waitReady reads ReadyLine of the helper name from r.
func waitReady(r *os.File, name string) error {
	if err := r.SetReadDeadline(time.Now().Add(readyTimeout)); err != nil {
		return fmt.Errorf("set the ready deadline: %w", err)
	}
	line, err := bufio.NewReader(r).ReadString('\n')
	if err != nil {
		return fmt.Errorf("the helper %s did not report ready: %w", name, err)
	}
	if strings.TrimSpace(line) != ReadyLine {
		return fmt.Errorf("the helper %s wrote %q in place of the ready line", name, line)
	}
	return nil
}

// Reattach finds the helper name of st again, for example after an agent
// restart. It returns an error if the process st.Pid is not that helper. Then
// the caller must not send a signal to st.Pid.
func Reattach(st State, name string, logger *slog.Logger) (*Process, error) {
	if st.Pid <= 0 || st.StartTime == 0 {
		return nil, fmt.Errorf("the helper state is not complete: %+v", st)
	}
	pidfd, err := unix.PidfdOpen(st.Pid, 0)
	if err != nil {
		return nil, fmt.Errorf("process %d does not run: %w", st.Pid, err)
	}
	h := &Process{name: name, state: st, pidfd: os.NewFile(uintptr(pidfd), "pidfd"), logger: logger}
	// Check the process after the pidfd open. Then the pidfd refers to
	// the checked process.
	if err := checkHelperProcess(st, name); err != nil {
		h.closePidfd()
		return nil, fmt.Errorf("process %d is not the helper %s of this task: %w", st.Pid, name, err)
	}
	return h, nil
}

// checkHelperProcess returns an error if the process st.Pid did not start at
// st.StartTime, or if its command line is not that of the helper name.
func checkHelperProcess(st State, name string) error {
	startTime, err := processStartTime(st.Pid)
	if err != nil {
		return err
	}
	if startTime != st.StartTime {
		return fmt.Errorf("the process started at %d, not at %d", startTime, st.StartTime)
	}
	cmdline, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", st.Pid))
	if err != nil {
		return fmt.Errorf("read the command line: %w", err)
	}
	if string(cmdline) != name+"\x00" {
		return errors.New("the command line is not that of the helper")
	}
	return nil
}

// processStartTime returns field 22 of /proc/<pid>/stat: the start time of
// the process in clock ticks after the boot of the host.
func processStartTime(pid int) (uint64, error) {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0, fmt.Errorf("read the process status: %w", err)
	}
	// Field 2 is the command name in parentheses, and it can contain spaces
	// and parentheses. Field 3 starts after the last ')'.
	end := bytes.LastIndexByte(data, ')')
	if end < 0 {
		return 0, errors.New("the process status has no command name")
	}
	fields := strings.Fields(string(data[end+1:]))
	const startTimeIndex = 22 - 3
	if len(fields) <= startTimeIndex {
		return 0, errors.New("the process status is too short")
	}
	var startTime uint64
	if _, err := fmt.Sscan(fields[startTimeIndex], &startTime); err != nil {
		return 0, fmt.Errorf("parse the process start time: %w", err)
	}
	return startTime, nil
}

// State returns the state that identifies the helper.
func (h *Process) State() State {
	return h.state
}

// Alive returns true while the helper process runs.
func (h *Process) Alive() bool {
	return !h.exited(0)
}

// exited waits until the helper stops or the timeout ends. It returns true
// when the helper stopped, or when Stop or Release closed the pidfd.
func (h *Process) exited(timeout time.Duration) bool {
	exited := false
	if err := h.usePidfd(func(fd int) error {
		var err error
		exited, err = pollExit(fd, timeout)
		return err
	}); err != nil {
		if errors.Is(err, os.ErrClosed) {
			return true
		}
		// The state is not known. Do not tell that the helper stopped, because
		// the caller then does not stop the processes of the task.
		h.logger.Warn("failed to check a helper", "helper", h.name, "pid", h.state.Pid, "error", err)
	}
	return exited
}

// pollExit waits until the process of the pidfd fd stops or the timeout ends.
// It returns true when the process stopped.
func pollExit(fd int, timeout time.Duration) (bool, error) {
	// The kernel gives file descriptors below its open file limit, which is
	// far below 2^31.
	fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}} //nolint:gosec // G115: a file descriptor fits in int32.
	deadline := time.Now().Add(timeout)
	// semscope: allow(NASA-P10-02) The loop tries again only after a signal, and the wait ends at the deadline.
	for {
		wait := max(time.Until(deadline), 0)
		n, err := unix.Poll(fds, int((wait + time.Millisecond - 1).Milliseconds()))
		if errors.Is(err, unix.EINTR) {
			// The Go runtime sends signals to its threads. The signal tells
			// nothing about the helper.
			continue
		}
		if err != nil {
			return false, fmt.Errorf("poll the pidfd: %w", err)
		}
		return n > 0, nil
	}
}

// usePidfd calls f with the descriptor of the pidfd. It keeps the descriptor
// open during the call, and returns os.ErrClosed after a close.
// semscope: allow(NASA-P10-09) SyscallConn takes a function, so that a close cannot occur during the call.
func (h *Process) usePidfd(f func(fd int) error) error {
	conn, err := h.pidfd.SyscallConn()
	if err != nil {
		return fmt.Errorf("use the pidfd: %w", err)
	}
	var callErr error
	if err := conn.Control(func(fd uintptr) { callErr = f(int(fd)) }); err != nil {
		// Control gives an error only for a closed file, but that error is
		// not os.ErrClosed.
		return fmt.Errorf("use the pidfd: %w: %w", os.ErrClosed, err)
	}
	return callErr
}

// Stop stops the helper: it sends SIGTERM, and SIGKILL if the helper does not
// stop in stopTimeout. Then it releases the pidfd. Do not use h after Stop.
func (h *Process) Stop() error {
	defer h.closePidfd()
	if err := h.signal(unix.SIGTERM); err != nil {
		return nil
	}
	if h.exited(stopTimeout) {
		return nil
	}
	if err := h.signal(unix.SIGKILL); err != nil {
		return nil
	}
	if h.exited(killTimeout) {
		return nil
	}
	return fmt.Errorf("the helper %s %d did not stop", h.name, h.state.Pid)
}

// signal sends sig to the helper. It returns an error when the helper does
// not run.
func (h *Process) signal(sig unix.Signal) error {
	return h.usePidfd(func(fd int) error {
		return unix.PidfdSendSignal(fd, sig, nil, 0)
	})
}

// Release releases the pidfd of h. The helper continues to run. Do not use h
// after Release.
func (h *Process) Release() {
	h.closePidfd()
}

// closeFile closes f and logs an error.
func closeFile(f *os.File, logger *slog.Logger) {
	if err := f.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
		logger.Debug("failed to close a pipe of a helper", "error", err)
	}
}

// closePidfd releases the pidfd of h.
func (h *Process) closePidfd() {
	if err := h.pidfd.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
		h.logger.Debug("failed to close the pidfd of a helper", "helper", h.name, "error", err)
	}
}
