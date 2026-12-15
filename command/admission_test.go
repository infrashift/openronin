// SPDX-License-Identifier: MPL-2.0

package command

import (
	"path/filepath"
	"testing"

	"github.com/infrashift/openronin/api"
	"github.com/infrashift/openronin/ci"
	"github.com/mitchellh/cli"
	"github.com/shoenig/test/must"
)

func TestAdmissionCommands_Implements(t *testing.T) {
	ci.Parallel(t)
	var _ cli.Command = &AdmissionCommand{}
	var _ cli.Command = &AdmissionPolicyCommand{}
	var _ cli.Command = &AdmissionPolicyApplyCommand{}
	var _ cli.Command = &AdmissionPolicyDeleteCommand{}
	var _ cli.Command = &AdmissionPolicyListCommand{}
	var _ cli.Command = &AdmissionPolicyInspectCommand{}
	var _ cli.Command = &AdmissionPolicyInitCommand{}
}

// TestAdmissionPolicyCommands_Run writes the example policy, applies it and
// registers a job that does not obey it (ADR-0044).
func TestAdmissionPolicyCommands_Run(t *testing.T) {
	ci.Parallel(t)
	srv, client, url := testServer(t, true, nil)
	defer srv.Shutdown()

	ui := cli.NewMockUi()
	path := filepath.Join(t.TempDir(), "policy.cue")
	initCmd := &AdmissionPolicyInitCommand{Meta: Meta{Ui: ui}}
	must.Zero(t, initCmd.Run([]string{"-quiet", path}), must.Sprint(ui.ErrorWriter.String()))
	must.One(t, initCmd.Run([]string{"-quiet", path}))

	apply := &AdmissionPolicyApplyCommand{Meta: Meta{Ui: ui}}
	must.Zero(t, apply.Run([]string{"-address", url, path}), must.Sprint(ui.ErrorWriter.String()))

	ui.OutputWriter.Reset()
	list := &AdmissionPolicyListCommand{Meta: Meta{Ui: ui}}
	must.Zero(t, list.Run([]string{"-address", url}))
	must.StrContains(t, ui.OutputWriter.String(), "advisory")

	ui.OutputWriter.Reset()
	inspect := &AdmissionPolicyInspectCommand{Meta: Meta{Ui: ui}}
	must.Zero(t, inspect.Run([]string{"-address", url, "example"}))
	must.StrContains(t, ui.OutputWriter.String(), `"EnforcementLevel": "advisory"`)

	// The example policy is advisory, so the job of the exec driver runs
	// with a warning.
	job := testJob("admission")
	resp, _, err := client.Jobs().Register(job, nil)
	must.NoError(t, err)
	must.StrContains(t, resp.Warnings, `admission policy "example"`)

	policy, _, err := client.AdmissionPolicies().Info("example", nil)
	must.NoError(t, err)
	policy.EnforcementLevel = api.AdmissionEnforcementMandatory
	_, err = client.AdmissionPolicies().Register(policy, nil)
	must.NoError(t, err)
	_, _, err = client.Jobs().Register(job, nil)
	must.ErrorContains(t, err, `admission policy "example"`)

	del := &AdmissionPolicyDeleteCommand{Meta: Meta{Ui: ui}}
	must.Zero(t, del.Run([]string{"-address", url, "example"}))
	must.One(t, del.Run([]string{"-address", url, "example"}))
	_, _, err = client.Jobs().Register(job, nil)
	must.NoError(t, err)
}
