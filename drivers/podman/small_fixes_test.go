// SPDX-License-Identifier: MPL-2.0

package podman

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/plugins/drivers"
	"github.com/shoenig/test/must"
)

// TestContainerMounts_TmpfsOptions checks that the driver reads the mount
// options after the colon of a tmpfs entry (nomad-driver-podman #439).
func TestContainerMounts_TmpfsOptions(t *testing.T) {
	ci.Parallel(t)
	task := &drivers.TaskConfig{Name: "web", AllocDir: t.TempDir(), Env: map[string]string{}}
	d := &Driver{config: &PluginConfig{}}

	mounts, err := d.containerMounts(task, &TaskConfig{Tmpfs: []string{"/scratch", "/cache:size=64m,mode=1777"}})
	must.NoError(t, err)
	found := 0
	for _, m := range mounts {
		if m.Type != "tmpfs" {
			continue
		}
		found++
		switch m.Destination {
		case "/scratch":
			must.SliceEmpty(t, m.Options)
		case "/cache":
			must.Eq(t, []string{"size=64m", "mode=1777"}, m.Options)
		default:
			t.Fatalf("unexpected tmpfs destination %q", m.Destination)
		}
	}
	must.Eq(t, 2, found)
}

// TestStartTask_NoHostInfo checks that StartTask returns an error, and does
// not panic, before the driver has the host information of Podman
// (nomad-driver-podman #415).
func TestStartTask_NoHostInfo(t *testing.T) {
	ci.Parallel(t)
	d := &Driver{config: &PluginConfig{}}
	_, _, err := d.StartTask(&drivers.TaskConfig{ID: "x", Name: "web"})
	must.ErrorContains(t, err, "host information is not available")
}
