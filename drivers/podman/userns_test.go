// SPDX-License-Identifier: MPL-2.0

package podman

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/drivers/podman/api"
	"github.com/infrashift/openronin/helper/logging"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/plugins/drivers"
	"github.com/shoenig/test/must"
)

// TestParseUserNSConfig checks the modes and the options of the userns task
// option (nomad-driver-podman #481 and #511).
func TestParseUserNSConfig(t *testing.T) {
	ci.Parallel(t)
	cases := []struct {
		in       string
		mode     api.NamespaceMode
		value    string
		mappings *api.IDMappingOptions
		err      string
	}{
		{in: "host", mode: "host"},
		{in: "private", mode: "private"},
		{in: "ns:/proc/1/ns/user", mode: "ns", value: "/proc/1/ns/user"},
		{in: "container:abc", mode: "container", value: "abc"},
		{in: "keep-id", mode: "keep-id", mappings: &api.IDMappingOptions{}},
		{in: "keep-id:uid=10", mode: "keep-id", value: "uid=10", mappings: &api.IDMappingOptions{}},
		{
			in: "auto", mode: "auto",
			mappings: &api.IDMappingOptions{UIDMap: []api.IDMap{}, GIDMap: []api.IDMap{}, AutoUserNs: true},
		},
		{
			in: "auto:size=2048,uidmapping=0:1000:1,gidmapping=0:100:1", mode: "auto",
			value: "size=2048,uidmapping=0:1000:1,gidmapping=0:100:1",
			mappings: &api.IDMappingOptions{
				UIDMap:     []api.IDMap{{ContainerID: 0, HostID: 1000, Size: 1}},
				GIDMap:     []api.IDMap{{ContainerID: 0, HostID: 100, Size: 1}},
				AutoUserNs: true,
				AutoUserNsOpts: api.AutoUserNsOptions{
					Size:                  2048,
					AdditionalUIDMappings: []api.IDMap{{ContainerID: 0, HostID: 1000, Size: 1}},
					AdditionalGIDMappings: []api.IDMap{{ContainerID: 0, HostID: 100, Size: 1}},
				},
			},
		},
		{in: "bogus", err: `unknown userns mode "bogus"`},
		{in: "auto:size", err: "invalid userns configuration"},
		{in: "auto:size=-1", err: "invalid userns size"},
		{in: "auto:color=red", err: `invalid userns auto option "color"`},
		{in: "auto:uidmapping=0:1000", err: "invalid uidmapping configuration"},
		{in: "auto:gidmapping=a:1:1", err: "invalid gidmapping configuration"},
	}
	for _, tc := range cases {
		ns, mappings, err := parseUserNSConfig(tc.in)
		if tc.err != "" {
			must.ErrorContains(t, err, tc.err, must.Sprintf("input %q", tc.in))
			continue
		}
		must.NoError(t, err, must.Sprintf("input %q", tc.in))
		must.Eq(t, api.Namespace{NSMode: tc.mode, Value: tc.value}, ns, must.Sprintf("input %q", tc.in))
		must.Eq(t, tc.mappings, mappings, must.Sprintf("input %q", tc.in))
	}
}

// TestStartTask_BadUserNS checks that StartTask stops a task with a bad
// userns option. Before #511, the driver ignored the parse error.
func TestStartTask_BadUserNS(t *testing.T) {
	ci.Parallel(t)
	d := &Driver{config: &PluginConfig{}, tasks: newTaskStore(), logger: logging.Discard()}
	d.systemInfo.Host = &api.HostInfo{}
	cfg := &drivers.TaskConfig{
		ID: "x", Name: "web", AllocDir: t.TempDir(), Env: map[string]string{},
		Resources: &drivers.Resources{
			NomadResources: &structs.AllocatedTaskResources{Memory: structs.AllocatedMemoryResources{MemoryMB: 64}},
			LinuxResources: &drivers.LinuxResources{CPUShares: 100},
		},
	}
	must.NoError(t, cfg.EncodeConcreteDriverConfig(&TaskConfig{Image: "busybox", UserNS: "auto:color=red"}))
	_, _, err := d.StartTask(cfg)
	must.ErrorContains(t, err, "failed to parse userns configuration")
}
