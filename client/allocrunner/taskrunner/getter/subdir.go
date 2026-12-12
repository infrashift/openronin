// SPDX-License-Identifier: MPL-2.0

package getter

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	getter "github.com/hashicorp/go-getter/v2"
	"github.com/infrashift/openronin/helper/assert"
)

// subdirError is the type of the errors of copySubdir.
type subdirError string

func (e subdirError) Error() string { return string(e) }

const (
	// errSubdirLink tells that the subdirectory or a file in it is a link.
	errSubdirLink = subdirError("the artifact subdirectory contains a symbolic link")

	// errSubdirOutside tells that the subdirectory is not in the download.
	errSubdirOutside = subdirError("the artifact subdirectory is not in the download")

	// errSubdirFileType tells that the subdirectory has a file that is not a
	// regular file or a directory.
	errSubdirFileType = subdirError("the artifact subdirectory contains a special file")
)

// copySubdir copies the subdirectory subDir of the download in download to
// dst. subDir can be a glob pattern with one match. It refuses a link at any
// level: in the subdirectory, in its path or in its files (CVE-2025-8959).
// os.Root makes all the reads stay in download and all the writes stay in
// dst.
func copySubdir(download, subDir, dst string) (err error) {
	assert.That(filepath.IsAbs(download), "copySubdir must have an absolute download directory")
	assert.That(filepath.IsAbs(dst), "copySubdir must have an absolute destination")

	rel, err := subdirPath(download, subDir)
	if err != nil {
		return err
	}

	src, err := os.OpenRoot(download)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, src.Close()) }()
	if linkErr := checkNoLinkInPath(src, rel); linkErr != nil {
		return linkErr
	}

	if mkErr := os.MkdirAll(dst, mode(0o755)); mkErr != nil {
		return mkErr
	}
	out, err := os.OpenRoot(dst)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, out.Close()) }()

	return fs.WalkDir(src.FS(), rel, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		target, relErr := filepath.Rel(rel, path)
		if relErr != nil {
			return relErr
		}
		return copyEntry(src, out, path, target, d)
	})
}

// subdirPath returns the path of subDir relative to download. It expands a
// glob pattern and refuses a path that leaves download.
func subdirPath(download, subDir string) (string, error) {
	match, err := getter.SubdirGlob(download, subDir)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(download, match)
	if err != nil || !filepath.IsLocal(rel) {
		return "", errSubdirOutside
	}
	return rel, nil
}

// checkNoLinkInPath returns errSubdirLink when rel or one of its parents in
// root is a symbolic link.
func checkNoLinkInPath(root *os.Root, rel string) error {
	for p := rel; p != "." && p != string(filepath.Separator); p = filepath.Dir(p) {
		info, err := root.Lstat(p)
		if err != nil {
			return err
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return errSubdirLink
		}
	}
	return nil
}

// copyEntry copies the entry d at path in src to target in out.
func copyEntry(src, out *os.Root, path, target string, d fs.DirEntry) error {
	switch {
	case d.Type()&fs.ModeSymlink != 0:
		return errSubdirLink
	case d.IsDir():
		if target == "." {
			return nil
		}
		return out.MkdirAll(target, mode(0o755))
	case d.Type().IsRegular():
		info, err := d.Info()
		if err != nil {
			return err
		}
		return copyRegular(src, out, path, target, info.Mode().Perm())
	default:
		return fmt.Errorf("%w: %s", errSubdirFileType, path)
	}
}

// copyRegular copies the regular file path in src to target in out with the
// permissions perm.
func copyRegular(src, out *os.Root, path, target string, perm fs.FileMode) (err error) {
	in, err := src.Open(path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, in.Close()) }()

	w, err := out.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode(perm))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, w.Close()) }()

	if _, err = io.Copy(w, in); err != nil {
		return err
	}
	return w.Chmod(mode(perm))
}

// mode removes the bits of umask from perm.
func mode(perm fs.FileMode) fs.FileMode {
	return perm &^ umask
}
