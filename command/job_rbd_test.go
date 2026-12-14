// SPDX-License-Identifier: MPL-2.0

package command

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/shoenig/test/must"
)

// TestDecodeJob_RBDVolume checks that a CUE job file can declare an rbd
// volume (ADR-0023), and that a misspelled field of the RBD block is an
// error.
func TestDecodeJob_RBDVolume(t *testing.T) {
	ci.Parallel(t)

	src := `
Job: {
	ID: "db"
	TaskGroups: [{
		Name: "db"
		Volumes: data: {
			Type: "rbd"
			RBD: {Pool: "rbd", Image: "pg-data", FSType: "xfs", MakeFS: true}
		}
		Tasks: [{
			Name: "pg"
			Driver: "podman"
			VolumeMounts: [{Volume: "data", Destination: "/var/lib/postgresql"}]
		}]
	}]
}
`
	job, err := decodeJob("db.cue", src, nil)
	must.NoError(t, err)
	vol := job.TaskGroups[0].Volumes["data"]
	must.NotNil(t, vol.RBD)
	must.Eq(t, "rbd", vol.Type)
	must.Eq(t, "rbd", vol.RBD.Pool)
	must.Eq(t, "pg-data", vol.RBD.Image)
	must.Eq(t, "xfs", vol.RBD.FSType)
	must.True(t, vol.RBD.MakeFS)

	bad := `Job: {ID: "db", TaskGroups: [{Name: "db", Volumes: data: {Type: "rbd", RBD: {Pool: "rbd", Imag: "x"}}}]}`
	_, err = decodeJob("bad.cue", bad, nil)
	must.ErrorContains(t, err, "Imag")
}
