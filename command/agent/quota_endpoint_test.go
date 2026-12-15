// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/shoenig/test/must"
)

// TestHTTP_QuotaRoutes checks the quota routes and their errors (ADR-0043).
func TestHTTP_QuotaRoutes(t *testing.T) {
	ci.Parallel(t)
	httpTest(t, nil, func(s *TestAgent) {
		var req *http.Request
		spec := &structs.QuotaSpec{Name: "apps", Limit: &structs.QuotaLimit{MemoryMB: 1024}}
		req = quotaRequest(t, http.MethodPut, "/v1/quota", encodeReq(spec))
		respW := httptest.NewRecorder()
		_, err := s.Server.QuotaCreateRequest(respW, req)
		must.NoError(t, err)
		must.NotEq(t, "", respW.Header().Get("X-Ronin-Index"))

		// The name in the path must match the name in the body.
		req = quotaRequest(t, http.MethodPut, "/v1/quota/other", encodeReq(spec))
		_, err = s.Server.QuotaSpecificRequest(httptest.NewRecorder(), req)
		must.ErrorContains(t, err, "does not match")

		req = quotaRequest(t, http.MethodGet, "/v1/quota/apps", http.NoBody)
		obj, err := s.Server.QuotaSpecificRequest(httptest.NewRecorder(), req)
		must.NoError(t, err)
		got, ok := obj.(*structs.QuotaSpec)
		must.True(t, ok)
		must.Eq(t, int64(1024), got.Limit.MemoryMB)

		req = quotaRequest(t, http.MethodGet, "/v1/quota/usage/apps", http.NoBody)
		obj, err = s.Server.QuotaSpecificRequest(httptest.NewRecorder(), req)
		must.NoError(t, err)
		usage, ok := obj.(*structs.QuotaUsage)
		must.True(t, ok)
		must.Eq(t, "apps", usage.Name)

		req = quotaRequest(t, http.MethodGet, "/v1/quota/usage/missing", http.NoBody)
		_, err = s.Server.QuotaSpecificRequest(httptest.NewRecorder(), req)
		must.ErrorContains(t, err, "quota not found")

		req = quotaRequest(t, http.MethodPost, "/v1/quotas", http.NoBody)
		_, err = s.Server.QuotasRequest(httptest.NewRecorder(), req)
		must.ErrorContains(t, err, ErrInvalidMethod)

		req = quotaRequest(t, http.MethodGet, "/v1/quota-usages", http.NoBody)
		obj, err = s.Server.QuotaUsagesRequest(httptest.NewRecorder(), req)
		must.NoError(t, err)
		usages, ok := obj.([]*structs.QuotaUsage)
		must.True(t, ok)
		must.SliceLen(t, 1, usages)

		req = quotaRequest(t, http.MethodDelete, "/v1/quota/apps", http.NoBody)
		_, err = s.Server.QuotaSpecificRequest(httptest.NewRecorder(), req)
		must.NoError(t, err)

		req = quotaRequest(t, http.MethodGet, "/v1/quota/apps", http.NoBody)
		_, err = s.Server.QuotaSpecificRequest(httptest.NewRecorder(), req)
		must.ErrorContains(t, err, "quota not found")
	})
}

// quotaRequest returns an HTTP request with a context.
func quotaRequest(t *testing.T, method, path string, body io.Reader) *http.Request {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), method, path, body)
	must.NoError(t, err)
	return req
}
