// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"net/http"
	"strings"

	"github.com/infrashift/openronin/nomad/structs"
)

// The paths of the dynamic host volume routes (ADR-0049).
const (
	hostVolumePathPrefix      = "/v1/volume/host/"
	hostVolumeClaimPathPrefix = "/v1/volumes/claim/"

	hostVolumeCreatePath   = "create"
	hostVolumeRegisterPath = "register"
)

// HostVolumesRequest lists the dynamic host volumes: GET /v1/volumes. The
// parameters "node_id", "name" and "prefix" select volumes.
func (s *HTTPServer) HostVolumesRequest(resp http.ResponseWriter, req *http.Request) (any, error) {
	if req.Method != http.MethodGet {
		return nil, CodedError(http.StatusMethodNotAllowed, ErrInvalidMethod)
	}
	query := req.URL.Query()
	args := structs.HostVolumeListRequest{NodeID: query.Get("node_id"), Name: query.Get("name")}
	if s.parse(resp, req, &args.Region, &args.QueryOptions) {
		return nil, nil
	}
	var out structs.HostVolumeListResponse
	if err := s.agent.RPC("HostVolume.List", &args, &out); err != nil {
		return nil, err
	}
	setMeta(resp, &out.QueryMeta)
	if out.Volumes == nil {
		out.Volumes = []*structs.HostVolumeStub{}
	}
	return out.Volumes, nil
}

// HostVolumeSpecificRequest serves /v1/volume/host/create,
// /v1/volume/host/register and /v1/volume/host/<id>.
func (s *HTTPServer) HostVolumeSpecificRequest(resp http.ResponseWriter, req *http.Request) (any, error) {
	name := strings.TrimPrefix(req.URL.Path, hostVolumePathPrefix)
	switch {
	case name == "" || strings.Contains(name, "/"):
		return nil, CodedError(http.StatusBadRequest, "invalid volume ID")
	case name == hostVolumeCreatePath:
		return s.hostVolumeWrite(resp, req, "HostVolume.Create")
	case name == hostVolumeRegisterPath:
		return s.hostVolumeWrite(resp, req, "HostVolume.Register")
	case req.Method == http.MethodGet:
		return s.hostVolumeQuery(resp, req, name)
	case req.Method == http.MethodDelete:
		return s.hostVolumeDelete(resp, req, name)
	}
	return nil, CodedError(http.StatusMethodNotAllowed, ErrInvalidMethod)
}

// hostVolumeWrite makes or registers the volume in the body.
func (s *HTTPServer) hostVolumeWrite(resp http.ResponseWriter, req *http.Request, method string) (any, error) {
	if req.Method != http.MethodPut && req.Method != http.MethodPost {
		return nil, CodedError(http.StatusMethodNotAllowed, ErrInvalidMethod)
	}
	args := structs.HostVolumeCreateRequest{}
	if err := decodeBody(req, &args.Volume); err != nil {
		return nil, CodedError(http.StatusBadRequest, err.Error())
	}
	s.parseWriteRequest(req, &args.WriteRequest)
	var out structs.HostVolumeCreateResponse
	if err := s.agent.RPC(method, &args, &out); err != nil {
		return nil, err
	}
	setIndex(resp, out.Index)
	return out.Volume, nil
}

// hostVolumeQuery returns one volume.
func (s *HTTPServer) hostVolumeQuery(resp http.ResponseWriter, req *http.Request, id string) (any, error) {
	args := structs.HostVolumeGetRequest{VolumeID: id}
	if s.parse(resp, req, &args.Region, &args.QueryOptions) {
		return nil, nil
	}
	var out structs.HostVolumeGetResponse
	if err := s.agent.RPC("HostVolume.Get", &args, &out); err != nil {
		return nil, err
	}
	setMeta(resp, &out.QueryMeta)
	if out.Volume == nil {
		return nil, CodedError(http.StatusNotFound, "volume not found")
	}
	return out.Volume, nil
}

// hostVolumeDelete deletes one volume.
func (s *HTTPServer) hostVolumeDelete(resp http.ResponseWriter, req *http.Request, id string) (any, error) {
	force, err := parseBool(req, "force")
	if err != nil {
		return nil, CodedError(http.StatusBadRequest, err.Error())
	}
	args := structs.HostVolumeDeleteRequest{VolumeID: id, Force: force != nil && *force}
	s.parseWriteRequest(req, &args.WriteRequest)
	var out structs.HostVolumeDeleteResponse
	if err := s.agent.RPC("HostVolume.Delete", &args, &out); err != nil {
		return nil, err
	}
	setIndex(resp, out.Index)
	return nil, nil
}

// HostVolumeClaimsRequest lists the sticky claims: GET /v1/volumes/claims.
// The parameters "job_id", "volume_id" and "prefix" select claims.
func (s *HTTPServer) HostVolumeClaimsRequest(resp http.ResponseWriter, req *http.Request) (any, error) {
	if req.Method != http.MethodGet {
		return nil, CodedError(http.StatusMethodNotAllowed, ErrInvalidMethod)
	}
	query := req.URL.Query()
	args := structs.HostVolumeClaimListRequest{JobID: query.Get("job_id"), VolumeID: query.Get("volume_id")}
	if s.parse(resp, req, &args.Region, &args.QueryOptions) {
		return nil, nil
	}
	var out structs.HostVolumeClaimListResponse
	if err := s.agent.RPC("HostVolume.ListClaims", &args, &out); err != nil {
		return nil, err
	}
	setMeta(resp, &out.QueryMeta)
	if out.Claims == nil {
		out.Claims = []*structs.HostVolumeClaim{}
	}
	return out.Claims, nil
}

// HostVolumeClaimSpecificRequest deletes one sticky claim:
// DELETE /v1/volumes/claim/<id>.
func (s *HTTPServer) HostVolumeClaimSpecificRequest(resp http.ResponseWriter, req *http.Request) (any, error) {
	if req.Method != http.MethodDelete {
		return nil, CodedError(http.StatusMethodNotAllowed, ErrInvalidMethod)
	}
	id := strings.TrimPrefix(req.URL.Path, hostVolumeClaimPathPrefix)
	if id == "" || strings.Contains(id, "/") {
		return nil, CodedError(http.StatusBadRequest, "invalid claim ID")
	}
	args := structs.HostVolumeClaimDeleteRequest{ClaimID: id}
	s.parseWriteRequest(req, &args.WriteRequest)
	var out structs.GenericResponse
	if err := s.agent.RPC("HostVolume.DeleteClaim", &args, &out); err != nil {
		return nil, err
	}
	setIndex(resp, out.Index)
	return nil, nil
}
