// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"testing"

	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
)

// TestPlanApply_EvalNodePlan_HostVolume checks plans that a scheduler made
// with an old snapshot (ADR-0049).
func TestPlanApply_EvalNodePlan_HostVolume(t *testing.T) {
	ci.Parallel(t)
	store := testStateStore(t)
	node := mock.Node()
	vol := mock.HostVolume(node, "data")
	must.NoError(t, store.UpsertNode(structs.MsgTypeTestSetup, 1000, node))
	must.NoError(t, store.UpsertHostVolume(structs.MsgTypeTestSetup, 1001, vol))

	newAlloc := func(volumeID string) *structs.Allocation {
		alloc := mock.Alloc()
		job := mock.HostVolumeJob("data", false)
		alloc.Job, alloc.JobID, alloc.NodeID = job, job.ID, node.ID
		alloc.Name = structs.AllocName(job.ID, alloc.TaskGroup, 0)
		alloc.HostVolumeIDs = map[string]string{"data": volumeID}
		// Two mock allocations cannot share the ports of a node.
		alloc.AllocatedResources.Tasks["web"].Networks = nil
		alloc.AllocatedResources.Shared.Networks = nil
		alloc.AllocatedResources.Shared.Ports = nil
		return alloc
	}
	evaluate := func(plan *structs.Plan) string {
		snap, err := store.Snapshot()
		must.NoError(t, err)
		fit, reason, err := evaluateNodePlan(snap, plan, node.ID)
		must.NoError(t, err)
		must.Eq(t, reason == "", fit)
		return reason
	}
	planOf := func(alloc *structs.Allocation) *structs.Plan {
		// A plan has the job one time.
		inPlan := alloc.CopySkipJob()
		inPlan.Job = nil
		return &structs.Plan{Job: alloc.Job, NodeAllocation: map[string][]*structs.Allocation{node.ID: {inPlan}}}
	}

	running := newAlloc(vol.ID)
	must.Eq(t, "", evaluate(planOf(running)))
	must.Eq(t, structs.HostVolumeReasonChanged, evaluate(planOf(newAlloc("other"))))

	must.NoError(t, store.UpsertAllocs(structs.MsgTypeTestSetup, 1002, []*structs.Allocation{running}))
	second := planOf(newAlloc(vol.ID))
	must.Eq(t, structs.HostVolumeReasonWriter, evaluate(second))
	second.NodeUpdate = map[string][]*structs.Allocation{node.ID: {running}}
	must.Eq(t, "", evaluate(second))

	// Two new writers of one plan also conflict.
	both := planOf(newAlloc(vol.ID))
	both.NodeUpdate = second.NodeUpdate
	twin := both.NodeAllocation[node.ID][0].Copy()
	twin.ID, twin.Name = mock.Alloc().ID, structs.AllocName(twin.JobID, twin.TaskGroup, 1)
	both.NodeAllocation[node.ID] = append(both.NodeAllocation[node.ID], twin)
	must.Eq(t, structs.HostVolumeReasonWriter, evaluate(both))

	stopped := running.Copy()
	stopped.ClientStatus = structs.AllocClientStatusComplete
	must.NoError(t, store.UpdateAllocsFromClient(structs.MsgTypeTestSetup, 1003, []*structs.Allocation{stopped}))
	must.NoError(t, store.MarkHostVolumeDeleting(structs.MsgTypeTestSetup, 1004, vol.ID))
	must.Eq(t, structs.HostVolumeReasonDeleting, evaluate(planOf(newAlloc(vol.ID))))
}
