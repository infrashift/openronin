// SPDX-License-Identifier: MPL-2.0

package api

import "net/url"

// RBDClaimKey names the claim of one allocation on one Ceph RBD image.
type RBDClaimKey struct {
	VolumeID string
	AllocID  string
}

// RBDClaimStub is an RBD claim with the status of its allocation and its
// node (ADR-0045 of OpenRonin).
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

	// Orphaned is true when no client can release the claim. An operator
	// can fence it.
	Orphaned bool

	CreateIndex uint64
	ModifyIndex uint64
}

// RBDClaims returns the RBD claims. volumePrefix is a prefix of the volume
// ID, or "" for each claim.
func (op *Operator) RBDClaims(volumePrefix string, q *QueryOptions) ([]*RBDClaimStub, *QueryMeta, error) {
	path := "/v1/operator/rbd/claims"
	if volumePrefix != "" {
		path += "?volume=" + url.QueryEscape(volumePrefix)
	}
	var resp []*RBDClaimStub
	qm, err := op.c.query(path, &resp, q)
	if err != nil {
		return nil, nil, err
	}
	return resp, qm, nil
}

// RBDClaimFence marks orphaned RBD claims lost. The next allocation on each
// image then breaks the lock of the old Ceph client. The server refuses a
// claim that a client can still release.
func (op *Operator) RBDClaimFence(claims []RBDClaimKey, w *WriteOptions) (*WriteMeta, error) {
	return op.c.put("/v1/operator/rbd/fence", claims, nil, w)
}
