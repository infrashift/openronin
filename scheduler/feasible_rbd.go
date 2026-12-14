// SPDX-License-Identifier: MPL-2.0

package scheduler

import (
	"github.com/infrashift/openronin/nomad/structs"
)

// The reasons that the RBD checker gives when a node cannot run the task
// group (ADR-0023).
const (
	FilterConstraintRBD      = "missing Ceph RBD support"
	FilterConstraintRBDClaim = "rbd volume has a claim of another allocation"
)

// rbdVersionAttr is the node attribute that the ceph fingerprinter sets when
// the client can prepare RBD volumes.
const rbdVersionAttr = "ceph.rbd.version"

// RBDVolumeChecker is a FeasibilityChecker for the RBD volumes of a task
// group. The node must be able to prepare RBD volumes. No allocation that
// still runs can have a claim on a volume that conflicts. The claims do not
// depend on the node, so SetVolumes finds the conflict one time for each new
// allocation.
type RBDVolumeChecker struct {
	ctx      Context
	job      *structs.Job
	needsRBD bool
	conflict string
}

// NewRBDVolumeChecker returns an RBD volume checker.
func NewRBDVolumeChecker(ctx Context) *RBDVolumeChecker {
	return &RBDVolumeChecker{ctx: ctx}
}

// SetJob sets the job of the next placements.
func (c *RBDVolumeChecker) SetJob(job *structs.Job) {
	c.job = job
}

// SetVolumes finds the RBD volumes of the task group and a conflict of their
// claims. allocName gives the index for a PerAlloc volume.
func (c *RBDVolumeChecker) SetVolumes(allocName string, tg *structs.TaskGroup) {
	c.needsRBD, c.conflict = false, ""
	for _, v := range tg.Volumes {
		if v.Type == structs.VolumeTypeRBD {
			c.needsRBD = true
			break
		}
	}
	if !c.needsRBD {
		return
	}
	probe := &structs.Allocation{Name: allocName, TaskGroup: tg.Name, Job: c.job}
	reason, err := structs.RBDPlacementConflict(rbdStateReader{state: c.ctx.State()}, c.ctx.Plan(), probe)
	if err != nil {
		c.ctx.Logger().Error("failed to read rbd claims", "error", err)
		reason = err.Error()
	}
	c.conflict = reason
}

// Feasible tells if the node can run the task group with its RBD volumes.
func (c *RBDVolumeChecker) Feasible(n *structs.Node) bool {
	if !c.needsRBD {
		return true
	}
	if n.Attributes[rbdVersionAttr] == "" {
		c.ctx.Metrics().FilterNode(n, FilterConstraintRBD)
		return false
	}
	if c.conflict != "" {
		c.ctx.Metrics().FilterNode(n, FilterConstraintRBDClaim)
		return false
	}
	return true
}

// rbdStateReader reads RBD claims and allocations from the scheduler state.
type rbdStateReader struct {
	state State
}

func (r rbdStateReader) RBDClaims(volumeID string) ([]*structs.RBDClaim, error) {
	return r.state.RBDClaimsByVolume(nil, volumeID)
}

func (r rbdStateReader) Alloc(id string) (*structs.Allocation, error) {
	return r.state.AllocByID(nil, id)
}
