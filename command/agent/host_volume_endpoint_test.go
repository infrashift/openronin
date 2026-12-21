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

// TestHTTP_HostVolumeRoutes checks the HTTP code of each kind of error of the
// volume routes (ADR-0049). TestVolumeCommands_Run has the correct requests.
func TestHTTP_HostVolumeRoutes(t *testing.T) {
	ci.Parallel(t)
	httpTest(t, nil, func(s *TestAgent) {
		id := uuid.Generate()
		cases := []struct {
			method, path string
			body         any
			code         int
		}{
			{http.MethodGet, "/v1/volumes", nil, http.StatusOK},
			{http.MethodPut, "/v1/volumes", nil, http.StatusMethodNotAllowed},
			{http.MethodGet, "/v1/volumes/claims", nil, http.StatusOK},
			{http.MethodGet, "/v1/volumes/claim/" + id, nil, http.StatusMethodNotAllowed},
			{http.MethodDelete, "/v1/volumes/claim/" + id, nil, http.StatusNotFound},
			{http.MethodDelete, "/v1/volumes/claim/", nil, http.StatusBadRequest},
			{http.MethodGet, "/v1/volume/host/" + id, nil, http.StatusNotFound},
			{http.MethodPut, "/v1/volume/host/" + id, nil, http.StatusMethodNotAllowed},
			{http.MethodDelete, "/v1/volume/host/" + id, nil, http.StatusNotFound},
			{http.MethodDelete, "/v1/volume/host/" + id + "?force=x", nil, http.StatusBadRequest},
			{http.MethodGet, "/v1/volume/host/create", nil, http.StatusMethodNotAllowed},
			{http.MethodPut, "/v1/volume/host/create", structs.HostVolume{Name: "a/b"}, http.StatusBadRequest},
			{http.MethodPut, "/v1/volume/host/create", structs.HostVolume{Name: "a", NodePool: "none"}, http.StatusConflict},
			{http.MethodPut, "/v1/volume/host/register", structs.HostVolume{Name: "a", NodeID: id, Path: "/srv/a"}, http.StatusBadRequest},
		}
		for _, tc := range cases {
			req := quotaRequest(t, tc.method, tc.path, http.NoBody)
			if tc.body != nil {
				req = quotaRequest(t, tc.method, tc.path, encodeReq(tc.body))
			}
			rec := httptest.NewRecorder()
			s.Server.mux.ServeHTTP(rec, req)
			must.Eq(t, tc.code, rec.Code, must.Sprintf("%s %s: %s", tc.method, tc.path, rec.Body.String()))
		}
	})
}

// TestDynamicVolumesConfig checks the defaults and the errors of the agent
// setting Client.DynamicVolumes.
func TestDynamicVolumesConfig(t *testing.T) {
	ci.Parallel(t)
	var none *DynamicVolumesConfig
	must.NoError(t, none.check())
	dir, paths := none.resolve("/data")
	must.Eq(t, "/data/host_volumes", dir)
	must.SliceEmpty(t, paths)
	dir, _ = none.resolve("")
	must.Eq(t, "", dir)

	set := &DynamicVolumesConfig{Dir: "/srv", RegisterPaths: []string{"/mnt"}}
	must.NoError(t, set.check())
	dir, paths = set.resolve("/data")
	must.Eq(t, "/srv", dir)
	must.Eq(t, []string{"/mnt"}, paths)
	must.ErrorContains(t, (&DynamicVolumesConfig{Dir: "srv"}).check(), "absolute path")
	must.ErrorContains(t, (&DynamicVolumesConfig{RegisterPaths: []string{"mnt"}}).check(), "absolute path")
}
