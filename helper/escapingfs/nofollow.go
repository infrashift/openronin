// SPDX-License-Identifier: MPL-2.0

package escapingfs

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// A task can make symbolic links in its directories. The client and the
// executor run as root, so they must not write through such a link. The
// functions in this file open and make files, and they do not follow a
// symbolic link (CVE-2026-107347 and CVE-2026-119168).

// CheckParents returns an error if a directory between base and path is a
// symbolic link. A directory that does not exist stops the check: the
// directories under it cannot exist. path must be in base.
func CheckParents(base, path string) error {
	rel, err := filepath.Rel(base, filepath.Dir(path))
	if err != nil {
		return err
	}
	if rel == "." {
		return nil
	}
	if !filepath.IsLocal(rel) {
		return fmt.Errorf("%q is not in %q", path, base)
	}
	current := base
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("parent %q is a symbolic link", current)
		}
	}
	return nil
}

// WriteFileNoFollow writes data to the file name in the directory base. name
// must be relative and stay in base. The function makes the parent
// directories with the mode dirPerm. It refuses a symbolic link as a parent
// directory. It removes a file or a symbolic link at the path, and then makes
// a new file. It does not replace a directory.
func WriteFileNoFollow(base, name string, data []byte, dirPerm, perm os.FileMode) error {
	if filepath.IsAbs(name) || !filepath.IsLocal(filepath.Clean(name)) {
		return fmt.Errorf("%q is not in %q", name, base)
	}
	path := filepath.Join(base, filepath.Clean(name))
	if err := CheckParents(base, path); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), dirPerm); err != nil {
		return err
	}
	// MkdirAll follows links, so check the parents again after it.
	if err := CheckParents(base, path); err != nil {
		return err
	}
	if err := removeNotDir(path); err != nil {
		return err
	}

	flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL | syscall.O_NOFOLLOW
	f, err := os.OpenFile(path, flags, perm) //nolint:gosec // G304: the checks above keep the path in base, and O_NOFOLLOW refuses a link.
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		return errors.Join(err, f.Close())
	}
	return f.Close()
}

// OpenAppendNoFollow opens the file at path to add data at its end. It makes
// the file if it does not exist. It removes a symbolic link at path first, so
// it never writes through a link. It removes nothing else: the path can be a
// device such as /dev/null.
func OpenAppendNoFollow(path string, perm os.FileMode) (*os.File, error) {
	info, err := os.Lstat(path)
	if err == nil && info.Mode()&os.ModeSymlink != 0 {
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	}
	flags := os.O_WRONLY | os.O_CREATE | os.O_APPEND | syscall.O_NOFOLLOW
	return os.OpenFile(path, flags, perm) //nolint:gosec // G304: the caller gives a path that it controls, and O_NOFOLLOW refuses a link.
}

// removeNotDir removes a file or a symbolic link at path. It returns an error
// for a directory. A path that does not exist is not an error.
func removeNotDir(path string) error {
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil
	case err != nil:
		return err
	case info.IsDir():
		return fmt.Errorf("%q is a directory", path)
	}
	return os.Remove(path)
}
