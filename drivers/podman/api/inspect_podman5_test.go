// SPDX-License-Identifier: MPL-2.0

package api

import (
	"encoding/json"
	"testing"

	"github.com/shoenig/test/must"
)

// TestInspectContainerData_Podman5 checks that the driver can decode an
// inspect response of Podman 5.0. Podman 5.0 changed the type of
// Config.Entrypoint and Config.StopSignal (nomad-driver-podman #332).
func TestInspectContainerData_Podman5(t *testing.T) {
	body := []byte(`{"Id":"abc","Config":{"WorkingDir":"/",` +
		`"Entrypoint":["/bin/sh","-c"],"StopSignal":"SIGTERM"}}`)
	var data InspectContainerData
	must.NoError(t, json.Unmarshal(body, &data))
	must.Eq(t, "abc", data.ID)
	must.NotNil(t, data.Config)
	must.Eq(t, "/", data.Config.WorkingDir)
}
