// SPDX-License-Identifier: MPL-2.0

package template

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"syscall"

	"github.com/hashicorp/consul-template/renderer"

	"github.com/infrashift/openronin/helper/assert"
)

// sandboxError is the type of errSandboxEscape. A constant of this type
// needs no package variable.
type sandboxError string

// Error returns the text of the error.
func (e sandboxError) Error() string { return string(e) }

// errSandboxEscape tells that a template path is not in a directory of the
// sandbox.
const errSandboxEscape = sandboxError("template path is not in the task directory or the alloc directory")

// sandboxDirMode is the mode of a directory that a render makes.
const sandboxDirMode = 0o755

// sandboxFS reads and writes template files only in its directories
// (CVE-2024-1329). It opens each directory as an os.Root, so a path or a
// symbolic link that goes out of the directory causes an error.
type sandboxFS struct {
	dirs []string
}

// newSandboxFS returns a sandbox for the given directories. It ignores an
// empty directory name. A sandbox with no directory refuses each path.
func newSandboxFS(dirs ...string) *sandboxFS {
	kept := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		if dir != "" {
			kept = append(kept, filepath.Clean(dir))
		}
	}
	assert.That(len(kept) <= len(dirs), "a sandbox must not add directories")
	return &sandboxFS{dirs: kept}
}

// open finds the sandbox directory that holds path and opens it as a root.
// It returns the root and the path relative to the root.
func (s *sandboxFS) open(path string) (*os.Root, string, error) {
	if !filepath.IsAbs(path) {
		return nil, "", fmt.Errorf("%w: %q", errSandboxEscape, path)
	}
	for _, dir := range s.dirs {
		rel, err := filepath.Rel(dir, filepath.Clean(path))
		if err != nil || rel == "." || !filepath.IsLocal(rel) {
			continue
		}
		assert.That(filepath.IsAbs(dir), "a sandbox directory must be an absolute path")
		root, err := os.OpenRoot(dir)
		if err != nil {
			return nil, "", err
		}
		return root, rel, nil
	}
	return nil, "", fmt.Errorf("%w: %q", errSandboxEscape, path)
}

// ReadFile reads a template source in the sandbox. It is a consul-template
// reader.
func (s *sandboxFS) ReadFile(path string) (data []byte, err error) {
	root, rel, err := s.open(path)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	return root.ReadFile(rel)
}

// Render writes a rendered template in the sandbox. It is a consul-template
// renderer. It writes a temporary file next to the target path, then renames
// it to the target path. The rename replaces a symbolic link at the target
// path. It does not write through the link.
func (s *sandboxFS) Render(in *renderer.RenderInput) (result *renderer.RenderResult, err error) {
	if in == nil || in.Path == "" {
		return nil, renderer.ErrMissingDest
	}
	if in.Backup {
		return nil, errors.New("a template backup is not supported")
	}
	uid, err := ownerID("user", in.User)
	if err != nil {
		return nil, err
	}
	gid, err := ownerID("group", in.Group)
	if err != nil {
		return nil, err
	}
	if in.Dry {
		_, err = fmt.Fprintf(in.DryStream, "> %s\n%s", in.Path, in.Contents)
		return &renderer.RenderResult{WouldRender: true, Contents: in.Contents}, err
	}

	root, rel, err := s.open(in.Path)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()

	existing, info, err := readRegular(root, rel)
	if err != nil {
		return nil, err
	}
	if info != nil && bytes.Equal(existing, in.Contents) && !ownerDiffers(info, uid, gid) {
		return &renderer.RenderResult{WouldRender: true, Contents: existing}, nil
	}

	perms := in.Perms
	if perms == 0 {
		perms = renderer.DefaultFilePerms
		if info != nil {
			perms = info.Mode().Perm()
		}
	}
	if err := writeInRoot(root, rel, in, perms, uid, gid); err != nil {
		return nil, err
	}
	return &renderer.RenderResult{DidRender: true, WouldRender: true, Contents: in.Contents}, nil
}

// readRegular reads the file at rel when it is a regular file. When the file
// does not exist, or is a symbolic link, it returns no contents and no file
// information. The render replaces the link and does not read through it.
func readRegular(root *os.Root, rel string) ([]byte, fs.FileInfo, error) {
	info, err := root.Lstat(rel)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return nil, nil, nil
	}
	if !info.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("template destination %q is not a regular file", rel)
	}
	existing, err := root.ReadFile(rel)
	if err != nil {
		return nil, nil, err
	}
	return existing, info, nil
}

// writeInRoot writes the contents to a temporary file in the directory of
// rel, sets its mode and owner, and renames it to rel.
func writeInRoot(root *os.Root, rel string, in *renderer.RenderInput, perms os.FileMode, uid, gid int) error {
	dir := filepath.Dir(rel)
	if in.CreateDestDirs && dir != "." {
		if err := root.MkdirAll(dir, sandboxDirMode); err != nil {
			return fmt.Errorf("failed to make the template directory: %w", err)
		}
	}
	tmp, err := tempName(rel)
	if err != nil {
		return err
	}
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perms)
	if err != nil {
		return fmt.Errorf("failed to make the template file: %w", err)
	}
	err = fillFile(f, in.Contents, perms, uid, gid)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = root.Rename(tmp, rel)
	}
	if err != nil {
		return errors.Join(fmt.Errorf("failed to write the template file: %w", err), removeTemp(root, tmp))
	}
	return nil
}

// fillFile writes the contents to the open file and sets its mode and owner.
// The open file is not a symbolic link, so these steps cannot change a file
// outside of the sandbox.
func fillFile(f *os.File, contents []byte, perms os.FileMode, uid, gid int) error {
	if _, err := f.Write(contents); err != nil {
		return err
	}
	if err := f.Chmod(perms); err != nil {
		return err
	}
	if uid >= 0 || gid >= 0 {
		if err := f.Chown(uid, gid); err != nil {
			return err
		}
	}
	return f.Sync()
}

// removeTemp removes the temporary file tmp. A file that does not exist is
// not an error.
func removeTemp(root *os.Root, tmp string) error {
	err := root.Remove(tmp)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// tempName returns a random name for a temporary file next to rel.
func tempName(rel string) (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	name := "." + filepath.Base(rel) + ".tmp-" + hex.EncodeToString(b[:])
	return filepath.Join(filepath.Dir(rel), name), nil
}

// ownerID returns the numeric owner ID in value, or -1 when value is empty.
// The client gives only numeric IDs, so a name is an error.
func ownerID(kind, value string) (int, error) {
	if value == "" {
		return -1, nil
	}
	id, err := strconv.Atoi(value)
	if err != nil || id < 0 {
		return -1, fmt.Errorf("template %s %q must be a number that is not negative", kind, value)
	}
	return id, nil
}

// ownerDiffers tells if the file at info must get a new owner.
func ownerDiffers(info fs.FileInfo, uid, gid int) bool {
	if uid < 0 && gid < 0 {
		return false
	}
	fileUID, fileGID, ok := fileOwner(info)
	if !ok {
		return true
	}
	return (uid >= 0 && uid != fileUID) || (gid >= 0 && gid != fileGID)
}

// fileOwner returns the user ID and the group ID of the file at info.
func fileOwner(info fs.FileInfo) (uid, gid int, ok bool) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, false
	}
	// OpenRonin builds only for 64-bit Linux, so an int holds each uint32 ID.
	return int(st.Uid), int(st.Gid), true
}
