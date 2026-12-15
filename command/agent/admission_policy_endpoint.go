// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"net/http"
	"strings"

	"github.com/infrashift/openronin/nomad/structs"
)

// admissionPathPrefix is the path prefix of one admission policy
// (ADR-0044).
const admissionPathPrefix = "/v1/admission-policy/"

// AdmissionPoliciesRequest lists the admission policies:
// GET /v1/admission-policies.
func (s *HTTPServer) AdmissionPoliciesRequest(resp http.ResponseWriter, req *http.Request) (interface{}, error) {
	if req.Method != http.MethodGet {
		return nil, CodedError(http.StatusMethodNotAllowed, ErrInvalidMethod)
	}
	args := structs.AdmissionPolicyListRequest{}
	if s.parse(resp, req, &args.Region, &args.QueryOptions) {
		return nil, nil
	}
	var out structs.AdmissionPolicyListResponse
	if err := s.agent.RPC("AdmissionPolicy.ListPolicies", &args, &out); err != nil {
		return nil, err
	}
	setMeta(resp, &out.QueryMeta)
	if out.Policies == nil {
		out.Policies = []*structs.AdmissionPolicy{}
	}
	return out.Policies, nil
}

// AdmissionPolicyCreateRequest writes an admission policy:
// PUT or POST /v1/admission-policy.
func (s *HTTPServer) AdmissionPolicyCreateRequest(resp http.ResponseWriter, req *http.Request) (interface{}, error) {
	if req.Method != http.MethodPut && req.Method != http.MethodPost {
		return nil, CodedError(http.StatusMethodNotAllowed, ErrInvalidMethod)
	}
	return s.admissionPolicyUpdate(resp, req, "")
}

// AdmissionPolicySpecificRequest serves /v1/admission-policy/<name>.
func (s *HTTPServer) AdmissionPolicySpecificRequest(resp http.ResponseWriter, req *http.Request) (interface{}, error) {
	name := strings.TrimPrefix(req.URL.Path, admissionPathPrefix)
	if name == "" {
		return nil, CodedError(http.StatusBadRequest, "missing admission policy name")
	}
	switch req.Method {
	case http.MethodGet:
		return s.admissionPolicyQuery(resp, req, name)
	case http.MethodPut, http.MethodPost:
		return s.admissionPolicyUpdate(resp, req, name)
	case http.MethodDelete:
		return s.admissionPolicyDelete(resp, req, name)
	default:
		return nil, CodedError(http.StatusMethodNotAllowed, ErrInvalidMethod)
	}
}

// admissionPolicyQuery returns one admission policy.
func (s *HTTPServer) admissionPolicyQuery(resp http.ResponseWriter, req *http.Request, name string) (interface{}, error) {
	args := structs.AdmissionPolicySpecificRequest{Name: name}
	if s.parse(resp, req, &args.Region, &args.QueryOptions) {
		return nil, nil
	}
	var out structs.SingleAdmissionPolicyResponse
	if err := s.agent.RPC("AdmissionPolicy.GetPolicy", &args, &out); err != nil {
		return nil, err
	}
	setMeta(resp, &out.QueryMeta)
	if out.Policy == nil {
		return nil, CodedError(http.StatusNotFound, "admission policy not found")
	}
	return out.Policy, nil
}

// admissionPolicyUpdate writes the admission policy in the body. If the path
// has a name, the policy must have the same name.
func (s *HTTPServer) admissionPolicyUpdate(resp http.ResponseWriter, req *http.Request, name string) (interface{}, error) {
	var policy structs.AdmissionPolicy
	if err := decodeBody(req, &policy); err != nil {
		return nil, CodedError(http.StatusBadRequest, err.Error())
	}
	if name != "" && policy.Name != name {
		return nil, CodedError(http.StatusBadRequest, "admission policy name does not match request path")
	}
	args := structs.AdmissionPolicyUpsertRequest{Policies: []*structs.AdmissionPolicy{&policy}}
	s.parseWriteRequest(req, &args.WriteRequest)
	var out structs.GenericResponse
	if err := s.agent.RPC("AdmissionPolicy.UpsertPolicies", &args, &out); err != nil {
		return nil, err
	}
	setIndex(resp, out.Index)
	return nil, nil
}

// admissionPolicyDelete deletes one admission policy.
func (s *HTTPServer) admissionPolicyDelete(resp http.ResponseWriter, req *http.Request, name string) (interface{}, error) {
	args := structs.AdmissionPolicyDeleteRequest{Names: []string{name}}
	s.parseWriteRequest(req, &args.WriteRequest)
	var out structs.GenericResponse
	if err := s.agent.RPC("AdmissionPolicy.DeletePolicies", &args, &out); err != nil {
		return nil, err
	}
	setIndex(resp, out.Index)
	return nil, nil
}
