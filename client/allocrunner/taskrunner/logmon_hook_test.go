// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package taskrunner

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client/allocrunner/interfaces"
	"github.com/infrashift/openronin/client/logmon"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/shoenig/test/must"
	"golang.org/x/exp/maps"
)

// Statically assert the logmon hook implements the expected interfaces
var _ interfaces.TaskPrestartHook = (*logmonHook)(nil)
var _ interfaces.TaskStopHook = (*logmonHook)(nil)

// newTestLogmonHook returns a logmon hook for task with logs in a new
// directory.
func newTestLogmonHook(t *testing.T, task *structs.Task) *logmonHook {
	t.Helper()
	hookConf := newLogMonHookConfig(task.Name, task.LogConfig, t.TempDir())
	runner := &TaskRunner{logmonHookConfig: hookConf}
	return newLogMonHook(runner, testlog.HCLogger(t))
}

// helperState decodes the log helper state of hook data.
func helperState(t *testing.T, data map[string]string) logmon.State {
	t.Helper()
	var st logmon.State
	must.NoError(t, json.Unmarshal([]byte(data[logmonStateKey]), &st))
	return st
}

// TestTaskRunner_LogmonHook_Reattach makes sure that the hook ignores a hook
// state that is empty or not valid. It also ignores the state of a process
// that is not a helper.
func TestTaskRunner_LogmonHook_Reattach(t *testing.T) {
	ci.Parallel(t)
	task := mock.BatchAlloc().Job.TaskGroups[0].Tasks[0]
	hook := newTestLogmonHook(t, task)

	must.Nil(t, hook.reattach(nil))
	must.Nil(t, hook.reattach(map[string]string{"foo": "bar"}))
	must.Nil(t, hook.reattach(map[string]string{logmonStateKey: "not json"}))
	must.Nil(t, hook.reattach(map[string]string{logmonStateKey: `{"Pid":1,"StartTime":1}`}))
}

// TestTaskRunner_LogmonHook_StartStop makes sure that the first Prestart
// starts a helper, that a later Prestart uses the same helper, and that Stop
// stops it.
func TestTaskRunner_LogmonHook_StartStop(t *testing.T) {
	ci.Parallel(t)
	task := mock.BatchAlloc().Job.TaskGroups[0].Tasks[0]
	hook := newTestLogmonHook(t, task)

	req := interfaces.TaskPrestartRequest{Task: task}
	resp := interfaces.TaskPrestartResponse{}

	// The hook is never done: it must run again after an agent restart.
	must.NoError(t, hook.Prestart(context.Background(), &req, &resp))
	t.Cleanup(func() { must.NoError(t, hook.Stop(context.Background(), nil, nil)) })
	must.False(t, resp.Done)
	orig := resp.State[logmonStateKey]
	must.NotEq(t, "", orig)

	// A Prestart with the previous state keeps the same helper.
	req.PreviousState = map[string]string{logmonStateKey: orig}
	must.NoError(t, hook.Prestart(context.Background(), &req, &resp))
	must.False(t, resp.Done)
	must.Eq(t, orig, resp.State[logmonStateKey])

	// A new hook, as after an agent restart, finds the same helper.
	restarted := newTestLogmonHook(t, task)
	restarted.config = hook.config
	resp2 := interfaces.TaskPrestartResponse{}
	must.NoError(t, restarted.Prestart(context.Background(), &req, &resp2))
	must.Eq(t, orig, resp2.State[logmonStateKey])

	// Stop with the state stops the helper.
	helper := restarted.helper
	stopReq := interfaces.TaskStopRequest{ExistingState: maps.Clone(resp.State)}
	must.NoError(t, restarted.Stop(context.Background(), &stopReq, nil))
	_, err := logmon.Reattach(helperState(t, resp.State), testlog.HCLogger(t))
	must.Error(t, err)
	must.Nil(t, restarted.helper)
	must.NotNil(t, helper)
}

// TestTaskRunner_LogmonHook_Disabled makes sure that the hook starts no
// helper and keeps no state when the task disables log collection.
func TestTaskRunner_LogmonHook_Disabled(t *testing.T) {
	ci.Parallel(t)
	task := mock.BatchAlloc().Job.TaskGroups[0].Tasks[0]
	task.LogConfig.Disabled = true
	hook := newTestLogmonHook(t, task)

	req := interfaces.TaskPrestartRequest{Task: task}
	resp := interfaces.TaskPrestartResponse{}
	must.NoError(t, hook.Prestart(context.Background(), &req, &resp))
	t.Cleanup(func() { must.NoError(t, hook.Stop(context.Background(), nil, nil)) })
	must.False(t, resp.Done)
	_, ok := resp.State[logmonStateKey]
	must.False(t, ok)
	must.Nil(t, hook.helper)

	// A nil previous state must not cause a panic.
	req.PreviousState = nil
	must.NoError(t, hook.Prestart(context.Background(), &req, &resp))

	stopReq := interfaces.TaskStopRequest{ExistingState: maps.Clone(resp.State)}
	must.NoError(t, hook.Stop(context.Background(), &stopReq, nil))
}
