// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/shoenig/test/must"
)

// TestHTTP_AdmissionPolicyRoutes checks the admission policy routes and
// their errors (ADR-0044).
func TestHTTP_AdmissionPolicyRoutes(t *testing.T) {
	ci.Parallel(t)
	httpTest(t, nil, func(s *TestAgent) {
		policy := &structs.AdmissionPolicy{
			Name:             "podman-only",
			Namespaces:       []string{"*"},
			EnforcementLevel: structs.AdmissionEnforcementAdvisory,
			Policy:           `Job: TaskGroups: [...{Tasks: [...{Driver: "podman"}]}]`,
		}
		respW := httptest.NewRecorder()
		_, err := s.Server.AdmissionPolicyCreateRequest(respW, quotaRequest(t, http.MethodPut, "/v1/admission-policy", encodeReq(policy)))
		must.NoError(t, err)
		must.NotEq(t, "", respW.Header().Get("X-Ronin-Index"))

		_, err = s.Server.AdmissionPolicySpecificRequest(httptest.NewRecorder(),
			quotaRequest(t, http.MethodPut, "/v1/admission-policy/other", encodeReq(policy)))
		must.ErrorContains(t, err, "does not match")

		obj, err := s.Server.AdmissionPolicySpecificRequest(httptest.NewRecorder(),
			quotaRequest(t, http.MethodGet, "/v1/admission-policy/podman-only", http.NoBody))
		must.NoError(t, err)
		got, ok := obj.(*structs.AdmissionPolicy)
		must.True(t, ok)
		must.Eq(t, policy.Policy, got.Policy)

		obj, err = s.Server.AdmissionPoliciesRequest(httptest.NewRecorder(),
			quotaRequest(t, http.MethodGet, "/v1/admission-policies", http.NoBody))
		must.NoError(t, err)
		list, ok := obj.([]*structs.AdmissionPolicy)
		must.True(t, ok)
		must.SliceLen(t, 1, list)

		_, err = s.Server.AdmissionPolicySpecificRequest(httptest.NewRecorder(),
			quotaRequest(t, http.MethodDelete, "/v1/admission-policy/podman-only", http.NoBody))
		must.NoError(t, err)
		_, err = s.Server.AdmissionPolicySpecificRequest(httptest.NewRecorder(),
			quotaRequest(t, http.MethodGet, "/v1/admission-policy/podman-only", http.NoBody))
		must.ErrorContains(t, err, "admission policy not found")

		_, err = s.Server.AdmissionPolicySpecificRequest(httptest.NewRecorder(),
			quotaRequest(t, http.MethodGet, "/v1/admission-policy/", http.NoBody))
		must.ErrorContains(t, err, "missing admission policy name")
	})
}
