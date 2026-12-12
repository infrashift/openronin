// SPDX-License-Identifier: MPL-2.0

package allocdir

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/testlog"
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

// TestAllocDir_FS_SecretsDir checks that the Alloc FS functions refuse the
// secrets and private directories of a task (GH-24125, GH-28468). A link in
// the allocation directory to one of these directories must not open it.
func TestAllocDir_FS_SecretsDir(t *testing.T) {
	ci.Parallel(t)

	d := NewAllocDir(testlog.HCLogger(t), t.TempDir(), "alloc")
	must.NoError(t, d.Build())
	t.Cleanup(func() { must.NoError(t, d.Destroy()) })
	td := d.NewTaskDir("web")
	must.NoError(t, td.Build(false, nil))
	must.NoError(t, os.WriteFile(filepath.Join(td.SecretsDir, "vault_token"), []byte("token"), 0o600))
	must.NoError(t, os.WriteFile(filepath.Join(td.PrivateDir, "key"), []byte("key"), 0o600))

	// The task makes links in the shared data directory. The links stay in
	// the allocation directory.
	shared := filepath.Join(d.SharedDir, SharedDataDir)
	must.NoError(t, os.Symlink("../../web/secrets/vault_token", filepath.Join(shared, "token")))
	must.NoError(t, os.Symlink("../../web/secrets", filepath.Join(shared, "secrets")))
	must.NoError(t, os.Symlink("../../web/private", filepath.Join(shared, "private")))

	tokenLink := filepath.Join(SharedAllocName, SharedDataDir, "token")
	secretsLink := filepath.Join(SharedAllocName, SharedDataDir, "secrets")
	privateLink := filepath.Join(SharedAllocName, SharedDataDir, "private")
	direct := filepath.Join("web", TaskSecrets)

	for _, path := range []string{tokenLink, filepath.Join(secretsLink, "vault_token"), filepath.Join(privateLink, "key")} {
		_, err := d.ReadAt(path, 0)
		must.ErrorContains(t, err, "prohibited", must.Sprintf("ReadAt %s", path))
		_, err = d.Stat(path)
		must.ErrorContains(t, err, "prohibited", must.Sprintf("Stat %s", path))
	}
	for _, path := range []string{direct, secretsLink, privateLink} {
		_, err := d.List(path)
		must.ErrorContains(t, err, "prohibited", must.Sprintf("List %s", path))
	}

	// The task directory itself stays readable.
	_, err := d.List("web")
	must.NoError(t, err)
}
