// SPDX-License-Identifier: MPL-2.0

//go:build linux

package rbd

import (
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/moby/sys/mountinfo"
	"golang.org/x/sys/unix"
)

// lockFileMode is the mode of a lock file.
const lockFileMode = 0o600

// hostMounter uses the mount system calls of Linux.
type hostMounter struct{}

func (hostMounter) Mount(device, target, fsType string, readOnly bool) error {
	flags := uintptr(unix.MS_NOSUID | unix.MS_NODEV)
	if readOnly {
		flags |= unix.MS_RDONLY
	}
	return unix.Mount(device, target, fsType, flags, "")
}

func (hostMounter) Unmount(target string) error {
	return unix.Unmount(target, 0)
}

func (hostMounter) Mounted(target string) (bool, error) {
	return mountinfo.Mounted(target)
}

func (hostMounter) DeviceMounted(device string) (bool, error) {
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
func (hostMounter) Lock(path string) (io.Closer, error) {
	f, err := os.OpenFile(filepath.Clean(path), os.O_CREATE|os.O_RDWR, lockFileMode)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX); err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return f, nil
}
