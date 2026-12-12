// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package taskrunner

import (
	"context"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client/allocrunner/interfaces"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/shoenig/test/must"
	"github.com/shoenig/test/wait"
)

// TestTaskRunner_LogmonHook_StartCrashStop makes sure that the hook starts a
// new helper when the helper of the previous state stopped, for example
// after a crash.
func TestTaskRunner_LogmonHook_StartCrashStop(t *testing.T) {
	ci.Parallel(t)
	task := mock.BatchAlloc().Job.TaskGroups[0].Tasks[0]
	hook := newTestLogmonHook(t, task)

	req := interfaces.TaskPrestartRequest{Task: task}
	resp := interfaces.TaskPrestartResponse{}
	must.NoError(t, hook.Prestart(context.Background(), &req, &resp))
	t.Cleanup(func() { must.NoError(t, hook.Stop(context.Background(), nil, nil)) })
	orig := resp.State[logmonStateKey]
	pid := helperState(t, resp.State).Pid
	must.Positive(t, pid)

	// Kill the helper, and wait for its end.
	proc, err := os.FindProcess(pid)
	must.NoError(t, err)
	must.NoError(t, proc.Signal(os.Kill))
	must.Wait(t, wait.InitialSuccess(
		wait.BoolFunc(func() bool { return !hook.helper.Alive() }),
		wait.Timeout(5*time.Second),
		wait.Gap(10*time.Millisecond),
	))

	// The next Prestart starts a new helper with a new state.
	req.PreviousState = map[string]string{logmonStateKey: orig}
	resp = interfaces.TaskPrestartResponse{}
	must.NoError(t, hook.Prestart(context.Background(), &req, &resp))
	must.NotEq(t, orig, resp.State[logmonStateKey])
	newPid := helperState(t, resp.State).Pid
	must.NoError(t, syscall.Kill(newPid, 0))

	must.NoError(t, hook.Stop(context.Background(), nil, nil))
}
