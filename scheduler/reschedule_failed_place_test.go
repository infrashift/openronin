// SPDX-License-Identifier: MPL-2.0

package scheduler

import (
	"testing"
	"time"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/uuid"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/shoenig/test/must"
)

// TestServiceSched_Reschedule_FailedPlacementKeepsTracker makes sure that the
// scheduler does not stop a failed allocation when it cannot place a new
// allocation for it. The failed allocation holds the reschedule tracker. An
// old bug stopped it anyway. The next new allocation then had no previous
// allocation, so it lost the tracker and the limits of the reschedule policy.
func TestServiceSched_Reschedule_FailedPlacementKeepsTracker(t *testing.T) {
	ci.Parallel(t)

	h := NewHarness(t)
	node := mock.Node()
	must.NoError(t, h.State.UpsertNode(structs.MsgTypeTestSetup, h.NextIndex(), node))

	job := mock.Job()
	job.TaskGroups[0].Count = 1
	job.TaskGroups[0].ReschedulePolicy = &structs.ReschedulePolicy{
		Attempts:      1,
		Interval:      15 * time.Minute,
		Delay:         5 * time.Second,
		DelayFunction: "constant",
	}
	must.NoError(t, h.State.UpsertJob(structs.MsgTypeTestSetup, h.NextIndex(), nil, job))

	now := time.Now()
	failed := mock.Alloc()
	failed.Job = job
	failed.JobID = job.ID
	failed.NodeID = node.ID
	failed.Name = structs.AllocName(job.ID, job.TaskGroups[0].Name, 0)
	failed.ClientStatus = structs.AllocClientStatusFailed
	failed.TaskStates = map[string]*structs.TaskState{"web": {
		State:      structs.TaskStateDead,
		StartedAt:  now.Add(-time.Hour),
		FinishedAt: now.Add(-10 * time.Second),
	}}
	must.NoError(t, h.State.UpsertAllocs(structs.MsgTypeTestSetup, h.NextIndex(), []*structs.Allocation{failed}))

	// No node can take a new allocation.
	must.NoError(t, h.State.UpdateNodeEligibility(structs.MsgTypeTestSetup, h.NextIndex(),
		node.ID, structs.NodeSchedulingIneligible, time.Now().UnixNano(), nil))

	process := func() {
		eval := &structs.Evaluation{
			Namespace:   structs.DefaultNamespace,
			ID:          uuid.Generate(),
			Priority:    50,
			TriggeredBy: structs.EvalTriggerNodeUpdate,
			JobID:       job.ID,
			Status:      structs.EvalStatusPending,
		}
		must.NoError(t, h.State.UpsertEvals(structs.MsgTypeTestSetup, h.NextIndex(), []*structs.Evaluation{eval}))
		must.NoError(t, h.Process(NewServiceScheduler, eval))
	}
	process()

	out, err := h.State.AllocByID(nil, failed.ID)
	must.NoError(t, err)
	must.Eq(t, structs.AllocDesiredStatusRun, out.DesiredStatus,
		must.Sprint("the scheduler stopped the failed allocation without a replacement"))

	// A node is free again. The new allocation must have the failed
	// allocation as its previous allocation, with a reschedule event.
	must.NoError(t, h.State.UpdateNodeEligibility(structs.MsgTypeTestSetup, h.NextIndex(),
		node.ID, structs.NodeSchedulingEligible, time.Now().UnixNano(), nil))
	process()

	allocs, err := h.State.AllocsByJob(nil, job.Namespace, job.ID, false)
	must.NoError(t, err)
	must.Len(t, 2, allocs)
	for _, a := range allocs {
		if a.ID == failed.ID {
			must.Eq(t, structs.AllocDesiredStatusStop, a.DesiredStatus)
			continue
		}
		must.Eq(t, failed.ID, a.PreviousAllocation)
		must.NotNil(t, a.RescheduleTracker)
		must.Len(t, 1, a.RescheduleTracker.Events)
	}
}
