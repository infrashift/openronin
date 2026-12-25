// SPDX-License-Identifier: MPL-2.0

package helperproc

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"testing"
	"time"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/shoenig/test/must"
	"golang.org/x/sys/unix"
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
	_, err = Reattach(State{Pid: cmd.Process.Pid, StartTime: startTime}, "ronin-test", testlog.Logger(t))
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

// sleepProcess starts a process that sleeps, and returns a Process for it.
func sleepProcess(t *testing.T) (*Process, *exec.Cmd) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, "sleep", "60")
	must.NoError(t, cmd.Start())
	h, err := newProcess("sleep", cmd.Process.Pid, testlog.Logger(t))
	must.NoError(t, err)
	t.Cleanup(func() {
		cancel()
		_ = cmd.Wait() //nolint:errcheck // The cancel kills the process, so Wait returns an error.
	})
	return h, cmd
}

// TestAlive_Signals makes sure that a signal to the thread of the agent does
// not make a helper look dead. The Go runtime sends SIGURG to its threads to
// stop long goroutines. An old bug read the EINTR error of poll as an exit of
// the helper. Then the driver did not stop the processes of the task.
func TestAlive_Signals(t *testing.T) {
	ci.Parallel(t)
	h, _ := sleepProcess(t)
	defer h.Release()

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	tid := unix.Gettid()
	done := make(chan struct{})
	sent := make(chan error, 1)
	go func() {
		for {
			select {
			case <-done:
				sent <- nil
				return
			default:
			}
			if err := unix.Tgkill(os.Getpid(), tid, unix.SIGURG); err != nil {
				sent <- err
				return
			}
		}
	}()

	dead := 0
	const checks = 10_000
	for range checks {
		if !h.Alive() {
			dead++
		}
	}
	// A wait must also continue after a signal.
	start := time.Now()
	exited := h.exited(200 * time.Millisecond)
	waited := time.Since(start)
	close(done)
	must.NoError(t, <-sent)
	must.Zero(t, dead, must.Sprintf("the helper looked dead in %d of %d checks", dead, checks))
	must.False(t, exited)
	must.GreaterEq(t, 200*time.Millisecond, waited)
}

// TestStop_ReusedDescriptor makes sure that a stopped helper does not use its
// pidfd again. The kernel gives the number of a closed descriptor to the next
// file. An old bug could then signal the helper of a different task.
func TestStop_ReusedDescriptor(t *testing.T) {
	// Not parallel: a different test can take the number of the descriptor.
	first, _ := sleepProcess(t)
	must.NoError(t, first.Stop())
	second, cmd := sleepProcess(t)
	defer second.Release()

	must.False(t, first.Alive())
	must.NoError(t, first.Stop())
	must.True(t, second.Alive(), must.Sprint("the second stop of a helper stopped a different helper"))
	must.NoError(t, cmd.Process.Signal(syscall.Signal(0)))
}
