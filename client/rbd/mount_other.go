// SPDX-License-Identifier: MPL-2.0

//go:build !linux

package rbd

import (
	"errors"
	"io"
)

// errNotLinux returns the error of each mount operation on a host that is
// not Linux. Only Linux has the RBD kernel module.
func errNotLinux() error {
	return errors.New("rbd volumes need Linux")
}

// hostMounter fails on a host that is not Linux.
type hostMounter struct{}

func (hostMounter) Mount(_, _, _ string, _ bool) error { return errNotLinux() }
func (hostMounter) Unmount(_ string) error             { return errNotLinux() }
func (hostMounter) Mounted(_ string) (bool, error)     { return false, errNotLinux() }
func (hostMounter) DeviceMounted(_ string) (bool, error) {
	return false, errNotLinux()
}
func (hostMounter) Lock(_ string) (io.Closer, error) { return nil, errNotLinux() }
