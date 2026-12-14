// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/structs/config"
	"github.com/shoenig/test/must"
)

// TestHTTPServer_AuditLog sends requests to an agent with ACLs and checks
// the events of the audit log (ADR-0041).
func TestHTTPServer_AuditLog(t *testing.T) {
	ci.Parallel(t)

	path := filepath.Join(t.TempDir(), "audit.log")
	httpACLTest(t, func(c *Config) {
		c.Audit = testAuditConfig(path, config.AuditDeliveryEnforced,
			&config.AuditFilter{Name: "health", Endpoints: []string{"/v1/agent/health"}})
	}, func(s *TestAgent) {
		must.True(t, s.auditor.Enabled())

		// A request with the management token.
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/v1/jobs?namespace=default", http.NoBody)
		setToken(req, s.RootToken)
		resp := httptest.NewRecorder()
		s.Server.mux.ServeHTTP(resp, req)
		must.Eq(t, http.StatusOK, resp.Code)

		// A request with a token that does not resolve.
		bad := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/v1/jobs", http.NoBody)
		bad.Header.Set("X-Ronin-Token", "8f0b1d0e-5d5c-4b52-9a51-1c3b6a2b0c11")
		resp = httptest.NewRecorder()
		s.Server.mux.ServeHTTP(resp, bad)
		must.Eq(t, http.StatusForbidden, resp.Code)

		// The filter removes this request, and the fallthrough gives 404.
		for _, p := range []string{"/v1/agent/health", "/v2/none"} {
			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, p, http.NoBody)
			resp = httptest.NewRecorder()
			s.Server.mux.ServeHTTP(resp, r)
		}
		must.Eq(t, http.StatusNotFound, resp.Code)

		raw, err := os.ReadFile(filepath.Clean(path))
		must.NoError(t, err)
		must.StrNotContains(t, string(raw), s.RootToken.SecretID)
		must.StrNotContains(t, string(raw), "8f0b1d0e-5d5c-4b52-9a51-1c3b6a2b0c11")

		events := readAuditLog(t, path)
		must.Len(t, 6, events, must.Sprint(string(raw)))
		ok, done := events[0], events[1]
		must.Eq(t, config.AuditStageReceived, ok.Stage)
		must.Eq(t, ok.Request.ID, done.Request.ID)
		must.Eq(t, "/v1/jobs", ok.Request.Endpoint)
		must.Eq(t, "default", ok.Request.Namespace)
		must.Eq(t, s.RootToken.AccessorID, ok.Auth.AccessorID)
		must.Eq(t, "management", ok.Auth.TokenType)
		must.Eq(t, http.StatusOK, done.Response.StatusCode)

		must.Eq(t, auditUnresolved, events[2].Auth.Error)
		must.Eq(t, http.StatusForbidden, events[3].Response.StatusCode)

		must.Eq(t, "/v2/none", events[4].Request.Endpoint)
		must.Eq(t, http.StatusNotFound, events[5].Response.StatusCode)

		// A failed write of an "enforced" sink stops the request before the
		// handler runs.
		must.NoError(t, s.auditLog.sinks[0].file.FileInfo.Close())
		req = httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/v1/jobs", http.NoBody)
		setToken(req, s.RootToken)
		resp = httptest.NewRecorder()
		s.Server.mux.ServeHTTP(resp, req)
		must.Eq(t, http.StatusInternalServerError, resp.Code)
		must.True(t, strings.Contains(resp.Body.String(), auditWriteFailed))

		// A reload with a bad Audit block keeps the audit log. Reload holds
		// the configuration lock, so this also checks for a deadlock.
		badConf := s.GetConfig().Copy()
		badConf.Audit = testAuditConfig("audit.log", "")
		must.ErrorContains(t, s.Reload(badConf), "not absolute")
		must.True(t, s.auditor.Enabled())

		// A reload without the Audit block turns the audit log off.
		off := s.GetConfig().Copy()
		off.Audit = nil
		must.NoError(t, s.Reload(off))
		must.False(t, s.auditor.Enabled())
		resp = httptest.NewRecorder()
		s.Server.mux.ServeHTTP(resp, req)
		must.Eq(t, http.StatusOK, resp.Code)
	})
}
