// SPDX-License-Identifier: MPL-2.0

package command

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/mitchellh/cli"
	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/api"
	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/command/agent"
)

// TestVolumeCommands_Run makes, registers, lists, shows and deletes volumes
// through the CLI, the API client and the HTTP routes (ADR-0049).
func TestVolumeCommands_Run(t *testing.T) {
	ci.Parallel(t)
	allowed, err := filepath.EvalSymlinks(t.TempDir())
	must.NoError(t, err)
	srv, client, url := testServer(t, true, func(c *agent.Config) {
		c.Client.DynamicVolumes = &agent.DynamicVolumesConfig{RegisterPaths: []string{allowed}}
	})
	defer srv.Shutdown()
	waitForNodes(t, client)

	ui := cli.NewMockUi()
	meta := Meta{Ui: ui}
	run := func(cmd cli.Command, code int, args ...string) string {
		t.Helper()
		ui.OutputWriter.Reset()
		ui.ErrorWriter.Reset()
		must.Eq(t, code, cmd.Run(args), must.Sprint(ui.ErrorWriter.String()))
		return ui.OutputWriter.String() + ui.ErrorWriter.String()
	}

	// The example is a correct volume spec.
	path := filepath.Join(t.TempDir(), "volume.cue")
	run(&VolumeInitCommand{Meta: meta}, 0, "-quiet", path)
	run(&VolumeInitCommand{Meta: meta}, 1, "-quiet", path)
	spec, err := readVolumeSpec(path)
	must.NoError(t, err)
	must.Eq(t, "example", spec.Name)
	must.Len(t, 1, spec.Constraints)

	// Only root can change the owner, so the test uses its own user.
	text := fmt.Sprintf(`Volume: {Name: "example", UID: %d, GID: %d}`, os.Getuid(), os.Getgid())
	must.NoError(t, os.WriteFile(path, []byte(text), 0o600))
	out := run(&VolumeCreateCommand{Meta: meta}, 0, "-address", url, path)
	must.StrContains(t, out, "The volume is ready")
	out = run(&VolumeCreateCommand{Meta: meta}, 1, "-address", url, path)
	must.StrContains(t, out, "the node has a host volume with the name")

	vols, _, err := client.HostVolumes().List(api.HostVolumeListOptions{Name: "example"}, nil)
	must.NoError(t, err)
	must.Len(t, 1, vols)
	vol := vols[0]
	must.Eq(t, api.HostVolumeStateReady, vol.State)
	must.Eq(t, "directory", vol.Backend)

	register := filepath.Join(t.TempDir(), "register.cue")
	text = fmt.Sprintf(`Volume: {Name: "old", NodeID: %q, Path: %q}`, vol.NodeID, allowed)
	must.NoError(t, os.WriteFile(register, []byte(text), 0o600))
	run(&VolumeCreateCommand{Meta: meta, Register: true}, 0, "-address", url, register)
	out = run(&VolumeCreateCommand{Meta: meta}, 1, "-address", url, register)
	must.StrContains(t, out, "use register")

	out = run(&VolumeStatusCommand{Meta: meta}, 0, "-address", url)
	must.StrContains(t, out, vol.ID[:shortId])
	must.StrContains(t, out, "old")
	out = run(&VolumeStatusCommand{Meta: meta}, 0, "-address", url, "-name", "old", "-verbose")
	must.StrNotContains(t, out, vol.ID)
	out = run(&VolumeStatusCommand{Meta: meta}, 0, "-address", url, vol.ID[:shortId])
	must.StrContains(t, out, vol.ID)
	must.StrContains(t, out, "No allocations use the volume")
	out = run(&VolumeStatusCommand{Meta: meta}, 0, "-address", url, "-t", "{{.State}}", vol.ID)
	must.StrContains(t, out, "ready")
	run(&VolumeStatusCommand{Meta: meta}, 1, "-address", url, "ffffffff-none")
	out = run(&NodeStatusCommand{Meta: meta}, 0, "-address", url, "-verbose", "-self")
	must.StrContains(t, out, vol.ID)

	out = run(&VolumeClaimListCommand{Meta: meta}, 0, "-address", url)
	must.StrContains(t, out, "No volume claims found")
	out = run(&VolumeClaimDeleteCommand{Meta: meta}, 1, "-address", url, vol.ID)
	must.StrContains(t, out, "does not exist")

	// A delete needs the full ID.
	run(&VolumeDeleteCommand{Meta: meta}, 1, "-address", url, vol.ID[:shortId])
	out = run(&VolumeDeleteCommand{Meta: meta}, 1, "-address", url, "-force", vol.ID)
	must.StrContains(t, out, "forced delete")
	run(&VolumeDeleteCommand{Meta: meta}, 0, "-address", url, vol.ID)
	_, _, err = client.HostVolumes().Info(vol.ID, nil)
	must.ErrorContains(t, err, "404")
	must.DirExists(t, allowed)
}
