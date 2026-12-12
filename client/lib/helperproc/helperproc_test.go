// SPDX-License-Identifier: MPL-2.0

package helperproc

import (
	"context"
	"os"
	"os/exec"
	"syscall"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/shoenig/test/must"
)

// TestReattach_RefusesOtherProcess makes sure that Reattach refuses a process
// that is not the helper, also when its start time matches. After a host
// restart, a different process can have the process ID of the stored state.
// The agent must not send a signal to that process.
func TestReattach_RefusesOtherProcess(t *testing.T) {
	ci.Parallel(t)
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, "sleep", "60")
	must.NoError(t, cmd.Start())
	t.Cleanup(func() {
		cancel()
		_ = cmd.Wait() //nolint:errcheck // The cancel kills the process, so Wait returns an error.
	})

	startTime, err := processStartTime(cmd.Process.Pid)
	must.NoError(t, err)
	_, err = Reattach(State{Pid: cmd.Process.Pid, StartTime: startTime}, "ronin-test", testlog.HCLogger(t))
	must.ErrorContains(t, err, "not the helper ronin-test")

	// The other process still runs. Signal 0 only checks that.
	must.NoError(t, cmd.Process.Signal(syscall.Signal(0)))
}

// TestProcessStartTime makes sure that the parse of /proc/<pid>/stat finds
// the start time of this process, and refuses a process that does not run.
func TestProcessStartTime(t *testing.T) {
	ci.Parallel(t)
	startTime, err := processStartTime(os.Getpid())
	must.NoError(t, err)
	must.Positive(t, startTime)

	_, err = processStartTime(-1)
	must.Error(t, err)
}
