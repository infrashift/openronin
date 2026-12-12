// SPDX-License-Identifier: MPL-2.0

package client

import (
	"sync"
	"testing"
	"time"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client/allocrunner/interfaces"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/infrashift/openronin/helper/uuid"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/shoenig/test/must"
	"github.com/shoenig/test/wait"
)

// destroyRecorder is an alloc runner that only records Destroy. The other
// methods of the interface panic, and heartbeatStop does not call them.
type destroyRecorder struct {
	interfaces.AllocRunner
	id        string
	destroyed func(string)
}

func (d *destroyRecorder) Destroy() { d.destroyed(d.id) }

// TestHeartbeatStop_StopsManyAllocs makes sure that the heartbeat stop loop
// stops more than one allocation and still takes new allocations. An old bug
// sent each allocation to stop on a channel with one slot. The same loop
// reads that channel, so with two allocations the loop blocked for ever.
// Then allocHook blocked the client.
func TestHeartbeatStop_StopsManyAllocs(t *testing.T) {
	ci.Parallel(t)

	var l sync.Mutex
	destroyed := map[string]bool{}
	getRunner := func(id string) (interfaces.AllocRunner, error) {
		return &destroyRecorder{id: id, destroyed: func(id string) {
			l.Lock()
			defer l.Unlock()
			destroyed[id] = true
		}}, nil
	}

	shutdownCh := make(chan struct{})
	t.Cleanup(func() { close(shutdownCh) })
	h := newHeartbeatStop(getRunner, time.Hour, testlog.HCLogger(t), shutdownCh)
	go h.watch()

	d := 10 * time.Millisecond
	newAlloc := func() *structs.Allocation {
		return &structs.Allocation{
			ID:        uuid.Generate(),
			TaskGroup: "foo",
			Job: &structs.Job{TaskGroups: []*structs.TaskGroup{{
				Name: "foo", StopAfterClientDisconnect: &d,
			}}},
		}
	}
	a1, a2 := newAlloc(), newAlloc()
	h.allocHook(a1)
	h.allocHook(a2)

	// The client lost contact with the servers a minute ago.
	h.setLastOk(time.Now().Add(-time.Minute))

	must.Wait(t, wait.InitialSuccess(
		wait.BoolFunc(func() bool {
			l.Lock()
			defer l.Unlock()
			return destroyed[a1.ID] && destroyed[a2.ID]
		}),
		wait.Timeout(10*time.Second),
		wait.Gap(10*time.Millisecond),
	), must.Sprint("the loop did not stop both allocations"))

	done := make(chan struct{})
	go func() {
		h.allocHook(newAlloc())
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("allocHook blocked")
	}
}
