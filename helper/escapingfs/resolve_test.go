// SPDX-License-Identifier: MPL-2.0

package escapingfs

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/shoenig/test/must"
)

// TestResolvesOutside checks paths, relative paths and symbolic links. Some
// links point outside base: to a file, to a directory and to an ancestor of
// base. Other links point to places inside base.
func TestResolvesOutside(t *testing.T) {
	base := t.TempDir()
	other := t.TempDir()
	must.NoError(t, os.WriteFile(filepath.Join(other, "secret"), []byte("x"), 0o600))
	must.NoError(t, os.Mkdir(filepath.Join(base, "sub"), 0o750))
	must.NoError(t, os.WriteFile(filepath.Join(base, "sub", "file"), []byte("x"), 0o600))
	links := map[string]string{
		"to-file-outside": filepath.Join(other, "secret"),
		"to-dir-outside":  other,
		"to-etc":          "/etc",
		"to-root":         "/",
		"to-sub":          filepath.Join(base, "sub"),
		"to-sub-relative": "sub",
		"to-parent":       "..",
	}
	for name, target := range links {
		must.NoError(t, os.Symlink(target, filepath.Join(base, name)))
	}
	cases := []struct {
		path string
		want bool
	}{
		{path: "sub/file", want: false},
		{path: filepath.Join(base, "sub"), want: false},
		{path: ".", want: false},
		{path: "missing/file", want: false},
		{path: "../x", want: true},
		{path: "..foo", want: false},
		{path: "/etc/passwd", want: true},
		{path: "to-file-outside", want: true},
		{path: "to-dir-outside", want: true},
		{path: "to-dir-outside/secret", want: true},
		{path: "to-dir-outside/missing", want: true},
		{path: "to-etc", want: true},
		{path: "to-root", want: true},
		{path: "to-parent", want: true},
		{path: "to-sub/file", want: false},
		{path: "to-sub-relative/missing", want: false},
	}
	for _, tc := range cases {
		got, err := ResolvesOutside(base, tc.path)
		must.NoError(t, err, must.Sprintf("path %q", tc.path))
		must.Eq(t, tc.want, got, must.Sprintf("path %q", tc.path))
	}
}

// TestResolvesOutsideBaseLink checks a base directory that is itself a
// symbolic link.
func TestResolvesOutsideBaseLink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	must.NoError(t, os.Mkdir(target, 0o750))
	must.NoError(t, os.WriteFile(filepath.Join(target, "file"), []byte("x"), 0o600))
	base := filepath.Join(dir, "base")
	must.NoError(t, os.Symlink(target, base))

	got, err := ResolvesOutside(base, "file")
	must.NoError(t, err)
	must.False(t, got)
}

// TestResolvesOutsideErrors checks the errors for a bad base directory.
func TestResolvesOutsideErrors(t *testing.T) {
	_, err := ResolvesOutside("relative", "x")
	must.Error(t, err)
	_, err = ResolvesOutside(filepath.Join(t.TempDir(), "missing"), "x")
	must.Error(t, err)
}
