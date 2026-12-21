// SPDX-License-Identifier: MPL-2.0

package hostvolume

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	cstructs "github.com/infrashift/openronin/client/structs"
	"github.com/infrashift/openronin/nomad/structs"
)

const (
	// baseDirMode lets a task that is not root go through the directory to
	// its volume, but not list the other volumes.
	baseDirMode = 0o711

	// imageDataDir is the directory in the file system of an image that a
	// task mounts. The root of the file system has "lost+found", and some
	// databases refuse a directory that is not empty.
	imageDataDir = "data"

	bytesPerMB = 1 << 20
)

// make makes the volume on the disk and returns the path that a task mounts.
func (m *Manager) make(ctx context.Context, vol *structs.HostVolume) (string, error) {
	if vol.Backend == structs.HostVolumeBackendPath {
		return m.resolveRegistered(vol.Path)
	}
	if err := os.MkdirAll(m.conf.Dir, baseDirMode); err != nil { //nolint:gosec // G301: a task of a different user must go through the directory.
		return "", err
	}
	dir := m.volumeDir(vol.ID)
	if vol.Backend == structs.HostVolumeBackendDirectory {
		return dir, makeDir(dir, vol)
	}
	if err := m.makeImage(ctx, vol); err != nil {
		return "", err
	}
	if err := m.mountImage(vol); err != nil {
		return "", err
	}
	data := filepath.Join(dir, imageDataDir)
	return data, makeDir(data, vol)
}

// makeDir makes the directory with the mode and the owner of the volume.
func makeDir(dir string, vol *structs.HostVolume) error {
	mode, err := vol.FileMode()
	if err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	// Only root can change the owner. An agent that is not root keeps its own
	// user when the request has no owner.
	if os.Geteuid() == 0 || vol.UID != 0 || vol.GID != 0 {
		if err := os.Lchown(dir, int(vol.UID), int(vol.GID)); err != nil {
			return fmt.Errorf("failed to set the owner of the volume: %w", err)
		}
	}
	// A change of the owner clears the setgid bit, so the mode comes last.
	// os.Chmod uses different values for the high bits.
	if err := syscall.Chmod(dir, mode); err != nil {
		return fmt.Errorf("failed to set the mode of the volume: %w", err)
	}
	return nil
}

// makeImage makes the file of the volume and a file system in it. A file of
// an old try has no use, because no task used it.
func (m *Manager) makeImage(ctx context.Context, vol *structs.HostVolume) error {
	image := m.imagePath(vol.ID)
	if err := m.unmountImage(vol.ID); err != nil {
		return err
	}
	if err := os.Remove(image); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := m.mnt.Allocate(image, vol.SizeMB*bytesPerMB); err != nil {
		return err
	}
	args := []string{"-q", "-F", "-m", "0", image}
	if vol.FSType == structs.RBDFSTypeXFS {
		args = []string{"-q", "-f", image}
	}
	mkfs, err := m.cmds.Find("mkfs." + vol.FSType)
	if err != nil {
		return err
	}
	res, err := m.cmds.Run(ctx, mkfs, args...)
	if err != nil {
		return err
	}
	if res.Code != 0 {
		return fmt.Errorf("mkfs.%s %s: exit code %d: %s", vol.FSType, image, res.Code, strings.TrimSpace(res.Out))
	}
	return nil
}

// mountImage mounts the image of the volume if it is not mounted.
func (m *Manager) mountImage(vol *structs.HostVolume) error {
	dir := m.volumeDir(vol.ID)
	if err := os.MkdirAll(dir, baseDirMode); err != nil { //nolint:gosec // G301: a task of a different user must go through the directory.
		return err
	}
	mounted, err := m.mnt.Mounted(dir)
	if err != nil {
		return err
	}
	if mounted {
		return nil
	}
	if err := m.mnt.MountImage(m.imagePath(vol.ID), dir, vol.FSType); err != nil {
		return err
	}
	// The root directory of a new file system has the mode 0755.
	return os.Chmod(dir, baseDirMode) //nolint:gosec // G302: a task must go through the directory.
}

// unmountImage unmounts the image and removes its mount point.
func (m *Manager) unmountImage(id string) error {
	dir := m.volumeDir(id)
	if _, err := os.Lstat(dir); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	mounted, err := m.mnt.Mounted(dir)
	if err != nil {
		return err
	}
	if mounted {
		if err := m.mnt.Unmount(dir); err != nil {
			return fmt.Errorf("unmount %s: %w", dir, err)
		}
	}
	// The mount point is empty. If it has files, the remove fails.
	return os.Remove(dir)
}

// remove deletes the volume from the disk. It is safe to do again. It never
// changes a registered path.
func (m *Manager) remove(vol *structs.HostVolume) error {
	switch vol.Backend {
	case structs.HostVolumeBackendDirectory:
		dir := m.volumeDir(vol.ID)
		// A task with a bidirectional mount can mount a file system in the
		// volume. The delete must not go into that file system.
		below, err := m.mnt.MountsBelow(dir)
		if err != nil {
			return err
		}
		if len(below) > 0 {
			return fmt.Errorf("the volume has mounts, so the client does not delete it: %v", below)
		}
		return os.RemoveAll(dir)
	case structs.HostVolumeBackendImage:
		if err := m.unmountImage(vol.ID); err != nil {
			return err
		}
		if err := os.Remove(m.imagePath(vol.ID)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// restore makes sure that the volume is on the disk, and mounts an image.
func (m *Manager) restore(st *cstructs.HostVolumeState) error {
	switch st.Volume.Backend {
	case structs.HostVolumeBackendPath:
		// The path must not move out of the permitted directories.
		path, err := m.resolveRegistered(st.Volume.Path)
		if err != nil {
			return err
		}
		if path != st.Path {
			return fmt.Errorf("the path changed from %s to %s", st.Path, path)
		}
		return nil
	case structs.HostVolumeBackendImage:
		if err := m.mountImage(st.Volume); err != nil {
			return err
		}
	}
	info, err := os.Lstat(st.Path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", st.Path)
	}
	return nil
}

// resolveRegistered follows the symbolic links of a registered path. It
// returns an error if the result is not a directory in one of the
// RegisterPaths, or if it overlaps the volumes of the client.
func (m *Manager) resolveRegistered(path string) (string, error) {
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	info, err := os.Lstat(target)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a directory", path)
	}
	base := m.conf.Dir
	if resolved, err := filepath.EvalSymlinks(base); err == nil {
		base = resolved
	}
	if within(base, target) || within(target, base) {
		return "", fmt.Errorf("%s overlaps the directory of the dynamic volumes", path)
	}
	for _, allowed := range m.conf.RegisterPaths {
		dir, err := filepath.EvalSymlinks(allowed)
		if err == nil && within(dir, target) {
			return target, nil
		}
	}
	return "", fmt.Errorf("%s is not in a directory of Client.DynamicVolumes.RegisterPaths of this node", path)
}

// within tells if path is dir or is below dir. The two paths are clean and
// absolute.
func within(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, "../")
}
