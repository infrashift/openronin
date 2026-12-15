// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"net/http"

	"github.com/infrashift/openronin/nomad/structs"
)

// The query parameter of the claim list that holds a prefix of the volume
// ID.
const rbdVolumeQueryParam = "volume"

// OperatorRBDClaimsRequest lists the RBD claims: GET /v1/operator/rbd/claims
// (ADR-0045). The query parameter "volume" is a prefix of the volume ID.
func (s *HTTPServer) OperatorRBDClaimsRequest(resp http.ResponseWriter, req *http.Request) (interface{}, error) {
	if req.Method != http.MethodGet {
		return nil, CodedError(http.StatusMethodNotAllowed, ErrInvalidMethod)
	}
	args := structs.RBDClaimListRequest{}
	if s.parse(resp, req, &args.Region, &args.QueryOptions) {
		return nil, nil
	}
	if v := req.URL.Query().Get(rbdVolumeQueryParam); v != "" {
		args.Prefix = v
	}
	var out structs.RBDClaimListResponse
	if err := s.agent.RPC("Operator.RBDClaimList", &args, &out); err != nil {
		return nil, err
	}
	setMeta(resp, &out.QueryMeta)
	if out.Claims == nil {
		out.Claims = []*structs.RBDClaimStub{}
	}
	return out.Claims, nil
}

// OperatorRBDFenceRequest marks orphaned RBD claims lost: PUT or POST
// /v1/operator/rbd/fence (ADR-0045). The body is a list of claim keys.
func (s *HTTPServer) OperatorRBDFenceRequest(resp http.ResponseWriter, req *http.Request) (interface{}, error) {
	if req.Method != http.MethodPut && req.Method != http.MethodPost {
		return nil, CodedError(http.StatusMethodNotAllowed, ErrInvalidMethod)
	}
	var args structs.RBDClaimFenceRequest
	if err := decodeBody(req, &args.Claims); err != nil {
		return nil, CodedError(http.StatusBadRequest, err.Error())
	}
	s.parseWriteRequest(req, &args.WriteRequest)

	var out structs.GenericResponse
	if err := s.agent.RPC("Operator.RBDClaimFence", &args, &out); err != nil {
		return nil, err
	}
	setIndex(resp, out.Index)
	return nil, nil
}
