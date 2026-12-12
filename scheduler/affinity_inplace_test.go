// SPDX-License-Identifier: MPL-2.0

package scheduler

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/uuid"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/shoenig/test/must"
)

// TestServiceSched_JobModify_AffinitySpreadInPlace makes sure that a job
// update that changes only affinities and spreads updates the allocations in
// place. They are soft preferences, so the allocations still fit their
// nodes. An old bug stopped and placed the allocations again.
func TestServiceSched_JobModify_AffinitySpreadInPlace(t *testing.T) {
	ci.Parallel(t)

	h := NewHarness(t)
	node := mock.Node()
	must.NoError(t, h.State.UpsertNode(structs.MsgTypeTestSetup, h.NextIndex(), node))

	job := mock.Job()
	job.TaskGroups[0].Count = 1
	must.NoError(t, h.State.UpsertJob(structs.MsgTypeTestSetup, h.NextIndex(), nil, job))

	alloc := mock.Alloc()
	alloc.Job = job
	alloc.JobID = job.ID
	alloc.NodeID = node.ID
	alloc.Name = structs.AllocName(job.ID, job.TaskGroups[0].Name, 0)
	must.NoError(t, h.State.UpsertAllocs(structs.MsgTypeTestSetup, h.NextIndex(), []*structs.Allocation{alloc}))

	job2 := job.Copy()
	job2.TaskGroups[0].Affinities = []*structs.Affinity{{
		LTarget: "${node.datacenter}", RTarget: "dc1", Operand: "=", Weight: 50,
	}}
	job2.TaskGroups[0].Spreads = []*structs.Spread{{
		Attribute: "${node.datacenter}", Weight: 50,
	}}
	must.NoError(t, h.State.UpsertJob(structs.MsgTypeTestSetup, h.NextIndex(), nil, job2))

	eval := &structs.Evaluation{
		Namespace:   structs.DefaultNamespace,
		ID:          uuid.Generate(),
		Priority:    50,
		TriggeredBy: structs.EvalTriggerJobRegister,
		JobID:       job.ID,
		Status:      structs.EvalStatusPending,
	}
	must.NoError(t, h.State.UpsertEvals(structs.MsgTypeTestSetup, h.NextIndex(), []*structs.Evaluation{eval}))
	must.NoError(t, h.Process(NewServiceScheduler, eval))

	must.Len(t, 1, h.Plans)
	plan := h.Plans[0]
	must.MapEmpty(t, plan.NodeUpdate, must.Sprint("the update stopped the allocation"))
	placed := plan.NodeAllocation[node.ID]
	must.Len(t, 1, placed)
	must.Eq(t, alloc.ID, placed[0].ID)
}
