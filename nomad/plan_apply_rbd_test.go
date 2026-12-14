// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"testing"

	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
)

// rbdMockAlloc returns a mock allocation whose group writes the RBD image
// rbd/pg-data.
func rbdMockAlloc() *structs.Allocation {
	alloc := mock.Alloc()
	alloc.Job.TaskGroups[0].Volumes = map[string]*structs.VolumeRequest{
		"data": {Name: "data", Type: structs.VolumeTypeRBD, RBD: &structs.RBDVolume{Pool: "rbd", Image: "pg-data"}},
	}
	return alloc
}

// TestPlanApply_EvalNodePlan_RBDClaim checks that the plan applier does not
// put a new allocation on an image that an allocation that runs writes
// (ADR-0023).
func TestPlanApply_EvalNodePlan_RBDClaim(t *testing.T) {
	ci.Parallel(t)
	store := testStateStore(t)
	node := mock.Node()
	must.NoError(t, store.UpsertNode(structs.MsgTypeTestSetup, 1000, node))

	running := rbdMockAlloc()
	running.NodeID = node.ID
	must.NoError(t, store.UpsertJob(structs.MsgTypeTestSetup, 1001, nil, running.Job))
	must.NoError(t, store.UpsertAllocs(structs.MsgTypeTestSetup, 1002, []*structs.Allocation{running}))

	newAlloc := rbdMockAlloc()
	plan := &structs.Plan{
		Job:            newAlloc.Job,
		NodeAllocation: map[string][]*structs.Allocation{node.ID: {newAlloc}},
	}
	snap, err := store.Snapshot()
	must.NoError(t, err)
	fit, reason, err := evaluateNodePlan(snap, plan, node.ID)
	must.NoError(t, err)
	must.False(t, fit)
	must.StrContains(t, reason, "rbd volume rbd/pg-data has a claim of allocation "+running.ID)

	// The same plan fits when it also stops the allocation that runs.
	plan.NodeUpdate = map[string][]*structs.Allocation{node.ID: {running}}
	fit, reason, err = evaluateNodePlan(snap, plan, node.ID)
	must.NoError(t, err)
	must.True(t, fit, must.Sprint(reason))
}
