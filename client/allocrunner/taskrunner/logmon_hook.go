// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package taskrunner

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	hclog "github.com/hashicorp/go-hclog"
	"github.com/infrashift/openronin/client/allocrunner/interfaces"
	"github.com/infrashift/openronin/client/logmon"
	"github.com/infrashift/openronin/nomad/structs"
)

const (
	// logmonStateKey is the HookData key of the state of the log helper.
	logmonStateKey = "helper"
)

// logmonHook starts the log helper of the task and stops it (ADR-0015).
type logmonHook struct {
	runner *TaskRunner

	// helper is the log helper of the task, or nil.
	helper *logmon.Helper

	config *logmonHookConfig

	logger hclog.Logger
}

type logmonHookConfig struct {
	logDir     string
	disabled   bool
	stdoutFifo string
	stderrFifo string
}

func newLogMonHook(tr *TaskRunner, logger hclog.Logger) *logmonHook {
	hook := &logmonHook{
		runner: tr,
		config: tr.logmonHookConfig,
		logger: logger,
	}

	return hook
}

func newLogMonHookConfig(taskName string, logCfg *structs.LogConfig, logDir string) *logmonHookConfig {
	cfg := &logmonHookConfig{
		logDir:   logDir,
		disabled: logCfg.Disabled,
	}

	// If logging is disabled configure task's stdout/err to point to devnull
	if logCfg.Disabled {
		cfg.stdoutFifo = os.DevNull
		cfg.stderrFifo = os.DevNull
		return cfg
	}

	cfg.stdoutFifo = filepath.Join(logDir, fmt.Sprintf(".%s.stdout.fifo", taskName))
	cfg.stderrFifo = filepath.Join(logDir, fmt.Sprintf(".%s.stderr.fifo", taskName))
	return cfg
}

func (*logmonHook) Name() string {
	return "logmon"
}

// Prestart makes sure that a log helper runs for the task. After an agent
// restart, it uses the helper of the previous state again if that helper
// still runs. The hook is never done, so it runs again at each task restart.
func (h *logmonHook) Prestart(_ context.Context,
	req *interfaces.TaskPrestartRequest, resp *interfaces.TaskPrestartResponse,
) error {
	if h.isLoggingDisabled() {
		return nil
	}

	if h.helper == nil {
		h.helper = h.reattach(req.PreviousState)
	}
	if h.helper == nil || !h.helper.Alive() {
		helper, err := logmon.Start(h.logConfig(req.Task), h.logger)
		if err != nil {
			h.logger.Error("failed to start the log helper", "error", err)
			return structs.NewRecoverableError(err, true)
		}
		h.helper = helper
	}

	state, err := json.Marshal(h.helper.State())
	if err != nil {
		return fmt.Errorf("encode the log helper state: %w", err)
	}
	resp.State = map[string]string{logmonStateKey: string(state)}
	return nil
}

// logConfig returns the log configuration of task.
func (h *logmonHook) logConfig(task *structs.Task) *logmon.LogConfig {
	return &logmon.LogConfig{
		LogDir:        h.config.logDir,
		StdoutLogFile: fmt.Sprintf("%s.stdout", task.Name),
		StderrLogFile: fmt.Sprintf("%s.stderr", task.Name),
		StdoutFifo:    h.config.stdoutFifo,
		StderrFifo:    h.config.stderrFifo,
		MaxFiles:      task.LogConfig.MaxFiles,
		MaxFileSizeMB: task.LogConfig.MaxFileSizeMB,
	}
}

func (h *logmonHook) isLoggingDisabled() bool {
	if h.config.disabled {
		h.logger.Debug("log collection is disabled by task")
		return true
	}

	caps := h.runner.driverCapabilities
	if caps != nil && caps.DisableLogCollection {
		h.logger.Debug("log collection is disabled by driver")
		return true
	}

	return false
}

// reattach returns the log helper of the hook state data, or nil when that
// helper does not run.
func (h *logmonHook) reattach(data map[string]string) *logmon.Helper {
	raw := data[logmonStateKey]
	if raw == "" {
		return nil
	}
	var state logmon.State
	if err := json.Unmarshal([]byte(raw), &state); err != nil {
		h.logger.Warn("failed to decode the log helper state", "error", err)
		return nil
	}
	helper, err := logmon.Reattach(state, h.logger)
	if err != nil {
		h.logger.Debug("cannot use the previous log helper", "error", err)
		return nil
	}
	return helper
}

// Stop stops the log helper. After an agent restart, the agent can call Stop
// without Prestart. Then Stop finds the helper through the hook state.
func (h *logmonHook) Stop(_ context.Context, req *interfaces.TaskStopRequest, _ *interfaces.TaskStopResponse) error {
	if h.isLoggingDisabled() {
		return nil
	}

	if h.helper == nil && req != nil {
		h.helper = h.reattach(req.ExistingState)
	}
	if h.helper != nil {
		if err := h.helper.Stop(); err != nil {
			h.logger.Warn("failed to stop the log helper", "error", err)
		}
		h.helper = nil
	}
	return nil
}
