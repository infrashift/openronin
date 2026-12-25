// SPDX-License-Identifier: MPL-2.0

package drainer

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/shoenig/test/must"
	"golang.org/x/time/rate"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/state"
	"github.com/infrashift/openronin/nomad/structs"
)

// blockingRaft holds each drain update. It sends a channel to calls when an
// update starts, and the update ends when the test closes that channel.
type blockingRaft struct {
	calls chan chan struct{}
}

func (r *blockingRaft) AllocUpdateDesiredTransition(map[string]*structs.DesiredTransition, []*structs.Evaluation) (uint64, error) {
	release := make(chan struct{})
	r.calls <- release
	<-release
	return 1, nil
}

func (r *blockingRaft) NodesDrainComplete([]string, *structs.NodeEvent) (uint64, error) {
	return 1, nil
}

// TestNodeDrainer_EnableAgain_OneLoop makes sure that the event loop of the
// drainer stops when a server becomes leader again. An old bug let the loop
// read the context from the drainer. If the loop did work at that time, it got
// the new context and did not stop. Then two loops did the drains.
func TestNodeDrainer_EnableAgain_OneLoop(t *testing.T) {
	ci.Parallel(t)

	// Each SetEnabled call takes the next job watcher.
	watchers := make(chan *MockJobWatcher, 2)
	first := &MockJobWatcher{drainCh: make(chan *DrainRequest), jobs: map[structs.NamespacedID]struct{}{}}
	second := &MockJobWatcher{drainCh: make(chan *DrainRequest), jobs: map[structs.NamespacedID]struct{}{}}
	watchers <- first
	watchers <- second

	raft := &blockingRaft{calls: make(chan chan struct{}, 3)}
	drainer := NewNodeDrainer(&NodeDrainerConfig{
		Logger: testlog.Logger(t),
		Raft:   raft,
		JobFactory: func(context.Context, *rate.Limiter, *state.StateStore, *slog.Logger) DrainingJobWatcher {
			return <-watchers
		},
		NodeFactory: func(context.Context, *rate.Limiter, *state.StateStore, *slog.Logger, NodeTracker) DrainingNodeWatcher {
			return nil
		},
		DrainDeadlineFactory: func(context.Context) DrainDeadlineNotifier {
			return &MockDeadlineNotifier{nodes: map[string]struct{}{}}
		},
		StateQueriesPerSecond: 100,
		BatchUpdateInterval:   time.Millisecond,
	})
	request := func() *DrainRequest { return NewDrainRequest([]*structs.Allocation{mock.Alloc()}) }

	// The first loop is busy with a drain when the server becomes leader again.
	drainer.SetEnabled(true, nil)
	firstReq := request()
	first.drainCh <- firstReq
	releaseFirst := <-raft.calls
	drainer.SetEnabled(true, nil)
	defer drainer.SetEnabled(false, nil)

	// The second loop takes a drain and is then busy.
	secondReq := request()
	second.drainCh <- secondReq
	releaseSecond := <-raft.calls

	// The first loop completes its drain. It must then stop, so nothing takes
	// the next drain.
	close(releaseFirst)
	must.NoError(t, firstReq.Resp.Wait())
	thirdReq := request()
	select {
	case second.drainCh <- thirdReq:
		t.Fatal("the first loop did not stop")
	case <-time.After(300 * time.Millisecond):
	}

	// The second loop continues after its drain.
	close(releaseSecond)
	must.NoError(t, secondReq.Resp.Wait())
	second.drainCh <- thirdReq
	close(<-raft.calls)
	must.NoError(t, thirdReq.Resp.Wait())
}
