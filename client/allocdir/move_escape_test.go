// SPDX-License-Identifier: MPL-2.0

package allocdir

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/shoenig/test/must"
)

// TestAllocDir_Move_Symlinks checks that a sticky disk move does not change
// the mode or the owner of a directory outside the allocation directory
// (CVE-2026-119168). A task of the old allocation can replace its local
// directory or the shared data directory with a symbolic link.
func TestAllocDir_Move_Symlinks(t *testing.T) {
	ci.Parallel(t)

	root := t.TempDir()
	outsideLocal := filepath.Join(root, "outside-local")
	outsideData := filepath.Join(root, "outside-data")
	must.NoError(t, os.Mkdir(outsideLocal, 0o700))
	must.NoError(t, os.Mkdir(outsideData, 0o700))

	task := &structs.Task{Name: "web"}
	prev := NewAllocDir(testlog.HCLogger(t), filepath.Join(root, "prev"), "prev")
	must.NoError(t, prev.Build())
	t.Cleanup(func() { must.NoError(t, prev.Destroy()) })
	prevTask := prev.NewTaskDir(task.Name)
	must.NoError(t, prevTask.Build(false, nil))

	// The task replaces its directories with symbolic links.
	must.NoError(t, os.RemoveAll(prevTask.LocalDir))
	must.NoError(t, os.Symlink(outsideLocal, prevTask.LocalDir))
	prevData := filepath.Join(prev.SharedDir, SharedDataDir)
	must.NoError(t, os.RemoveAll(prevData))
	must.NoError(t, os.Symlink(outsideData, prevData))

	next := NewAllocDir(testlog.HCLogger(t), filepath.Join(root, "next"), "next")
	must.NoError(t, next.Build())
	t.Cleanup(func() { must.NoError(t, next.Destroy()) })
	nextTask := next.NewTaskDir(task.Name)

	// The move must fail. Then the client builds the task directory, and
	// it can build the allocation directory again after a restart. Both
	// builds must not change the directories outside.
	must.Error(t, next.Move(prev, []*structs.Task{task}))
	must.NoError(t, nextTask.Build(false, nil))
	must.NoError(t, next.Build())

	for _, dir := range []string{outsideLocal, outsideData} {
		info, err := os.Stat(dir)
		must.NoError(t, err)
		must.Eq(t, os.FileMode(0o700), info.Mode().Perm(), must.Sprintf("the mode of %s changed", dir))
	}
}
