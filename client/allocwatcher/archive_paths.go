// SPDX-License-Identifier: MPL-2.0

package allocwatcher

import (
	"archive/tar"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/hashicorp/nomad/helper/assert"
)

// A migration archive comes from the allocation directory on the old node. A
// task on that node controls those files, so the archive is not trusted. The
// functions in this file keep each write, mode change and owner change in the
// directory dest (GH-19887, CVE-2024-6717 and CVE-2024-7625). The client
// never follows a symbolic link when it unpacks the archive.

// archiveError is the type of errArchiveEscape. A constant of this type
// needs no package variable.
type archiveError string

// Error returns the text of the error.
func (e archiveError) Error() string { return string(e) }

// errArchiveEscape tells that an archive entry tried to leave dest.
const errArchiveEscape = archiveError("migration archive entry is outside the allocation directory")

// maxArchiveMode is the largest file mode that an archive entry can set: the
// permission bits, setuid, setgid and sticky.
const maxArchiveMode = 0o7777

// archiveMode returns the file mode of an archive entry. It returns an error
// for a mode that is not a permission mode.
func archiveMode(hdr *tar.Header) (os.FileMode, error) {
	if hdr.Mode < 0 || hdr.Mode > maxArchiveMode {
		return 0, fmt.Errorf("migration archive entry %q has the mode %o", hdr.Name, hdr.Mode)
	}
	return os.FileMode(uint32(hdr.Mode)), nil
}

// archivePath returns the path in dest for the archive entry name. It returns
// an error if name is absolute, if name leaves dest, or if a parent directory
// of the path is a symbolic link.
func archivePath(dest, name string) (string, error) {
	assert.That(filepath.IsAbs(dest), "archive destination must be an absolute path")
	if filepath.IsAbs(name) || !filepath.IsLocal(filepath.Clean(name)) {
		return "", fmt.Errorf("%w: %q", errArchiveEscape, name)
	}
	path := filepath.Join(dest, filepath.Clean(name))
	if err := checkParents(dest, path); err != nil {
		return "", fmt.Errorf("%w: %q: %w", errArchiveEscape, name, err)
	}
	return path, nil
}

// checkParents returns an error if a directory between dest and path is a
// symbolic link. A directory that does not exist stops the check: the
// directories under it cannot exist.
func checkParents(dest, path string) error {
	rel, err := filepath.Rel(dest, filepath.Dir(path))
	if err != nil {
		return err
	}
	if rel == "." {
		return nil
	}
	current := dest
	parts := strings.Split(rel, string(filepath.Separator))
	for _, part := range parts {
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

// checkLinkTarget returns an error if the symbolic link at path, with the
// target link, can point outside dest. The target must be relative and in
// clean form. In clean form, ".." can only come first, and these elements
// go up through real directories: checkParents made sure of that. So a
// target that stays in dest by its text also stays in dest on the disk.
func checkLinkTarget(dest, path, link string) error {
	if link == "" || filepath.IsAbs(link) || filepath.Clean(link) != link {
		return fmt.Errorf("%w: symbolic link %q has the target %q", errArchiveEscape, path, link)
	}
	rel, err := filepath.Rel(dest, filepath.Join(filepath.Dir(path), link))
	if err != nil || !filepath.IsLocal(rel) {
		return fmt.Errorf("%w: symbolic link %q has the target %q", errArchiveEscape, path, link)
	}
	return nil
}

// unpackDir makes the directory of an archive entry. It does not follow a
// symbolic link at path.
func unpackDir(path string, hdr *tar.Header, chown bool) error {
	info, err := os.Lstat(path)
	if err == nil && info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: directory %q is a symbolic link", errArchiveEscape, path)
	}
	mode, err := archiveMode(hdr)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(path, mode); err != nil {
		return fmt.Errorf("error making directory %q: %w", path, err)
	}
	if chown {
		if err := os.Lchown(path, hdr.Uid, hdr.Gid); err != nil {
			return fmt.Errorf("error chowning directory %w", err)
		}
	}
	return nil
}

// unpackSymlink makes the symbolic link of an archive entry, if its target
// stays in dest.
func unpackSymlink(dest, path string, hdr *tar.Header) error {
	if err := checkLinkTarget(dest, path, hdr.Linkname); err != nil {
		return err
	}
	if err := os.Symlink(hdr.Linkname, path); err != nil {
		return fmt.Errorf("error creating symlink: %w", err)
	}
	return nil
}

// createArchiveFile makes a new file at path for an archive entry. It removes
// a file or a symbolic link at path first, and it does not follow a symbolic
// link. It does not replace a directory.
func createArchiveFile(path string, hdr *tar.Header, chown bool) (*os.File, error) {
	mode, err := archiveMode(hdr)
	if err != nil {
		return nil, err
	}
	info, statErr := os.Lstat(path)
	switch {
	case statErr == nil && info.IsDir():
		return nil, fmt.Errorf("error creating file: %q is a directory", path)
	case statErr == nil:
		if rmErr := os.Remove(path); rmErr != nil {
			return nil, fmt.Errorf("error creating file: %w", rmErr)
		}
	case !errors.Is(statErr, os.ErrNotExist):
		return nil, fmt.Errorf("error creating file: %w", statErr)
	}

	flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL | syscall.O_NOFOLLOW
	f, err := os.OpenFile(path, flags, 0o600) //nolint:gosec // G304: archivePath checked the path, and O_NOFOLLOW refuses a link.
	if err != nil {
		return nil, fmt.Errorf("error creating file: %w", err)
	}
	if err := f.Chmod(mode); err != nil {
		return nil, errors.Join(fmt.Errorf("error chmoding file %w", err), f.Close())
	}
	if chown {
		if err := f.Chown(hdr.Uid, hdr.Gid); err != nil {
			return nil, errors.Join(fmt.Errorf("error chowning file %w", err), f.Close())
		}
	}
	return f, nil
}
