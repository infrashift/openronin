// SPDX-License-Identifier: MPL-2.0

//go:build linux

package blockfs

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/moby/sys/mountinfo"
	"golang.org/x/sys/unix"
)

// lockFileMode is the mode of a lock file.
const lockFileMode = 0o600

// HostMounter uses the mount system calls of Linux.
type HostMounter struct{}

// Mount mounts the file system of device at target.
func (HostMounter) Mount(device, target, fsType string, readOnly bool) error {
	flags := uintptr(unix.MS_NOSUID | unix.MS_NODEV)
	if readOnly {
		flags |= unix.MS_RDONLY
	}
	return unix.Mount(device, target, fsType, flags, "")
}

// Unmount unmounts the file system at target.
func (HostMounter) Unmount(target string) error {
	return unix.Unmount(target, 0)
}

// Mounted tells if target is a mount point.
func (HostMounter) Mounted(target string) (bool, error) {
	return mountinfo.Mounted(target)
}

// DeviceMounted tells if a path of this host has a mount of device.
func (HostMounter) DeviceMounted(device string) (bool, error) {
	mounts, err := mountinfo.GetMounts(nil)
	if err != nil {
		return false, err
	}
	for _, m := range mounts {
		if m.Source == device {
			return true, nil
		}
	}
	return false, nil
}

// Lock returns the open lock file. The close of the file releases the lock.
func (HostMounter) Lock(path string) (io.Closer, error) {
	f, err := os.OpenFile(filepath.Clean(path), os.O_CREATE|os.O_RDWR, lockFileMode)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX); err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return f, nil
}

// MountsBelow returns the mount points below the directory dir.
func (HostMounter) MountsBelow(dir string) ([]string, error) {
	infos, err := mountinfo.GetMounts(mountinfo.PrefixFilter(filepath.Clean(dir)))
	if err != nil {
		return nil, err
	}
	var below []string
	for _, m := range infos {
		if m.Mountpoint != filepath.Clean(dir) {
			below = append(below, m.Mountpoint)
		}
	}
	return below, nil
}

// Allocate makes the file path and reserves size bytes on the disk for it.
// The file must not exist. So a full disk is an error now, not when a task
// writes to the file system in the file.
func (HostMounter) Allocate(path string, size int64) error {
	f, err := os.OpenFile(filepath.Clean(path), os.O_CREATE|os.O_EXCL|os.O_RDWR, lockFileMode)
	if err != nil {
		return err
	}
	if err := unix.Fallocate(int(f.Fd()), 0, 0, size); err != nil {
		return errors.Join(fmt.Errorf("failed to reserve %d bytes for %s: %w", size, path, err), f.Close())
	}
	return f.Close()
}

const (
	loopControlPath = "/dev/loop-control"

	// loopTries is the number of tries to get a free loop device. Another
	// program can take the device between the two system calls.
	loopTries = 16
)

// MountImage mounts the file system in the file image at target. The kernel
// frees the loop device after the unmount of the file system.
func (m HostMounter) MountImage(image, target, fsType string) error {
	loop, err := attachLoop(image)
	if err != nil {
		return fmt.Errorf("failed to attach %s to a loop device: %w", image, err)
	}
	// After the mount, the kernel holds the device. The close also frees the
	// device when the mount fails.
	return errors.Join(m.Mount(loop.Name(), target, fsType, false), loop.Close())
}

// attachLoop attaches the file image to a free loop device and returns the
// open device.
func attachLoop(image string) (*os.File, error) {
	backing, err := os.OpenFile(filepath.Clean(image), os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	defer backing.Close() //nolint:errcheck // The loop device holds the file.
	control, err := os.OpenFile(loopControlPath, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	defer control.Close() //nolint:errcheck // The file has no data to write.

	for range loopTries {
		n, err := unix.IoctlRetInt(int(control.Fd()), unix.LOOP_CTL_GET_FREE)
		if err != nil {
			return nil, err
		}
		dev, err := os.OpenFile(fmt.Sprintf("/dev/loop%d", n), os.O_RDWR, 0)
		if err != nil {
			return nil, err
		}
		conf := &unix.LoopConfig{Fd: uint32(backing.Fd())} //nolint:gosec // G115: a file descriptor is a small number.
		conf.Info.Flags = unix.LO_FLAGS_AUTOCLEAR
		err = unix.IoctlLoopConfigure(int(dev.Fd()), conf)
		if err == nil {
			return dev, nil
		}
		if cerr := dev.Close(); cerr != nil {
			return nil, cerr
		}
		if !errors.Is(err, unix.EBUSY) {
			return nil, err
		}
	}
	return nil, fmt.Errorf("no free loop device after %d tries", loopTries)
}
