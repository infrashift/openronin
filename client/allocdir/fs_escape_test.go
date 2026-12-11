// SPDX-License-Identifier: MPL-2.0

package allocdir

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/hashicorp/nomad/ci"
	"github.com/hashicorp/nomad/helper/testlog"
	"github.com/shoenig/test/must"
)

// TestAllocDir_FS_SymlinkOutside checks that the Alloc FS functions refuse a
// symbolic link that a task makes to a host path. The host path is not an
// ancestor of the allocation directory. The check in Nomad 1.6.1 found only
// a link to an ancestor.
func TestAllocDir_FS_SymlinkOutside(t *testing.T) {
	ci.Parallel(t)

	root := t.TempDir()
	host := filepath.Join(root, "host")
	must.NoError(t, os.Mkdir(host, 0o750))
	must.NoError(t, os.WriteFile(filepath.Join(host, "secret"), []byte("secret"), 0o600))

	d := NewAllocDir(testlog.HCLogger(t), filepath.Join(root, "allocs"), "alloc")
	must.NoError(t, d.Build())
	t.Cleanup(func() { must.NoError(t, d.Destroy()) })

	// The task makes links to the host directory and to the host file.
	shared := filepath.Join(d.SharedDir, SharedDataDir)
	must.NoError(t, os.Symlink(host, filepath.Join(shared, "dirlink")))
	must.NoError(t, os.Symlink(filepath.Join(host, "secret"), filepath.Join(shared, "filelink")))

	dirLink := filepath.Join(SharedAllocName, SharedDataDir, "dirlink")
	fileLink := filepath.Join(SharedAllocName, SharedDataDir, "filelink")

	_, err := d.List(dirLink)
	must.ErrorContains(t, err, "escapes")
	_, err = d.Stat(fileLink)
	must.ErrorContains(t, err, "escapes")
	_, err = d.ReadAt(fileLink, 0)
	must.ErrorContains(t, err, "escapes")
	_, err = d.ReadAt(filepath.Join(dirLink, "secret"), 0)
	must.ErrorContains(t, err, "escapes")

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	_, err = d.BlockUntilExists(ctx, fileLink)
	must.ErrorContains(t, err, "escapes")
	_, err = d.ChangeEvents(ctx, fileLink, 0)
	must.ErrorContains(t, err, "escapes")
}
