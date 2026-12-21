// SPDX-License-Identifier: MPL-2.0

package scheduler

import (
	"github.com/infrashift/openronin/nomad/structs"
)

// HostVolumeChecker is a FeasibilityChecker for the host volumes of a task
// group. It runs for each node, outside the cache of the node classes: two
// nodes of one class can have different volumes. The rules for the dynamic
// host volumes are in structs.HostVolumeConflict (ADR-0049).
type HostVolumeChecker struct {
	ctx       Context
	job       *structs.Job
	group     *structs.TaskGroup
	allocName string
}

// NewHostVolumeChecker returns a host volume checker.
func NewHostVolumeChecker(ctx Context) *HostVolumeChecker {
	return &HostVolumeChecker{ctx: ctx, group: &structs.TaskGroup{}}
}

// SetJob sets the job of the next placements.
func (h *HostVolumeChecker) SetJob(job *structs.Job) {
	h.job = job
}

// SetVolumes sets the volume requests of the next allocation. allocName gives
// the index for a PerAlloc volume and names the sticky claim.
func (h *HostVolumeChecker) SetVolumes(allocName string, volumes map[string]*structs.VolumeRequest) {
	h.allocName = allocName
	h.group = &structs.TaskGroup{Volumes: volumes}
}

// Feasible tells if the node has each host volume of the task group, and if
// the new allocation can use it.
func (h *HostVolumeChecker) Feasible(n *structs.Node) bool {
	reason, err := h.conflict(n)
	if err != nil {
		h.ctx.Logger().Error("failed to read host volumes", "node_id", n.ID, "error", err)
		reason = FilterConstraintHostVolumes
	}
	if reason == "" {
		return true
	}
	h.ctx.Metrics().FilterNode(n, reason)
	return false
}

// conflict returns the reason why the node cannot hold the allocation, or "".
func (h *HostVolumeChecker) conflict(n *structs.Node) (string, error) {
	p := &structs.HostVolumePlacement{
		Node:      n,
		Job:       h.job,
		Group:     h.group,
		AllocName: h.allocName,
		PlanJob:   h.job,
	}
	if len(structs.HostVolumeIDsOnNode(n, h.group, h.allocName)) > 0 {
		proposed, err := h.ctx.ProposedAllocs(n.ID)
		if err != nil {
			return "", err
		}
		p.Proposed = proposed
	}
	return structs.HostVolumeConflict(hostVolumeStateReader{state: h.ctx.State()}, p)
}

// hostVolumeStateReader reads volumes and claims from the scheduler state.
type hostVolumeStateReader struct {
	state State
}

func (r hostVolumeStateReader) HostVolume(id string) (*structs.HostVolume, error) {
	return r.state.HostVolumeByID(nil, id)
}

func (r hostVolumeStateReader) HostVolumeClaim(id string) (*structs.HostVolumeClaim, error) {
	return r.state.HostVolumeClaimByID(nil, id)
}

func (r hostVolumeStateReader) HostVolumeClaims(volumeID string) ([]*structs.HostVolumeClaim, error) {
	return r.state.HostVolumeClaimsByVolume(nil, volumeID)
}
