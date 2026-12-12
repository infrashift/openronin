// SPDX-License-Identifier: MPL-2.0

package podman

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/plugins/drivers"
	"github.com/shoenig/test/must"
)

// TestContainerMounts_VolumesDisabled checks the plugin configuration that
// disables volumes. Then a task cannot mount a host path through a symbolic
// link in its allocation directory (nomad-driver-podman GH-527). The test
// does not need root or Podman.
func TestContainerMounts_VolumesDisabled(t *testing.T) {
	ci.Parallel(t)
	allocDir := t.TempDir()
	task := &drivers.TaskConfig{Name: "web", AllocDir: allocDir, Env: map[string]string{}}
	taskDir := task.TaskDir().Dir
	must.NoError(t, os.MkdirAll(filepath.Join(taskDir, "local"), 0o750))
	must.NoError(t, os.Symlink("/etc", filepath.Join(taskDir, "local", "etc")))
	must.NoError(t, os.Symlink(filepath.Join(taskDir, "local"), filepath.Join(taskDir, "inside")))

	d := &Driver{config: &PluginConfig{}}
	d.config.Volumes.Enabled = false

	cases := []struct {
		name   string
		volume string
		ok     bool
	}{
		{name: "relative path in the task directory", volume: "local:/data", ok: true},
		{name: "link to a directory in the task directory", volume: "inside:/data", ok: true},
		{name: "link to a host directory", volume: "local/etc:/data", ok: false},
		{name: "path through a link to a host directory", volume: "local/etc/passwd:/data", ok: false},
		{name: "absolute host path", volume: "/etc:/data", ok: false},
		{name: "relative path out of the allocation", volume: "../../..:/data", ok: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := d.containerMounts(task, &TaskConfig{Volumes: []string{tc.volume}})
			if tc.ok {
				must.NoError(t, err)
			} else {
				must.ErrorContains(t, err, "volumes are disabled")
			}
		})
	}
}

// TestContainerMounts_VolumesEnabled checks that the check does not apply
// when the plugin configuration enables volumes.
func TestContainerMounts_VolumesEnabled(t *testing.T) {
	ci.Parallel(t)
	task := &drivers.TaskConfig{Name: "web", AllocDir: t.TempDir(), Env: map[string]string{}}
	d := &Driver{config: &PluginConfig{}}
	d.config.Volumes.Enabled = true

	mounts, err := d.containerMounts(task, &TaskConfig{Volumes: []string{"/etc:/data"}})
	must.NoError(t, err)
	must.SliceNotEmpty(t, mounts)
}
