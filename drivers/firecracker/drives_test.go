// SPDX-License-Identifier: MPL-2.0

package firecracker

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/plugins/drivers"
	"github.com/shoenig/test/must"
	"golang.org/x/sys/unix"
)

// writeDrive makes a small file for a drive with the mode.
func writeDrive(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	must.NoError(t, os.WriteFile(path, make([]byte, 4096), 0o600))
	must.NoError(t, os.Chmod(path, mode))
}

func TestFindVolume(t *testing.T) {
	ci.Parallel(t)
	mounts := []*drivers.MountConfig{
		{TaskPath: "/disks", HostPath: "/vol/a"},
		{TaskPath: "/disks/deep", HostPath: "/vol/b"},
		{TaskPath: "relative", HostPath: "/vol/c"},
	}
	m, rel, err := findVolume(mounts, "/disks/x/y")
	must.NoError(t, err)
	must.Eq(t, "/vol/a", m.HostPath)
	must.Eq(t, "x/y", rel)

	m, rel, err = findVolume(mounts, "/disks/deep/z")
	must.NoError(t, err)
	must.Eq(t, "/vol/b", m.HostPath)
	must.Eq(t, "z", rel)

	for _, path := range []string{
		"", "disks/x", "/etc/shadow", "/disks", "/disks/", "/disks/../etc/shadow", "/disks/./x", "/disksx/y", "/",
	} {
		_, _, err := findVolume(mounts, path)
		must.Error(t, err, must.Sprintf("path %q", path))
	}
}

func TestPlanDrives_ReadonlyMount(t *testing.T) {
	ci.Parallel(t)
	mounts := []*drivers.MountConfig{{TaskPath: "/d", HostPath: "/vol", Readonly: true}}
	_, err := planDrives(mounts, []DriveConfig{{Path: "/d/x"}})
	must.NoError(t, err)
	_, err = planDrives(mounts, []DriveConfig{{Path: "/d/x", Writable: true}})
	must.ErrorContains(t, err, "read-only")
}

// TestOpenDrives_Hostile gives root the files that a hostile owner of a volume
// can make. Each one must fail, and the driver must not change its owner.
func TestOpenDrives_Hostile(t *testing.T) {
	ci.Parallel(t)
	outside := filepath.Join(t.TempDir(), "secret")
	writeDrive(t, outside, 0o644)

	cases := map[string]struct {
		rel      string
		writable bool
		make     func(t *testing.T, vol string)
		want     string
	}{
		"symbolic link to a file outside": {"d", false, func(t *testing.T, vol string) {
			must.NoError(t, os.Symlink(outside, filepath.Join(vol, "d")))
		}, "too many levels of symbolic links"},
		"symbolic link in the volume": {"d", false, func(t *testing.T, vol string) {
			writeDrive(t, filepath.Join(vol, "real"), 0o644)
			must.NoError(t, os.Symlink("real", filepath.Join(vol, "d")))
		}, "too many levels of symbolic links"},
		"directory is a symbolic link": {"dir/secret", true, func(t *testing.T, vol string) {
			must.NoError(t, os.Symlink(filepath.Dir(outside), filepath.Join(vol, "dir")))
		}, "too many levels of symbolic links"},
		"directory": {"d", false, func(t *testing.T, vol string) {
			must.NoError(t, os.Mkdir(filepath.Join(vol, "d"), 0o750))
		}, "regular file"},
		"writable for all users": {"d", false, func(t *testing.T, vol string) {
			writeDrive(t, filepath.Join(vol, "d"), 0o666)
		}, "must not be writable for all users"},
		"FIFO": {"d", false, func(t *testing.T, vol string) {
			must.NoError(t, unix.Mkfifo(filepath.Join(vol, "d"), 0o666))
		}, "regular file"},
		"missing": {"d", false, func(*testing.T, string) {}, "no such file"},
		"empty": {"d", false, func(t *testing.T, vol string) {
			must.NoError(t, os.WriteFile(filepath.Join(vol, "d"), nil, 0o600))
		}, "empty"},
		"hard link to a different file": {"d", true, func(t *testing.T, vol string) {
			must.NoError(t, os.Link(outside, filepath.Join(vol, "d")))
		}, "only one hard link"},
		"setuid": {"d", true, func(t *testing.T, vol string) {
			writeDrive(t, filepath.Join(vol, "d"), 0o755)
			must.NoError(t, unix.Chmod(filepath.Join(vol, "d"), 0o4755))
		}, "setuid"},
		"owner cannot write": {"d", true, func(t *testing.T, vol string) {
			writeDrive(t, filepath.Join(vol, "d"), 0o444)
		}, "read and write permission"},
		"secret of the owner, read-only": {"d", false, func(t *testing.T, vol string) {
			writeDrive(t, filepath.Join(vol, "d"), 0o600)
		}, "readable for all users"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			vol := t.TempDir()
			tc.make(t, vol)
			files, err := openDrives([]*drive{{Name: "d0", Writable: tc.writable, volume: vol, rel: tc.rel}})
			for _, f := range files {
				f.close()
			}
			must.ErrorContains(t, err, tc.want)
		})
	}
}

func TestOpenDrives_SameFile(t *testing.T) {
	ci.Parallel(t)
	vol := t.TempDir()
	writeDrive(t, filepath.Join(vol, "a"), 0o644)
	files, err := openDrives([]*drive{
		{Name: "d0", Writable: true, volume: vol, rel: "a"},
		{Name: "d1", volume: vol, rel: "a"},
	})
	for _, f := range files {
		f.close()
	}
	must.ErrorContains(t, err, "two times")
}

// TestRestoreDrive_WrongFile checks that the driver changes the owner of only
// the file in its record.
func TestRestoreDrive_WrongFile(t *testing.T) {
	ci.Parallel(t)
	keep := t.TempDir()
	path := filepath.Join(keep, "d0")
	writeDrive(t, path, 0o640)
	var st unix.Stat_t
	must.NoError(t, unix.Stat(path, &st))
	d := &drive{Name: "d0", Writable: true, Device: st.Dev, Inode: st.Ino, UID: st.Uid, GID: st.Gid, Mode: 0o600}
	must.NoError(t, restoreDrive(d, keep))
	info, err := os.Stat(path)
	must.NoError(t, err)
	must.Eq(t, os.FileMode(0o600), info.Mode())

	d.Inode++
	must.ErrorContains(t, restoreDrive(d, keep), "not the file of the record")
	must.NoError(t, os.Remove(path))
	must.NoError(t, os.Symlink("/etc/passwd", path))
	must.Error(t, restoreDrive(d, keep))
	must.NoError(t, os.Remove(path))
	must.NoError(t, restoreDrive(d, keep)) // Done before, so no error.
}
