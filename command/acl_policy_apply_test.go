// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package command

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/command/agent"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/mitchellh/cli"
	"github.com/shoenig/test/must"
)

func TestACLPolicyApplyCommand(t *testing.T) {
	ci.Parallel(t)

	config := func(c *agent.Config) {
		c.ACL.Enabled = true
	}

	srv, _, url := testServer(t, true, config)
	defer srv.Shutdown()

	// Bootstrap an initial ACL token
	token := srv.RootToken
	must.NotNil(t, token)

	ui := cli.NewMockUi()
	cmd := &ACLPolicyApplyCommand{Meta: Meta{Ui: ui, flagAddress: url}}

	// Create a test policy
	policy := mock.ACLPolicy()

	// Get a file
	file, rm := getTempFile(t, "nomad-test")
	t.Cleanup(rm)

	// Write the policy to the file
	err := os.WriteFile(file, []byte(policy.Rules), 0700)
	must.NoError(t, err)

	// Attempt to apply a policy without a valid management token
	code := cmd.Run([]string{"-address=" + url, "-token=foo", "test-policy", file})
	must.One(t, code)

	// Apply a policy with a valid management token
	code = cmd.Run([]string{"-address=" + url, "-token=" + token.SecretID, "test-policy", file})
	must.Zero(t, code)

	// Check the output
	out := ui.OutputWriter.String()
	must.StrContains(t, out, "Successfully wrote")
}

// TestACLPolicyApplyCommand_CUE applies a CUE policy file. The server stores
// the rules as JSON (ADR-0034).
func TestACLPolicyApplyCommand_CUE(t *testing.T) {
	ci.Parallel(t)

	srv, client, url := testServer(t, true, func(c *agent.Config) { c.ACL.Enabled = true })
	defer srv.Shutdown()
	token := srv.RootToken
	must.NotNil(t, token)

	file := filepath.Join(t.TempDir(), "policy.cue")
	must.NoError(t, os.WriteFile(file, []byte(`
// The default namespace can read; the node pool "dev" can write.
#level: "read" | "write"
namespace: default: policy: #level & "read"
node_pool: dev: policy: "write"
`), 0o600))

	ui := cli.NewMockUi()
	cmd := &ACLPolicyApplyCommand{Meta: Meta{Ui: ui, flagAddress: url}}
	code := cmd.Run([]string{"-address=" + url, "-token=" + token.SecretID, "cue-policy", file})
	must.Zero(t, code, must.Sprint(ui.ErrorWriter.String()))

	client.SetSecretID(token.SecretID)
	policy, _, err := client.ACLPolicies().Info("cue-policy", nil)
	must.NoError(t, err)
	must.EqJSON(t, `{"namespace":{"default":{"policy":"read"}},"node_pool":{"dev":{"policy":"write"}}}`, policy.Rules)
}

func TestReadPolicyFile(t *testing.T) {
	ci.Parallel(t)

	dir := t.TempDir()
	write := func(name, text string) string {
		path := filepath.Join(dir, name)
		must.NoError(t, os.WriteFile(path, []byte(text), 0o600))
		return path
	}

	got, err := readPolicyFile(write("ok.json", `{"agent": {"policy": "read"}}`))
	must.NoError(t, err)
	must.EqJSON(t, `{"agent":{"policy":"read"}}`, got)

	for name, tc := range map[string]struct{ text, err string }{
		"not CUE":      {text: `agent { policy = "read" }`, err: "Failed to parse the policy file"},
		"not concrete": {text: `agent: policy: string`, err: "incomplete value string"},
		"not a struct": {text: `[1, 2]`, err: "the top level must be a struct"},
	} {
		t.Run(name, func(t *testing.T) {
			_, perr := readPolicyFile(write(name+".cue", tc.text))
			must.ErrorContains(t, perr, tc.err)
		})
	}

	_, err = readPolicyFile(filepath.Join(dir, "missing.cue"))
	must.ErrorContains(t, err, "Failed to read file")
}
