// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package command

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/mitchellh/cli"
	"github.com/shoenig/test"
	"github.com/shoenig/test/must"
)

func TestNodePoolApplyCommand_Implements(t *testing.T) {
	ci.Parallel(t)
	var _ cli.Command = &NodePoolApplyCommand{}
}

func TestNodePoolApplyCommand_Run(t *testing.T) {
	ci.Parallel(t)

	// Start test server.
	srv, client, url := testServer(t, true, nil)
	defer srv.Shutdown()

	waitForNodes(t, client)

	// Initialize UI and command.
	ui := cli.NewMockUi()
	cmd := &NodePoolApplyCommand{Meta: Meta{Ui: ui}}

	// Create node pool with a CUE file.
	path := writeSpec(t, "pool.cue", `NodePool: {Name: "dev", Description: "dev node pool"}`)
	args := []string{"-address", url, path}
	code := cmd.Run(args)
	must.Zero(t, code, must.Sprint(ui.ErrorWriter.String()))

	// Verify node pool was created.
	got, err := srv.Agent.Server().State().NodePoolByName(nil, "dev")
	must.NoError(t, err)
	must.NotNil(t, got)

	// Update node pool.
	must.NoError(t, os.WriteFile(path, []byte(`
NodePool: {
	Name:        "dev"
	Description: "dev node pool"
	Meta: test: "true"
}`), 0o600))
	code = cmd.Run(args)
	must.Zero(t, code, must.Sprint(ui.ErrorWriter.String()))

	// Verify node pool was updated.
	got, err = srv.Agent.Server().State().NodePoolByName(nil, "dev")
	must.NoError(t, err)
	must.NotNil(t, got)
	must.Eq(t, "true", got.Meta["test"])

	// Create node pool with a JSON file.
	path = writeSpec(t, "pool.json", `{"NodePool": {"Name": "prod", "Description": "prod node pool"}}`)
	code = cmd.Run([]string{"-address", url, path})
	must.Zero(t, code, must.Sprint(ui.ErrorWriter.String()))

	// Verify node pool was created.
	got, err = srv.Agent.Server().State().NodePoolByName(nil, "prod")
	must.NoError(t, err)
	must.NotNil(t, got)
}

func TestNodePoolApplyCommand_Run_fail(t *testing.T) {
	ci.Parallel(t)

	// Start test server.
	srv, client, url := testServer(t, true, nil)
	defer srv.Shutdown()

	waitForNodes(t, client)

	testCases := []struct {
		name           string
		args           []string
		input          string
		expectedOutput string
		expectedCode   int
	}{
		{
			name:           "missing file",
			args:           []string{},
			expectedOutput: "This command takes one argument",
			expectedCode:   1,
		},
		{
			name:           "file doesn't exist",
			args:           []string{"doesn-exist.cue"},
			expectedOutput: "no such file",
			expectedCode:   1,
		},
		{
			name:           "json flag is gone",
			args:           []string{"-json", "valid.json"},
			input:          `{"NodePool": {"Name": "dev"}}`,
			expectedOutput: "flag provided but not defined: -json",
			expectedCode:   1,
		},
		{
			name:           "HCL",
			args:           []string{"invalid.hcl"},
			input:          `node_pool "dev" {}`,
			expectedOutput: "Failed to parse the node pool file",
			expectedCode:   1,
		},
		{
			name:           "JSON without NodePool field",
			args:           []string{"valid.json"},
			input:          `{"Name": "dev"}`,
			expectedOutput: "Name",
			expectedCode:   1,
		},
		{
			name:           "empty",
			args:           []string{"empty.cue"},
			input:          `{}`,
			expectedOutput: "the file must have a NodePool field",
			expectedCode:   1,
		},
		{
			name:           "unknown field",
			args:           []string{"unknown.cue"},
			input:          `NodePool: {Name: "dev", Colour: "red"}`,
			expectedOutput: "Colour",
			expectedCode:   1,
		},
		{
			name:           "invalid node pool",
			args:           []string{"-address", url, "invalid_node_pool.cue"},
			input:          `NodePool: Name: "invalid name"`,
			expectedOutput: "Error applying node pool",
			expectedCode:   1,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// Initialize UI and command.
			ui := cli.NewMockUi()
			cmd := &NodePoolApplyCommand{Meta: Meta{Ui: ui}}

			// Write input to file.
			if tc.input != "" {
				// Split the filename and extension from the last argument to
				// add a "*" between them so os.CreateTemp retains the file
				// extension.
				filename := tc.args[len(tc.args)-1]
				ext := filepath.Ext(filename)
				name, _ := strings.CutSuffix(filename, ext)

				file, err := os.CreateTemp(t.TempDir(), fmt.Sprintf("%s-*%s", name, ext))
				must.NoError(t, err)
				_, err = file.WriteString(tc.input)
				must.NoError(t, err)

				// Update last arg with full test file path.
				tc.args[len(tc.args)-1] = file.Name()
			}

			got := cmd.Run(tc.args)
			test.Eq(t, tc.expectedCode, got)
			test.StrContains(t, ui.ErrorWriter.String(), tc.expectedOutput)
		})
	}
}
