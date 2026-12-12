// SPDX-License-Identifier: MPL-2.0

package allocwatcher

import (
	"archive/tar"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/shoenig/test/must"
)

// tarEntry is one entry of a test migration archive.
type tarEntry struct {
	name     string
	typeflag byte
	link     string
	body     string
}

// testArchive writes the entries to a tar archive.
func testArchive(t *testing.T, entries []tarEntry) io.ReadCloser {
	t.Helper()
	buf := bytes.NewBuffer(nil)
	tw := tar.NewWriter(buf)
	for _, e := range entries {
		hdr := &tar.Header{Name: e.name, Typeflag: e.typeflag, Linkname: e.link, Mode: 0o644}
		if e.typeflag == tar.TypeDir {
			hdr.Mode = 0o755
		}
		if e.typeflag == tar.TypeReg {
			hdr.Size = int64(len(e.body))
		}
		must.NoError(t, tw.WriteHeader(hdr))
		if e.typeflag == tar.TypeReg {
			_, err := tw.Write([]byte(e.body))
			must.NoError(t, err)
		}
	}
	must.NoError(t, tw.Close())
	return io.NopCloser(buf)
}

// testRemotePrevAlloc returns a remotePrevAlloc that can only stream an
// archive.
func testRemotePrevAlloc(t *testing.T) *remotePrevAlloc {
	t.Helper()
	return &remotePrevAlloc{
		logger:      testlog.HCLogger(t),
		allocID:     "new",
		prevAllocID: "old",
		migrate:     true,
	}
}

// TestPrevAlloc_StreamAllocDir_Escapes checks that a migration archive cannot
// write outside the allocation directory (GH-19887, CVE-2024-6717 and
// CVE-2024-7625). A task on the old node controls the files in its
// allocation directory, so it controls the archive.
func TestPrevAlloc_StreamAllocDir_Escapes(t *testing.T) {
	ci.Parallel(t)

	cases := []struct {
		name    string
		entries func(outside string) []tarEntry
		// plant makes a symbolic link in the allocation directory before
		// the stream starts. The key is the path in that directory.
		plant map[string]string
	}{
		{
			name: "file name with a parent directory",
			entries: func(string) []tarEntry {
				return []tarEntry{{name: "../escape", typeflag: tar.TypeReg, body: "x"}}
			},
		},
		{
			name: "absolute file name",
			entries: func(outside string) []tarEntry {
				return []tarEntry{{name: filepath.Join(outside, "escape"), typeflag: tar.TypeReg, body: "x"}}
			},
		},
		{
			name: "directory name with a parent directory",
			entries: func(string) []tarEntry {
				return []tarEntry{{name: "../escape", typeflag: tar.TypeDir}}
			},
		},
		{
			name: "symbolic link to an absolute path",
			entries: func(outside string) []tarEntry {
				return []tarEntry{
					{name: "local", typeflag: tar.TypeDir},
					{name: "local/link", typeflag: tar.TypeSymlink, link: outside},
					{name: "local/link/escape", typeflag: tar.TypeReg, body: "x"},
				}
			},
		},
		{
			name: "symbolic link to a parent directory",
			entries: func(string) []tarEntry {
				return []tarEntry{
					{name: "local", typeflag: tar.TypeDir},
					{name: "local/link", typeflag: tar.TypeSymlink, link: "../../outside"},
					{name: "local/link/escape", typeflag: tar.TypeReg, body: "x"},
				}
			},
		},
		{
			name: "symbolic link target not in clean form",
			entries: func(string) []tarEntry {
				return []tarEntry{
					{name: "local", typeflag: tar.TypeDir},
					{name: "local/sub", typeflag: tar.TypeDir},
					{name: "local/link", typeflag: tar.TypeSymlink, link: "sub/../../../outside"},
					{name: "local/link/escape", typeflag: tar.TypeReg, body: "x"},
				}
			},
		},
		{
			name: "file through a symbolic link in the allocation directory",
			entries: func(string) []tarEntry {
				return []tarEntry{{name: "local/link/escape", typeflag: tar.TypeReg, body: "x"}}
			},
			plant: map[string]string{"local/link": "outside"},
		},
		{
			name: "file that replaces a symbolic link in the allocation directory",
			entries: func(string) []tarEntry {
				return []tarEntry{{name: "local/escape", typeflag: tar.TypeReg, body: "x"}}
			},
			plant: map[string]string{"local/escape": "outside/escape"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dest := filepath.Join(root, "alloc")
			outside := filepath.Join(root, "outside")
			must.NoError(t, os.MkdirAll(dest, 0o750))
			must.NoError(t, os.MkdirAll(outside, 0o750))
			for name, target := range tc.plant {
				path := filepath.Join(dest, name)
				must.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
				must.NoError(t, os.Symlink(filepath.Join(root, target), path))
			}

			err := testRemotePrevAlloc(t).streamAllocDir(context.Background(), testArchive(t, tc.entries(outside)), dest)

			// The file outside the allocation directory must not exist,
			// with or without an error.
			_, statErr := os.Lstat(filepath.Join(outside, "escape"))
			must.True(t, os.IsNotExist(statErr), must.Sprint("the archive wrote outside the allocation directory"))
			_, statErr = os.Lstat(filepath.Join(root, "escape"))
			must.True(t, os.IsNotExist(statErr), must.Sprint("the archive wrote outside the allocation directory"))
			if tc.plant == nil || tc.name == "file through a symbolic link in the allocation directory" {
				must.Error(t, err)
			}
		})
	}
}

// TestPrevAlloc_StreamAllocDir_LocalLinks checks that a symbolic link that
// stays in the allocation directory still migrates.
func TestPrevAlloc_StreamAllocDir_LocalLinks(t *testing.T) {
	ci.Parallel(t)

	dest := t.TempDir()
	entries := []tarEntry{
		{name: "local", typeflag: tar.TypeDir},
		{name: "local/data", typeflag: tar.TypeReg, body: "123"},
		{name: "local/current", typeflag: tar.TypeSymlink, link: "data"},
		{name: "local/sub", typeflag: tar.TypeDir},
		{name: "local/sub/up", typeflag: tar.TypeSymlink, link: "../data"},
	}
	must.NoError(t, testRemotePrevAlloc(t).streamAllocDir(context.Background(), testArchive(t, entries), dest))

	for _, name := range []string{"local/current", "local/sub/up"} {
		b, err := os.ReadFile(filepath.Join(dest, name)) //nolint:gosec // G304: the test reads a file in its own temporary directory.
		must.NoError(t, err)
		must.Eq(t, "123", string(b))
	}
}
