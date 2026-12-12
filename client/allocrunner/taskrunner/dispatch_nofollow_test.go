// SPDX-License-Identifier: MPL-2.0

package taskrunner

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/golang/snappy"
	"github.com/infrashift/openronin/ci"
	"github.com/shoenig/test/must"
)

// TestDispatchPayload_SymlinkTarget checks that the dispatch payload is not
// written through a symbolic link (CVE-2026-107347). A sticky disk can bring
// a link at the payload path, or in a directory of that path.
func TestDispatchPayload_SymlinkTarget(t *testing.T) {
	ci.Parallel(t)

	cases := []struct {
		name string
		file string
		// link is the path in the local directory that is a symbolic link
		// to the outside directory or file.
		link    string
		toDir   bool
		wantErr bool
	}{
		{name: "link at the file", file: "payload", link: "payload"},
		{name: "link in a parent directory", file: "in/payload", link: "in", toDir: true, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			local := filepath.Join(root, "local")
			outside := filepath.Join(root, "outside")
			must.NoError(t, os.MkdirAll(local, 0o750))
			must.NoError(t, os.MkdirAll(outside, 0o750))
			secret := filepath.Join(outside, "payload")
			must.NoError(t, os.WriteFile(secret, []byte("secret"), 0o600))
			target := secret
			if tc.toDir {
				target = outside
			}
			must.NoError(t, os.Symlink(target, filepath.Join(local, tc.link)))

			err := writeDispatchPayload(local, tc.file, snappy.Encode(nil, []byte("payload")))

			b, readErr := os.ReadFile(secret) //nolint:gosec // G304: the test reads a file in its own temporary directory.
			must.NoError(t, readErr)
			must.Eq(t, "secret", string(b))
			if tc.wantErr {
				must.Error(t, err)
				return
			}
			must.NoError(t, err)
			info, err := os.Lstat(filepath.Join(local, tc.file))
			must.NoError(t, err)
			must.True(t, info.Mode().IsRegular())
		})
	}
}
