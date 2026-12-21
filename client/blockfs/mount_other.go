// SPDX-License-Identifier: MPL-2.0

//go:build !linux

package blockfs

import (
	"errors"
	"io"
)

// errNotLinux returns the error of each mount operation on a host that is
// not Linux.
func errNotLinux() error {
	return errors.New("this operation needs Linux")
}

// HostMounter fails on a host that is not Linux.
type HostMounter struct{}

// Mount returns an error.
func (HostMounter) Mount(_, _, _ string, _ bool) error { return errNotLinux() }

// Unmount returns an error.
func (HostMounter) Unmount(_ string) error { return errNotLinux() }

// Mounted returns an error.
func (HostMounter) Mounted(_ string) (bool, error) { return false, errNotLinux() }

// DeviceMounted returns an error.
func (HostMounter) DeviceMounted(_ string) (bool, error) { return false, errNotLinux() }

// Lock returns an error.
func (HostMounter) Lock(_ string) (io.Closer, error) { return nil, errNotLinux() }

// MountsBelow returns no mount points.
func (HostMounter) MountsBelow(_ string) ([]string, error) { return nil, nil }

// Allocate returns an error.
func (HostMounter) Allocate(_ string, _ int64) error { return errNotLinux() }

// MountImage returns an error.
func (HostMounter) MountImage(_, _, _ string) error { return errNotLinux() }
