// SPDX-License-Identifier: MPL-2.0

package podman

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/drivers/podman/api"
	caps "github.com/infrashift/openronin/drivers/shared/capabilities"
	"github.com/infrashift/openronin/helper/pluginutils/hclutils"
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

// TestApplySecurityGates_IsolationRisks checks the options that need
// allow_privileged because they weaken the isolation of the container.
func TestApplySecurityGates_IsolationRisks(t *testing.T) {
	ci.Parallel(t)
	cases := []struct {
		name string
		task TaskConfig
		risk string
	}{
		{name: "device", task: TaskConfig{Devices: []string{"/dev/sda"}}, risk: "devices"},
		{name: "apparmor unconfined", task: TaskConfig{ApparmorProfile: "Unconfined"}, risk: "apparmor_profile"},
		{name: "network of a container", task: TaskConfig{NetworkMode: "container:abc"}, risk: "network_mode"},
		{name: "network namespace path", task: TaskConfig{NetworkMode: "ns:/proc/1/ns/net"}, risk: "network_mode"},
		{name: "user namespace path", task: TaskConfig{UserNS: "ns:/proc/1/ns/user"}, risk: "userns"},
		{name: "host network", task: TaskConfig{NetworkMode: "host"}},
		{name: "network of a task", task: TaskConfig{NetworkMode: "task:web"}},
		{name: "named apparmor profile", task: TaskConfig{ApparmorProfile: "my-profile"}},
	}
	for i := range cases {
		tc := cases[i]
		t.Run(tc.name, func(t *testing.T) {
			cfg := defaultPluginConfig(t)
			var sec api.ContainerSecurityConfig
			err := applySecurityGates(cfg, &tc.task, &sec)
			if tc.risk == "" {
				must.NoError(t, err)
				return
			}
			must.ErrorContains(t, err, tc.risk)
			cfg.AllowPrivileged = true
			must.NoError(t, applySecurityGates(cfg, &tc.task, &sec))
		})
	}
}
