// SPDX-License-Identifier: MPL-2.0

package firecracker

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client/lib/cgutil"
	"github.com/infrashift/openronin/client/taskenv"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/plugins/drivers"
	"github.com/shoenig/test/must"
	"golang.org/x/sys/unix"
)

func TestNewVMConfig(t *testing.T) {
	ci.Parallel(t)
	task := &TaskConfig{
		Kernel: "k", Initrd: "i", BootArgs: "cuix.job=0", VCPUs: 2,
		Drives: []DriveConfig{{Path: "/d/a"}, {Path: "/d/b", Writable: true}},
	}
	b, err := json.Marshal(newVMConfig(task, []*drive{{Name: "d0"}, {Name: "d1", Writable: true}}, 944))
	must.NoError(t, err)
	must.Eq(t, `{"boot-source":{"kernel_image_path":"/vmlinux","initrd_path":"/initrd",`+
		`"boot_args":"console=ttyS0 reboot=k panic=-1 pci=off cuix.job=0"},`+
		`"drives":[{"drive_id":"d0","path_on_host":"/d0","is_root_device":false,"is_read_only":true},`+
		`{"drive_id":"d1","path_on_host":"/d1","is_root_device":false,"is_read_only":false}],`+
		`"machine-config":{"vcpu_count":2,"mem_size_mib":944,"smt":false}}`, string(b))
}

func TestJailerArgs(t *testing.T) {
	ci.Parallel(t)
	id := jailID("alloc/task/1")
	args := jailerArgs("/usr/local/bin/firecracker", "/base", &record{ID: id, UID: 70005})
	must.Eq(t, []string{
		"--id", id, "--exec-file", "/usr/local/bin/firecracker", "--uid", "70005", "--gid", "70005",
		"--chroot-base-dir", "/base/jails", "--netns", "/var/run/netns/fc-" + id, "--cgroup-version", "2",
		"--", "--no-api", "--config-file", "/vm.json", "--level", "Error",
	}, args)
	must.False(t, slices.Contains(args, "--no-seccomp"))
}

// TestVMCommand_TaskDir checks that the executor does not look for the jailer
// in the task directory, where a task can put its own program.
func TestVMCommand_TaskDir(t *testing.T) {
	ci.Parallel(t)
	cfg := hostileEnvTask()
	c := vmCommand(cfg, cgutil.CgroupRoot+"/p.slice/a.vm.scope", "/usr/local/bin/jailer", nil, "/base/vms/1")
	must.Eq(t, "/base/vms/1", c.TaskDir)
	must.True(t, c.HostCommand)
	must.True(t, c.BasicProcessCgroup)
	must.Eq(t, []string{"RONIN_ALLOC_ID=a", "RONIN_TASK_NAME=vm", "RONIN_PARENT_CGROUP=/p.slice"}, c.Env)
}

// hostileEnvTask returns a task whose job set the variables of the client.
func hostileEnvTask() *drivers.TaskConfig {
	return &drivers.TaskConfig{
		Name: "vm", AllocID: "a", AllocDir: "/alloc",
		Env: map[string]string{
			taskenv.AllocID: "x", taskenv.TaskName: "/../../init", taskenv.CgroupParent: "../../../volume",
			"LD_PRELOAD": "local/p.so",
		},
		Resources: &drivers.Resources{LinuxResources: &drivers.LinuxResources{
			CpusetCgroupPath: cgutil.CgroupRoot + "/p.slice/a.vm.scope",
		}},
	}
}

func TestCgroupPath(t *testing.T) {
	ci.Parallel(t)
	cfg := hostileEnvTask()
	path, err := cgroupPath(cfg)
	must.NoError(t, err)
	must.Eq(t, cgutil.CgroupRoot+"/p.slice/a.vm.scope", path)
	for _, bad := range []string{
		"", "a.vm.scope", "/srv/volume/a.vm.scope", cgutil.CgroupRoot + "/p.slice/b.vm.scope",
		cgutil.CgroupRoot + "/../../srv/a.vm.scope", cgutil.CgroupRoot + "x/a.vm.scope",
	} {
		cfg.Resources.LinuxResources.CpusetCgroupPath = bad
		_, err = cgroupPath(cfg)
		must.ErrorContains(t, err, "not the cgroup of the task", must.Sprint(bad))
	}
	cfg.Resources.LinuxResources = nil
	_, err = cgroupPath(cfg)
	must.ErrorContains(t, err, "no cgroup")
}

// TestWriteLimit checks that root changes only a file that is there.
func TestWriteLimit(t *testing.T) {
	ci.Parallel(t)
	dir := t.TempDir()
	victim, link := filepath.Join(dir, "victim"), filepath.Join(dir, "memory.max")
	must.NoError(t, os.WriteFile(victim, []byte("data"), 0o600))
	must.NoError(t, os.Symlink(victim, link))
	must.ErrorIs(t, writeLimit(link, "1"), unix.ELOOP)
	must.ErrorIs(t, writeLimit(filepath.Join(dir, "pids.max"), "1"), os.ErrNotExist)
	b, err := os.ReadFile(victim) //nolint:gosec // G304: a file in the test directory.
	must.NoError(t, err)
	must.Eq(t, "data", string(b))
}

func TestLimitCgroup(t *testing.T) {
	ci.Parallel(t)
	dir := t.TempDir()
	res := &drivers.Resources{NomadResources: &structs.AllocatedTaskResources{
		Memory: structs.AllocatedMemoryResources{MemoryMB: 1024, MemoryMaxMB: 2048},
	}}
	for _, name := range []string{"memory.max", "pids.max", "cpu.weight"} {
		must.NoError(t, os.WriteFile(filepath.Join(dir, name), nil, 0o600))
	}
	must.NoError(t, limitCgroup(dir, res))
	b, err := os.ReadFile(filepath.Join(dir, "memory.max")) //nolint:gosec // G304: a file in the test directory.
	must.NoError(t, err)
	must.Eq(t, strconv.Itoa(2048<<20), string(b))
	must.Error(t, limitCgroup(filepath.Join(dir, "missing"), res))
}

func TestCheckTrusted(t *testing.T) {
	ci.Parallel(t)
	// The directory for temporary files is open for all users.
	path := filepath.Join(t.TempDir(), "vmlinux")
	must.NoError(t, os.WriteFile(path, []byte("x"), 0o600))
	must.ErrorContains(t, checkTrusted(path), "can change")
	must.Error(t, checkTrusted("/does/not/exist"))
}

func TestStatusHasUser(t *testing.T) {
	ci.Parallel(t)
	const running = "Name:\tUid: 70001\nState:\tS (sleeping)\nUid:\t70000\t70000\t70000\t70000\n"
	must.True(t, statusHasUser([]byte(running), 70000))
	must.False(t, statusHasUser([]byte(running), 70001)) // Only in the name.
	must.False(t, statusHasUser([]byte(running), 7000))
	must.True(t, statusHasUser([]byte("State:\tR\nUid:\t0\t0\t70000\t0\n"), 70000))
	const zombie = "State:\tZ (zombie)\nUid:\t70000\t70000\t70000\t70000\nThreads:\t"
	must.False(t, statusHasUser([]byte(zombie+"1\n"), 70000))
	// The first thread stopped, but a different thread runs.
	must.True(t, statusHasUser([]byte(zombie+"2\n"), 70000))
	must.False(t, statusHasUser(nil, 70000))
}

// TestStore_Records checks the state on the disk without root.
func TestStore_Records(t *testing.T) {
	ci.Parallel(t)
	cfg := validConfig()
	cfg.ChrootBase = filepath.Join(t.TempDir(), "fc")
	cfg.UIDMin, cfg.UIDMax = 190000, 190002
	s := newStore(cfg, testlog.Logger(t))
	list, err := s.records()
	must.NoError(t, err)
	must.SliceEmpty(t, list)

	ids := map[int]bool{}
	for _, task := range []string{"a", "b", "c"} {
		r, cerr := s.create(task, "firecracker", nil)
		must.NoError(t, cerr)
		ids[r.UID] = true
		must.Eq(t, filepath.Join(cfg.ChrootBase, "jails", "firecracker", r.ID, "root"), r.root())
	}
	must.MapLen(t, 3, ids) // Each VM has its own user.
	_, err = s.create("d", "firecracker", nil)
	must.ErrorContains(t, err, "no free user ID")
	_, err = s.create("a", "firecracker", nil)
	must.ErrorContains(t, err, "not released")

	must.NoError(t, s.release(jailID("b")))
	must.NoError(t, s.release(jailID("b"))) // The second call does no harm.
	_, err = s.create("d", "firecracker", nil)
	must.NoError(t, err)

	// A record that is not readable stops the selection of a user ID.
	must.NoError(t, s.release(jailID("a")))
	must.NoError(t, os.WriteFile(filepath.Join(s.dir(jailID("c")), recordFile), []byte("{"), 0o600))
	_, err = s.create("a", "firecracker", nil)
	must.Error(t, err)

	// Other users cannot read the records.
	must.NoError(t, os.Chmod(cfg.ChrootBase, 0o755)) //nolint:gosec // G302: the test makes a wrong mode.
	must.ErrorContains(t, s.prepare(), "0700")
}

func TestStartTask_Disabled(t *testing.T) {
	ci.Parallel(t)
	d := NewDriver(t.Context(), testlog.Logger(t))
	_, _, err := d.StartTask(taskWithMemory(1024))
	must.ErrorIs(t, err, errDisabled)
	ch, err := d.Fingerprint(t.Context())
	must.NoError(t, err)
	must.Eq(t, drivers.HealthStateUndetected, (<-ch).Health)
	must.ErrorIs(t, d.DestroyTask("x", true), drivers.ErrTaskNotFound)
}
