// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/uuid"
	"github.com/infrashift/openronin/nomad/structs"
)

// TestHTTP_OperatorRBDRoutes checks the RBD claim routes (ADR-0045).
func TestHTTP_OperatorRBDRoutes(t *testing.T) {
	ci.Parallel(t)
	httpTest(t, nil, func(s *TestAgent) {
		obj, err := s.Server.OperatorRBDClaimsRequest(httptest.NewRecorder(),
			quotaRequest(t, http.MethodGet, "/v1/operator/rbd/claims", http.NoBody))
		must.NoError(t, err)
		empty, ok := obj.([]*structs.RBDClaimStub)
		must.True(t, ok)
		must.SliceEmpty(t, empty)

		store := s.Agent.Server().State()
		latest, err := store.LatestIndex()
		must.NoError(t, err)
		claim := &structs.RBDClaim{VolumeID: "rbd/a", AllocID: uuid.Generate(), NodeID: uuid.Generate()}
		must.NoError(t, store.UpsertRBDClaims(structs.MsgTypeTestSetup, latest, []*structs.RBDClaim{claim}))

		obj, err = s.Server.OperatorRBDClaimsRequest(httptest.NewRecorder(),
			quotaRequest(t, http.MethodGet, "/v1/operator/rbd/claims?volume=rbd/", http.NoBody))
		must.NoError(t, err)
		list, ok := obj.([]*structs.RBDClaimStub)
		must.True(t, ok)
		must.SliceLen(t, 1, list)
		must.True(t, list[0].Orphaned)

		obj, err = s.Server.OperatorRBDClaimsRequest(httptest.NewRecorder(),
			quotaRequest(t, http.MethodGet, "/v1/operator/rbd/claims?volume=other/", http.NoBody))
		must.NoError(t, err)
		list, ok = obj.([]*structs.RBDClaimStub)
		must.True(t, ok)
		must.SliceEmpty(t, list)

		_, err = s.Server.OperatorRBDFenceRequest(httptest.NewRecorder(),
			quotaRequest(t, http.MethodGet, "/v1/operator/rbd/fence", http.NoBody))
		must.ErrorContains(t, err, ErrInvalidMethod)

		respW := httptest.NewRecorder()
		_, err = s.Server.OperatorRBDFenceRequest(respW,
			quotaRequest(t, http.MethodPut, "/v1/operator/rbd/fence", encodeReq([]structs.RBDClaimKey{claim.Key()})))
		must.NoError(t, err)
		must.NotEq(t, "", respW.Header().Get("X-Ronin-Index"))

		out, err := store.RBDClaim(nil, claim.Key())
		must.NoError(t, err)
		must.True(t, out.Lost)
	})
}
