// SPDX-License-Identifier: MPL-2.0

package structs

import "fmt"

// RBDClaim is the claim of one allocation on one Ceph RBD image (ADR-0023).
// A volume has one writer claim or any number of reader claims.
type RBDClaim struct {
	// VolumeID is "pool/image". With PerAlloc, the image name has the
	// index of the allocation, for example "rbd/pg-data[0]".
	VolumeID string

	// AllocID is the allocation that claims the image.
	AllocID string

	// NodeID is the node of the allocation.
	NodeID string

	// Namespace and JobID name the job of the allocation.
	Namespace string
	JobID     string

	// ReadOnly is true for a reader claim.
	ReadOnly bool

	// Lost is true when the server marked the allocation lost. A lost claim
	// does not stop a new claim. It lets the new owner of the image break
	// the lock of the old Ceph client (ADR-0023).
	Lost bool

	CreateIndex uint64
	ModifyIndex uint64
}

// Copy returns a copy of the claim.
func (c *RBDClaim) Copy() *RBDClaim {
	if c == nil {
		return nil
	}
	nc := *c
	return &nc
}

// Key returns the key of the claim.
func (c *RBDClaim) Key() RBDClaimKey {
	return RBDClaimKey{VolumeID: c.VolumeID, AllocID: c.AllocID}
}

// RBDClaimKey names one claim.
type RBDClaimKey struct {
	VolumeID string
	AllocID  string
}

// RBDClaimDeleteRequest deletes claims. A client sends it after it unmaps
// the images of an allocation. Each claim must be a claim of the node.
type RBDClaimDeleteRequest struct {
	NodeID string
	Claims []RBDClaimKey
	WriteRequest
}

// MaxRBDClaimVolumes is the maximum number of volumes or claims in one RBD
// claim request.
const MaxRBDClaimVolumes = 64

// RBDClaimsRequest asks for the claims on volumes. A client sends it before
// it maps an image, and waits until no other claim conflicts with its claim.
type RBDClaimsRequest struct {
	NodeID    string
	VolumeIDs []string
	QueryOptions
}

// RBDClaimsResponse holds the claims on the volumes of the request.
type RBDClaimsResponse struct {
	Claims []*RBDClaim
	QueryMeta
}

// RBDVolumeID returns the volume ID of an RBD image: "pool/image".
func RBDVolumeID(pool, image string) string {
	return pool + "/" + image
}

// RBDVolumeID returns the volume ID of the RBD volume request for the
// allocation with the name allocName. It returns "" for a request that is
// not an RBD volume.
func (v *VolumeRequest) RBDVolumeID(allocName string) string {
	if v == nil || v.Type != VolumeTypeRBD || v.RBD == nil {
		return ""
	}
	image := v.RBD.Image
	if v.PerAlloc {
		image += AllocSuffix(allocName)
	}
	return RBDVolumeID(v.RBD.Pool, image)
}

// NewRBDClaims returns the claims of the RBD volumes of the task group of
// alloc. It returns nil when the group has no RBD volume.
func NewRBDClaims(alloc *Allocation) []*RBDClaim {
	if alloc == nil {
		return nil
	}
	return rbdClaimsForJob(alloc, alloc.Job)
}

// rbdClaimsForJob returns the claims of alloc with the task group of job. A
// plan has the job one time, not in each allocation.
func rbdClaimsForJob(alloc *Allocation, job *Job) []*RBDClaim {
	if alloc == nil || job == nil {
		return nil
	}
	tg := job.LookupTaskGroup(alloc.TaskGroup)
	if tg == nil {
		return nil
	}
	var claims []*RBDClaim
	for _, v := range tg.Volumes {
		id := v.RBDVolumeID(alloc.Name)
		if id == "" {
			continue
		}
		claims = append(claims, &RBDClaim{
			VolumeID:  id,
			AllocID:   alloc.ID,
			NodeID:    alloc.NodeID,
			Namespace: alloc.Namespace,
			JobID:     alloc.JobID,
			ReadOnly:  v.ReadOnly,
		})
	}
	return claims
}

// RBDClaimReader gives the claims and the allocations that the RBD check of
// a new allocation reads. The scheduler and the plan applier read their state snapshot.
type RBDClaimReader interface {
	RBDClaims(volumeID string) ([]*RBDClaim, error)
	Alloc(id string) (*Allocation, error)
}

// RBDClaimsConflict tells if two claims on one image cannot exist at the same
// time. Only readers can share an image.
func RBDClaimsConflict(aReadOnly, bReadOnly bool) bool {
	return !aReadOnly || !bReadOnly
}

// RBDPlacementConflict returns the reason why alloc cannot use its RBD
// volumes, or "" if it can (ADR-0023). The claim of another allocation stops
// alloc when the two claims conflict and the other allocation still runs.
// It runs when it is not terminal, and the plan does not stop or preempt
// it. A new allocation of the plan with a claim that conflicts also stops
// alloc. A claim of an allocation that stops does not stop alloc: the client
// of alloc waits for the release.
func RBDPlacementConflict(r RBDClaimReader, plan *Plan, alloc *Allocation) (string, error) {
	job := alloc.Job
	if job == nil && plan != nil {
		job = plan.Job
	}
	wanted := rbdClaimsForJob(alloc, job)
	if len(wanted) == 0 {
		return "", nil
	}
	stopping := planStoppedAllocIDs(plan)
	for _, w := range wanted {
		reason, err := rbdStateConflict(r, stopping, alloc.ID, w)
		if err != nil || reason != "" {
			return reason, err
		}
		if reason := rbdPlanConflict(plan, alloc.ID, w); reason != "" {
			return reason, nil
		}
	}
	return "", nil
}

// rbdStateConflict returns a reason if a claim in the state stops the claim
// w of the allocation allocID.
func rbdStateConflict(r RBDClaimReader, stopping map[string]bool, allocID string, w *RBDClaim) (string, error) {
	claims, err := r.RBDClaims(w.VolumeID)
	if err != nil {
		return "", err
	}
	for _, c := range claims {
		if c.AllocID == allocID || c.Lost || stopping[c.AllocID] || !RBDClaimsConflict(w.ReadOnly, c.ReadOnly) {
			continue
		}
		holder, err := r.Alloc(c.AllocID)
		if err != nil {
			return "", err
		}
		if holder != nil && !holder.TerminalStatus() {
			return fmt.Sprintf("rbd volume %s has a claim of allocation %s", w.VolumeID, c.AllocID), nil
		}
	}
	return "", nil
}

// rbdPlanConflict returns a reason if another allocation that the plan
// places has a claim that conflicts with w.
func rbdPlanConflict(plan *Plan, allocID string, w *RBDClaim) string {
	if plan == nil {
		return ""
	}
	for _, allocs := range plan.NodeAllocation {
		for _, other := range allocs {
			if other.ID != allocID && rbdAllocConflicts(plan, other, w) {
				return fmt.Sprintf("rbd volume %s has a claim of allocation %s of the same plan", w.VolumeID, other.ID)
			}
		}
	}
	return ""
}

// rbdAllocConflicts tells if a claim of the allocation other of the plan
// conflicts with w.
func rbdAllocConflicts(plan *Plan, other *Allocation, w *RBDClaim) bool {
	job := other.Job
	if job == nil {
		job = plan.Job
	}
	for _, c := range rbdClaimsForJob(other, job) {
		if c.VolumeID == w.VolumeID && RBDClaimsConflict(w.ReadOnly, c.ReadOnly) {
			return true
		}
	}
	return false
}

// planStoppedAllocIDs returns the IDs of the allocations that the plan stops
// or preempts.
func planStoppedAllocIDs(plan *Plan) map[string]bool {
	ids := make(map[string]bool)
	if plan == nil {
		return ids
	}
	for _, m := range []map[string][]*Allocation{plan.NodeUpdate, plan.NodePreemptions} {
		for _, allocs := range m {
			for _, a := range allocs {
				ids[a.ID] = true
			}
		}
	}
	return ids
}

// RBDClaimFenceRequest marks orphaned claims lost (ADR-0045). The next
// allocation on the image then breaks the lock of the old Ceph client.
type RBDClaimFenceRequest struct {
	Claims []RBDClaimKey
	WriteRequest
}

// RBDClaimListRequest asks for the RBD claims. QueryOptions.Prefix is a
// prefix of the volume ID.
type RBDClaimListRequest struct {
	QueryOptions
}

// RBDClaimStub is a claim with the status of its allocation and its node.
type RBDClaimStub struct {
	VolumeID  string
	AllocID   string
	NodeID    string
	Namespace string
	JobID     string
	ReadOnly  bool
	Lost      bool

	// AllocStatus is the client status of the allocation, or "" when the
	// allocation does not exist.
	AllocStatus string

	// NodeStatus is the status of the node, or "" when the node does not
	// exist.
	NodeStatus string

	// Orphaned is true when an operator can fence the claim (ADR-0045).
	Orphaned bool

	CreateIndex uint64
	ModifyIndex uint64
}

// RBDClaimListResponse holds the RBD claims.
type RBDClaimListResponse struct {
	Claims []*RBDClaimStub
	QueryMeta
}

// RBDClaimOrphaned tells if no client can release the claim of alloc on
// node (ADR-0045). This is true when the allocation does not exist, or
// when it is terminal and its node does not exist or is down. alloc and
// node are nil when they do not exist.
func RBDClaimOrphaned(alloc *Allocation, node *Node) bool {
	if alloc == nil {
		return true
	}
	if !alloc.TerminalStatus() {
		return false
	}
	return node == nil || node.Status == NodeStatusDown
}

// NewRBDClaimStub returns the stub of the claim c of alloc on node. alloc
// and node are nil when they do not exist.
func NewRBDClaimStub(c *RBDClaim, alloc *Allocation, node *Node) *RBDClaimStub {
	stub := &RBDClaimStub{
		VolumeID:    c.VolumeID,
		AllocID:     c.AllocID,
		NodeID:      c.NodeID,
		Namespace:   c.Namespace,
		JobID:       c.JobID,
		ReadOnly:    c.ReadOnly,
		Lost:        c.Lost,
		Orphaned:    RBDClaimOrphaned(alloc, node),
		CreateIndex: c.CreateIndex,
		ModifyIndex: c.ModifyIndex,
	}
	if alloc != nil {
		stub.AllocStatus = alloc.ClientStatus
	}
	if node != nil {
		stub.NodeStatus = node.Status
	}
	return stub
}
