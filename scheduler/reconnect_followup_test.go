// SPDX-License-Identifier: MPL-2.0

package scheduler

import (
	"testing"
	"time"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/pointer"
	"github.com/infrashift/openronin/helper/uuid"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/shoenig/test/must"
)

// TestServiceSched_Reconnect_ClearsFollowupEval makes sure that the
// scheduler removes the link to the follow-up eval of a disconnect when the
// allocation reconnects. An old bug kept the link. The allocation then had a
// follow-up eval. So when it failed later, the reconciler did not make a new
// one, and the scheduler did not reschedule the allocation.
func TestServiceSched_Reconnect_ClearsFollowupEval(t *testing.T) {
	ci.Parallel(t)

	h := NewHarness(t)
	node := mock.Node()
	must.NoError(t, h.State.UpsertNode(structs.MsgTypeTestSetup, h.NextIndex(), node))

	job := mock.Job()
	job.TaskGroups[0].Count = 1
	job.TaskGroups[0].MaxClientDisconnect = pointer.Of(time.Hour)
	job.TaskGroups[0].ReschedulePolicy = &structs.ReschedulePolicy{
		Unlimited:     true,
		Delay:         time.Minute,
		DelayFunction: "constant",
	}
	must.NoError(t, h.State.UpsertJob(structs.MsgTypeTestSetup, h.NextIndex(), nil, job))

	// The client of the allocation lost contact with the servers. The
	// allocation has the follow-up eval of the disconnect, and now runs again
	// on its node.
	staleEvalID := uuid.Generate()
	alloc := mock.Alloc()
	alloc.Job = job
	alloc.JobID = job.ID
	alloc.NodeID = node.ID
	alloc.Name = structs.AllocName(job.ID, job.TaskGroups[0].Name, 0)
	alloc.ClientStatus = structs.AllocClientStatusRunning
	alloc.FollowupEvalID = staleEvalID
	alloc.AllocStates = []*structs.AllocState{{
		Field: structs.AllocStateFieldClientStatus,
		Value: structs.AllocClientStatusUnknown,
		Time:  time.Now().Add(-time.Minute),
	}}
	must.NoError(t, h.State.UpsertAllocs(structs.MsgTypeTestSetup, h.NextIndex(), []*structs.Allocation{alloc}))

	process := func(trigger string) {
		eval := &structs.Evaluation{
			Namespace:   structs.DefaultNamespace,
			ID:          uuid.Generate(),
			Priority:    50,
			TriggeredBy: trigger,
			JobID:       job.ID,
			NodeID:      node.ID,
			Status:      structs.EvalStatusPending,
		}
		must.NoError(t, h.State.UpsertEvals(structs.MsgTypeTestSetup, h.NextIndex(), []*structs.Evaluation{eval}))
		must.NoError(t, h.Process(NewServiceScheduler, eval))
	}

	process(structs.EvalTriggerNodeUpdate)
	stored, err := h.State.AllocByID(nil, alloc.ID)
	must.NoError(t, err)
	must.Eq(t, "", stored.FollowupEvalID,
		must.Sprint("the allocation kept the follow-up eval of its disconnect"))

	// Then the allocation fails. The reschedule delay is one minute, so the
	// scheduler must make a new follow-up eval.
	failed := stored.Copy()
	failed.ClientStatus = structs.AllocClientStatusFailed
	failed.TaskStates = map[string]*structs.TaskState{"web": {
		State:      structs.TaskStateDead,
		Failed:     true,
		StartedAt:  time.Now().Add(-time.Hour),
		FinishedAt: time.Now(),
	}}
	must.NoError(t, h.State.UpdateAllocsFromClient(structs.MsgTypeTestSetup, h.NextIndex(), []*structs.Allocation{failed}))

	h.CreateEvals = nil
	process(structs.EvalTriggerRetryFailedAlloc)
	must.Len(t, 1, h.CreateEvals,
		must.Sprint("the scheduler did not make a follow-up eval for the failed allocation"))
	must.Positive(t, h.CreateEvals[0].WaitUntil.Unix())
}
