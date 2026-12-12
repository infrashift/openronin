// SPDX-License-Identifier: MPL-2.0

package escapingfs

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/infrashift/openronin/helper/assert"
)

// maxPathDepth is the largest number of path elements that ResolvesOutside
// removes to find a part of the path that exists.
const maxPathDepth = 4096

// ResolvesOutside reports whether path is outside the directory base after
// the system resolves all symbolic links. A relative path starts at base.
//
// When path does not exist, the function resolves the longest part of path
// that exists. The parts that do not exist cannot be symbolic links, so the
// result is correct at the time of the check. A process that changes the
// files after the check can change the result.
//
// The base directory must exist and must be an absolute path.
func ResolvesOutside(base, path string) (bool, error) {
	if !filepath.IsAbs(base) {
		return false, fmt.Errorf("base directory must be absolute: %q", base)
	}
	full := path
	if !filepath.IsAbs(full) {
		full = filepath.Join(base, full)
	}
	full = filepath.Clean(full)
	assert.That(filepath.IsAbs(full), "a path joined to an absolute base is absolute")
	if outside(filepath.Clean(base), full) {
		return true, nil
	}
	realBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		return false, err
	}
	realPath, err := resolveExisting(full)
	if err != nil {
		return false, err
	}
	assert.That(filepath.IsAbs(realBase) && filepath.IsAbs(realPath), "resolved paths must be absolute")
	return outside(realBase, realPath), nil
}

// resolveExisting resolves the symbolic links in the longest part of the
// absolute path full that exists.
func resolveExisting(full string) (string, error) {
	assert.That(filepath.IsAbs(full), "the path must be absolute")
	cur := full
	for depth := 0; depth < maxPathDepth; depth++ {
		resolved, err := filepath.EvalSymlinks(cur)
		if err == nil {
			return resolved, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", err
		}
		assert.That(len(parent) < len(cur), "each step must remove a path element")
		cur = parent
	}
	return "", fmt.Errorf("path has more than %d elements: %q", maxPathDepth, full)
}

// outside reports whether the clean absolute path p is outside the clean
// absolute directory dir.
func outside(dir, p string) bool {
	assert.That(filepath.IsAbs(dir) && filepath.IsAbs(p), "both paths must be absolute")
	rel, err := filepath.Rel(dir, p)
	if err != nil {
		return true
	}
	assert.That(rel != "", "filepath.Rel gives \".\" for the same path")
	return rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// ResolveExisting resolves the symbolic links in the longest part of the
// absolute path full that exists, and returns the result.
func ResolveExisting(full string) (string, error) {
	if !filepath.IsAbs(full) {
		return "", fmt.Errorf("path must be absolute: %q", full)
	}
	resolved, err := resolveExisting(filepath.Clean(full))
	if err != nil {
		return "", err
	}
	assert.That(filepath.IsAbs(resolved), "a resolved path is absolute")
	assert.That(filepath.Clean(resolved) == resolved, "a resolved path is clean")
	return resolved, nil
}

// IsWithin reports whether the clean absolute path p is the directory dir or
// a path in it. It does not resolve symbolic links.
func IsWithin(dir, p string) bool {
	assert.That(filepath.IsAbs(dir), "the directory must be absolute")
	assert.That(filepath.IsAbs(p), "the path must be absolute")
	return !outside(filepath.Clean(dir), filepath.Clean(p))
}
