// SPDX-License-Identifier: MPL-2.0

package getter

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	getter "github.com/hashicorp/go-getter/v2"
	"github.com/infrashift/openronin/ci"
	"github.com/shoenig/test/must"
)

// gitRepo makes a git repository in a new directory with the files of
// files. A value that starts with "->" is the target of a symbolic link.
func gitRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("test requires git")
	}
	repo := t.TempDir()
	for name, content := range files {
		path := filepath.Join(repo, name)
		must.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		if len(content) > 2 && content[:2] == "->" {
			must.NoError(t, os.Symlink(content[2:], path))
			continue
		}
		must.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	}
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"add", "-A"},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "files"},
	} {
		cmd := exec.CommandContext(t.Context(), "git", args...) //nolint:gosec // G204: the test makes the git arguments.
		cmd.Dir = repo
		out, err := cmd.CombinedOutput()
		must.NoError(t, err, must.Sprint(string(out)))
	}
	return repo
}

// gitParams returns the parameters to get source into a new task directory.
func gitParams(t *testing.T, source string) *parameters {
	t.Helper()
	allocDir := t.TempDir()
	taskDir := filepath.Join(allocDir, "task")
	must.NoError(t, os.MkdirAll(filepath.Join(taskDir, "local"), 0o750))
	return &parameters{
		GitTimeout:                  time.Minute,
		HTTPReadTimeout:             time.Minute,
		DecompressionLimitFileCount: 100,
		DecompressionLimitSize:      1 << 20,
		Mode:                        modeAny,
		Source:                      source,
		Destination:                 filepath.Join(taskDir, "local", "out"),
		AllocDir:                    allocDir,
		TaskDir:                     taskDir,
	}
}

// TestGet_SubdirLinkEscape checks that a subdirectory of the source that is a
// link to a directory out of the download does not copy that directory
// (CVE-2025-8959). go-getter v2 does not have the fix of v1.
func TestGet_SubdirLinkEscape(t *testing.T) {
	ci.Parallel(t)
	outside := t.TempDir()
	must.NoError(t, os.WriteFile(filepath.Join(outside, "secret"), []byte("host secret"), 0o600))
	repo := gitRepo(t, map[string]string{
		"README": "repo",
		"sub":    "->" + outside,
	})

	p := gitParams(t, "git::file://"+repo+"//sub")
	err := p.get(context.Background())
	must.ErrorIs(t, err, errSubdirLink)
	_, statErr := os.Stat(filepath.Join(p.Destination, "secret"))
	must.True(t, os.IsNotExist(statErr), must.Sprint("the secret of the host was copied"))
}

// TestGet_SubdirInnerLink checks that a link inside the subdirectory stops
// the copy.
func TestGet_SubdirInnerLink(t *testing.T) {
	ci.Parallel(t)
	repo := gitRepo(t, map[string]string{
		"sub/ok":   "ok",
		"sub/link": "->/etc/hostname",
	})

	p := gitParams(t, "git::file://"+repo+"//sub")
	must.ErrorIs(t, p.get(context.Background()), errSubdirLink)
	_, statErr := os.Stat(filepath.Join(p.Destination, "link"))
	must.True(t, os.IsNotExist(statErr))
}

// TestGet_Subdir checks that a normal subdirectory arrives with its files.
func TestGet_Subdir(t *testing.T) {
	ci.Parallel(t)
	repo := gitRepo(t, map[string]string{
		"README":        "repo",
		"sub/a.txt":     "a",
		"sub/dir/b.txt": "b",
	})

	p := gitParams(t, "git::file://"+repo+"//sub")
	must.NoError(t, p.get(context.Background()))
	b, err := os.ReadFile(filepath.Join(p.Destination, "a.txt"))
	must.NoError(t, err)
	must.Eq(t, "a", string(b))
	b, err = os.ReadFile(filepath.Join(p.Destination, "dir", "b.txt"))
	must.NoError(t, err)
	must.Eq(t, "b", string(b))
	_, err = os.Stat(filepath.Join(p.Destination, "README"))
	must.True(t, os.IsNotExist(err))
	entries, err := os.ReadDir(p.TaskDir)
	must.NoError(t, err)
	must.Len(t, 1, entries, must.Sprint("the temporary download stays in the task directory"))
}

// TestGet_NoSubdir checks a source without a subdirectory.
func TestGet_NoSubdir(t *testing.T) {
	ci.Parallel(t)
	repo := gitRepo(t, map[string]string{"a.txt": "a"})

	p := gitParams(t, "git::file://"+repo)
	must.NoError(t, p.get(context.Background()))
	b, err := os.ReadFile(filepath.Join(p.Destination, "a.txt"))
	must.NoError(t, err)
	must.Eq(t, "a", string(b))
}

// modeAny is the mode that gets a file or a directory.
const modeAny = getter.ModeAny
