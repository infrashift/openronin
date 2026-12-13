// SPDX-License-Identifier: MPL-2.0

package template

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hashicorp/consul-template/renderer"
	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/testutil"
)

// writeOutside makes a file outside of the sandbox and returns its path.
func writeOutside(t *testing.T, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "outside.txt")
	must.NoError(t, os.WriteFile(path, []byte(contents), 0o600))
	return path
}

// TestTaskTemplateManager_ParentLinkEscape checks CVE-2024-1329. A directory
// in the target path of a template is a symbolic link to a directory
// outside of the task directory. The render must not write in the directory
// outside, and the template manager must kill the task.
func TestTaskTemplateManager_ParentLinkEscape(t *testing.T) {
	ci.Parallel(t)
	outsideDir := t.TempDir()

	tmpl := &structs.Template{
		EmbeddedTmpl: "rendered",
		DestPath:     "local/dir/my.tmpl",
		ChangeMode:   structs.TemplateChangeModeNoop,
	}
	harness := newTestHarness(t, []*structs.Template{tmpl}, false, false)
	must.NoError(t, os.MkdirAll(filepath.Join(harness.taskDir, "local"), 0o750))
	must.NoError(t, os.Symlink(outsideDir, filepath.Join(harness.taskDir, "local", "dir")))
	harness.start(t)
	defer harness.stop()

	select {
	case <-harness.mockHooks.KillCh:
	case <-harness.mockHooks.UnblockCh:
		t.Fatal("the template rendered through the link")
	case <-time.After(time.Duration(5*testutil.TestMultiplier()) * time.Second):
		t.Fatal("the task was not killed")
	}

	entries, err := os.ReadDir(outsideDir)
	must.NoError(t, err)
	must.SliceEmpty(t, entries)
}

// TestTaskTemplateManager_DestinationLinkEscape checks that the render does not
// write through a symbolic link at the target path to a file outside of the
// task directory. It replaces the link with the rendered file in the task
// directory.
func TestTaskTemplateManager_DestinationLinkEscape(t *testing.T) {
	ci.Parallel(t)
	outside := writeOutside(t, "original")

	file := "my.tmpl"
	tmpl := &structs.Template{
		EmbeddedTmpl: "rendered",
		DestPath:     file,
		ChangeMode:   structs.TemplateChangeModeNoop,
	}
	harness := newTestHarness(t, []*structs.Template{tmpl}, false, false)
	dest := filepath.Join(harness.taskDir, file)
	must.NoError(t, os.Symlink(outside, dest))
	harness.start(t)
	defer harness.stop()

	select {
	case <-harness.mockHooks.UnblockCh:
	case <-time.After(time.Duration(5*testutil.TestMultiplier()) * time.Second):
		t.Fatal("the task did not unblock")
	}

	raw, err := os.ReadFile(outside) //nolint:gosec // G304: the test reads a file in its own temporary directory.
	must.NoError(t, err)
	must.Eq(t, "original", string(raw))

	info, err := os.Lstat(dest)
	must.NoError(t, err)
	must.True(t, info.Mode().IsRegular())
	raw, err = os.ReadFile(dest) //nolint:gosec // G304: the test reads a file in its own temporary directory.
	must.NoError(t, err)
	must.Eq(t, "rendered", string(raw))
}

// newTestSandbox returns a sandbox with a task directory and a shared alloc
// directory.
func newTestSandbox(t *testing.T) (sb *sandboxFS, taskDir, allocDir string) {
	t.Helper()
	taskDir = t.TempDir()
	allocDir = t.TempDir()
	return newSandboxFS(taskDir, allocDir), taskDir, allocDir
}

func TestSandboxFS_Render(t *testing.T) {
	ci.Parallel(t)
	sb, taskDir, allocDir := newTestSandbox(t)

	for _, path := range []string{
		filepath.Join(taskDir, "local", "a.txt"),
		filepath.Join(allocDir, "data", "b.txt"),
	} {
		in := &renderer.RenderInput{Contents: []byte("one"), CreateDestDirs: true, Path: path}
		result, err := sb.Render(in)
		must.NoError(t, err)
		must.True(t, result.DidRender)

		raw, err := os.ReadFile(path) //nolint:gosec // G304: the test reads a file in its own temporary directory.
		must.NoError(t, err)
		must.Eq(t, "one", string(raw))
		info, err := os.Stat(path)
		must.NoError(t, err)
		must.Eq(t, renderer.DefaultFilePerms, info.Mode().Perm())

		// The same contents again do not write the file.
		result, err = sb.Render(in)
		must.NoError(t, err)
		must.False(t, result.DidRender)
		must.True(t, result.WouldRender)
	}
}

func TestSandboxFS_RenderPerms(t *testing.T) {
	ci.Parallel(t)
	sb, taskDir, _ := newTestSandbox(t)
	path := filepath.Join(taskDir, "a.txt")

	_, err := sb.Render(&renderer.RenderInput{Contents: []byte("one"), Path: path, Perms: 0o600})
	must.NoError(t, err)
	info, err := os.Stat(path)
	must.NoError(t, err)
	must.Eq(t, os.FileMode(0o600), info.Mode().Perm())

	// With no mode in the input, the render keeps the mode of the file.
	_, err = sb.Render(&renderer.RenderInput{Contents: []byte("two"), Path: path})
	must.NoError(t, err)
	info, err = os.Stat(path)
	must.NoError(t, err)
	must.Eq(t, os.FileMode(0o600), info.Mode().Perm())
}

// TestSandboxFS_RenderParentLinkEscape checks that a render does not write
// through a parent directory that is a symbolic link to a directory outside
// of the sandbox.
func TestSandboxFS_RenderParentLinkEscape(t *testing.T) {
	ci.Parallel(t)
	sb, taskDir, _ := newTestSandbox(t)
	outsideDir := t.TempDir()
	must.NoError(t, os.Symlink(outsideDir, filepath.Join(taskDir, "local")))

	_, err := sb.Render(&renderer.RenderInput{
		Contents:       []byte("one"),
		CreateDestDirs: true,
		Path:           filepath.Join(taskDir, "local", "a.txt"),
	})
	must.Error(t, err)

	entries, err := os.ReadDir(outsideDir)
	must.NoError(t, err)
	must.SliceEmpty(t, entries)
}

func TestSandboxFS_RenderOutsideRoots(t *testing.T) {
	ci.Parallel(t)
	sb, taskDir, _ := newTestSandbox(t)
	outsideDir := t.TempDir()

	for _, path := range []string{
		filepath.Join(outsideDir, "a.txt"),
		filepath.Join(taskDir, "..", filepath.Base(outsideDir), "a.txt"),
		"a.txt",
	} {
		_, err := sb.Render(&renderer.RenderInput{Contents: []byte("one"), Path: path})
		must.ErrorIs(t, err, errSandboxEscape, must.Sprint(path))
	}
	entries, err := os.ReadDir(outsideDir)
	must.NoError(t, err)
	must.SliceEmpty(t, entries)
}

func TestSandboxFS_NoDirectories(t *testing.T) {
	ci.Parallel(t)
	sb := newSandboxFS("", "")
	path := filepath.Join(t.TempDir(), "a.txt")

	_, err := sb.Render(&renderer.RenderInput{Contents: []byte("one"), Path: path})
	must.ErrorIs(t, err, errSandboxEscape)
	_, err = sb.ReadFile(path)
	must.ErrorIs(t, err, errSandboxEscape)
}

func TestSandboxFS_RenderDry(t *testing.T) {
	ci.Parallel(t)
	sb, taskDir, _ := newTestSandbox(t)
	path := filepath.Join(taskDir, "a.txt")
	var out bytes.Buffer

	result, err := sb.Render(&renderer.RenderInput{
		Contents: []byte("one"), Dry: true, DryStream: &out, Path: path,
	})
	must.NoError(t, err)
	must.True(t, result.WouldRender)
	must.Eq(t, "> "+path+"\none", out.String())
	_, err = os.Stat(path)
	must.ErrorIs(t, err, os.ErrNotExist)
}

func TestSandboxFS_RenderOwnerNames(t *testing.T) {
	ci.Parallel(t)
	sb, taskDir, _ := newTestSandbox(t)

	for _, in := range []*renderer.RenderInput{
		{User: "root"},
		{Group: "wheel"},
		{User: "-2"},
	} {
		in.Contents = []byte("one")
		in.Path = filepath.Join(taskDir, "a.txt")
		_, err := sb.Render(in)
		must.ErrorContains(t, err, "must be a number")
	}
}

// TestSandboxFS_ReadFile checks CVE-2024-1329 for the template source. The
// sandbox must not read a source that is a symbolic link to a file outside of
// the sandbox.
func TestSandboxFS_ReadFile(t *testing.T) {
	ci.Parallel(t)
	sb, taskDir, _ := newTestSandbox(t)
	outside := writeOutside(t, "outside-secret")

	inside := filepath.Join(taskDir, "src.tpl")
	must.NoError(t, os.WriteFile(inside, []byte("{{ \"ok\" }}"), 0o600))
	raw, err := sb.ReadFile(inside)
	must.NoError(t, err)
	must.Eq(t, "{{ \"ok\" }}", string(raw))

	link := filepath.Join(taskDir, "link.tpl")
	must.NoError(t, os.Symlink(outside, link))
	raw, err = sb.ReadFile(link)
	must.Error(t, err)
	must.StrNotContains(t, string(raw), "outside-secret")

	_, err = sb.ReadFile(outside)
	must.ErrorIs(t, err, errSandboxEscape)
}

// TestNewRunnerConfig_Sandbox checks the renderer of the runner configuration.
// With the template sandbox on, it is the sandbox renderer. With the sandbox
// off, it is the renderer of consul-template, which writes through a parent
// directory that is a link.
func TestNewRunnerConfig_Sandbox(t *testing.T) {
	ci.Parallel(t)
	tmpl := &structs.Template{
		EmbeddedTmpl: "rendered",
		DestPath:     "my.tmpl",
		ChangeMode:   structs.TemplateChangeModeNoop,
	}

	for _, disable := range []bool{false, true} {
		harness := newTestHarness(t, []*structs.Template{tmpl}, false, false)
		harness.config.TemplateConfig.DisableSandbox = disable
		cfg := &TaskTemplateManagerConfig{
			ClientConfig: harness.config,
			Templates:    harness.templates,
			TaskDir:      harness.taskDir,
			EnvBuilder:   harness.envBuilder,
		}
		mapping, err := parseTemplateConfigs(cfg)
		must.NoError(t, err)
		conf, err := newRunnerConfig(cfg, mapping)
		must.NoError(t, err)

		outsideDir := t.TempDir()
		must.NoError(t, os.Symlink(outsideDir, filepath.Join(harness.taskDir, "linkdir")))
		dest := filepath.Join(harness.taskDir, "linkdir", "check.txt")
		_, err = conf.RendererFunc(&renderer.RenderInput{Contents: []byte("new"), Path: dest})

		_, statErr := os.Stat(filepath.Join(outsideDir, "check.txt"))
		if disable {
			must.NoError(t, err, must.Sprint("sandbox off"))
			must.NoError(t, statErr, must.Sprint("sandbox off"))
		} else {
			must.Error(t, err, must.Sprint("sandbox on"))
			must.ErrorIs(t, statErr, os.ErrNotExist, must.Sprint("sandbox on"))
		}
	}
}
