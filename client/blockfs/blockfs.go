// SPDX-License-Identifier: MPL-2.0

// Package blockfs runs the file system tools of the host, and mounts block
// devices and images. The RBD volumes (ADR-0023) and the dynamic host volumes
// (ADR-0049) use it.
package blockfs

import (
	"context"
	"io"
)

// Result is the output and the exit code of a command.
type Result struct {
	// Stdout is the standard output. Read data only from here: a program can
	// write a warning to the standard error and still succeed.
	Stdout string
	// Out is the standard output and then the standard error, for messages.
	Out  string
	Code int
}

// Commands runs system programs.
type Commands interface {
	// Run runs the program at path with args. It returns an error only
	// when the program did not start or did not stop in time.
	Run(ctx context.Context, path string, args ...string) (Result, error)
	// Find returns the path of the system program name.
	Find(name string) (string, error)
}

// Mounter mounts and unmounts file systems, and locks files on this host.
type Mounter interface {
	Mount(device, target, fsType string, readOnly bool) error
	Unmount(target string) error
	Mounted(target string) (bool, error)
	// DeviceMounted tells if a path of this host has a mount of device.
	DeviceMounted(device string) (bool, error)
	// Lock holds a lock on the file path until the close of the result.
	// Other agents on the host can see the lock.
	Lock(path string) (io.Closer, error)
}
