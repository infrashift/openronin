// SPDX-License-Identifier: MPL-2.0

package getter

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/infrashift/openronin/helper/testlog"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/mitchellh/go-homedir"
	"github.com/shoenig/go-landlock"
	"github.com/shoenig/test/must"
)

// runGit runs git with args in dir, with a configuration that the test
// gives on the command line.
func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	all := make([]string, 0, 6+len(args))
	all = append(all, "-c", "user.name=test", "-c", "user.email=test@example.invalid", "-c", "init.defaultBranch=main")
	all = append(all, args...)
	cmd := exec.CommandContext(t.Context(), "git", all...) //nolint:gosec // G204: a test runs git with fixed arguments
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	must.NoError(t, err, must.Sprintf("git %v: %s", args, out))
}

// TestSandbox_Get_gitHomeConfig makes sure that a git artifact downloads in
// the sandbox when the agent user has a personal git configuration. The
// sandbox does not let git read that file, so git must not try to read it.
func TestSandbox_Get_gitHomeConfig(t *testing.T) {
	// not parallel: the test sets HOME
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	if _, err := exec.LookPath("ronin"); err != nil {
		t.Skip("the ronin binary is not in PATH")
	}
	if !landlock.Available() {
		t.Skip("landlock is not available")
	}

	homedir.DisableCache = true
	t.Cleanup(func() { homedir.DisableCache = false })
	home := t.TempDir()
	must.NoError(t, os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[user]\n\tname = home\n"), 0o600))
	t.Setenv("HOME", home)

	allocDir, taskDir := SetupDir(t)
	repo := filepath.Join(allocDir, "src")
	must.NoError(t, os.Mkdir(repo, 0o750))
	runGit(t, repo, "init", "--quiet")
	must.NoError(t, os.WriteFile(filepath.Join(repo, "hello.txt"), []byte("hello\n"), 0o600))
	runGit(t, repo, "add", "hello.txt")
	runGit(t, repo, "commit", "--quiet", "-m", "first")

	sbox := New(artifactConfig(30*time.Second), testlog.HCLogger(t))
	artifact := &structs.TaskArtifact{
		GetterSource: "git::file://" + repo,
		RelativeDest: "local/repo",
	}
	must.NoError(t, sbox.Get(noopTaskEnv(taskDir), artifact))

	b, err := os.ReadFile(filepath.Join(taskDir, "local", "repo", "hello.txt")) //nolint:gosec // G304: a file in the test directory
	must.NoError(t, err)
	must.Eq(t, "hello\n", string(b))
}
