// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"net/http"
	"strings"

	"github.com/infrashift/openronin/nomad/structs"
)

// The paths of the quota routes (ADR-0043).
const (
	quotaPathPrefix      = "/v1/quota/"
	quotaUsagePathPrefix = "usage/"
)

// QuotasRequest lists the quota specs: GET /v1/quotas.
func (s *HTTPServer) QuotasRequest(resp http.ResponseWriter, req *http.Request) (interface{}, error) {
	if req.Method != http.MethodGet {
		return nil, CodedError(http.StatusMethodNotAllowed, ErrInvalidMethod)
	}
	args := structs.QuotaSpecListRequest{}
	if s.parse(resp, req, &args.Region, &args.QueryOptions) {
		return nil, nil
	}
	var out structs.QuotaSpecListResponse
	if err := s.agent.RPC("Quota.ListQuotaSpecs", &args, &out); err != nil {
		return nil, err
	}
	setMeta(resp, &out.QueryMeta)
	if out.Quotas == nil {
		out.Quotas = []*structs.QuotaSpec{}
	}
	return out.Quotas, nil
}

// QuotaUsagesRequest lists the usage of each quota: GET /v1/quota-usages.
func (s *HTTPServer) QuotaUsagesRequest(resp http.ResponseWriter, req *http.Request) (interface{}, error) {
	if req.Method != http.MethodGet {
		return nil, CodedError(http.StatusMethodNotAllowed, ErrInvalidMethod)
	}
	args := structs.QuotaSpecListRequest{}
	if s.parse(resp, req, &args.Region, &args.QueryOptions) {
		return nil, nil
	}
	var out structs.QuotaUsageListResponse
	if err := s.agent.RPC("Quota.ListQuotaUsages", &args, &out); err != nil {
		return nil, err
	}
	setMeta(resp, &out.QueryMeta)
	if out.Usages == nil {
		out.Usages = []*structs.QuotaUsage{}
	}
	return out.Usages, nil
}

// QuotaCreateRequest writes a quota spec: PUT or POST /v1/quota.
func (s *HTTPServer) QuotaCreateRequest(resp http.ResponseWriter, req *http.Request) (interface{}, error) {
	if req.Method != http.MethodPut && req.Method != http.MethodPost {
		return nil, CodedError(http.StatusMethodNotAllowed, ErrInvalidMethod)
	}
	return s.quotaUpdate(resp, req, "")
}

// QuotaSpecificRequest serves /v1/quota/<name> and /v1/quota/usage/<name>.
func (s *HTTPServer) QuotaSpecificRequest(resp http.ResponseWriter, req *http.Request) (interface{}, error) {
	path := strings.TrimPrefix(req.URL.Path, quotaPathPrefix)
	if name, ok := strings.CutPrefix(path, quotaUsagePathPrefix); ok {
		if req.Method != http.MethodGet {
			return nil, CodedError(http.StatusMethodNotAllowed, ErrInvalidMethod)
		}
		return s.quotaUsageQuery(resp, req, name)
	}
	if path == "" {
		return nil, CodedError(http.StatusBadRequest, "missing quota name")
	}
	switch req.Method {
	case http.MethodGet:
		return s.quotaQuery(resp, req, path)
	case http.MethodPut, http.MethodPost:
		return s.quotaUpdate(resp, req, path)
	case http.MethodDelete:
		return s.quotaDelete(resp, req, path)
	default:
		return nil, CodedError(http.StatusMethodNotAllowed, ErrInvalidMethod)
	}
}

// quotaQuery returns one quota spec.
func (s *HTTPServer) quotaQuery(resp http.ResponseWriter, req *http.Request, name string) (interface{}, error) {
	args := structs.QuotaSpecSpecificRequest{Name: name}
	if s.parse(resp, req, &args.Region, &args.QueryOptions) {
		return nil, nil
	}
	var out structs.SingleQuotaSpecResponse
	if err := s.agent.RPC("Quota.GetQuotaSpec", &args, &out); err != nil {
		return nil, err
	}
	setMeta(resp, &out.QueryMeta)
	if out.Quota == nil {
		return nil, CodedError(http.StatusNotFound, "quota not found")
	}
	return out.Quota, nil
}

// quotaUsageQuery returns the usage of one quota.
func (s *HTTPServer) quotaUsageQuery(resp http.ResponseWriter, req *http.Request, name string) (interface{}, error) {
	if name == "" {
		return nil, CodedError(http.StatusBadRequest, "missing quota name")
	}
	args := structs.QuotaSpecSpecificRequest{Name: name}
	if s.parse(resp, req, &args.Region, &args.QueryOptions) {
		return nil, nil
	}
	var out structs.SingleQuotaUsageResponse
	if err := s.agent.RPC("Quota.GetQuotaUsage", &args, &out); err != nil {
		return nil, err
	}
	setMeta(resp, &out.QueryMeta)
	if out.Usage == nil {
		return nil, CodedError(http.StatusNotFound, "quota not found")
	}
	return out.Usage, nil
}

// quotaUpdate writes the quota spec in the body. If the path has a name,
// the spec must have the same name.
func (s *HTTPServer) quotaUpdate(resp http.ResponseWriter, req *http.Request, name string) (interface{}, error) {
	var spec structs.QuotaSpec
	if err := decodeBody(req, &spec); err != nil {
		return nil, CodedError(http.StatusBadRequest, err.Error())
	}
	if name != "" && spec.Name != name {
		return nil, CodedError(http.StatusBadRequest, "quota name does not match request path")
	}
	args := structs.QuotaSpecUpsertRequest{Quotas: []*structs.QuotaSpec{&spec}}
	s.parseWriteRequest(req, &args.WriteRequest)
	var out structs.GenericResponse
	if err := s.agent.RPC("Quota.UpsertQuotaSpecs", &args, &out); err != nil {
		return nil, err
	}
	setIndex(resp, out.Index)
	return nil, nil
}

// quotaDelete deletes one quota spec.
func (s *HTTPServer) quotaDelete(resp http.ResponseWriter, req *http.Request, name string) (interface{}, error) {
	args := structs.QuotaSpecDeleteRequest{Names: []string{name}}
	s.parseWriteRequest(req, &args.WriteRequest)
	var out structs.GenericResponse
	if err := s.agent.RPC("Quota.DeleteQuotaSpecs", &args, &out); err != nil {
		return nil, err
	}
	setIndex(resp, out.Index)
	return nil, nil
}
