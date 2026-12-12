// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

// Package logmon starts and stops the log helper of a task (ADR-0015). The
// helper is a separate process, so it continues to copy the task output when
// the agent restarts. See package helper for the helper itself, and package
// helperproc for the process control.
package logmon

import (
	hclog "github.com/hashicorp/go-hclog"
	"github.com/infrashift/openronin/client/lib/helperproc"
	"github.com/infrashift/openronin/client/logmon/helper"
	"github.com/infrashift/openronin/client/logmon/tasklog"
	"github.com/infrashift/openronin/helper/assert"
)

// LogConfig is the log configuration of one task.
type LogConfig = tasklog.Config

// State identifies a log helper process. The task runner keeps it in its
// hook state, so that the agent can find the helper again after a restart.
type State = helperproc.State

// Helper is the log helper process of one task.
type Helper = helperproc.Process

// Start starts a log helper for cfg. It returns when the helper reports that
// both FIFOs exist, so the task can open them.
func Start(cfg *LogConfig, logger hclog.Logger) (*Helper, error) {
	assert.That(cfg != nil, "Start needs a configuration")
	return helperproc.Start(helperproc.Path(helper.Name, logger), helper.Name, cfg, logger)
}

// Reattach finds the log helper of st again, for example after an agent
// restart. It returns an error if the process st.Pid is not that helper.
func Reattach(st State, logger hclog.Logger) (*Helper, error) {
	return helperproc.Reattach(st, helper.Name, logger)
}
