// SPDX-License-Identifier: MPL-2.0

package command

import (
	"testing"
	"time"

	"github.com/infrashift/openronin/ci"
	"github.com/shoenig/test/must"
)

// TestDecodeJob_NamedIdentities checks that a CUE job file can declare named
// identities with an audience and a TTL (ADR-0038).
func TestDecodeJob_NamedIdentities(t *testing.T) {
	ci.Parallel(t)

	src := `
import "time"

Job: {
	ID: "web"
	TaskGroups: [{
		Name: "web"
		Tasks: [{
			Name: "app"
			Driver: "raw_exec"
			Identity: {Env: true}
			Identities: [{Name: "bao", Audience: ["openbao"], File: true, TTL: 30 * time.Minute}]
		}]
	}]
}
`
	job, err := decodeJob("web.cue", src, nil)
	must.NoError(t, err)
	task := job.TaskGroups[0].Tasks[0]
	must.True(t, task.Identity.Env)
	must.SliceLen(t, 1, task.Identities)
	wi := task.Identities[0]
	must.Eq(t, "bao", wi.Name)
	must.Eq(t, []string{"openbao"}, wi.Audience)
	must.True(t, wi.File)
	must.Eq(t, 30*time.Minute, wi.TTL)
}
