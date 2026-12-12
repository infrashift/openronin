// SPDX-License-Identifier: MPL-2.0

package podman

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/drivers/podman/api"
	"github.com/infrashift/openronin/helper/pluginutils/hclutils"
	"github.com/infrashift/openronin/plugins/drivers"
	"github.com/shoenig/test/must"
)

// TestTaskConfig_NewOptions checks that the task spec reads ipc_mode,
// oom_score_adj and security_opt.
func TestTaskConfig_NewOptions(t *testing.T) {
	ci.Parallel(t)
	var tc TaskConfig
	hclutils.NewConfigParser(taskConfigSpec).ParseHCL(t, `config {
  image         = "busybox"
  ipc_mode      = "shareable"
  oom_score_adj = 500
  security_opt  = ["no-new-privileges", "label=level:s0:c100"]
}`, &tc)
	must.Eq(t, "shareable", tc.IPCMode)
	must.Eq(t, 500, tc.OOMScoreAdj)
	must.Eq(t, []string{"no-new-privileges", "label=level:s0:c100"}, tc.SecurityOpt)
}

// TestApplyOOMScoreAdj checks that 0 keeps the default of Podman.
func TestApplyOOMScoreAdj(t *testing.T) {
	ci.Parallel(t)
	var opts api.SpecGenerator
	applyOOMScoreAdj(&TaskConfig{}, &opts)
	must.Nil(t, opts.OOMScoreAdj)
	applyOOMScoreAdj(&TaskConfig{OOMScoreAdj: 300}, &opts)
	must.Eq(t, 300, *opts.OOMScoreAdj)
}

// TestParseIPCMode checks each form of ipc_mode.
func TestParseIPCMode(t *testing.T) {
	ci.Parallel(t)
	cfg := &drivers.TaskConfig{Name: "web", AllocID: "a1b2"}
	cases := []struct {
		mode string
		want api.Namespace
		err  bool
	}{
		{mode: "host", want: api.Namespace{NSMode: api.Host}},
		{mode: "private", want: api.Namespace{NSMode: api.Private}},
		{mode: "shareable", want: api.Namespace{NSMode: api.Shareable}},
		{mode: "none", want: api.Namespace{NSMode: "none"}},
		{mode: "container:abc", want: api.Namespace{NSMode: api.FromContainer, Value: "abc"}},
		{mode: "ns:/proc/1/ns/ipc", want: api.Namespace{NSMode: api.Path, Value: "/proc/1/ns/ipc"}},
		{mode: "task:db", want: api.Namespace{NSMode: api.FromContainer, Value: BuildContainerNameForTask("db", cfg)}},
		{mode: "bogus", err: true},
	}
	for _, tc := range cases {
		got, err := parseIPCMode(tc.mode, cfg)
		if tc.err {
			must.Error(t, err, must.Sprintf("mode %q", tc.mode))
			continue
		}
		must.NoError(t, err, must.Sprintf("mode %q", tc.mode))
		must.Eq(t, tc.want, got, must.Sprintf("mode %q", tc.mode))
	}
}

// TestApplySecurityOpt checks the security_opt entries.
func TestApplySecurityOpt(t *testing.T) {
	ci.Parallel(t)
	var opts api.SpecGenerator
	task := &TaskConfig{SecurityOpt: []string{
		"no-new-privileges", "label=level:s0:c100", "label=nested", "apparmor=my-profile",
		"seccomp=/etc/podman/seccomp.json", "proc-opts=hidepid=2", "mask=/a:/b", "unmask=/c",
		"systempaths=unconfined",
	}}
	must.NoError(t, applySecurityOpt(task, &opts))
	sec := opts.ContainerSecurityConfig
	must.True(t, sec.NoNewPrivileges)
	must.True(t, opts.LabelsNested)
	must.Eq(t, []string{"level:s0:c100"}, sec.SelinuxOpts)
	must.Eq(t, "my-profile", sec.ApparmorProfile)
	must.Eq(t, "/etc/podman/seccomp.json", sec.SeccompProfilePath)
	must.Eq(t, []string{"hidepid=2"}, sec.ProcOpts)
	must.Eq(t, []string{"/a", "/b"}, sec.Mask)
	must.Eq(t, []string{"/c", "ALL"}, sec.Unmask)
	must.Eq(t, "my-profile", opts.Annotations["io.podman.annotations.apparmor"])

	for _, bad := range []string{"nokey", "color=red", "systempaths=strict"} {
		var o api.SpecGenerator
		must.Error(t, applySecurityOpt(&TaskConfig{SecurityOpt: []string{bad}}, &o), must.Sprintf("entry %q", bad))
	}
}

// TestPrivilegedOptions_NewOptions checks the gates of the new options
// (ADR-0020).
func TestPrivilegedOptions_NewOptions(t *testing.T) {
	ci.Parallel(t)
	needPrivileged := []TaskConfig{
		{IPCMode: "host"},
		{IPCMode: "container:abc"},
		{IPCMode: "ns:/proc/1/ns/ipc"},
		{OOMScoreAdj: -500},
		{SecurityOpt: []string{"seccomp=unconfined"}},
		{SecurityOpt: []string{"seccomp=/alloc/data/profile.json"}},
		{SecurityOpt: []string{"apparmor=unconfined"}},
		{SecurityOpt: []string{"label=disable"}},
		{SecurityOpt: []string{"label=nested"}},
		{SecurityOpt: []string{"unmask=/proc/kcore"}},
		{SecurityOpt: []string{"systempaths=unconfined"}},
	}
	for i := range needPrivileged {
		must.SliceNotEmpty(t, privilegedOptions(&needPrivileged[i]), must.Sprintf("case %d", i))
	}
	allowed := []TaskConfig{
		{IPCMode: "private"},
		{IPCMode: "shareable"},
		{IPCMode: "task:db"},
		{OOMScoreAdj: 500},
		{SecurityOpt: []string{"no-new-privileges", "label=level:s0:c100", "apparmor=my-profile", "mask=/a"}},
	}
	for i := range allowed {
		must.SliceEmpty(t, privilegedOptions(&allowed[i]), must.Sprintf("case %d", i))
	}
}
