// SPDX-License-Identifier: MPL-2.0

package api

import (
	"net/url"
)

// The states of a dynamic host volume.
const (
	HostVolumeStateReady       = "ready"
	HostVolumeStatePending     = "pending"
	HostVolumeStateUnavailable = "unavailable"
	HostVolumeStateDeleting    = "deleting"
)

const (
	hostVolumesPath      = "/v1/volumes"
	hostVolumeClaimsPath = "/v1/volumes/claims"
	hostVolumeClaimPath  = "/v1/volumes/claim/"
	hostVolumePath       = "/v1/volume/host/"
)

// HostVolumes is the client of the dynamic host volume endpoints (ADR-0049 of
// OpenRonin).
type HostVolumes struct {
	client *Client
}

// HostVolumes returns a client of the dynamic host volume endpoints.
func (c *Client) HostVolumes() *HostVolumes {
	return &HostVolumes{client: c}
}

// HostVolume is a dynamic host volume: a volume that a user makes with the
// API on one node.
type HostVolume struct {
	// ID is empty in a create or register request.
	ID        string `json:",omitempty"`
	Name      string
	Namespace string `json:",omitempty"`

	// NodeID is the node that holds the volume. If it is empty in a create
	// request, the server selects a node in NodePool that agrees with
	// Constraints.
	NodeID      string        `json:",omitempty"`
	NodePool    string        `json:",omitempty"`
	Constraints []*Constraint `json:",omitempty"`

	// Backend is "directory" (the default) or "image". The backend of a
	// registered volume is "path".
	Backend string `json:",omitempty"`

	// AccessMode is "single-writer" (the default), "multi-writer" or
	// "reader-only".
	AccessMode string `json:",omitempty"`

	// Path is the path of a registered volume on the node.
	Path string `json:",omitempty"`

	// SizeMB and FSType are for the image backend. FSType is "ext4" (the
	// default) or "xfs".
	SizeMB int64  `json:",omitempty"`
	FSType string `json:",omitempty"`

	// Mode is the octal mode of the volume directory. The default is 0700.
	Mode string `json:",omitempty"`
	UID  int64  `json:",omitempty"`
	GID  int64  `json:",omitempty"`

	// The servers set these fields.
	State       string   `json:",omitempty"`
	AllocIDs    []string `json:",omitempty"`
	CreateTime  int64    `json:",omitempty"`
	CreateIndex uint64   `json:",omitempty"`
	ModifyIndex uint64   `json:",omitempty"`
}

// HostVolumeClaim binds one sticky volume request of one allocation name to
// one volume.
type HostVolumeClaim struct {
	ID          string
	Namespace   string
	JobID       string
	TaskGroup   string
	AllocName   string
	Request     string
	VolumeID    string
	VolumeName  string
	ReadOnly    bool
	AllocID     string
	CreateIndex uint64
	ModifyIndex uint64
}

// HostVolumeListOptions selects the volumes of a list. An empty field selects
// all.
type HostVolumeListOptions struct {
	NodeID string
	Name   string
}

// HostVolumeClaimListOptions selects the claims of a list. An empty field
// selects all.
type HostVolumeClaimListOptions struct {
	JobID    string
	VolumeID string
}

// List returns the volumes of the namespace. QueryOptions.Prefix is a prefix
// of the ID.
func (h *HostVolumes) List(opts HostVolumeListOptions, q *QueryOptions) ([]*HostVolume, *QueryMeta, error) {
	var resp []*HostVolume
	qm, err := h.client.query(pathWithParams(hostVolumesPath, map[string]string{
		"node_id": opts.NodeID, "name": opts.Name,
	}), &resp, q)
	if err != nil {
		return nil, nil, err
	}
	return resp, qm, nil
}

// Info returns one volume.
func (h *HostVolumes) Info(id string, q *QueryOptions) (*HostVolume, *QueryMeta, error) {
	var resp HostVolume
	qm, err := h.client.query(hostVolumePath+url.PathEscape(id), &resp, q)
	if err != nil {
		return nil, nil, err
	}
	return &resp, qm, nil
}

// Create makes a new volume on a node.
func (h *HostVolumes) Create(vol *HostVolume, w *WriteOptions) (*HostVolume, *WriteMeta, error) {
	return h.write("create", vol, w)
}

// Register makes a volume from a path that exists on a node.
func (h *HostVolumes) Register(vol *HostVolume, w *WriteOptions) (*HostVolume, *WriteMeta, error) {
	return h.write("register", vol, w)
}

// write sends a create or a register request.
func (h *HostVolumes) write(op string, vol *HostVolume, w *WriteOptions) (*HostVolume, *WriteMeta, error) {
	var resp HostVolume
	wm, err := h.client.put(hostVolumePath+op, vol, &resp, w)
	if err != nil {
		return nil, nil, err
	}
	return &resp, wm, nil
}

// Delete deletes a volume and its data. With force, it deletes only the
// record of a volume on a node that is down or gone.
func (h *HostVolumes) Delete(id string, force bool, w *WriteOptions) (*WriteMeta, error) {
	path := hostVolumePath + url.PathEscape(id)
	if force {
		path = pathWithParams(path, map[string]string{"force": "true"})
	}
	return h.client.delete(path, nil, nil, w)
}

// ListClaims returns the sticky claims of the namespace. QueryOptions.Prefix
// is a prefix of the ID.
func (h *HostVolumes) ListClaims(opts HostVolumeClaimListOptions, q *QueryOptions) ([]*HostVolumeClaim, *QueryMeta, error) {
	var resp []*HostVolumeClaim
	qm, err := h.client.query(pathWithParams(hostVolumeClaimsPath, map[string]string{
		"job_id": opts.JobID, "volume_id": opts.VolumeID,
	}), &resp, q)
	if err != nil {
		return nil, nil, err
	}
	return resp, qm, nil
}

// DeleteClaim deletes one sticky claim. Then the job can get a different
// volume.
func (h *HostVolumes) DeleteClaim(id string, w *WriteOptions) (*WriteMeta, error) {
	return h.client.delete(hostVolumeClaimPath+url.PathEscape(id), nil, nil, w)
}

// pathWithParams returns the path with the query parameters that have a value.
func pathWithParams(path string, params map[string]string) string {
	values := url.Values{}
	for name, value := range params {
		if value != "" {
			values.Set(name, value)
		}
	}
	if len(values) == 0 {
		return path
	}
	return path + "?" + values.Encode()
}
