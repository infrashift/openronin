// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package command

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mitchellh/cli"
	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/command/asset"
)

func TestNodePoolInitCommand_Implements(t *testing.T) {
	ci.Parallel(t)
	var _ cli.Command = &NodePoolInitCommand{}
}

// TestNodePoolInitCommand_Run changes the current directory, so it does not
// run in parallel.
func TestNodePoolInitCommand_Run(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	ui := cli.NewMockUi()
	cmd := &NodePoolInitCommand{Meta: Meta{Ui: ui}}

	// Fails on misuse
	ec := cmd.Run([]string{"some", "bad", "args"})
	must.Eq(t, 1, ec)
	must.StrContains(t, ui.ErrorWriter.String(), commandErrorText(cmd))
	must.Eq(t, "", ui.OutputWriter.String())
	reset(ui)

	// The -out flag is gone (ADR-0035).
	ec = cmd.Run([]string{"-out", "hcl"})
	must.Eq(t, 1, ec)
	reset(ui)

	// Works if the file doesn't exist
	ec = cmd.Run(nil)
	must.Eq(t, "", ui.ErrorWriter.String())
	must.Eq(t, "Example node pool specification written to pool.cue\n", ui.OutputWriter.String())
	must.Zero(t, ec)
	reset(ui)

	content, err := os.ReadFile(filepath.Join(dir, DefaultNodePoolInitName)) //nolint:gosec // G304: a file in the test directory
	must.NoError(t, err)
	must.Eq(t, asset.NodePoolSpec, content)

	// Fails if the file exists
	ec = cmd.Run(nil)
	must.StrContains(t, ui.ErrorWriter.String(), "exists")
	must.Eq(t, "", ui.OutputWriter.String())
	must.Eq(t, 1, ec)
	reset(ui)

	// Works with a file name
	ec = cmd.Run([]string{"myTest.cue"})
	must.Eq(t, "", ui.ErrorWriter.String())
	must.Eq(t, "Example node pool specification written to myTest.cue\n", ui.OutputWriter.String())
	must.Zero(t, ec)
	reset(ui)

	content, err = os.ReadFile(filepath.Join(dir, "myTest.cue")) //nolint:gosec // G304: a file in the test directory
	must.NoError(t, err)
	must.Eq(t, asset.NodePoolSpec, content)
}

// TestNodePoolInitCommand_ExampleDecodes checks that the example is a valid
// node pool spec.
func TestNodePoolInitCommand_ExampleDecodes(t *testing.T) {
	ci.Parallel(t)

	var spec nodePoolSpec
	path := writeSpec(t, "pool.cue", string(asset.NodePoolSpec))
	must.NoError(t, decodeSpecFile(path, "node pool", &spec))
	must.NotNil(t, spec.NodePool)
	must.Eq(t, "example", spec.NodePool.Name)
	must.Eq(t, map[string]string{"environment": "prod", "owner": "sre"}, spec.NodePool.Meta)
	must.Nil(t, spec.NodePool.SchedulerConfiguration)
}

// reset clears the output and the error output of ui.
func reset(ui *cli.MockUi) {
	ui.OutputWriter.Reset()
	ui.ErrorWriter.Reset()
}
