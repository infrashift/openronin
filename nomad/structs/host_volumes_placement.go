// SPDX-License-Identifier: MPL-2.0

package structs

import "maps"

// The reasons why an allocation cannot use the host volumes of a node.
const (
	HostVolumeReasonMissing   = "missing compatible host volumes"
	HostVolumeReasonNamespace = "host volume is in a different namespace"
	HostVolumeReasonUnknown   = "host volume has no record on the servers"
	HostVolumeReasonDeleting  = "host volume is being deleted"
	HostVolumeReasonReadOnly  = "host volume permits only readers"
	HostVolumeReasonWriter    = "host volume has a writer"
	HostVolumeReasonClaimed   = "host volume has a sticky claim of another allocation"
	HostVolumeReasonSticky    = "sticky claim is on a different host volume"
	HostVolumeReasonStatic    = "sticky needs a dynamic host volume"
	HostVolumeReasonChanged   = "host volumes of the node changed"
)

// HostVolumeReader gives the records that the check of a node reads. The
// scheduler and the plan applier read their state snapshot.
type HostVolumeReader interface {
	HostVolume(id string) (*HostVolume, error)
	HostVolumeClaim(id string) (*HostVolumeClaim, error)
	HostVolumeClaims(volumeID string) ([]*HostVolumeClaim, error)
}

// HostVolumePlacement is one allocation that a node must hold.
type HostVolumePlacement struct {
	Node *Node

	// Job and Group are the job and the task group of the allocation.
	Job   *Job
	Group *TaskGroup

	// AllocID is the ID of the allocation, or "" before it has one.
	AllocID   string
	AllocName string

	// Proposed holds the allocations that the node has after the plan. It
	// can hold the allocation itself.
	Proposed []*Allocation

	// PlanJob is the job of the allocations in Proposed that have no job. A
	// plan has the job one time.
	PlanJob *Job
}

// HostVolumeConflict returns the reason why the node cannot give the task
// group its host volumes, or "" if it can (ADR-0049).
func HostVolumeConflict(r HostVolumeReader, p *HostVolumePlacement) (string, error) {
	for name, req := range p.Group.Volumes {
		if req.Type != VolumeTypeHost {
			continue
		}
		nv := p.Node.HostVolumes[req.VolumeID(p.AllocName)]
		if nv == nil || nv.ID == "" && nv.ReadOnly && !req.ReadOnly {
			return HostVolumeReasonMissing, nil
		}
		if nv.ID == "" {
			if req.Sticky {
				return HostVolumeReasonStatic, nil
			}
			continue
		}
		reason, err := hostVolumeRequestConflict(r, p, name, nv.ID)
		if err != nil || reason != "" {
			return reason, err
		}
	}
	return "", nil
}

// HostVolumeIDsOnNode returns the IDs of the dynamic volumes that the task
// group uses on the node. The key is the name of the volume request. It returns
// nil when there is none.
func HostVolumeIDsOnNode(node *Node, tg *TaskGroup, allocName string) map[string]string {
	var ids map[string]string
	for name, req := range tg.Volumes {
		if req.Type != VolumeTypeHost {
			continue
		}
		nv := node.HostVolumes[req.VolumeID(allocName)]
		if nv == nil || nv.ID == "" {
			continue
		}
		if ids == nil {
			ids = make(map[string]string)
		}
		ids[name] = nv.ID
	}
	return ids
}

// hostVolumeRequestConflict returns the reason why the request with the name
// cannot use the dynamic volume id.
func hostVolumeRequestConflict(r HostVolumeReader, p *HostVolumePlacement, name, id string) (string, error) {
	req := p.Group.Volumes[name]
	vol, err := r.HostVolume(id)
	if err != nil {
		return "", err
	}
	switch {
	case vol == nil || vol.NodeID != p.Node.ID:
		return HostVolumeReasonUnknown, nil
	case vol.Namespace != p.Job.Namespace:
		return HostVolumeReasonNamespace, nil
	case vol.Deleting:
		return HostVolumeReasonDeleting, nil
	case vol.AccessMode == HostVolumeReaderOnly && !req.ReadOnly:
		return HostVolumeReasonReadOnly, nil
	}

	claimID := HostVolumeClaimID(p.Job.Namespace, p.Job.ID, p.AllocName, name)
	if req.Sticky {
		claim, err := r.HostVolumeClaim(claimID)
		if err != nil {
			return "", err
		}
		// A claim on a volume with a different name is old: the job now has
		// a different Source.
		if claim != nil && claim.VolumeID != id && claim.VolumeName == vol.Name {
			return HostVolumeReasonSticky, nil
		}
	}
	if req.ReadOnly || vol.AccessMode != HostVolumeSingleWriter {
		return "", nil
	}
	return hostVolumeWriterConflict(r, p, id)
}

// hostVolumeWriterConflict returns the reason why the request cannot write
// the single-writer volume id. Another allocation of the node can write it. A
// sticky claim of another allocation name can also keep it. The requests of one
// allocation can share the volume.
func hostVolumeWriterConflict(r HostVolumeReader, p *HostVolumePlacement, id string) (string, error) {
	for _, other := range p.Proposed {
		// The client waits for an allocation that the server stops.
		if p.AllocID != "" && other.ID == p.AllocID || other.TerminalStatus() {
			continue
		}
		if _, writes := other.usesHostVolume(id, p.PlanJob); writes {
			return HostVolumeReasonWriter, nil
		}
	}
	claims, err := r.HostVolumeClaims(id)
	if err != nil {
		return "", err
	}
	for _, c := range claims {
		own := c.Namespace == p.Job.Namespace && c.JobID == p.Job.ID && c.AllocName == p.AllocName
		if !own && !c.ReadOnly {
			return HostVolumeReasonClaimed, nil
		}
	}
	return "", nil
}

// AllocHostVolumeConflict returns the reason why the node cannot hold the
// new allocation alloc of a plan, or "". The volumes of the node can change
// after the scheduler selected it, so the IDs must be the same.
func AllocHostVolumeConflict(r HostVolumeReader, plan *Plan, node *Node, alloc *Allocation, proposed []*Allocation) (string, error) {
	job := alloc.Job
	if job == nil {
		job = plan.Job
	}
	if job == nil {
		return "", nil
	}
	tg := job.LookupTaskGroup(alloc.TaskGroup)
	if tg == nil || len(tg.Volumes) == 0 {
		return "", nil
	}
	reason, err := HostVolumeConflict(r, &HostVolumePlacement{
		Node:      node,
		Job:       job,
		Group:     tg,
		AllocID:   alloc.ID,
		AllocName: alloc.Name,
		Proposed:  proposed,
		PlanJob:   plan.Job,
	})
	if err != nil || reason != "" {
		return reason, err
	}
	if !maps.Equal(alloc.HostVolumeIDs, HostVolumeIDsOnNode(node, tg, alloc.Name)) {
		return HostVolumeReasonChanged, nil
	}
	return "", nil
}
