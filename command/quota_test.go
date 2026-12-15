// SPDX-License-Identifier: MPL-2.0

package command

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/infrashift/openronin/api"
	"github.com/infrashift/openronin/ci"
	"github.com/mitchellh/cli"
	"github.com/shoenig/test/must"
)

func TestQuotaCommands_Implements(t *testing.T) {
	ci.Parallel(t)
	var _ cli.Command = &QuotaCommand{}
	var _ cli.Command = &QuotaApplyCommand{}
	var _ cli.Command = &QuotaDeleteCommand{}
	var _ cli.Command = &QuotaListCommand{}
	var _ cli.Command = &QuotaInspectCommand{}
	var _ cli.Command = &QuotaStatusCommand{}
	var _ cli.Command = &QuotaInitCommand{}
}

// TestQuotaCommands_Run applies, lists, shows and deletes a quota through
// the CLI, the API client and the HTTP routes (ADR-0043).
func TestQuotaCommands_Run(t *testing.T) {
	ci.Parallel(t)
	srv, client, url := testServer(t, true, nil)
	defer srv.Shutdown()

	ui := cli.NewMockUi()
	path := filepath.Join(t.TempDir(), "quota.cue")
	initCmd := &QuotaInitCommand{Meta: Meta{Ui: ui}}
	must.Zero(t, initCmd.Run([]string{"-quiet", path}), must.Sprint(ui.ErrorWriter.String()))
	must.One(t, initCmd.Run([]string{"-quiet", path}))

	apply := &QuotaApplyCommand{Meta: Meta{Ui: ui}}
	must.Zero(t, apply.Run([]string{"-address", url, path}), must.Sprint(ui.ErrorWriter.String()))
	must.StrContains(t, ui.OutputWriter.String(), `Successfully applied quota "example"`)

	_, err := client.Namespaces().Register(&api.Namespace{Name: "apps", Quota: "example"}, nil)
	must.NoError(t, err)

	ui.OutputWriter.Reset()
	list := &QuotaListCommand{Meta: Meta{Ui: ui}}
	must.Zero(t, list.Run([]string{"-address", url}))
	must.StrContains(t, ui.OutputWriter.String(), "Example quota")

	ui.OutputWriter.Reset()
	status := &QuotaStatusCommand{Meta: Meta{Ui: ui}}
	must.Zero(t, status.Run([]string{"-address", url, "example"}), must.Sprint(ui.ErrorWriter.String()))
	out := ui.OutputWriter.String()
	must.StrContains(t, out, "apps")
	must.StrContains(t, out, "4000")
	must.StrContains(t, out, "no limit")

	ui.OutputWriter.Reset()
	inspect := &QuotaInspectCommand{Meta: Meta{Ui: ui}}
	must.Zero(t, inspect.Run([]string{"-address", url, "example"}))
	must.StrContains(t, ui.OutputWriter.String(), `"MemoryMB": 8192`)

	// The servers refuse to delete a quota that a namespace names.
	del := &QuotaDeleteCommand{Meta: Meta{Ui: ui}}
	must.One(t, del.Run([]string{"-address", url, "example"}))
	must.StrContains(t, ui.ErrorWriter.String(), "in use by namespaces")
	_, err = client.Namespaces().Register(&api.Namespace{Name: "apps"}, nil)
	must.NoError(t, err)
	must.Zero(t, del.Run([]string{"-address", url, "example"}))

	usages, _, err := client.Quotas().ListUsage(nil)
	must.NoError(t, err)
	must.SliceEmpty(t, usages)
}

func TestQuotaApplyCommand_BadFile(t *testing.T) {
	ci.Parallel(t)
	srv, _, url := testServer(t, false, nil)
	defer srv.Shutdown()

	ui := cli.NewMockUi()
	cmd := &QuotaApplyCommand{Meta: Meta{Ui: ui}}
	path := filepath.Join(t.TempDir(), "quota.cue")
	must.NoError(t, os.WriteFile(path, []byte(`Namespace: {Name: "x"}`), 0o600))
	must.One(t, cmd.Run([]string{"-address", url, path}))
	must.One(t, cmd.Run([]string{"-address", url}))

	must.NoError(t, os.WriteFile(path, []byte(`Quota: {Name: "x", Limit: CPU: -3}`), 0o600))
	must.One(t, cmd.Run([]string{"-address", url, path}))
	must.StrContains(t, ui.ErrorWriter.String(), "limit cpu is -3")
}
