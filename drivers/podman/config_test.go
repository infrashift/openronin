// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package podman

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	dtestutil "github.com/infrashift/openronin/plugins/drivers/testutils"
	"github.com/shoenig/test/must"
)

func TestConfig_Ports(t *testing.T) {
	ci.Parallel(t)

	expectedPorts := []string{"redis"}
	validJSON := `
{"image": "docker://redis", "ports": ["redis"]}`

	var tc *TaskConfig
	dtestutil.DecodeTaskConfig(t, &Driver{}, validJSON, &tc)
	must.SliceContainsAll(t, expectedPorts, tc.Ports)
}

func TestConfig_Logging(t *testing.T) {
	ci.Parallel(t)

	expectedDriver := "journald"
	expectedTag := "redis"
	validJSON := `
{"image": "docker://redis", "logging": {"driver": "journald", "options": [{"tag": "redis"}]}}`

	var tc *TaskConfig
	dtestutil.DecodeTaskConfig(t, &Driver{}, validJSON, &tc)
	must.Eq(t, expectedDriver, tc.Logging.Driver)
	must.Eq(t, expectedTag, tc.Logging.Options["tag"])
}

func TestConfig_Labels(t *testing.T) {
	ci.Parallel(t)

	validJSON := `
{"image": "docker://redis", "labels": {"nomad": "job"}}`

	var tc *TaskConfig
	dtestutil.DecodeTaskConfig(t, &Driver{}, validJSON, &tc)
	must.Eq(t, "job", tc.Labels["nomad"])
}

func TestConfig_ForcePull(t *testing.T) {
	ci.Parallel(t)

	validJSON := `
{"image": "docker://redis", "force_pull": true}`

	var tc *TaskConfig
	dtestutil.DecodeTaskConfig(t, &Driver{}, validJSON, &tc)
	must.Eq(t, true, tc.ForcePull)
}

func TestConfig_CPUHardLimit(t *testing.T) {
	ci.Parallel(t)

	validJSON := `
{"image": "docker://redis", "cpu_hard_limit": true, "cpu_cfs_period": 200000}`

	var tc *TaskConfig
	dtestutil.DecodeTaskConfig(t, &Driver{}, validJSON, &tc)
	must.True(t, tc.CPUHardLimit)
	must.Eq(t, 200000, tc.CPUCFSPeriod)
}

func TestConfig_ImagePullTimeout(t *testing.T) {
	ci.Parallel(t)

	validJSON := `
{"image": "docker://redis", "image_pull_timeout": "10m"}`

	var tc *TaskConfig
	dtestutil.DecodeTaskConfig(t, &Driver{}, validJSON, &tc)
	must.Eq(t, "10m", tc.ImagePullTimeout)
}

func TestConfig_ExtraHosts(t *testing.T) {
	ci.Parallel(t)

	validJSON := `
{"image": "docker://redis", "extra_hosts": ["myhost:127.0.0.2", "example.com:10.0.0.1"]}`

	var tc *TaskConfig
	dtestutil.DecodeTaskConfig(t, &Driver{}, validJSON, &tc)
	must.Eq(t, []string{"myhost:127.0.0.2", "example.com:10.0.0.1"}, tc.ExtraHosts)
}

// TestConfig_TLSVerifyDefault checks that an image pull verifies TLS when the
// task has no auth block. With the HCL spec, a task without an auth block
// got a zero TaskAuthConfig, so TLSVerify was false (see the CVE register).
func TestConfig_TLSVerifyDefault(t *testing.T) {
	ci.Parallel(t)

	cases := map[string]struct {
		config string
		want   bool
	}{
		"no auth block":      {config: `{"image": "docker://redis"}`, want: true},
		"auth without tls":   {config: `{"image": "docker://redis", "auth": {"username": "u"}}`, want: true},
		"tls_verify false":   {config: `{"image": "docker://redis", "auth": {"tls_verify": false}}`, want: false},
		"tls_verify as text": {config: `{"image": "docker://redis", "auth": {"tls_verify": "false"}}`, want: false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var cfg TaskConfig
			dtestutil.DecodeTaskConfig(t, &Driver{}, tc.config, &cfg)
			must.Eq(t, tc.want, cfg.Auth.TLSVerify)
		})
	}
}

// TestPluginConfig_Defaults checks the defaults of NewConfig that a plugin
// block can change.
func TestPluginConfig_Defaults(t *testing.T) {
	ci.Parallel(t)

	var cfg PluginConfig
	dtestutil.DecodePluginConfig(t, &Driver{}, `{}`, &cfg)
	must.Eq(t, "auto", cfg.DefaultUserNS)
	must.True(t, cfg.GC.Container)
	must.False(t, cfg.Volumes.Enabled)

	// A gc block without "container" keeps the default.
	dtestutil.DecodePluginConfig(t, &Driver{}, `{"gc": [{}], "volumes": [{"enabled": true}]}`, &cfg)
	must.True(t, cfg.GC.Container)
	must.True(t, cfg.Volumes.Enabled)
}
