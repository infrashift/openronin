// SPDX-License-Identifier: MPL-2.0

package podman

import (
	"testing"

	"github.com/hashicorp/nomad/ci"
	"github.com/hashicorp/nomad/drivers/podman/api"
	caps "github.com/hashicorp/nomad/drivers/shared/capabilities"
	"github.com/hashicorp/nomad/helper/pluginutils/hclutils"
	"github.com/shoenig/test/must"
)

// defaultPluginConfig parses an empty plugin configuration, so the test gets
// the defaults of the configuration spec.
func defaultPluginConfig(t *testing.T) *PluginConfig {
	t.Helper()
	var cfg PluginConfig
	hclutils.NewConfigParser(configSpec).ParseHCL(t, "config {}", &cfg)
	return &cfg
}

// TestPluginConfig_SecureDefaults checks the defaults of ADR-0020. The
// defaults disable volumes and privileged mode, and allow_caps has the
// default set of Nomad.
func TestPluginConfig_SecureDefaults(t *testing.T) {
	ci.Parallel(t)
	cfg := defaultPluginConfig(t)
	must.False(t, cfg.Volumes.Enabled)
	must.False(t, cfg.AllowPrivileged)
	must.Eq(t, caps.NomadDefaults().Slice(false), caps.New(cfg.AllowCaps).Slice(false))
}

// TestApplySecurityGates checks privileged mode and the capability limits.
func TestApplySecurityGates(t *testing.T) {
	ci.Parallel(t)
	cases := []struct {
		name    string
		allowP  bool
		allow   []string
		task    TaskConfig
		err     string
		add     []string
		drop    []string
		privile bool
	}{
		{name: "privileged denied by default", task: TaskConfig{Privileged: true}, err: "privileged mode is disabled"},
		{name: "privileged allowed", allowP: true, task: TaskConfig{Privileged: true}, privile: true, drop: []string{"net_raw"}},
		{name: "default task drops net_raw", task: TaskConfig{}, add: []string{}, drop: []string{"net_raw"}},
		{name: "allowed cap_add", task: TaskConfig{CapAdd: []string{"chown"}}, add: []string{"chown"}, drop: []string{"net_raw"}},
		{name: "cap_add outside allow_caps", task: TaskConfig{CapAdd: []string{"sys_admin"}}, err: "does not allow the following capabilities: sys_admin"},
		{name: "cap_add all", task: TaskConfig{CapAdd: []string{"all"}}, err: "does not allow"},
		{name: "narrow allow_caps drops the rest", allow: []string{"chown"}, task: TaskConfig{}},
	}
	for i := range cases {
		tc := cases[i]
		t.Run(tc.name, func(t *testing.T) {
			cfg := defaultPluginConfig(t)
			cfg.AllowPrivileged = tc.allowP
			if tc.allow != nil {
				cfg.AllowCaps = tc.allow
			}
			var sec api.ContainerSecurityConfig
			err := applySecurityGates(cfg, &tc.task, &sec)
			if tc.err != "" {
				must.ErrorContains(t, err, tc.err)
				must.False(t, sec.Privileged)
				return
			}
			must.NoError(t, err)
			must.Eq(t, tc.privile, sec.Privileged)
			if tc.add != nil {
				must.Eq(t, tc.add, sec.CapAdd)
			}
			if tc.drop != nil {
				must.Eq(t, tc.drop, sec.CapDrop)
			}
			if tc.allow != nil {
				must.SliceContains(t, sec.CapDrop, "kill")
				must.SliceNotContains(t, sec.CapDrop, "chown")
			}
		})
	}
}
