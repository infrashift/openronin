// SPDX-License-Identifier: MPL-2.0

package hostvolume

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client/blockfs"
	cstate "github.com/infrashift/openronin/client/state"
	"github.com/infrashift/openronin/helper/uuid"
	"github.com/infrashift/openronin/nomad/structs"
)

// fakeDisk acts as the mount system calls and the mkfs programs.
type fakeDisk struct {
	mounts   map[string]string
	below    []string
	mkfsCode int
	calls    []string
}

func (f *fakeDisk) Allocate(path string, size int64) error {
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		return err
	}
	return os.Truncate(path, size)
}

func (f *fakeDisk) MountImage(image, target, _ string) error {
	f.mounts[target] = image
	return nil
}

func (f *fakeDisk) Unmount(target string) error {
	delete(f.mounts, target)
	// The files of a file system are not in the mount point.
	return os.RemoveAll(filepath.Join(target, imageDataDir))
}

func (f *fakeDisk) Mounted(target string) (bool, error) {
	_, ok := f.mounts[target]
	return ok, nil
}

func (f *fakeDisk) MountsBelow(string) ([]string, error) { return f.below, nil }

func (f *fakeDisk) Find(name string) (string, error) { return "/sbin/" + name, nil }

func (f *fakeDisk) Run(_ context.Context, path string, args ...string) (blockfs.Result, error) {
	f.calls = append(f.calls, path+" "+strings.Join(args, " "))
	return blockfs.Result{Code: f.mkfsCode, Out: "mkfs output"}, nil
}

// testVolumes is the disk and the state database of one client.
type testVolumes struct {
	disk *fakeDisk
	db   *cstate.MemDB
	conf Config
}

func newTestVolumes(t *testing.T) *testVolumes {
	return &testVolumes{
		disk: &fakeDisk{mounts: map[string]string{}},
		db:   cstate.NewMemDB(slog.New(slog.DiscardHandler)),
		conf: Config{Dir: filepath.Join(t.TempDir(), "volumes")},
	}
}

// manager returns a manager, as after a start of the agent.
func (v *testVolumes) manager(t *testing.T) *Manager {
	m, err := NewManager(slog.New(slog.DiscardHandler), v.conf, v.db)
	must.NoError(t, err)
	m.cmds, m.mnt = v.disk, v.disk
	m.Restore()
	return m
}

// newVolume returns a volume as the servers send it.
func newVolume(change func(*structs.HostVolume)) *structs.HostVolume {
	vol := &structs.HostVolume{ID: uuid.Generate(), Name: "data", NodeID: "node"}
	if change != nil {
		change(vol)
	}
	vol.Canonicalize()
	return vol
}

func imageVolume(vol *structs.HostVolume) {
	vol.Backend, vol.SizeMB = structs.HostVolumeBackendImage, 20
}

// TestManager_Directory checks the life of a directory volume.
func TestManager_Directory(t *testing.T) {
	ci.Parallel(t)
	tv := newTestVolumes(t)
	m := tv.manager(t)
	vol := newVolume(func(v *structs.HostVolume) { v.Mode = "2750" })
	must.NoError(t, m.Create(context.Background(), vol))
	must.NoError(t, m.Create(context.Background(), vol))

	got := m.Volumes()["data"]
	must.Eq(t, &structs.ClientHostVolumeConfig{Name: "data", ID: vol.ID, Path: filepath.Join(tv.conf.Dir, vol.ID)}, got)
	info, err := os.Stat(got.Path)
	must.NoError(t, err)
	must.Eq(t, fs.ModeDir|fs.ModeSetgid|0o750, info.Mode())
	must.NoError(t, os.WriteFile(filepath.Join(got.Path, "file"), []byte("x"), 0o600))

	// The volume comes back after a restart.
	m = tv.manager(t)
	must.Eq(t, got, m.Volumes()["data"])

	// The delete does not go into a mount in the volume.
	tv.disk.below = []string{got.Path + "/mnt"}
	must.ErrorContains(t, m.Delete(vol), "has mounts")
	must.FileExists(t, filepath.Join(got.Path, "file"))
	must.MapEmpty(t, m.Volumes())
	tv.disk.below = nil

	must.NoError(t, m.Delete(vol))
	must.NoError(t, m.Delete(vol))
	must.DirNotExists(t, got.Path)
	must.MapEmpty(t, tv.manager(t).Volumes())
}

// TestManager_Image checks the life of an image volume.
func TestManager_Image(t *testing.T) {
	ci.Parallel(t)
	tv := newTestVolumes(t)
	m := tv.manager(t)
	vol := newVolume(imageVolume)
	must.NoError(t, m.Create(context.Background(), vol))

	image, dir := filepath.Join(tv.conf.Dir, vol.ID+".img"), filepath.Join(tv.conf.Dir, vol.ID)
	must.Eq(t, []string{"/sbin/mkfs.ext4 -q -F -m 0 " + image}, tv.disk.calls)
	must.Eq(t, map[string]string{dir: image}, tv.disk.mounts)
	must.Eq(t, filepath.Join(dir, "data"), m.Volumes()["data"].Path)
	info, err := os.Stat(image)
	must.NoError(t, err)
	must.Eq(t, int64(20<<20), info.Size())

	// After a restart of the host, the client mounts the image again. It does
	// not make a new file system.
	delete(tv.disk.mounts, dir)
	m = tv.manager(t)
	must.Eq(t, map[string]string{dir: image}, tv.disk.mounts)
	must.Len(t, 1, tv.disk.calls)
	must.MapContainsKey(t, m.Volumes(), "data")

	must.NoError(t, m.Delete(vol))
	must.MapEmpty(t, tv.disk.mounts)
	must.FileNotExists(t, image)
	must.DirNotExists(t, dir)
}

// TestManager_CreateError checks that an error leaves nothing on the node.
func TestManager_CreateError(t *testing.T) {
	ci.Parallel(t)
	tv := newTestVolumes(t)
	tv.disk.mkfsCode = 1
	m := tv.manager(t)
	must.ErrorContains(t, m.Create(context.Background(), newVolume(imageVolume)), "mkfs output")
	must.False(t, m.HasName("data"))
	entries, err := os.ReadDir(tv.conf.Dir)
	must.NoError(t, err)
	must.SliceEmpty(t, entries)

	for _, id := range []string{"", "../../etc", "x"} {
		bad := newVolume(nil)
		bad.ID = id
		must.ErrorContains(t, m.Create(context.Background(), bad), "invalid volume ID")
	}
	bad := newVolume(nil)
	bad.Backend = "../mkdir"
	must.ErrorContains(t, m.Create(context.Background(), bad), "invalid backend")
}

// TestManager_Namespace checks that a record of a different namespace does not
// change a volume.
func TestManager_Namespace(t *testing.T) {
	ci.Parallel(t)
	m := newTestVolumes(t).manager(t)
	vol := newVolume(nil)
	must.NoError(t, m.Create(context.Background(), vol))
	other := vol.Copy()
	other.Namespace = "other"
	must.ErrorContains(t, m.Create(context.Background(), other), "different name or namespace")
	must.ErrorContains(t, m.Delete(other), "different namespace")
	must.MapContainsKey(t, m.Volumes(), "data")
}

// TestManager_RestoreError checks that a volume without its data is not
// usable, and that it is usable again when the data is back.
func TestManager_RestoreError(t *testing.T) {
	ci.Parallel(t)
	tv := newTestVolumes(t)
	m := tv.manager(t)
	lost, good := newVolume(nil), newVolume(func(v *structs.HostVolume) { v.Name = "good" })
	must.NoError(t, m.Create(context.Background(), lost))
	must.NoError(t, m.Create(context.Background(), good))
	path := m.Volumes()["data"].Path
	must.NoError(t, os.Rename(path, path+".away"))

	m = tv.manager(t)
	must.MapNotContainsKey(t, m.Volumes(), "data")
	must.True(t, m.HasName("data"))
	must.ErrorContains(t, m.Reserve(context.Background(), lost.ID, "a1", true), "not ready")
	must.ErrorContains(t, m.Create(context.Background(), lost), "failed to restore")
	// This writes the state database.
	must.NoError(t, m.Reserve(context.Background(), good.ID, "a1", true))

	must.NoError(t, os.Rename(path+".away", path))
	must.MapContainsKey(t, tv.manager(t).Volumes(), "data")
}

// TestManager_SameName checks that the client forgets an old volume that the
// servers do not know, and keeps its data.
func TestManager_SameName(t *testing.T) {
	ci.Parallel(t)
	tv := newTestVolumes(t)
	m := tv.manager(t)
	old, next := newVolume(nil), newVolume(nil)
	must.NoError(t, m.Create(context.Background(), old))
	must.NoError(t, m.Reserve(context.Background(), old.ID, "a1", true))
	must.ErrorContains(t, m.Create(context.Background(), next), "allocations use the old volume")
	must.NoError(t, m.Release("a1"))
	must.NoError(t, m.Create(context.Background(), next))
	must.Eq(t, next.ID, m.Volumes()["data"].ID)
	must.DirExists(t, filepath.Join(tv.conf.Dir, old.ID))
}

// TestManager_Register checks which paths a user can register.
func TestManager_Register(t *testing.T) {
	ci.Parallel(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	must.NoError(t, err)
	for _, dir := range []string{"allowed/db", "allowed-not", "secret"} {
		must.NoError(t, os.MkdirAll(filepath.Join(root, dir), 0o750))
	}
	must.NoError(t, os.WriteFile(filepath.Join(root, "allowed", "file"), nil, 0o600))
	must.NoError(t, os.Symlink(filepath.Join(root, "secret"), filepath.Join(root, "allowed", "link")))
	must.NoError(t, os.Symlink(filepath.Join(root, "allowed", "db"), filepath.Join(root, "alias")))

	tv := newTestVolumes(t)
	register := func(m *Manager, path string) (*structs.HostVolume, error) {
		vol := newVolume(func(v *structs.HostVolume) {
			v.Backend, v.Path = structs.HostVolumeBackendPath, filepath.Join(root, path)
		})
		return vol, m.Create(context.Background(), vol)
	}

	_, err = register(tv.manager(t), "allowed/db")
	must.ErrorContains(t, err, "RegisterPaths")

	tv.conf.RegisterPaths = []string{filepath.Join(root, "allowed")}
	m := tv.manager(t)
	for path, want := range map[string]string{
		"secret": "RegisterPaths", "allowed-not": "RegisterPaths", "allowed/link": "RegisterPaths",
		"allowed/file": "not a directory", "allowed/none": "no such file",
	} {
		_, err = register(m, path)
		must.ErrorContains(t, err, want, must.Sprint(path))
	}
	must.False(t, m.HasName("data"))

	vol, err := register(m, "alias")
	must.NoError(t, err)
	must.Eq(t, filepath.Join(root, "allowed", "db"), m.Volumes()["data"].Path)

	// After a restart, the link points to a different path.
	must.NoError(t, os.Remove(filepath.Join(root, "alias")))
	must.NoError(t, os.Symlink(filepath.Join(root, "secret"), filepath.Join(root, "alias")))
	m = tv.manager(t)
	must.MapEmpty(t, m.Volumes())

	// The delete keeps the data.
	must.NoError(t, m.Delete(vol))
	must.DirExists(t, filepath.Join(root, "allowed", "db"))

	// The volumes of the client are not a permitted path.
	tv.conf.RegisterPaths = []string{"/"}
	m = tv.manager(t)
	made := newVolume(nil)
	must.NoError(t, m.Create(context.Background(), made))
	steal := newVolume(func(v *structs.HostVolume) {
		v.Name, v.Backend, v.Path = "steal", structs.HostVolumeBackendPath, filepath.Join(tv.conf.Dir, made.ID)
	})
	must.ErrorContains(t, m.Create(context.Background(), steal), "overlaps")
	steal.Path = filepath.Dir(tv.conf.Dir)
	must.ErrorContains(t, m.Create(context.Background(), steal), "overlaps")
}

// TestManager_Reserve checks that a new writer waits for the last writer, also
// after a restart of the agent.
func TestManager_Reserve(t *testing.T) {
	ci.Parallel(t)
	tv := newTestVolumes(t)
	m := tv.manager(t)
	ctx := context.Background()
	vol := newVolume(nil)
	must.NoError(t, m.Create(ctx, vol))
	must.NoError(t, m.Reserve(ctx, vol.ID, "writer", true))
	must.NoError(t, m.Reserve(ctx, vol.ID, "reader", false))

	m = tv.manager(t)
	must.NoError(t, m.Reserve(ctx, vol.ID, "writer", true))
	short, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	err := m.Reserve(short, vol.ID, "next", true)
	must.True(t, errors.Is(err, context.DeadlineExceeded))
	must.ErrorContains(t, err, "allocation writer writes")
	must.ErrorContains(t, m.Delete(vol), "2 allocations")

	done := make(chan error, 1)
	go func() { done <- m.Reserve(ctx, vol.ID, "next", true) }()
	select {
	case err := <-done:
		t.Fatalf("the writer did not wait: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	must.NoError(t, m.Release("writer"))
	select {
	case err := <-done:
		must.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("the writer waits too long")
	}

	// The client lost the allocation "next".
	must.NoError(t, m.Prune(map[string]struct{}{"reader": {}}))
	must.NoError(t, m.Reserve(ctx, vol.ID, "last", true))
}

// TestManager_AccessModes checks the two other access modes.
func TestManager_AccessModes(t *testing.T) {
	ci.Parallel(t)
	m := newTestVolumes(t).manager(t)
	ctx := context.Background()
	readers := newVolume(func(v *structs.HostVolume) { v.AccessMode = structs.HostVolumeReaderOnly })
	must.NoError(t, m.Create(ctx, readers))
	must.True(t, m.Volumes()["data"].ReadOnly)
	must.ErrorContains(t, m.Reserve(ctx, readers.ID, "a1", true), "only readers")
	must.NoError(t, m.Reserve(ctx, readers.ID, "a1", false))

	multi := newVolume(func(v *structs.HostVolume) { v.Name, v.AccessMode = "multi", structs.HostVolumeMultiWriter })
	must.NoError(t, m.Create(ctx, multi))
	must.NoError(t, m.Reserve(ctx, multi.ID, "a1", true))
	must.NoError(t, m.Reserve(ctx, multi.ID, "a2", true))
}
