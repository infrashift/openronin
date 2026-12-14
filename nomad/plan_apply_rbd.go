// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"github.com/infrashift/openronin/nomad/state"
	"github.com/infrashift/openronin/nomad/structs"
)

// rbdNodePlanConflict returns the reason why the plan cannot place its new
// allocations on the node, or "" (ADR-0023). Two schedulers can plan with
// old snapshots, so the plan applier checks the RBD claims again with the
// latest state.
func rbdNodePlanConflict(snap *state.StateSnapshot, plan *structs.Plan, nodeID string) (string, error) {
	reader := rbdSnapshotReader{snap: snap}
	for _, alloc := range plan.NodeAllocation[nodeID] {
		reason, err := structs.RBDPlacementConflict(reader, plan, alloc)
		if err != nil || reason != "" {
			return reason, err
		}
	}
	return "", nil
}

// rbdSnapshotReader reads RBD claims and allocations from a state snapshot.
type rbdSnapshotReader struct {
	snap *state.StateSnapshot
}

func (r rbdSnapshotReader) RBDClaims(volumeID string) ([]*structs.RBDClaim, error) {
	return r.snap.RBDClaimsByVolume(nil, volumeID)
}

func (r rbdSnapshotReader) Alloc(id string) (*structs.Allocation, error) {
	return r.snap.AllocByID(nil, id)
}
