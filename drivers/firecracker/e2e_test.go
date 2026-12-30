// SPDX-License-Identifier: MPL-2.0

//go:build firecracker_e2e

package firecracker

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client/lib/cgutil"
	"github.com/infrashift/openronin/client/taskenv"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/infrashift/openronin/helper/uuid"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/plugins/base"
	"github.com/infrashift/openronin/plugins/drivers"
	dtestutil "github.com/infrashift/openronin/plugins/drivers/testutils"
	"github.com/shoenig/test/must"
	"golang.org/x/sys/unix"
)

// These tests start real VMs. They need root, /dev/kvm and the files of
// scripts/firecracker-e2e.sh in RONIN_FIRECRACKER_E2E_DIR.

const (
	volumeUser = 2001
	guestText  = "written by the guest"
	parent     = "testing.slice"
	startLimit = 60 * time.Second
)

// host is a driver with its directories.
type host struct {
	t      *testing.T
	conf   *Config
	volume string
	driver *Driver
	stop   context.CancelFunc
}

func newHost(t *testing.T) *host {
	ci.SkipTestWithoutRootAccess(t)
	files := os.Getenv("RONIN_FIRECRACKER_E2E_DIR")
	must.NotEq(t, "", files, must.Sprint("run scripts/firecracker-e2e.sh"))
	// All users can write to /tmp, so the driver does not trust it.
	dir, err := os.MkdirTemp("/var/lib", "fc-e2e-")
	must.NoError(t, err)
	must.NoError(t, os.Chmod(dir, 0o755))
	h := &host{t: t, volume: filepath.Join(dir, "volume"), conf: &Config{
		Enabled: true, Firecracker: filepath.Join(files, "firecracker"), Jailer: filepath.Join(files, "jailer"),
		ImageDir: files, ChrootBase: filepath.Join(dir, "fc"), UIDMin: defaultUIDMin, UIDMax: defaultUIDMax,
	}}
	must.NoError(t, os.Mkdir(h.volume, 0o755))
	must.NoError(t, os.Chown(h.volume, volumeUser, volumeUser))
	h.agent()
	t.Cleanup(func() {
		h.stop()
		if t.Failed() {
			h.removeAll() // The next test must not find these VMs.
		}
		h.clean()
		must.NoError(t, os.RemoveAll(dir))
	})
	return h
}

// agent starts a new driver, as a start of the agent does.
func (h *host) agent() {
	if h.stop != nil {
		h.stop()
	}
	ctx, stop := context.WithCancel(context.Background())
	h.stop = stop
	d, ok := NewDriver(ctx, testlog.Logger(h.t)).(*Driver)
	must.True(h.t, ok)
	var b []byte
	must.NoError(h.t, base.MsgPackEncode(&b, h.conf))
	must.NoError(h.t, d.SetConfig(&base.Config{PluginConfig: b}))
	h.driver = d
}

// removeAll removes the VMs of a failed test.
func (h *host) removeAll() {
	list, err := h.driver.store.records()
	must.NoError(h.t, err)
	for _, r := range list {
		must.NoError(h.t, h.driver.removeLost(h.driver.store, r.ID))
	}
}

// clean checks that nothing of a VM is on the host.
func (h *host) clean() {
	h.t.Helper()
	list, err := h.driver.store.records()
	must.NoError(h.t, err)
	must.SliceEmpty(h.t, list)
	for _, pattern := range []string{
		h.conf.ChrootBase + "/vms/*", h.conf.ChrootBase + "/jails/*/*", "/var/run/netns/" + netNSPrefix + "*",
	} {
		left, err := filepath.Glob(pattern)
		must.NoError(h.t, err)
		must.SliceEmpty(h.t, left, must.Sprint(pattern))
	}
	for uid := h.conf.UIDMin; uid < h.conf.UIDMin+20; uid++ {
		pids, err := pidsOf(uid)
		must.NoError(h.t, err)
		must.SliceEmpty(h.t, pids)
	}
}

// disk makes a drive of the volume user.
func (h *host) disk(name string, mode os.FileMode) string {
	h.t.Helper()
	path := filepath.Join(h.volume, name)
	must.NoError(h.t, os.WriteFile(path, make([]byte, 1<<20), 0o600))
	must.NoError(h.t, os.Chown(path, volumeUser, volumeUser))
	must.NoError(h.t, os.Chmod(path, mode))
	return path
}

// owned checks the owner, the mode and the links of a drive.
func (h *host) owned(path string, uid uint32, mode uint32) {
	h.t.Helper()
	var st unix.Stat_t
	must.NoError(h.t, unix.Stat(path, &st))
	must.Eq(h.t, uid, st.Uid)
	must.Eq(h.t, uid, st.Gid)
	must.Eq(h.t, mode, st.Mode&0o7777)
	must.Eq(h.t, 1, st.Nlink)
}

// written returns true when the guest wrote to the drive.
func (h *host) written(path string) bool {
	h.t.Helper()
	b, err := os.ReadFile(path)
	must.NoError(h.t, err)
	return strings.HasPrefix(string(b), guestText)
}

// task makes the task configuration and the cgroup, as the client does.
func (h *host) task(do string, drives ...DriveConfig) *drivers.TaskConfig {
	h.t.Helper()
	id := uuid.Generate()
	cfg := &drivers.TaskConfig{
		ID: id + "/vm/1", AllocID: id, Name: "vm",
		Env: map[string]string{taskenv.AllocID: id, taskenv.TaskName: "vm", taskenv.CgroupParent: parent},
		Resources: &drivers.Resources{NomadResources: &structs.AllocatedTaskResources{
			Memory: structs.AllocatedMemoryResources{MemoryMB: 256},
			Cpu:    structs.AllocatedCpuResources{CpuShares: 500},
		}, LinuxResources: &drivers.LinuxResources{
			CpusetCgroupPath: filepath.Join(cgutil.CgroupRoot, parent, cgutil.CgroupScope(id, "vm")),
		}},
		Mounts: []*drivers.MountConfig{{TaskPath: "/disks", HostPath: h.volume}},
	}
	must.NoError(h.t, cfg.EncodeConcreteDriverConfig(&TaskConfig{
		Kernel: "vmlinux", Initrd: "initrd.cpio", BootArgs: "quiet test.do=" + do, VCPUs: 1, Drives: drives,
	}))
	harness := dtestutil.NewDriverHarness(h.t, h.driver)
	h.t.Cleanup(harness.MkAllocDir(cfg, true))
	h.t.Cleanup(harness.Kill)
	// The client turns the controllers on. The harness does not.
	for _, dir := range []string{cgutil.CgroupRoot, filepath.Join(cgutil.CgroupRoot, parent)} {
		must.NoError(h.t, os.WriteFile(filepath.Join(dir, "cgroup.subtree_control"), []byte("+memory +pids +cpu"), 0o600))
	}
	return cfg
}

func (h *host) start(cfg *drivers.TaskConfig) *drivers.TaskHandle {
	h.t.Helper()
	handle, network, err := h.driver.StartTask(cfg)
	must.NoError(h.t, err)
	must.Nil(h.t, network)
	return handle
}

func (h *host) wait(id string) *drivers.ExitResult {
	h.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), startLimit)
	defer cancel()
	ch, err := h.driver.WaitTask(ctx, id)
	must.NoError(h.t, err)
	r, ok := <-ch
	must.True(h.t, ok, must.Sprint("the VM did not stop"))
	return r
}

// log returns the console of the VM after it has the text.
func (h *host) log(cfg *drivers.TaskConfig, text string) string {
	h.t.Helper()
	path := filepath.Join(cfg.TaskDir().LogDir, "vm.stdout.0")
	var b []byte
	for end := time.Now().Add(startLimit); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		b, _ = os.ReadFile(path)
		if strings.Contains(string(b), text) {
			return string(b)
		}
	}
	h.t.Fatalf("no %q in the console of the VM: %s", text, b)
	return ""
}

func TestE2E_Life(t *testing.T) {
	h := newHost(t)
	image, result := h.disk("image", 0o644), h.disk("result", 0o640)
	cfg := h.task("exit", DriveConfig{Path: "/disks/image"}, DriveConfig{Path: "/disks/result", Writable: true})
	h.start(cfg)
	r := h.wait(cfg.ID)
	must.NoError(t, r.Err)
	must.Eq(t, 0, r.ExitCode)
	// The result is ready, so the owner must be back before DestroyTask.
	h.owned(result, volumeUser, 0o640)
	h.owned(image, volumeUser, 0o644)
	must.True(t, h.written(result))
	must.False(t, h.written(image))

	console := h.log(cfg, "GUEST-READY")
	must.StrContains(t, console, "DRIVE /dev/vda write=false")
	must.StrContains(t, console, "DRIVE /dev/vdb write=true")
	must.Eq(t, 1, strings.Count(console, "LINK "), must.Sprint("the VM must have only the loopback interface"))
	must.StrNotContains(t, console, "GUEST-ERROR")
	must.NoError(t, h.driver.DestroyTask(cfg.ID, false))
	h.clean()
}

// TestE2E_Isolation examines the process of a VM from the host.
func TestE2E_Isolation(t *testing.T) {
	h := newHost(t)
	disk := h.disk("d", 0o600)
	cfg := h.task("sleep", DriveConfig{Path: "/disks/d", Writable: true})
	h.start(cfg)
	h.log(cfg, "GUEST-READY")
	status, err := h.driver.InspectTask(cfg.ID)
	must.NoError(t, err)
	proc := filepath.Join("/proc", status.DriverAttributes["pid"])

	b, err := os.ReadFile(filepath.Join(proc, "status"))
	must.NoError(t, err)
	uid := strconv.Itoa(defaultUIDMin)
	for _, want := range []string{
		"Name:\tfirecracker", fmt.Sprintf("Uid:\t%[1]s\t%[1]s\t%[1]s\t%[1]s", uid),
		fmt.Sprintf("Gid:\t%[1]s\t%[1]s\t%[1]s\t%[1]s", uid),
		"CapPrm:\t0000000000000000", "CapEff:\t0000000000000000", "NoNewPrivs:\t1", "Seccomp:\t2",
	} {
		must.StrContains(t, string(b), want)
	}
	for _, line := range strings.Split(string(b), "\n") {
		if groups, ok := strings.CutPrefix(line, "Groups:"); ok {
			must.Eq(t, "", strings.TrimSpace(groups))
		}
	}
	names, err := os.ReadDir(filepath.Join(proc, "root"))
	must.NoError(t, err)
	got := map[string]bool{}
	for _, n := range names {
		got[n.Name()] = true
	}
	must.Eq(t, map[string]bool{
		"d0": true, "dev": true, "firecracker": true, "firecracker.pid": true, "initrd": true, "run": true,
		"vm.json": true, "vmlinux": true,
	}, got)
	links, err := exec.Command("nsenter", "-t", status.DriverAttributes["pid"], "-n", "ip", "-o", "link").Output()
	must.NoError(t, err)
	must.Eq(t, 1, strings.Count(string(links), "\n"))
	must.StrNotContains(t, string(links), "state UP")

	path, err := cgroupPath(cfg)
	must.NoError(t, err)
	limit, err := os.ReadFile(filepath.Join(path, "memory.max"))
	must.NoError(t, err)
	must.Eq(t, strconv.Itoa(256<<20), strings.TrimSpace(string(limit)))
	member, err := os.ReadFile(filepath.Join(proc, "cgroup"))
	must.NoError(t, err)
	must.StrContains(t, string(member), cgutil.CgroupScope(cfg.AllocID, "vm"))

	// The volume owner cannot open the drive again while the VM has it.
	err = exec.Command("setpriv", "--reuid=2001", "--regid=2001", "--clear-groups", "head", "-c1", disk).Run()
	must.Error(t, err)
	must.ErrorContains(t, h.driver.DestroyTask(cfg.ID, false), "runs")
	must.NoError(t, h.driver.StopTask(cfg.ID, time.Minute, "SIGTERM"))
	must.Eq(t, 137, h.wait(cfg.ID).ExitCode)
	h.owned(disk, volumeUser, 0o600)
	must.NoError(t, h.driver.DestroyTask(cfg.ID, false))
	h.clean()
}

// TestE2E_ManyVMs starts VMs at the same time, two of them with one image.
func TestE2E_ManyVMs(t *testing.T) {
	h := newHost(t)
	h.disk("image", 0o644)
	const count = 4
	tasks := make([]*drivers.TaskConfig, 0, count)
	for i := range count {
		name := "r" + strconv.Itoa(i)
		h.disk(name, 0o600)
		tasks = append(tasks, h.task("sleep", DriveConfig{Path: "/disks/image"}, DriveConfig{Path: "/disks/" + name, Writable: true}))
	}
	errs := make(chan error, count)
	for _, cfg := range tasks {
		go func() {
			_, _, err := h.driver.StartTask(cfg)
			errs <- err
		}()
	}
	for range count {
		must.NoError(t, <-errs)
	}
	list, err := h.driver.store.records()
	must.NoError(t, err)
	users := map[int]bool{}
	for _, r := range list {
		users[r.UID] = true
	}
	must.MapLen(t, count, users)

	// A second VM cannot get a drive that a VM has.
	second := h.task("exit", DriveConfig{Path: "/disks/r0", Writable: true})
	_, _, err = h.driver.StartTask(second)
	must.ErrorContains(t, err, "hard link")
	for i, cfg := range tasks {
		h.log(cfg, "GUEST-READY")
		must.NoError(t, h.driver.DestroyTask(cfg.ID, true))
		h.owned(filepath.Join(h.volume, "r"+strconv.Itoa(i)), volumeUser, 0o600)
	}
	h.owned(filepath.Join(h.volume, "image"), volumeUser, 0o644)
	h.clean()
}

// TestE2E_AgentRestart finds a VM again with a new driver.
func TestE2E_AgentRestart(t *testing.T) {
	h := newHost(t)
	disk := h.disk("d", 0o600)
	cfg := h.task("sleep", DriveConfig{Path: "/disks/d", Writable: true})
	handle := h.start(cfg)
	h.log(cfg, "GUEST-READY")
	h.agent()
	must.NoError(t, h.driver.RecoverTask(handle))
	must.NoError(t, h.driver.RecoverTask(handle)) // The second call does nothing.
	h.driver.reap(time.Now().Add(time.Hour))
	status, err := h.driver.InspectTask(cfg.ID)
	must.NoError(t, err)
	must.Eq(t, drivers.TaskStateRunning, status.State)
	must.NoError(t, h.driver.StopTask(cfg.ID, 0, ""))
	must.Eq(t, 137, h.wait(cfg.ID).ExitCode)
	h.owned(disk, volumeUser, 0o600)
	must.NoError(t, h.driver.DestroyTask(cfg.ID, true))
	h.clean()
}

// TestE2E_LostState removes VMs that a new driver does not know: with
// DestroyTask, as after an error of RecoverTask, and with the reaper.
func TestE2E_LostState(t *testing.T) {
	for _, how := range []string{"destroy", "reap", "dead helper"} {
		t.Run(how, func(t *testing.T) {
			h := newHost(t)
			disk := h.disk("d", 0o600)
			cfg := h.task("sleep", DriveConfig{Path: "/disks/d", Writable: true})
			h.start(cfg)
			h.log(cfg, "GUEST-READY")
			r, err := h.driver.store.read(jailID(cfg.ID))
			must.NoError(t, err)
			h.agent()
			switch how {
			case "dead helper":
				must.NoError(t, syscall.Kill(r.Executor.Pid, syscall.SIGKILL))
				must.ErrorIs(t, h.driver.DestroyTask(cfg.ID, true), drivers.ErrTaskNotFound)
			case "destroy":
				must.ErrorIs(t, h.driver.DestroyTask(cfg.ID, true), drivers.ErrTaskNotFound)
			default:
				h.driver.reap(time.Now().Add(-time.Hour)) // The VM is too new.
				_, err := h.driver.store.read(r.ID)
				must.NoError(t, err)
				h.driver.reap(time.Now().Add(time.Hour))
			}
			h.owned(disk, volumeUser, 0o600)
			h.clean()
			must.ErrorIs(t, syscall.Kill(r.Executor.Pid, 0), syscall.ESRCH)
		})
	}
}

// TestE2E_CrashDuringStart starts a task again after the agent stopped before
// the client had the handle. The first VM must not keep the drive.
func TestE2E_CrashDuringStart(t *testing.T) {
	h := newHost(t)
	disk := h.disk("d", 0o600)
	drive := DriveConfig{Path: "/disks/d", Writable: true}
	first := h.task("sleep", drive)
	h.start(first)
	h.log(first, "GUEST-READY")
	h.agent()

	other := h.task("exit", drive)
	_, _, err := h.driver.StartTask(other)
	must.ErrorContains(t, err, "hard link", must.Sprint("a different task cannot stop the VM"))

	second := h.task("exit", drive)
	second.AllocID = first.AllocID
	second.ID = first.AllocID + "/vm/2"
	second.Resources.LinuxResources.CpusetCgroupPath = first.Resources.LinuxResources.CpusetCgroupPath
	must.NoError(t, os.MkdirAll(second.Resources.LinuxResources.CpusetCgroupPath, 0o755))
	h.start(second)
	must.Eq(t, 0, h.wait(second.ID).ExitCode)
	h.owned(disk, volumeUser, 0o600)
	must.NoError(t, h.driver.DestroyTask(second.ID, false))
	h.clean()
}

// TestE2E_FirstThreadStopped checks that killUser finds a process of a VM when
// only its first thread stopped.
func TestE2E_FirstThreadStopped(t *testing.T) {
	ci.SkipTestWithoutRootAccess(t)
	const uid = defaultUIDMax
	code := "import ctypes,threading,time\n" +
		"threading.Thread(target=time.sleep, args=(60,)).start()\n" +
		"ctypes.CDLL(None).syscall(60, 0)\n"
	id := strconv.Itoa(uid)
	cmd := exec.Command("setpriv", "--reuid="+id, "--regid="+id, "--clear-groups", "/usr/bin/python3", "-I", "-c", code)
	must.NoError(t, cmd.Start())
	zombie := false
	for end := time.Now().Add(startLimit); !zombie && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		b, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", cmd.Process.Pid))
		must.NoError(t, err)
		zombie = strings.Contains(string(b), "State:\tZ")
	}
	must.True(t, zombie)
	pids, err := pidsOf(uid)
	must.NoError(t, err)
	must.Eq(t, []int{cmd.Process.Pid}, pids)
	must.NoError(t, killUser(uid))
	must.ErrorContains(t, cmd.Wait(), "killed")
}

// TestE2E_ReleaseAgain makes the first release fail. The reaper must do the
// work later, also when the client does not ask again.
func TestE2E_ReleaseAgain(t *testing.T) {
	h := newHost(t)
	disk := h.disk("d", 0o600)
	cfg := h.task("sleep", DriveConfig{Path: "/disks/d", Writable: true})
	h.start(cfg)
	h.log(cfg, "GUEST-READY")
	record := filepath.Join(h.driver.store.dir(jailID(cfg.ID)), recordFile)
	good, err := os.ReadFile(record)
	must.NoError(t, err)
	must.NoError(t, os.WriteFile(record, []byte("{"), 0o600))
	must.Error(t, h.driver.DestroyTask(cfg.ID, true))
	must.NoError(t, os.WriteFile(record, good, 0o600))
	h.driver.reap(time.Now().Add(time.Hour))
	h.owned(disk, volumeUser, 0o600)
	h.clean()
}

// TestE2E_Failures checks that a failed VM leaves nothing, for each way to fail.
func TestE2E_Failures(t *testing.T) {
	h := newHost(t)
	disk := h.disk("d", 0o600)
	drive := DriveConfig{Path: "/disks/d", Writable: true}

	t.Run("signal", func(*testing.T) {
		cfg := h.task("sleep", drive)
		h.start(cfg)
		h.log(cfg, "GUEST-READY")
		must.NoError(t, killUser(defaultUIDMin))
		must.Eq(t, 137, h.wait(cfg.ID).ExitCode)
		h.owned(disk, volumeUser, 0o600)
		must.NoError(t, h.driver.DestroyTask(cfg.ID, false))
	})
	t.Run("panic of the guest", func(*testing.T) {
		cfg := h.task("panic", drive)
		h.start(cfg)
		must.NoError(t, h.wait(cfg.ID).Err)
		must.StrContains(t, h.log(cfg, "Kernel panic"), "GUEST-READY")
		must.NoError(t, h.driver.DestroyTask(cfg.ID, false))
	})
	t.Run("bad kernel", func(*testing.T) {
		cfg := h.task("exit", drive)
		must.NoError(t, cfg.EncodeConcreteDriverConfig(&TaskConfig{Kernel: "initrd.cpio", VCPUs: 1, Drives: []DriveConfig{drive}}))
		h.start(cfg)
		must.NotEq(t, 0, h.wait(cfg.ID).ExitCode)
		must.NoError(t, h.driver.DestroyTask(cfg.ID, false))
	})
	t.Run("missing kernel", func(*testing.T) {
		cfg := h.task("exit", drive)
		must.NoError(t, cfg.EncodeConcreteDriverConfig(&TaskConfig{Kernel: "missing", VCPUs: 1, Drives: []DriveConfig{drive}}))
		_, _, err := h.driver.StartTask(cfg)
		must.ErrorContains(t, err, "no such file")
	})
	t.Run("no cgroup", func(*testing.T) {
		cfg := h.task("exit", drive)
		cfg.Resources.LinuxResources.CpusetCgroupPath = filepath.Join(cgutil.CgroupRoot, "missing.slice", cgutil.CgroupScope(cfg.AllocID, "vm"))
		_, _, err := h.driver.StartTask(cfg)
		must.ErrorContains(t, err, "limit the VM")
	})
	h.owned(disk, volumeUser, 0o600)
	h.clean()
}

// TestE2E_Memory uses most of the memory of the VM. The task must also have
// room for the processes on the host.
func TestE2E_Memory(t *testing.T) {
	h := newHost(t)
	cfg := h.task("memory")
	h.start(cfg)
	r := h.wait(cfg.ID)
	must.NoError(t, r.Err)
	must.Eq(t, 0, r.ExitCode)
	must.False(t, r.OOMKilled)
	h.log(cfg, "MEMORY-USED")
	must.NoError(t, h.driver.DestroyTask(cfg.ID, false))
}

// TestE2E_HostileTask puts programs in the task directory with the paths of
// the two binaries. Root must not run them.
//
// The job also sets the variables that name the cgroup and a library. The VM
// must stay in the cgroup of its task.
func TestE2E_HostileTask(t *testing.T) {
	h := newHost(t)
	cfg := h.task("exit")
	scope := filepath.Join(h.volume, "a.b.scope")
	must.NoError(t, os.Mkdir(scope, 0o755))
	victim := h.disk("victim", 0o600)
	must.NoError(t, os.Symlink(victim, filepath.Join(scope, "memory.max")))
	cfg.Env[taskenv.AllocID], cfg.Env[taskenv.TaskName] = "a", "b"
	cfg.Env[taskenv.CgroupParent] = "../../.." + h.volume
	cfg.Env["LD_PRELOAD"] = "local/p.so"
	proof := filepath.Join(h.volume, "ran")
	script := []byte("#!/bin/sh\ntouch " + proof + "\n")
	for _, dir := range []string{cfg.TaskDir().LocalDir, cfg.TaskDir().Dir} {
		for _, bin := range []string{h.conf.Jailer, h.conf.Firecracker} {
			path := filepath.Join(dir, bin)
			must.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
			must.NoError(t, os.WriteFile(path, script, 0o755))
		}
	}
	h.start(cfg)
	must.Eq(t, 0, h.wait(cfg.ID).ExitCode)
	h.log(cfg, "GUEST-READY")
	_, err := os.Stat(proof)
	must.ErrorIs(t, err, os.ErrNotExist)
	h.owned(victim, volumeUser, 0o600)
	b, err := os.ReadFile(victim)
	must.NoError(t, err)
	must.Len(t, 1<<20, b)
	must.Eq(t, 0, b[0])
	must.NoError(t, h.driver.DestroyTask(cfg.ID, false))
}

func TestE2E_Fingerprint(t *testing.T) {
	h := newHost(t)
	f := h.driver.buildFingerprint(t.Context())
	must.Eq(t, drivers.HealthStateHealthy, f.Health, must.Sprint(f.HealthDescription))
	version, ok := f.Attributes[attrVersion].GetString()
	must.True(t, ok)
	must.Eq(t, os.Getenv("RONIN_FIRECRACKER_E2E_VERSION"), version)

	// A kernel directory that a user can change makes the driver unhealthy.
	open := filepath.Join(filepath.Dir(h.volume), "images")
	must.NoError(t, os.Mkdir(open, 0o755))
	must.NoError(t, os.Chown(open, volumeUser, volumeUser))
	h.conf.ImageDir = open
	h.agent()
	f = h.driver.buildFingerprint(t.Context())
	must.Eq(t, drivers.HealthStateUnhealthy, f.Health)
	must.StrContains(t, f.HealthDescription, "can change")
}
