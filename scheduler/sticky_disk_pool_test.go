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

// TestServiceSched_StickyDisk_NodePoolChange makes sure that a job update
// can move an allocation with a sticky ephemeral disk to a new node pool.
// The scheduler must not keep it on its previous node. An old bug always
// preferred the previous node, and it did not check the node pool.
func TestServiceSched_StickyDisk_NodePoolChange(t *testing.T) {
	ci.Parallel(t)

	h := NewHarness(t)
	must.NoError(t, h.State.UpsertNodePools(structs.MsgTypeTestSetup, h.NextIndex(),
		[]*structs.NodePool{{Name: "old"}, {Name: "new"}}))
	oldNode := mock.Node()
	oldNode.NodePool = "old"
	newNode := mock.Node()
	newNode.NodePool = "new"
	for _, n := range []*structs.Node{oldNode, newNode} {
		must.NoError(t, h.State.UpsertNode(structs.MsgTypeTestSetup, h.NextIndex(), n))
	}

	job := mock.Job()
	job.NodePool = "old"
	job.TaskGroups[0].Count = 1
	job.TaskGroups[0].EphemeralDisk.Sticky = true
	must.NoError(t, h.State.UpsertJob(structs.MsgTypeTestSetup, h.NextIndex(), nil, job))

	alloc := mock.Alloc()
	alloc.Job = job
	alloc.JobID = job.ID
	alloc.NodeID = oldNode.ID
	alloc.Name = structs.AllocName(job.ID, job.TaskGroups[0].Name, 0)
	must.NoError(t, h.State.UpsertAllocs(structs.MsgTypeTestSetup, h.NextIndex(), []*structs.Allocation{alloc}))

	// Move the job to the new node pool, with a destructive change.
	job2 := job.Copy()
	job2.NodePool = "new"
	job2.TaskGroups[0].Tasks[0].Config["command"] = "/bin/other"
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
	must.MapNotContainsKey(t, plan.NodeAllocation, oldNode.ID,
		must.Sprint("the scheduler put the allocation on a node of the old node pool"))
	must.Len(t, 1, plan.NodeAllocation[newNode.ID])
}
