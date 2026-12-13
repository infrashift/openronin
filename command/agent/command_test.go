// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/pointer"
	"github.com/mitchellh/cli"
	"github.com/shoenig/test/must"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/nomad/structs/config"
	"github.com/infrashift/openronin/version"
)

func TestCommand_Implements(t *testing.T) {
	ci.Parallel(t)
	var _ cli.Command = &Command{}
}

// runAgent runs the agent command with the configuration text and the
// arguments. The command stops at once after it starts. It returns the exit
// code, the output and the error output.
func runAgent(t *testing.T, text string, args ...string) (code int, out, errOut string) {
	t.Helper()
	if text != "" {
		path := filepath.Join(t.TempDir(), "agent.cue")
		must.NoError(t, os.WriteFile(path, []byte(text), 0o600))
		args = append([]string{"-config=" + path}, args...)
	}
	ui := cli.NewMockUi()
	shutdownCh := make(chan struct{})
	close(shutdownCh)
	cmd := &Command{
		Version:    version.GetVersion(),
		Ui:         ui,
		ShutdownCh: shutdownCh,
	}
	code = cmd.Run(args)
	return code, ui.OutputWriter.String(), ui.ErrorWriter.String()
}

// metaConfig returns a client configuration with a meta key.
func metaConfig(dir, key string) string {
	return "BindAddr: \"169.254.0.1\"\nDataDir: \"" + dir + "\"\n" +
		"Client: {Enabled: true, Meta: {valid: \"yes\", \"" + key + "\": \"kaboom!\", \"nested.var\": \"x\"}}"
}

func TestCommand_Config(t *testing.T) {
	ci.Parallel(t)
	dir := t.TempDir()

	// BindAddr prevents test failures on hosts whose hostname resolves to a
	// loopback address.
	const bind = "BindAddr: \"169.254.0.1\"\n"
	cases := []struct {
		name   string
		text   string
		errOut string
	}{
		{"no role", bind, "Must enable a server or a client"},
		{
			"bootstrap without server",
			bind + "DataDir: \"" + dir + "\"\nClient: Enabled: true\nServer: BootstrapExpect: 1",
			"Bootstrap requires server mode to be enabled",
		},
		{
			"bootstrap one",
			bind + "DataDir: \"" + dir + "\"\nServer: {Enabled: true, BootstrapExpect: 1}",
			"WARNING: Bootstrap mode enabled!",
		},
		{
			"bootstrap even",
			bind + "DataDir: \"" + dir + "\"\nServer: {Enabled: true, BootstrapExpect: 2}",
			"Number of bootstrap servers should ideally be set to an odd number",
		},
		{"server without data dir", bind + "Server: Enabled: true", "Must specify DataDir"},
		{"client without dirs", bind + "Client: Enabled: true", "Must specify Client.StateDir and Client.AllocDir"},
		{"node pool", bind + "Client: {Enabled: true, NodePool: \"not@valid\"}", "Invalid node pool"},
		{"datacenter", bind + "Datacenter: \"dc*\"\nClient: Enabled: true", "Datacenter contains invalid characters"},
		{"region null char", bind + "Region: \"r\\u0000\"\nClient: Enabled: true", "Region contains invalid characters"},
		{"meta dots", metaConfig(dir, "foo..invalid"), "Invalid Client.Meta key: foo..invalid"},
		{"meta start", metaConfig(dir, ".invalid"), "Invalid Client.Meta key: .invalid"},
		{"meta end", metaConfig(dir, "invalid."), "Invalid Client.Meta key: invalid."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, _, errOut := runAgent(t, tc.text)
			must.One(t, code)
			must.StrContains(t, errOut, tc.errOut)
		})
	}
}

// TestCommand_Flags checks that the agent takes only the flags of ADR-0021.
func TestCommand_Flags(t *testing.T) {
	ci.Parallel(t)

	for _, flag := range []string{
		"-server", "-client", "-data-dir=/tmp", "-bind=127.0.0.1",
		"-log-level=debug", "-log-json", "-vault-token=x", "-consul-token=x",
		"-acl-replication-token=x", "-encrypt=x", "-meta=a=b", "-servers=a",
	} {
		code, _, errOut := runAgent(t, "", flag)
		must.One(t, code, must.Sprintf("flag %s", flag))
		must.StrContains(t, errOut, "Usage: ronin agent")
	}

	code, _, errOut := runAgent(t, "Client: Enabled: true", "extra")
	must.One(t, code)
	must.StrContains(t, errOut, "takes no arguments")

	code, _, errOut = runAgent(t, "Region: \"a\"\nRegion: \"b\"")
	must.One(t, code)
	must.StrContains(t, errOut, "conflicting values")
}

// TestCommand_Validate checks that `-validate` prints the configuration
// without the secrets and does not start the agent.
func TestCommand_Validate(t *testing.T) {
	ci.Parallel(t)

	text := `
DataDir:  "/srv/ronin"
NodeName: string @tag(node)
Server: {Enabled: true, EncryptKey: "c2VjcmV0LWtleS0xNmJ5dA=="}
Consul: Token: "consul-secret"
Vault: Token: "vault-secret"
ACL: ReplicationToken: "acl-secret"
`
	code, out, errOut := runAgent(t, text, "-validate", "-t", "node=n7")
	must.Zero(t, code, must.Sprint(errOut))
	var got map[string]any
	must.NoError(t, json.Unmarshal([]byte(out), &got))
	must.Eq(t, "/srv/ronin", got["DataDir"])
	must.Eq(t, "n7", got["NodeName"])
	must.Eq(t, "global", got["Region"])
	for _, secret := range []string{"c2VjcmV0", "consul-secret", "vault-secret", "acl-secret"} {
		must.StrNotContains(t, out, secret)
	}
	must.StrContains(t, out, "<redacted>")
}

// TestIsValidConfig asserts that invalid configurations return false.
func TestIsValidConfig(t *testing.T) {
	ci.Parallel(t)

	cases := []struct {
		name string
		conf Config // merged into DefaultConfig()

		// err should appear in error output; success expected if err
		// is empty
		err string
	}{
		{
			name: "Default",
			conf: Config{
				DataDir: "/tmp",
				Client:  &ClientConfig{Enabled: true},
			},
		},
		{
			name: "NoMode",
			conf: Config{
				Client: &ClientConfig{Enabled: false},
				Server: &ServerConfig{Enabled: false},
			},
			err: "Must enable a server or a client",
		},
		{
			name: "InvalidRegion",
			conf: Config{
				Client: &ClientConfig{
					Enabled: true,
				},
				Region: "Hello\000World",
			},
			err: "Region contains",
		},
		{
			name: "InvalidDatacenter",
			conf: Config{
				Client: &ClientConfig{
					Enabled: true,
				},
				Datacenter: "Hello\000World",
			},
			err: "Datacenter contains",
		},
		{
			name: "RelativeDir",
			conf: Config{
				Client: &ClientConfig{
					Enabled: true,
				},
				DataDir: "foo/bar",
			},
			err: "must be given as an absolute",
		},
		{
			name: "InvalidNodePoolChar",
			conf: Config{
				Client: &ClientConfig{
					Enabled:  true,
					NodePool: "not@valid",
				},
			},
			err: "Invalid node pool",
		},
		{
			name: "InvalidNodePoolName",
			conf: Config{
				Client: &ClientConfig{
					Enabled:  true,
					NodePool: structs.NodePoolAll,
				},
			},
			err: "not allowed",
		},
		{
			name: "NegativeMinDynamicPort",
			conf: Config{
				Client: &ClientConfig{
					Enabled:        true,
					MinDynamicPort: -1,
				},
			},
			err: "Client.MinDynamicPort",
		},
		{
			name: "NegativeMaxDynamicPort",
			conf: Config{
				Client: &ClientConfig{
					Enabled:        true,
					MaxDynamicPort: -1,
				},
			},
			err: "Client.MaxDynamicPort",
		},
		{
			name: "BigMinDynamicPort",
			conf: Config{
				Client: &ClientConfig{
					Enabled:        true,
					MinDynamicPort: math.MaxInt32,
				},
			},
			err: "Client.MinDynamicPort",
		},
		{
			name: "BigMaxDynamicPort",
			conf: Config{
				Client: &ClientConfig{
					Enabled:        true,
					MaxDynamicPort: math.MaxInt32,
				},
			},
			err: "Client.MaxDynamicPort",
		},
		{
			name: "MinMaxDynamicPortSwitched",
			conf: Config{
				Client: &ClientConfig{
					Enabled:        true,
					MinDynamicPort: 5000,
					MaxDynamicPort: 4000,
				},
			},
			err: "and Client.MaxDynamicPort",
		},
		{
			name: "DynamicPortOk",
			conf: Config{
				DataDir: "/tmp",
				Client: &ClientConfig{
					Enabled:        true,
					MinDynamicPort: 4000,
					MaxDynamicPort: 5000,
				},
			},
		},
		{
			name: "BadReservedPorts",
			conf: Config{
				Client: &ClientConfig{
					Enabled: true,
					Reserved: &Resources{
						ReservedPorts: "3-2147483647",
					},
				},
			},
			err: `Client.Reserved.ReservedPorts "3-2147483647" invalid: port must be < 65536 but found 2147483647`,
		},
		{
			name: "BadHostNetworkReservedPorts",
			conf: Config{
				Client: &ClientConfig{
					Enabled: true,
					HostNetworks: []*structs.ClientHostNetworkConfig{
						{
							Name:          "test",
							ReservedPorts: "3-2147483647",
						},
					},
				},
			},
			err: `Client.HostNetworks["test"].ReservedPorts "3-2147483647" invalid: port must be < 65536 but found 2147483647`,
		},
		{
			name: "BadArtifact",
			conf: Config{
				Client: &ClientConfig{
					Enabled: true,
					Artifact: &config.ArtifactConfig{
						HTTPReadTimeout: pointer.Of("-10m"),
					},
				},
			},
			err: "Client.Artifact is invalid: http_read_timeout must be > 0",
		},
		{
			name: "BadHostVolumeConfig",
			conf: Config{
				DataDir: "/tmp",
				Client: &ClientConfig{
					Enabled: true,
					HostVolumes: []*structs.ClientHostVolumeConfig{
						{
							Name:     "test",
							ReadOnly: true,
						},
						{
							Name:     "test",
							ReadOnly: true,
							Path:     "/random/path",
						},
					},
				},
			},
			err: "Missing Path in Client.HostVolumes",
		},
		{
			name: "ValidHostVolumeConfig",
			conf: Config{
				DataDir: "/tmp",
				Client: &ClientConfig{
					Enabled: true,
					HostVolumes: []*structs.ClientHostVolumeConfig{
						{
							Name:     "test",
							ReadOnly: true,
							Path:     "/random/path1",
						},
						{
							Name:     "test",
							ReadOnly: true,
							Path:     "/random/path2",
						},
					},
				},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mui := cli.NewMockUi()
			cmd := &Command{Ui: mui}
			config := DefaultConfig().Merge(&tc.conf)
			result := cmd.IsValidConfig(config)
			if tc.err == "" {
				// No error expected
				assert.True(t, result, mui.ErrorWriter.String())
				return
			}

			// Error expected
			assert.False(t, result)
			require.Contains(t, mui.ErrorWriter.String(), tc.err)
			t.Logf("%s returned: %s", tc.name, mui.ErrorWriter.String())
		})
	}
}
