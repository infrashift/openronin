// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"testing"
	"time"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/shoenig/test/must"
	"github.com/shoenig/test/wait"
)

// TestBlockedEvals_Unblock_DoesNotBlock makes sure that Unblock does not
// block when the capacity watcher falls behind. The FSM calls Unblock while
// it applies a Raft log, so a blocked Unblock stops all Raft applies. An old
// bug sent each update on a channel with a fixed buffer, and the send
// blocked when the buffer was full.
func TestBlockedEvals_Unblock_DoesNotBlock(t *testing.T) {
	ci.Parallel(t)

	broker := testBroker(t, 0)
	broker.SetEnabled(true)
	blocked := NewBlockedEvals(broker, testlog.HCLogger(t))

	// Enable the tracker but do not start the watcher yet, so nothing reads
	// the updates. This is a watcher that falls behind.
	blocked.l.Lock()
	blocked.enabled = true
	blocked.l.Unlock()

	e := mock.Eval()
	e.Status = structs.EvalStatusBlocked
	e.ClassEligibility = map[string]bool{"v1:123": true}
	blocked.Block(e)

	const updates = 20000
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < updates; i++ {
			blocked.Unblock("v1:123", uint64(1000+i))
		}
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Unblock blocked while the watcher was behind")
	}

	// Start the watcher. It must unblock the evaluation.
	go blocked.watchCapacity(blocked.stopCh, blocked.capacityChangeCh)
	t.Cleanup(func() { blocked.SetEnabled(false) })
	must.Wait(t, wait.InitialSuccess(
		wait.BoolFunc(func() bool {
			return broker.Stats().TotalReady == 1
		}),
		wait.Timeout(10*time.Second),
		wait.Gap(20*time.Millisecond),
	))
	must.Zero(t, blocked.Stats().TotalBlocked)
}
