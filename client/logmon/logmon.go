// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

// Package logmon starts and stops the log helper of a task (ADR-0015). The
// helper is a separate process, so it continues to copy the task output when
// the agent restarts. See package helper for the helper itself.
package logmon

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	hclog "github.com/hashicorp/go-hclog"
	"github.com/hashicorp/nomad/client/logmon/helper"
	"github.com/hashicorp/nomad/client/logmon/tasklog"
	"github.com/hashicorp/nomad/helper/assert"
	"golang.org/x/sys/unix"
)

// LogConfig is the log configuration of one task.
type LogConfig = tasklog.Config

const (
	// readyTimeout is the maximum time that Start waits for the ready line.
	readyTimeout = 10 * time.Second

	// stopTimeout is the maximum time that Stop waits after SIGTERM. Then
	// Stop sends SIGKILL.
	stopTimeout = 5 * time.Second

	// killTimeout is the maximum time that Stop waits after SIGKILL.
	killTimeout = time.Second
)

// State identifies a helper process. The task runner keeps it in its hook
// state, so that the agent can find the helper again after a restart.
type State struct {
	// Pid is the process ID of the helper.
	Pid int

	// StartTime is the start time of the helper process, in clock ticks
	// after the boot of the host (field 22 of /proc/<pid>/stat).
	StartTime uint64
}

// Helper is the log helper process of one task.
type Helper struct {
	state State

	// pidfd refers to the helper process. A signal through pidfd cannot go
	// to a different process that has the same process ID later.
	pidfd int

	logger hclog.Logger
}

// Start starts a log helper for cfg. It returns when the helper reports that
// both FIFOs exist, so the task can open them.
func Start(cfg *LogConfig, logger hclog.Logger) (*Helper, error) {
	assert.That(cfg != nil, "Start needs a configuration")
	return start(helperPath(logger), cfg, logger)
}

// helperPath returns the path of the helper program. A release installs it in
// the directory of the agent binary. If it is not there, the agent binary
// runs as the helper. The init function of this package runs the helper when
// argument 0 is helper.Name. That uses more memory.
func helperPath(logger hclog.Logger) string {
	exe, err := os.Executable()
	if err != nil {
		logger.Warn("cannot find the agent binary", "error", err)
		return helper.Name
	}
	path := filepath.Join(filepath.Dir(exe), helper.Name)
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0 {
		return path
	}
	logger.Warn("the log helper is not next to the agent binary; the agent binary runs as the log helper", "path", path)
	return exe
}

// start starts the program at path as the log helper for cfg.
func start(path string, cfg *LogConfig, logger hclog.Logger) (*Helper, error) {
	data, err := json.Marshal(cfg)
	if err != nil {
		return nil, fmt.Errorf("encode the log configuration: %w", err)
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
		Args:        []string{helper.Name},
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
		return nil, fmt.Errorf("start the log helper %q: %w", path, err)
	}
	go forwardLogs(logR, logger)

	h, err := newHelper(cmd.Process.Pid, logger)
	// Reap the helper when it stops. newHelper must come first, because
	// after the reap the process ID can belong to a different process.
	go reap(cmd, logger)
	if err != nil {
		return nil, err
	}
	if err := waitReady(readyR); err != nil {
		if serr := h.Stop(); serr != nil {
			logger.Warn("failed to stop the log helper", "error", serr)
		}
		return nil, err
	}
	return h, nil
}

// newHelper returns a Helper for the child process pid.
func newHelper(pid int, logger hclog.Logger) (*Helper, error) {
	pidfd, err := unix.PidfdOpen(pid, 0)
	if err != nil {
		return nil, fmt.Errorf("open a pidfd for the log helper: %w", err)
	}
	h := &Helper{state: State{Pid: pid}, pidfd: pidfd, logger: logger}
	if h.state.StartTime, err = processStartTime(pid); err != nil {
		h.closePidfd()
		return nil, err
	}
	return h, nil
}

// reap waits for the end of the helper process cmd.
func reap(cmd *exec.Cmd, logger hclog.Logger) {
	if err := cmd.Wait(); err != nil {
		logger.Debug("the log helper stopped", "error", err)
	}
}

// forwardLogs writes each log line of the helper to logger, at the level of
// the line.
func forwardLogs(r *os.File, logger hclog.Logger) {
	defer closeFile(r, logger)
	w := logger.StandardWriter(&hclog.StandardLoggerOptions{InferLevels: true})
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		if _, err := w.Write(scanner.Bytes()); err != nil {
			return
		}
	}
}

// waitReady reads the ready line of the helper from r.
func waitReady(r *os.File) error {
	if err := r.SetReadDeadline(time.Now().Add(readyTimeout)); err != nil {
		return fmt.Errorf("set the ready deadline: %w", err)
	}
	line, err := bufio.NewReader(r).ReadString('\n')
	if err != nil {
		return fmt.Errorf("the log helper did not report ready: %w", err)
	}
	if strings.TrimSpace(line) != helper.ReadyLine {
		return fmt.Errorf("the log helper wrote %q in place of the ready line", line)
	}
	return nil
}

// Reattach finds the helper of st again, for example after an agent restart.
// It returns an error if the process st.Pid is not that helper. Then the
// caller must not send a signal to st.Pid.
func Reattach(st State, logger hclog.Logger) (*Helper, error) {
	if st.Pid <= 0 || st.StartTime == 0 {
		return nil, fmt.Errorf("the helper state is not complete: %+v", st)
	}
	pidfd, err := unix.PidfdOpen(st.Pid, 0)
	if err != nil {
		return nil, fmt.Errorf("process %d does not run: %w", st.Pid, err)
	}
	h := &Helper{state: st, pidfd: pidfd, logger: logger}
	// Check the process after the pidfd open. Then the pidfd refers to
	// the checked process.
	if err := checkHelperProcess(st); err != nil {
		h.closePidfd()
		return nil, fmt.Errorf("process %d is not the log helper of this task: %w", st.Pid, err)
	}
	return h, nil
}

// checkHelperProcess returns an error if the process st.Pid did not start at
// st.StartTime, or if its command line is not that of the helper.
func checkHelperProcess(st State) error {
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
	if string(cmdline) != helper.Name+"\x00" {
		return errors.New("the command line is not that of the log helper")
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
func (h *Helper) State() State {
	return h.state
}

// Alive returns true while the helper process runs.
func (h *Helper) Alive() bool {
	return !h.exited(0)
}

// exited returns true if the helper process stops within timeout.
func (h *Helper) exited(timeout time.Duration) bool {
	// The kernel gives file descriptors below its open file limit, which is
	// far below 2^31.
	fds := []unix.PollFd{{Fd: int32(h.pidfd), Events: unix.POLLIN}} //nolint:gosec // G115: a file descriptor fits in int32.
	n, err := unix.Poll(fds, int(timeout.Milliseconds()))
	if err != nil {
		// The pidfd is not usable, so the agent cannot reach the helper.
		return true
	}
	return n > 0
}

// Stop stops the helper: it sends SIGTERM, and SIGKILL if the helper does not
// stop in stopTimeout. Then it releases the pidfd. Do not use h after Stop.
func (h *Helper) Stop() error {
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
	return fmt.Errorf("the log helper %d did not stop", h.state.Pid)
}

// signal sends sig to the helper. It returns an error when the helper does
// not run.
func (h *Helper) signal(sig unix.Signal) error {
	return unix.PidfdSendSignal(h.pidfd, sig, nil, 0)
}

// closeFile closes f and logs an error.
func closeFile(f *os.File, logger hclog.Logger) {
	if err := f.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
		logger.Debug("failed to close a pipe of the log helper", "error", err)
	}
}

// closePidfd releases the pidfd of h.
func (h *Helper) closePidfd() {
	if err := unix.Close(h.pidfd); err != nil {
		h.logger.Debug("failed to close the pidfd of the log helper", "error", err)
	}
}
