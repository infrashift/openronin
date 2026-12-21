// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"github.com/infrashift/openronin/nomad/state"
	"github.com/infrashift/openronin/nomad/structs"
)

// hostVolumeNodePlanConflict returns the reason why the node cannot give the
// new allocations of the plan their host volumes, or "" (ADR-0049). Two
// schedulers can plan with old snapshots, so the plan applier checks the
// volumes again with the latest state. proposed holds the allocations of the
// node after the plan. An allocation that exists has its volume.
func hostVolumeNodePlanConflict(snap *state.StateSnapshot, plan *structs.Plan, node *structs.Node, existing, proposed []*structs.Allocation) (string, error) {
	known := make(map[string]struct{}, len(existing))
	for _, alloc := range existing {
		known[alloc.ID] = struct{}{}
	}
	reader := hostVolumeSnapshotReader{snap: snap}
	for _, alloc := range plan.NodeAllocation[node.ID] {
		if _, ok := known[alloc.ID]; ok {
			continue
		}
		reason, err := structs.AllocHostVolumeConflict(reader, plan, node, alloc, proposed)
		if err != nil || reason != "" {
			return reason, err
		}
	}
	return "", nil
}

// hostVolumeSnapshotReader reads volumes and claims from a state snapshot.
type hostVolumeSnapshotReader struct {
	snap *state.StateSnapshot
}

func (r hostVolumeSnapshotReader) HostVolume(id string) (*structs.HostVolume, error) {
	return r.snap.HostVolumeByID(nil, id)
}

func (r hostVolumeSnapshotReader) HostVolumeClaim(id string) (*structs.HostVolumeClaim, error) {
	return r.snap.HostVolumeClaimByID(nil, id)
}

func (r hostVolumeSnapshotReader) HostVolumeClaims(volumeID string) ([]*structs.HostVolumeClaim, error) {
	return r.snap.HostVolumeClaimsByVolume(nil, volumeID)
}
