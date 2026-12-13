// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package executor

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/infrashift/openronin/client/lib/helperproc"
	"github.com/infrashift/openronin/drivers/shared/executor/taskexec"
	"github.com/infrashift/openronin/helper/assert"
	"github.com/infrashift/openronin/helper/logging"
	"github.com/infrashift/openronin/helper/stats"
)

// socketIDBytes is the number of random bytes in the socket name of a helper.
const socketIDBytes = 16

// State identifies the executor helper of a task. A driver keeps it in the
// state of the task, so that it can find the helper again after an agent
// restart.
type State struct {
	// Pid is the process ID of the helper.
	Pid int

	// StartTime is the start time of the helper process, in clock ticks
	// after the boot of the host.
	StartTime uint64

	// Socket is the name of the abstract Unix socket of the helper.
	Socket string
}

// Helper is the executor helper process of one task.
type Helper struct {
	proc   *helperproc.Process
	socket string
	logger *slog.Logger
}

// State returns the state that identifies the helper.
func (h *Helper) State() *State {
	st := h.proc.State()
	return &State{Pid: st.Pid, StartTime: st.StartTime, Socket: h.socket}
}

// Exited returns true when the helper process does not run.
func (h *Helper) Exited() bool {
	return !h.proc.Alive()
}

// Kill stops the helper process. The task process continues to run, so stop
// it first with Executor.Shutdown.
func (h *Helper) Kill() {
	if err := h.proc.Stop(); err != nil {
		h.logger.Warn("failed to stop the executor helper", "error", err)
	}
}

// CreateExecutor starts an executor helper for a task, and returns the
// executor and the helper.
func CreateExecutor(logger *slog.Logger, executorConfig *Config) (Executor, *Helper, error) {
	assert.That(executorConfig != nil, "CreateExecutor needs a configuration")
	logger = logging.Named(logger, "executor")
	executorConfig.CPUTotalTicks = stats.CpuTotalTicks()
	socket, err := socketName()
	if err != nil {
		return nil, nil, err
	}
	cfg := &taskexec.Config{
		Socket:        socket,
		LogFile:       executorConfig.LogFile,
		LogLevel:      executorConfig.LogLevel,
		Path:          os.Getenv("PATH"),
		FSIsolation:   executorConfig.FSIsolation,
		CPUTotalTicks: executorConfig.CPUTotalTicks,
	}
	proc, err := helperproc.Start(helperproc.Path(taskexec.Name, logger), taskexec.Name, cfg, logger)
	if err != nil {
		return nil, nil, fmt.Errorf("start the executor helper: %w", err)
	}
	h := &Helper{proc: proc, socket: socket, logger: logger}
	return newHelperExecutor(h, logger), h, nil
}

// ReattachToExecutor finds the executor helper of a task again, for example
// after an agent restart. It returns an error if the process st.Pid is not
// that helper.
func ReattachToExecutor(st *State, logger *slog.Logger) (Executor, *Helper, error) {
	if st == nil || st.Socket == "" {
		return nil, nil, errors.New("the executor state is not complete")
	}
	logger = logging.Named(logger, "executor")
	proc, err := helperproc.Reattach(helperproc.State{Pid: st.Pid, StartTime: st.StartTime}, taskexec.Name, logger)
	if err != nil {
		return nil, nil, err
	}
	h := &Helper{proc: proc, socket: st.Socket, logger: logger}
	return newHelperExecutor(h, logger), h, nil
}

// newHelperExecutor returns an executor that calls the helper h.
func newHelperExecutor(h *Helper, logger *slog.Logger) Executor {
	return &helperExecutor{client: taskexec.NewClient(h.socket, h.proc.State().Pid), logger: logger}
}

// socketName returns a new random name for the socket of a helper.
func socketName() (string, error) {
	b := make([]byte, socketIDBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("make a socket name: %w", err)
	}
	return taskexec.Name + "." + hex.EncodeToString(b), nil
}

// IsolationMode returns the namespace isolation mode as determined from agent
// plugin configuration and task driver configuration. The task configuration
// takes precedence, if it is configured.
func IsolationMode(plugin, task string) string {
	if task != "" {
		return task
	}
	return plugin
}
