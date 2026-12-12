// SPDX-License-Identifier: MPL-2.0

package taskrunner

import (
	"context"
	"testing"
	"time"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/shoenig/test/must"
)

// TestTaskRunner_TerminalBeforeStart_DoesNotStartTask makes sure that a task
// does not start when its allocation becomes terminal while the task waits
// for its start condition. The prestart hooks do not run for a terminal
// allocation. An old bug then started the task without them.
func TestTaskRunner_TerminalBeforeStart_DoesNotStartTask(t *testing.T) {
	ci.Parallel(t)

	alloc := mock.BatchAlloc()
	task := alloc.Job.TaskGroups[0].Tasks[0]
	task.Driver = "mock_driver"
	task.Config = map[string]any{"run_for": "1s"}

	conf, cleanup := testTaskRunnerConfig(t, alloc, task.Name)
	t.Cleanup(cleanup)
	startCh := make(chan struct{})
	conf.StartConditionMetCh = startCh
	updater := NewMockTaskStateUpdater()
	conf.StateUpdater = updater

	tr, err := NewTaskRunner(conf)
	must.NoError(t, err)
	go tr.Run()
	t.Cleanup(func() {
		// The task is dead at the end of the test, so Kill can fail.
		if err := tr.Kill(context.Background(), structs.NewTaskEvent("cleanup")); err != nil {
			t.Logf("kill at cleanup: %v", err)
		}
	})

	// Run reports the first task state immediately before it waits for the
	// start condition. Give it time to reach the wait.
	select {
	case <-updater.ch:
	case <-time.After(10 * time.Second):
		t.Fatal("the task runner did not report its state")
	}
	time.Sleep(200 * time.Millisecond)

	// The server stops the allocation while the task waits.
	stopped := alloc.Copy()
	stopped.DesiredStatus = structs.AllocDesiredStatusStop
	tr.Update(stopped)
	close(startCh)

	testWaitForTaskToDie(t, tr)
	for _, ev := range tr.TaskState().Events {
		must.NotEq(t, structs.TaskStarted, ev.Type,
			must.Sprint("the task started without its prestart hooks"))
	}
}
