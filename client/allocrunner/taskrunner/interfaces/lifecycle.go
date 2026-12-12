// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package interfaces

import (
	"context"
	"errors"

	"github.com/infrashift/openronin/nomad/structs"
)

// ErrTaskNotRunning is the error of a lifecycle call for a task that does not
// run, for example a task in a restart.
//
// semscope: allow(NASA-P10-06) A sentinel error must be a package value, so callers can check it with errors.Is.
var ErrTaskNotRunning = errors.New("Task not running") //nolint:staticcheck // ST1005: the CLI and the tests match this text.

type TaskLifecycle interface {
	// Restart a task in place. If failure=false then the restart does not
	// count as an attempt in the restart policy.
	Restart(ctx context.Context, event *structs.TaskEvent, failure bool) error

	// Sends a signal to a task.
	Signal(event *structs.TaskEvent, signal string) error

	// Kill a task permanently.
	Kill(ctx context.Context, event *structs.TaskEvent) error

	// IsRunning returns true if the task runner has a handle to the task
	// driver, which is useful for distinguishing restored tasks during
	// prestart hooks. But note that the driver handle could go away after you
	// check this, so callers should make sure they're handling that case
	// safely. Ideally prestart hooks should be idempotent whenever possible
	// to handle restored tasks; use this as an escape hatch.
	IsRunning() bool
}
