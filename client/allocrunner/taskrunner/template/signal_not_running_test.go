// SPDX-License-Identifier: MPL-2.0

package template

import (
	"errors"
	"os"
	"syscall"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client/allocrunner/taskrunner/interfaces"
	"github.com/shoenig/test/must"
)

// TestTaskTemplateManager_Signal_TaskNotRunning makes sure that a template
// re-render does not kill a task that does not run, for example during a
// restart. The task reads the new template when it starts. An old bug killed
// the task and marked it as failed.
func TestTaskTemplateManager_Signal_TaskNotRunning(t *testing.T) {
	ci.Parallel(t)

	newManager := func(signalErr error) (*TaskTemplateManager, *MockTaskHooks) {
		hooks := NewMockTaskHooks()
		hooks.SignalError = signalErr
		tm := &TaskTemplateManager{
			config:  &TaskTemplateManagerConfig{Lifecycle: hooks, Events: hooks},
			signals: map[string]os.Signal{"SIGHUP": syscall.SIGHUP},
		}
		return tm, hooks
	}

	tm, hooks := newManager(interfaces.ErrTaskNotRunning)
	tm.handleChangeModeSignal(map[string]struct{}{"SIGHUP": {}})
	must.Nil(t, hooks.KillEvent, must.Sprint("the template manager killed a task that does not run"))

	tm, hooks = newManager(errors.New("signal failed"))
	tm.handleChangeModeSignal(map[string]struct{}{"SIGHUP": {}})
	must.NotNil(t, hooks.KillEvent)
	must.StrContains(t, hooks.KillEvent.DisplayMessage, "failed to send signals")
}
