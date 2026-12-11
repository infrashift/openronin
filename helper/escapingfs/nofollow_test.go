// SPDX-License-Identifier: MPL-2.0

package escapingfs

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/shoenig/test/must"
)

// testSecret makes a file outside the test base directory and returns its
// path.
func testSecret(t *testing.T, root string) string {
	t.Helper()
	secret := filepath.Join(root, "secret")
	must.NoError(t, os.WriteFile(secret, []byte("secret"), 0o600))
	return secret
}

// requireSecret checks that the file at path is not changed.
func requireSecret(t *testing.T, path string) {
	t.Helper()
	b, err := os.ReadFile(path) //nolint:gosec // G304: the test reads a file in its own temporary directory.
	must.NoError(t, err)
	must.Eq(t, "secret", string(b))
}

// TestOpenAppendNoFollow checks that the executor log file is not opened
// through a symbolic link (CVE-2026-107347).
func TestOpenAppendNoFollow(t *testing.T) {
	root := t.TempDir()
	secret := testSecret(t, root)
	path := filepath.Join(root, "executor.out")
	must.NoError(t, os.Symlink(secret, path))

	f, err := OpenAppendNoFollow(path, 0o600)
	must.NoError(t, err)
	_, err = f.WriteString("log line\n")
	must.NoError(t, err)
	must.NoError(t, f.Close())
	requireSecret(t, secret)

	// A second open adds to the same regular file.
	f, err = OpenAppendNoFollow(path, 0o600)
	must.NoError(t, err)
	_, err = f.WriteString("second\n")
	must.NoError(t, err)
	must.NoError(t, f.Close())
	b, err := os.ReadFile(path) //nolint:gosec // G304: the test reads a file in its own temporary directory.
	must.NoError(t, err)
	must.Eq(t, "log line\nsecond\n", string(b))

	// A device stays: the function removes only a symbolic link.
	f, err = OpenAppendNoFollow(os.DevNull, 0o600)
	must.NoError(t, err)
	must.NoError(t, f.Close())
	info, err := os.Lstat(os.DevNull)
	must.NoError(t, err)
	must.True(t, info.Mode()&os.ModeDevice != 0)
}

// TestWriteFileNoFollow checks the refusals of WriteFileNoFollow.
func TestWriteFileNoFollow(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "base")
	must.NoError(t, os.Mkdir(base, 0o750))
	secret := testSecret(t, root)

	must.Error(t, WriteFileNoFollow(base, "../secret", []byte("x"), 0o750, 0o600))
	must.Error(t, WriteFileNoFollow(base, secret, []byte("x"), 0o750, 0o600))
	must.NoError(t, os.Mkdir(filepath.Join(base, "dir"), 0o750))
	must.Error(t, WriteFileNoFollow(base, "dir", []byte("x"), 0o750, 0o600))
	requireSecret(t, secret)

	must.NoError(t, WriteFileNoFollow(base, "a/b/file", []byte("data"), 0o750, 0o600))
	b, err := os.ReadFile(filepath.Join(base, "a", "b", "file")) //nolint:gosec // G304: the test reads a file in its own temporary directory.
	must.NoError(t, err)
	must.Eq(t, "data", string(b))

	// Write the same file again: the function replaces it.
	must.NoError(t, WriteFileNoFollow(base, "a/b/file", []byte("new"), 0o750, 0o600))
	b, err = os.ReadFile(filepath.Join(base, "a", "b", "file")) //nolint:gosec // G304: the test reads a file in its own temporary directory.
	must.NoError(t, err)
	must.Eq(t, "new", string(b))
}
