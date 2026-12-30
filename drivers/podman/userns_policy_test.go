// SPDX-License-Identifier: MPL-2.0

package podman

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/plugins/drivers"
	spec "github.com/opencontainers/runtime-spec/specs-go"
	"github.com/shoenig/test/must"
)

// TestPluginConfig_DefaultUserNS checks that the plugin gives each rootful
// container its own user namespace by default (ADR-0024).
func TestPluginConfig_DefaultUserNS(t *testing.T) {
	ci.Parallel(t)
	must.Eq(t, "auto", defaultPluginConfig(t).DefaultUserNS)
}

// TestValidateDefaultUserNS checks the values of the default_userns option.
func TestValidateDefaultUserNS(t *testing.T) {
	ci.Parallel(t)
	for _, ok := range []string{"auto", "auto:size=65536", "host", "private"} {
		must.NoError(t, validateDefaultUserNS(ok), must.Sprint(ok))
	}
	for _, bad := range []string{"keep-id", "nomap", "bogus", "auto:size"} {
		must.Error(t, validateDefaultUserNS(bad), must.Sprint(bad))
	}
}

// TestResolveUserNS checks the userns value of a task on rootful and rootless
// Podman.
func TestResolveUserNS(t *testing.T) {
	ci.Parallel(t)
	cases := []struct {
		name       string
		task       string
		def        string
		privileged bool
		rootless   bool
		want       string
		wantErr    string
	}{
		{name: "rootful default", want: "auto"},
		{name: "rootful plugin default", def: "auto:size=1024", want: "auto:size=1024"},
		{name: "rootful task auto", task: "auto:size=2048", want: "auto:size=2048"},
		{name: "rootful host refused", task: "host", wantErr: "privileged mode is disabled"},
		{name: "rootful host allowed", task: "host", privileged: true, want: "host"},
		{name: "rootful host mapping refused", task: "auto:uidmapping=0:0:1", wantErr: "privileged mode is disabled"},
		{name: "rootful group mapping refused", task: "auto:size=1024,gidmapping=0:0:1", wantErr: "privileged mode is disabled"},
		{name: "rootful namespace path refused", task: "ns:/proc/1/ns/user", wantErr: "privileged mode is disabled"},
		{name: "rootful other container refused", task: "container:web", wantErr: "privileged mode is disabled"},
		{name: "rootful mapping allowed", task: "auto:uidmapping=0:0:1", privileged: true, want: "auto:uidmapping=0:0:1"},
		{name: "rootful keep-id refused", task: "keep-id", wantErr: "only with rootless"},
		{name: "rootful nomap refused", task: "nomap", privileged: true, wantErr: "only with rootless"},
		{name: "rootful operator host default", def: "host", want: "host"},
		{name: "rootless no default", rootless: true, want: ""},
		{name: "rootless keep-id", task: "keep-id", rootless: true, want: "keep-id"},
		{name: "rootless host", task: "host", rootless: true, want: "host"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &PluginConfig{DefaultUserNS: tc.def, AllowPrivileged: tc.privileged}
			got, err := resolveUserNS(cfg, &TaskConfig{UserNS: tc.task}, tc.rootless)
			if tc.wantErr != "" {
				must.ErrorContains(t, err, tc.wantErr)
				return
			}
			must.NoError(t, err)
			must.Eq(t, tc.want, got)
		})
	}
}

// TestAddIDMapOptions checks that the binds of the task directories and the
// host volumes get the idmap option, and other mounts do not.
func TestAddIDMapOptions(t *testing.T) {
	ci.Parallel(t)
	task := &drivers.TaskConfig{
		Name:     "web",
		AllocDir: "/alloc-dir",
		Mounts:   []*drivers.MountConfig{{HostPath: "/srv/data", TaskPath: "/data"}},
	}
	dirs := task.TaskDir()
	mounts := []spec.Mount{
		{Type: "bind", Source: dirs.SharedAllocDir, Destination: "/alloc"},
		{Type: "bind", Source: dirs.LocalDir, Destination: "/local", Options: []string{"ro"}},
		{Type: "bind", Source: dirs.SecretsDir, Destination: "/secrets", Options: []string{idmapOption}},
		{Type: "bind", Source: "/srv/data", Destination: "/data"},
		{Type: "bind", Source: "/other", Destination: "/other"},
		{Type: "tmpfs", Destination: "/tmp"},
	}
	addIDMapOptions(mounts, task)
	must.Eq(t, []string{idmapOption}, mounts[0].Options)
	must.Eq(t, []string{"ro", idmapOption}, mounts[1].Options)
	must.Eq(t, []string{idmapOption}, mounts[2].Options)
	must.Eq(t, []string{idmapOption}, mounts[3].Options)
	must.SliceEmpty(t, mounts[4].Options)
	must.SliceEmpty(t, mounts[5].Options)
}

// TestNeedsIDMap checks which userns values need ID-mapped binds.
func TestNeedsIDMap(t *testing.T) {
	ci.Parallel(t)
	must.True(t, needsIDMap("auto"))
	must.True(t, needsIDMap("auto:size=65536"))
	must.False(t, needsIDMap(""))
	must.False(t, needsIDMap("host"))
	must.False(t, needsIDMap("keep-id"))
}

// TestCheckSubIDRanges checks the subordinate ID files for the containers
// user.
func TestCheckSubIDRanges(t *testing.T) {
	ci.Parallel(t)
	dir := t.TempDir()
	write := func(name, text string) string {
		path := filepath.Join(dir, name)
		must.NoError(t, os.WriteFile(path, []byte(text), 0o600))
		return path
	}
	good := write("good", "alice:100000:65536\ncontainers:2147483647:2147483648\n")
	other := write("other", "alice:100000:65536\ncontainersx:1:2\n")
	missing := filepath.Join(dir, "missing")

	must.NoError(t, checkSubIDRanges(good, good))
	must.ErrorContains(t, checkSubIDRanges(good, other), "other")
	must.ErrorContains(t, checkSubIDRanges(missing, good), "missing")
}

// TestCheckRootlessNetwork checks that rootless Podman refuses a task in the
// network namespace of its group.
func TestCheckRootlessNetwork(t *testing.T) {
	ci.Parallel(t)
	group := &drivers.TaskConfig{NetworkIsolation: &drivers.NetworkIsolationSpec{
		Mode: drivers.NetIsolationModeGroup,
		Path: "/var/run/netns/x",
	}}
	plain := &drivers.TaskConfig{}
	must.ErrorContains(t, checkRootlessNetwork(true, group), "rootless Podman cannot join")
	must.NoError(t, checkRootlessNetwork(false, group))
	must.NoError(t, checkRootlessNetwork(true, plain))
}

// TestExplainStartError checks that the error of the ping sysctl tells the
// operator what to do, and that other errors do not change.
func TestExplainStartError(t *testing.T) {
	ci.Parallel(t)

	// The text is from Podman 6.1.4 with crun 1.30.1.
	sysctl := errors.New("cannot start container, status code: 500: {\"cause\":\"OCI permission denied\",\"message\":\"crun: open `/proc/sys/net/ipv4/ping_group_range`: Permission denied: OCI permission denied\",\"response\":500}")
	err := explainStartError(sysctl)
	must.ErrorIs(t, err, sysctl)
	must.ErrorContains(t, err, "default_sysctls = []")

	other := errors.New("cannot start container, status code: 500: no such file")
	must.Eq(t, other, explainStartError(other))
}
