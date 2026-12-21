// SPDX-License-Identifier: MPL-2.0

//go:build linux

package hostvolume

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/shoenig/test/must"

	cstate "github.com/infrashift/openronin/client/state"
	"github.com/infrashift/openronin/nomad/structs"
)

// TestVolumeE2E makes images with the real mkfs programs and loop devices. It
// needs root. Use scripts/volume-e2e-run.sh.
func TestVolumeE2E(t *testing.T) {
	if os.Getenv("RONIN_VOLUME_E2E") != "1" {
		t.Skip("use scripts/volume-e2e-run.sh")
	}
	for fsType, sizeMB := range map[string]int64{structs.RBDFSTypeExt4: 20, structs.RBDFSTypeXFS: 300} {
		t.Run(fsType, func(t *testing.T) { testImageE2E(t, fsType, sizeMB) })
	}
}

func testImageE2E(t *testing.T, fsType string, sizeMB int64) {
	db := cstate.NewMemDB(slog.New(slog.DiscardHandler))
	conf := Config{Dir: filepath.Join(t.TempDir(), "volumes")}
	start := func() *Manager {
		m, err := NewManager(slog.New(slog.DiscardHandler), conf, db)
		must.NoError(t, err)
		m.Restore()
		return m
	}
	m := start()
	vol := newVolume(func(v *structs.HostVolume) {
		v.Backend, v.FSType, v.SizeMB, v.Mode, v.UID, v.GID = structs.HostVolumeBackendImage, fsType, sizeMB, "0750", 999, 998
	})
	must.NoError(t, m.Create(context.Background(), vol))
	t.Cleanup(func() { must.NoError(t, m.Delete(vol)) })
	image := filepath.Join(conf.Dir, vol.ID+".img")
	must.Len(t, 1, loopDevices(t, image))

	path := m.Volumes()["data"].Path
	info, err := os.Stat(path)
	must.NoError(t, err)
	must.Eq(t, os.FileMode(0o750), info.Mode().Perm())
	stat, ok := info.Sys().(*syscall.Stat_t)
	must.True(t, ok)
	must.Eq(t, uint32(999), stat.Uid)
	must.Eq(t, uint32(998), stat.Gid)
	entries, err := os.ReadDir(path)
	must.NoError(t, err)
	must.SliceEmpty(t, entries)

	// The size of the image is the limit of the data.
	must.NoError(t, os.WriteFile(filepath.Join(path, "value"), []byte("kept"), 0o600))
	full, err := os.Create(filepath.Join(path, "full")) //nolint:gosec // G304: a file in the test volume.
	must.NoError(t, err)
	block, written := make([]byte, 1<<20), int64(0)
	for written <= sizeMB && err == nil {
		if _, err = full.Write(block); err == nil {
			written++
		}
	}
	must.True(t, errors.Is(err, syscall.ENOSPC), must.Sprint(err))
	must.Less(t, sizeMB, written)
	must.NoError(t, full.Close())

	// A new agent finds the mount. After a restart of the host, the agent
	// mounts the image again.
	m = start()
	must.MapContainsKey(t, m.Volumes(), "data")
	must.NoError(t, m.mnt.Unmount(filepath.Join(conf.Dir, vol.ID)))
	must.SliceEmpty(t, loopDevices(t, image))
	m = start()
	data, err := os.ReadFile(filepath.Join(m.Volumes()["data"].Path, "value"))
	must.NoError(t, err)
	must.Eq(t, "kept", string(data))
	must.Len(t, 1, loopDevices(t, image))

	must.NoError(t, m.Delete(vol))
	must.SliceEmpty(t, loopDevices(t, image))
	must.FileNotExists(t, image)
}

// loopDevices returns the loop devices of the image.
func loopDevices(t *testing.T, image string) []string {
	t.Helper()
	files, err := filepath.Glob("/sys/block/loop*/loop/backing_file")
	must.NoError(t, err)
	found := []string{}
	for _, f := range files {
		if data, err := os.ReadFile(f); err == nil && strings.HasPrefix(string(data), image) { //nolint:gosec // G304: a file of sysfs.
			found = append(found, f)
		}
	}
	return found
}
