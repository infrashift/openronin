// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package taskrunner

import (
	"github.com/infrashift/openronin/client/allocrunner/taskrunner/interfaces"
	"github.com/infrashift/openronin/nomad/structs"
)

// ErrTaskNotRunning is the same value as in the interfaces package, so other
// packages can check for it with errors.Is.
//
// semscope: allow(NASA-P10-06) A sentinel error must be a package value, so callers can check it with errors.Is.
var ErrTaskNotRunning = interfaces.ErrTaskNotRunning

// NewHookError contains an underlying err and a pre-formatted task event.
func NewHookError(err error, taskEvent *structs.TaskEvent) error {
	return &hookError{
		err:       err,
		taskEvent: taskEvent,
	}
}

type hookError struct {
	taskEvent *structs.TaskEvent
	err       error
}

func (h *hookError) Error() string {
	return h.err.Error()
}

// Recoverable is true if the underlying error is recoverable.
func (h *hookError) IsRecoverable() bool {
	return structs.IsRecoverable(h.err)
}
