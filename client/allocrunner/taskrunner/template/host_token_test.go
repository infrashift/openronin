// SPDX-License-Identifier: MPL-2.0

package template

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/infrashift/openronin/client/config"
	"github.com/infrashift/openronin/helper/pointer"
	sconfig "github.com/infrashift/openronin/nomad/structs/config"
	"github.com/shoenig/test/must"
)

// TestRunnerConfig_HostToken checks that the templates of a task without a
// secrets server token do not get a token of the user that runs the agent. The
// test must not print the token, because an error can make it a real one.
func TestRunnerConfig_HostToken(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("BAO_TOKEN", "host")
	must.NoError(t, os.WriteFile(filepath.Join(home, ".vault-token"), []byte("host"), 0o600))

	for _, enabled := range []bool{true, false} {
		c := config.DefaultConfig()
		c.VaultConfig = &sconfig.VaultConfig{Enabled: pointer.Of(enabled), Addr: "http://127.0.0.1:1"}
		got, err := newRunnerConfig(&TaskTemplateManagerConfig{ClientConfig: c}, nil)
		must.NoError(t, err)
		if *got.OpenBao.Token != "" {
			t.Errorf("enabled=%t: the templates have a token of the host", enabled)
		}
	}
}
