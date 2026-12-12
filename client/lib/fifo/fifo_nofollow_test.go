// SPDX-License-Identifier: MPL-2.0

package fifo

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/shoenig/test/must"
)

// TestFIFO_RefusesOtherFiles checks that OpenReader and OpenWriter refuse a
// path that is not a FIFO (CVE-2026-6959). A task can put a symbolic link
// or a file in place of a log FIFO. Then the executor writes the output of
// the task into the target, and logmon reads the target into the task logs.
func TestFIFO_RefusesOtherFiles(t *testing.T) {
	ci.Parallel(t)

	dir := t.TempDir()
	secret := filepath.Join(dir, "secret")
	must.NoError(t, os.WriteFile(secret, []byte("secret"), 0o600))

	link := filepath.Join(dir, "link.fifo")
	must.NoError(t, os.Symlink(secret, link))
	plain := filepath.Join(dir, "plain.fifo")
	must.NoError(t, os.WriteFile(plain, nil, 0o600))

	for _, path := range []string{link, plain} {
		w, err := OpenWriter(path)
		if err == nil {
			_, writeErr := w.Write([]byte("output"))
			must.NoError(t, writeErr)
			must.NoError(t, w.Close())
		}
		must.Error(t, err, must.Sprintf("OpenWriter opened %s", path))

		r, err := OpenReader(path)
		if err == nil {
			must.NoError(t, r.Close())
		}
		must.Error(t, err, must.Sprintf("OpenReader opened %s", path))
	}

	b, err := os.ReadFile(secret) //nolint:gosec // G304: the test reads a file in its own temporary directory.
	must.NoError(t, err)
	must.Eq(t, "secret", string(b))
}
