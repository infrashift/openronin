// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package fifo

import (
	"errors"
	"fmt"
	"io"
	"os"

	"golang.org/x/sys/unix"
)

// Create makes a FIFO at path. The path must not exist.
func Create(path string) error {
	if err := mkfifo(path, 0o600); err != nil {
		return fmt.Errorf("error creating fifo %v: %w", path, err)
	}
	return nil
}

// CreateAndRead creates a fifo at the given path, and returns an open function for reading.
// For compatibility with windows, the fifo must not exist already.
//
// It returns a reader open function that may block until a writer opens
// so it's advised to run it in a goroutine different from reader goroutine
func CreateAndRead(path string) (func() (io.ReadCloser, error), error) {
	// create first
	if err := mkfifo(path, 0o600); err != nil {
		return nil, fmt.Errorf("error creating fifo %v: %v", path, err)
	}

	return func() (io.ReadCloser, error) {
		return OpenReader(path)
	}, nil
}

// OpenReader opens the FIFO at path to read. It refuses a symbolic link or a
// file that is not a FIFO (CVE-2026-6959).
func OpenReader(path string) (io.ReadCloser, error) {
	return openFIFO(path, unix.O_RDONLY)
}

// OpenReaderNonBlocking opens the FIFO at path to read, with O_NONBLOCK. The
// open does not wait for a writer. It refuses a symbolic link or a file that
// is not a FIFO (CVE-2026-6959).
func OpenReaderNonBlocking(path string) (io.ReadCloser, error) {
	return openFIFO(path, unix.O_RDONLY|unix.O_NONBLOCK)
}

// OpenWriter opens the FIFO at path to write. The FIFO must exist. It refuses
// a symbolic link or a file that is not a FIFO (CVE-2026-6959).
func OpenWriter(path string) (io.WriteCloser, error) {
	return openFIFO(path, unix.O_WRONLY)
}

// OpenWriterNonBlocking opens the FIFO at path to write, with O_NONBLOCK. It
// refuses a symbolic link or a file that is not a FIFO (CVE-2026-6959).
func OpenWriterNonBlocking(path string) (io.WriteCloser, error) {
	return openFIFO(path, unix.O_WRONLY|unix.O_NONBLOCK)
}

// IsFIFO returns true if path is a FIFO. It does not follow a symbolic link.
func IsFIFO(path string) (bool, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return false, err
	}
	return info.Mode()&os.ModeNamedPipe != 0, nil
}

// openFIFO opens the FIFO at path with flags. A task can put a symbolic link
// or a file in place of its log FIFO. The function checks the path. Then it
// opens the path with O_NOFOLLOW and checks the open file again.
func openFIFO(path string, flags int) (*os.File, error) {
	ok, err := IsFIFO(path)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%s is not a fifo", path)
	}
	f, err := os.OpenFile(path, flags|unix.O_NOFOLLOW, os.ModeNamedPipe) //nolint:gosec // G304: the caller gives the path of a log FIFO, and O_NOFOLLOW refuses a link.
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || info.Mode()&os.ModeNamedPipe == 0 {
		return nil, errors.Join(fmt.Errorf("%s is not a fifo", path), err, f.Close())
	}
	return f, nil
}

// Remove a fifo that already exists at a given path
func Remove(path string) error {
	return os.Remove(path)
}

func IsClosedErr(err error) bool {
	err2, ok := err.(*os.PathError)
	if ok {
		return err2.Err == os.ErrClosed
	}
	return false
}

func mkfifo(path string, mode uint32) (err error) {
	return unix.Mkfifo(path, mode)
}
