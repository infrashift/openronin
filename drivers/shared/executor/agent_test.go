// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package executor

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/infrashift/openronin/ci"
	cstructs "github.com/infrashift/openronin/client/structs"
	"github.com/infrashift/openronin/client/taskenv"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/plugins/drivers"
	"github.com/shoenig/test/must"
	"github.com/shoenig/test/wait"
)

// TestEnvValue checks the lookup of the task values in the environment.
// Nomad 1.6.1 used strings.TrimLeft, which gave "gent" for the task "Agent".
// On cgroup v2 the executor then made a cgroup for a task that did not
// exist.
func TestEnvValue(t *testing.T) {
	ci.Parallel(t)
	env := []string{
		"PATH=/bin",
		taskenv.TaskName + "=Agent",
		taskenv.AllocID + "=0f6c1a5e-8d49-4f5c-9d39-2a7a1f0c9e11",
		taskenv.CgroupParent + "=nomad.slice",
	}
	must.Eq(t, "Agent", envValue(env, taskenv.TaskName))
	must.Eq(t, "0f6c1a5e-8d49-4f5c-9d39-2a7a1f0c9e11", envValue(env, taskenv.AllocID))
	must.Eq(t, "nomad.slice", envValue(env, taskenv.CgroupParent))
	must.Eq(t, "", envValue(env, "MISSING"))

	cmd := taskCommand(&ExecCommand{Env: env})
	must.Eq(t, "Agent", cmd.TaskName)
	must.Eq(t, "nomad.slice", cmd.CgroupParent)
}

func TestTaskResources(t *testing.T) {
	ci.Parallel(t)
	must.Nil(t, taskResources(nil))
	r := taskResources(&drivers.Resources{
		NomadResources: &structs.AllocatedTaskResources{
			Cpu:    structs.AllocatedCpuResources{CpuShares: 500},
			Memory: structs.AllocatedMemoryResources{MemoryMB: 256, MemoryMaxMB: 512},
		},
		LinuxResources: &drivers.LinuxResources{CpusetCgroupPath: "/sys/fs/cgroup/x"},
	})
	must.Eq(t, "/sys/fs/cgroup/x", r.CpusetCgroupPath)
	must.Eq(t, int64(500), r.Limits.CPUShares)
	must.Eq(t, int64(256), r.Limits.MemoryMB)
	must.Eq(t, int64(512), r.Limits.MemoryMaxMB)
}

// testExecutor starts a helper for a test task, and returns it with the
// command of a task that sleeps.
func testExecutor(t *testing.T) (Executor, *Helper, *ExecCommand) {
	t.Helper()
	dir := t.TempDir()
	exec, h, err := CreateExecutor(testlog.HCLogger(t), &Config{
		LogFile:  filepath.Join(dir, "executor.out"),
		LogLevel: "debug",
	})
	must.NoError(t, err)
	t.Cleanup(h.Kill)
	cmd := &ExecCommand{
		Cmd:     "/bin/sleep",
		Args:    []string{"100"},
		TaskDir: dir,
		Env:     []string{"PATH=/bin:/usr/bin"},
	}
	return exec, h, cmd
}

// TestExecutor_Shutdown_Exit checks that Shutdown stops the task process.
func TestExecutor_Shutdown_Exit(t *testing.T) {
	ci.Parallel(t)
	exec, h, cmd := testExecutor(t)
	ps, err := exec.Launch(cmd)
	must.NoError(t, err)
	must.Positive(t, ps.Pid)

	must.NoError(t, exec.Shutdown("", 0))
	h.Kill()
	must.Wait(t, wait.InitialSuccess(
		wait.BoolFunc(func() bool { return syscall.Kill(ps.Pid, 0) != nil }),
		wait.Timeout(10*time.Second),
		wait.Gap(50*time.Millisecond),
	))
	must.True(t, h.Exited())
}

// TestExecutor_Reattach checks that a second agent finds the helper and the
// task again, as after an agent restart.
func TestExecutor_Reattach(t *testing.T) {
	ci.Parallel(t)
	exec, h, cmd := testExecutor(t)
	cmd.Args = []string{"-c", "sleep 0.5; exit 7"}
	cmd.Cmd = "/bin/sh"
	_, err := exec.Launch(cmd)
	must.NoError(t, err)

	again, h2, err := ReattachToExecutor(h.State(), testlog.HCLogger(t))
	must.NoError(t, err)
	must.Eq(t, h.State(), h2.State())

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ps, err := again.Wait(ctx)
	must.NoError(t, err)
	must.Eq(t, 7, ps.ExitCode)

	_, _, err = ReattachToExecutor(&State{Pid: h.State().Pid}, testlog.HCLogger(t))
	must.ErrorContains(t, err, "not complete")
	_, _, err = ReattachToExecutor(&State{Pid: os.Getpid(), StartTime: 1, Socket: "x"}, testlog.HCLogger(t))
	must.Error(t, err)
}

// TestExecutor_Stats checks that the usage of the helper arrives as the
// client type.
func TestExecutor_Stats(t *testing.T) {
	ci.Parallel(t)
	exec, _, cmd := testExecutor(t)
	_, err := exec.Launch(cmd)
	must.NoError(t, err)
	defer func() { must.NoError(t, exec.Shutdown("SIGKILL", 0)) }()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ch, err := exec.Stats(ctx, 100*time.Millisecond)
	must.NoError(t, err)
	var u *cstructs.TaskResourceUsage
	select {
	case u = <-ch:
	case <-ctx.Done():
		t.Fatal("no stats")
	}
	must.NotNil(t, u)
	must.NotNil(t, u.ResourceUsage)
	must.NotNil(t, u.ResourceUsage.MemoryStats)
	must.Positive(t, u.Timestamp)
}

// TestExecutor_TaskSignals checks that the helper does not pass ignored
// signals to the processes that it starts. A task that ignores SIGINT does
// not stop on the default stop signal. A task that ignores SIGPIPE does not
// stop when its reader goes away.
func TestExecutor_TaskSignals(t *testing.T) {
	ci.Parallel(t)
	exec, _, cmd := testExecutor(t)
	_, err := exec.Launch(cmd)
	must.NoError(t, err)
	defer func() { must.NoError(t, exec.Shutdown("SIGKILL", 0)) }()

	out, code, err := exec.Exec(time.Now().Add(10*time.Second), "/bin/sh", []string{"-c", "grep SigIgn /proc/self/status"})
	must.NoError(t, err)
	must.Zero(t, code)
	fields := strings.Fields(string(out))
	must.SliceLen(t, 2, fields)
	mask, err := strconv.ParseUint(fields[1], 16, 64)
	must.NoError(t, err)
	for _, sig := range []syscall.Signal{syscall.SIGHUP, syscall.SIGINT, syscall.SIGPIPE} {
		must.Zero(t, mask&(1<<(uint(sig)-1)), must.Sprintf("the task ignores %v", sig))
	}
}

// TestExecutor_CommandOnPath checks that the helper finds a command without a
// path, as the executor of Nomad 1.6.1 did. The helper starts with an empty
// environment, so the agent gives it its PATH.
func TestExecutor_CommandOnPath(t *testing.T) {
	ci.Parallel(t)
	exec, _, cmd := testExecutor(t)
	cmd.Cmd = "sh"
	cmd.Args = []string{"-c", "exit 5"}
	_, err := exec.Launch(cmd)
	must.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ps, err := exec.Wait(ctx)
	must.NoError(t, err)
	must.Eq(t, 5, ps.ExitCode)
}
