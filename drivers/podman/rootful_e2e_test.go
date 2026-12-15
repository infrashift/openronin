// SPDX-License-Identifier: MPL-2.0

//go:build podman_e2e

package podman

// This file has the root checks of ADR-0024 for the driver. The normal test
// run does not build it. Use scripts/podman-e2e-prepare.sh, then run
// scripts/podman-e2e-run.sh as root. The run script gives the tests their own
// Podman service, storage and ID ranges.
//
// Environment:
//
//	RONIN_E2E_BUSYBOX  the busybox image in the storage of the Podman service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/helper/uuid"
	"github.com/infrashift/openronin/plugins/drivers"
	dtestutil "github.com/infrashift/openronin/plugins/drivers/testutils"
)

const (
	// e2eTaskTimeout is the longest time of a short task.
	e2eTaskTimeout = 60 * time.Second

	// e2eVolumePath is the path of the host volume in the container.
	e2eVolumePath = "/volume"

	// e2ePlainPath is the path of the bind without ID mapping.
	e2ePlainPath = "/plain"
)

// idRange is a line of /proc/<pid>/uid_map.
type idRange struct {
	inside, outside, size int
}

// e2eTask is a task with its alloc directory.
type e2eTask struct {
	harness *dtestutil.DriverHarness
	cfg     *drivers.TaskConfig
	volume  string
}

// newE2ETask makes a task that runs script with the shell. The task has the
// default user namespace and a host volume.
func newE2ETask(t *testing.T, user, script string) *e2eTask {
	t.Helper()
	image := os.Getenv("RONIN_E2E_BUSYBOX")
	must.NotEq(t, "", image, must.Sprint("set RONIN_E2E_BUSYBOX"))
	volume, plain := t.TempDir(), t.TempDir()
	must.NoError(t, os.WriteFile(filepath.Join(plain, "root-only"), []byte("host\n"), 0o600))

	driverCfg := newTaskConfig(image, []string{"sh", "-c", script})
	driverCfg.Volumes = []string{plain + ":" + e2ePlainPath}
	task := &drivers.TaskConfig{
		ID:        uuid.Generate(),
		Name:      "userns",
		AllocID:   uuid.Generate(),
		User:      user,
		Resources: createBasicResources(),
		Mounts:    []*drivers.MountConfig{{TaskPath: e2eVolumePath, HostPath: volume}},
	}
	must.NoError(t, task.EncodeConcreteDriverConfig(&driverCfg))

	h := podmanDriverHarness(t, nil)
	// The default agent configuration does not permit privileged tasks.
	getPodmanDriver(t, h).config.AllowPrivileged = false
	t.Cleanup(h.MkAllocDir(task, true))
	return &e2eTask{harness: h, cfg: task, volume: volume}
}

// start starts the task and destroys it at the end of the test.
func (e *e2eTask) start(t *testing.T) {
	t.Helper()
	_, _, err := e.harness.StartTask(e.cfg)
	must.NoError(t, err)
	t.Cleanup(func() {
		if derr := e.harness.DestroyTask(e.cfg.ID, true); derr != nil {
			t.Logf("destroy the task: %v", derr)
		}
	})
}

// run starts the task and waits until it completes. The exit code must be 0.
func (e *e2eTask) run(t *testing.T) {
	t.Helper()
	e.start(t)
	ctx, cancel := context.WithTimeout(t.Context(), e2eTaskTimeout)
	defer cancel()
	ch, err := e.harness.WaitTask(ctx, e.cfg.ID)
	must.NoError(t, err)
	select {
	case res := <-ch:
		must.True(t, res.Successful(), must.Sprintf("task result %+v, log:\n%s", res, e.log()))
	case <-ctx.Done():
		t.Fatalf("the task did not complete, log:\n%s", e.log())
	}
}

// log returns the output of the task.
func (e *e2eTask) log() string {
	var b strings.Builder
	for _, kind := range [...]string{"stdout", "stderr"} {
		name := filepath.Join(e.cfg.TaskDir().SharedAllocDir, "logs", e.cfg.Name+"."+kind+".0")
		text, err := os.ReadFile(name) //nolint:gosec // G304: a log file in the test directory.
		fmt.Fprintf(&b, "%s: %s (read error: %v)\n", kind, text, err)
	}
	return b.String()
}

// uidMap returns the first range of the user namespace of the task, as the
// host sees it.
func (e *e2eTask) uidMap(t *testing.T) (pid int, r idRange) {
	t.Helper()
	data, err := getPodmanDriver(t, e.harness).podman.ContainerInspect(t.Context(), BuildContainerName(e.cfg))
	must.NoError(t, err)
	must.Positive(t, data.State.Pid)
	text, err := os.ReadFile(fmt.Sprintf("/proc/%d/uid_map", data.State.Pid))
	must.NoError(t, err)
	return data.State.Pid, parseIDRange(t, string(text))
}

// parseIDRange parses the first line of a uid_map file.
func parseIDRange(t *testing.T, text string) idRange {
	t.Helper()
	f := strings.Fields(text)
	must.GreaterEq(t, 3, len(f), must.Sprintf("uid_map: %q", text))
	var n [3]int
	for i := range n {
		v, err := strconv.Atoi(f[i])
		must.NoError(t, err)
		n[i] = v
	}
	return idRange{inside: n[0], outside: n[1], size: n[2]}
}

// hostOwner returns the user and the group of path on the host.
func hostOwner(t *testing.T, path string) (uid, gid int) {
	t.Helper()
	info, err := os.Lstat(path)
	must.NoError(t, err)
	st, ok := info.Sys().(*syscall.Stat_t)
	must.True(t, ok)
	return int(st.Uid), int(st.Gid)
}

// TestRootfulE2E_IDMappedBinds checks the binds of a task in an automatic user
// namespace. The task reads and writes the files of its directories and of its
// host volume with the correct owner. It cannot read a file of the host root
// user through a bind without ID mapping.
func TestRootfulE2E_IDMappedBinds(t *testing.T) {
	cases := []struct {
		name string
		user string
		id   int
	}{
		{name: "root", user: "", id: 0},
		{name: "user", user: "1234:1234", id: 1234},
	}
	const script = `set -eu
for d in /alloc/data /local /secrets /volume; do
  test "$(cat $d/in)" = "input"
  test "$(stat -c %u:%g $d/in)" = "$(id -u):$(id -g)"
  echo output > $d/out
done
if cat /plain/root-only; then echo "read a file of the host root" >&2; exit 9; fi
cat /proc/self/uid_map > /alloc/data/uid_map
`
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newE2ETask(t, tc.user, script)
			td := e.cfg.TaskDir()
			dirs := []string{filepath.Join(td.SharedAllocDir, "data"), td.LocalDir, td.SecretsDir, e.volume}
			for _, dir := range dirs {
				in := filepath.Join(dir, "in")
				must.NoError(t, os.WriteFile(in, []byte("input\n"), 0o600))
				must.NoError(t, os.Chown(in, tc.id, tc.id))
				must.NoError(t, os.Chown(dir, tc.id, tc.id))
			}
			e.run(t)
			for _, dir := range dirs {
				uid, gid := hostOwner(t, filepath.Join(dir, "out"))
				must.Eq(t, tc.id, uid, must.Sprintf("owner of %s/out", dir))
				must.Eq(t, tc.id, gid, must.Sprintf("group of %s/out", dir))
			}
			text, err := os.ReadFile(filepath.Join(dirs[0], "uid_map"))
			must.NoError(t, err)
			r := parseIDRange(t, string(text))
			t.Logf("uid_map in the container: %+v", r)
			must.Eq(t, 0, r.inside)
			must.Positive(t, r.outside, must.Sprint("root in the container is root on the host"))
		})
	}
}

// TestRootfulE2E_SeparateRanges checks that two tasks get different ID
// ranges, and that root in each container has no privilege on the host.
func TestRootfulE2E_SeparateRanges(t *testing.T) {
	var ranges [2]idRange
	for i := range ranges {
		e := newE2ETask(t, "", "exec sleep 300")
		e.start(t)
		pid, r := e.uidMap(t)
		uid, _ := hostOwner(t, fmt.Sprintf("/proc/%d", pid))
		t.Logf("task %d: process %d, host user %d, range %+v", i, pid, uid, r)
		must.Positive(t, r.outside)
		must.Eq(t, r.outside, uid, must.Sprint("the host user of root in the container"))
		ranges[i] = r
	}
	a, b := ranges[0], ranges[1]
	must.True(t, a.outside+a.size <= b.outside || b.outside+b.size <= a.outside,
		must.Sprintf("the ranges overlap: %+v and %+v", a, b))
}
