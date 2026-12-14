// SPDX-License-Identifier: MPL-2.0

package structs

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
	if alloc == nil || alloc.Job == nil {
		return nil
	}
	tg := alloc.Job.LookupTaskGroup(alloc.TaskGroup)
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
