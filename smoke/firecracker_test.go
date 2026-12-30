// SPDX-License-Identifier: MPL-2.0

//go:build firecracker_e2e

package smoke

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/infrashift/openronin/api"
	"github.com/shoenig/test/must"
)

// vmAgentConfig is a server and a client with the driver firecracker. It is
// not a dev agent, because the VM must run while the agent is not there.
const vmAgentConfig = `
BindAddr: "127.0.0.1"
DataDir:  %q
Ports: {HTTP: %d, RPC: %d, Serf: %d}
AdvertiseAddrs: {HTTP: "127.0.0.1", RPC: "127.0.0.1", Serf: "127.0.0.1"}
Server: {Enabled: true, BootstrapExpect: 1}
Client: {Enabled: true, NetworkInterface: "lo"}
Plugins: [{Name: "firecracker", Config: {
	enabled:     true
	firecracker: "%[5]s/firecracker"
	jailer:      "%[5]s/jailer"
	image_dir:   %[5]q
	chroot_base: %q
}}]
`

const vmJob = `
Job: {
	ID:   %q
	Type: "batch"
	TaskGroups: [{
		Name: "g"
		%s
		RestartPolicy: {Attempts: 0, Mode: "fail"}
		ReschedulePolicy: {Attempts: 0, Unlimited: false}
		Volumes: disks: {Type: "host", Source: "disks"}
		Tasks: [{
			Name:   "vm"
			Driver: "firecracker"
			%s
			Resources: {CPU: 200, MemoryMB: 256}
			VolumeMounts: [{Volume: "disks", Destination: "/disks"}]
			Config: {
				kernel:    "vmlinux"
				initrd:    "initrd.cpio"
				boot_args: "quiet test.do=%s"
				drives: [{path: "/disks/image"}, {path: "/disks/result", writable: true}]
			}
		}]
	}]
}`

// vmHost is an agent that the test can kill and start again.
type vmHost struct {
	agent
	t      *testing.T
	conf   string
	files  string
	volume string
	cmd    *exec.Cmd
}

func newVMHost(t *testing.T) *vmHost {
	requireSmoke(t)
	h := &vmHost{t: t, files: os.Getenv("RONIN_FIRECRACKER_E2E_DIR"), agent: agent{dir: t.TempDir()}}
	http := freePort(t)
	h.addr = fmt.Sprintf("http://127.0.0.1:%d", http)
	h.conf = h.writeFile(t, "agent.cue", fmt.Sprintf(vmAgentConfig, filepath.Join(h.dir, "data"),
		http, freePort(t), freePort(t), h.files, filepath.Join(h.dir, "fc")))
	conf := api.DefaultConfig()
	conf.Address = h.addr
	client, err := api.NewClient(conf)
	must.NoError(t, err)
	h.client = client
	t.Cleanup(func() {
		if h.cmd != nil && h.cmd.Process != nil {
			_ = h.cmd.Process.Signal(syscall.SIGINT)
			_ = h.cmd.Wait()
		}
		if t.Failed() {
			out, _ := os.ReadFile(filepath.Join(h.dir, "agent.log"))
			t.Logf("agent log:\n%s", tail(out, 8192))
		}
	})
	h.run()
	return h
}

// run starts the agent and waits for the driver.
func (h *vmHost) run() {
	h.t.Helper()
	log, err := os.OpenFile(filepath.Join(h.dir, "agent.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	must.NoError(h.t, err)
	defer log.Close()
	h.cmd = exec.Command(roninBin(h.t), "agent", "-config", h.conf)
	h.cmd.Stdout, h.cmd.Stderr = log, log
	must.NoError(h.t, h.cmd.Start())
	waitFor(h.t, "ready node with firecracker", func() error {
		// A process that stopped stays a zombie until Wait.
		stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", h.cmd.Process.Pid))
		if err != nil || strings.Contains(string(stat), ") Z ") {
			h.t.Fatal("the agent stopped")
		}
		return h.nodeReady("firecracker")
	})
}

// makeVolume makes the volume and the two drives of a user that is not root.
func (h *vmHost) makeVolume() {
	h.t.Helper()
	spec := h.writeFile(h.t, "volume.cue", `Volume: {Name: "disks", UID: 2001, GID: 2001}`)
	out, err := h.ronin(h.t, "", "volume", "create", spec)
	must.NoError(h.t, err, must.Sprint(out))
	nodes, _, err := h.client.Nodes().List(nil)
	must.NoError(h.t, err)
	node, _, err := h.client.Nodes().Info(nodes[0].ID, nil)
	must.NoError(h.t, err)
	h.volume = node.HostVolumes["disks"].Path
	for name, mode := range map[string]os.FileMode{"image": 0o644, "result": 0o600} {
		path := filepath.Join(h.volume, name)
		must.NoError(h.t, os.WriteFile(path, make([]byte, 1<<20), mode))
		must.NoError(h.t, os.Chown(path, 2001, 2001))
	}
}

func (h *vmHost) submit(id, group, task, do string) {
	h.t.Helper()
	job := h.writeFile(h.t, id+".cue", fmt.Sprintf(vmJob, id, group, task, do))
	out, err := h.ronin(h.t, "", "job", "run", "-detach", job)
	must.NoError(h.t, err, must.Sprint(out))
}

// alloc waits until the one allocation of the job has the status.
func (h *vmHost) alloc(job, status string) *api.AllocationListStub {
	h.t.Helper()
	var found *api.AllocationListStub
	waitFor(h.t, job+" is "+status, func() error {
		allocs, _, err := h.client.Jobs().Allocations(job, true, nil)
		if err != nil || len(allocs) != 1 {
			return fmt.Errorf("%d allocations, error %w", len(allocs), err)
		}
		found = allocs[0]
		if found.ClientStatus != status {
			return fmt.Errorf("status %s: %s", found.ClientStatus, describe(found))
		}
		return nil
	})
	return found
}

func (h *vmHost) console(alloc, text string) {
	h.t.Helper()
	waitFor(h.t, "console with "+text, func() error {
		out, err := h.ronin(h.t, "", "alloc", "logs", alloc, "vm")
		if err != nil || !strings.Contains(out, text) {
			return fmt.Errorf("%w: %s", err, out)
		}
		return nil
	})
}

// vmPID returns the process IDs of Firecracker.
func vmPID() string {
	out, _ := exec.Command("pgrep", "-x", "firecracker").Output()
	return strings.TrimSpace(string(out))
}

// clean checks that the result drive is back and that no VM is there.
func (h *vmHost) clean() {
	h.t.Helper()
	info, err := os.Stat(filepath.Join(h.volume, "result"))
	must.NoError(h.t, err)
	st, ok := info.Sys().(*syscall.Stat_t)
	must.True(h.t, ok)
	must.Eq(h.t, 2001, st.Uid)
	must.Eq(h.t, 1, st.Nlink)
	must.Eq(h.t, "", vmPID())
	for _, p := range []string{"vms/*", "jails/*/*"} {
		left, err := filepath.Glob(filepath.Join(h.dir, "fc", p))
		must.NoError(h.t, err)
		must.SliceEmpty(h.t, left)
	}
}

// TestFirecracker_Job runs jobs with an agent. One VM finishes, one continues
// through a crash of the agent, and the driver refuses the other jobs.
func TestFirecracker_Job(t *testing.T) {
	h := newVMHost(t)
	h.makeVolume()

	h.submit("finish", "", "", "exit")
	done := h.alloc("finish", "complete")
	h.clean()
	h.console(done.ID, "DRIVE /dev/vda write=false")
	h.console(done.ID, "DRIVE /dev/vdb write=true")
	b, err := os.ReadFile(filepath.Join(h.volume, "result"))
	must.NoError(t, err)
	must.StrHasPrefix(t, "written by the guest", string(b))

	h.submit("crash", "", "", "sleep")
	before := h.alloc("crash", "running")
	h.console(before.ID, "GUEST-READY")
	pid := vmPID()
	must.NotEq(t, "", pid)
	must.NoError(t, h.cmd.Process.Kill())
	_ = h.cmd.Wait()
	must.Eq(t, pid, vmPID(), must.Sprint("the VM must continue without the agent"))
	h.run()
	must.Eq(t, before.ID, h.alloc("crash", "running").ID)
	must.Eq(t, pid, vmPID())
	out, err := h.ronin(t, "", "job", "stop", "-detach", "crash")
	must.NoError(t, err, must.Sprint(out))
	h.alloc("crash", "complete")
	h.clean()

	h.submit("user", "", `User: "root"`, "exit")
	must.StrContains(t, describe(h.alloc("user", "failed")), "selects the user")
	h.submit("network", `Networks: [{Mode: "bridge"}]`, "", "exit")
	refused := h.alloc("network", "failed")
	info, _, err := h.client.Allocations().Info(refused.ID, nil)
	must.NoError(t, err)
	t.Logf("network: %s; %s", info.ClientDescription, describe(refused))
	h.clean()
	h.collect()
}

// collect removes the finished allocations. No mount and no directory of a
// task may stay.
func (h *vmHost) collect() {
	h.t.Helper()
	waitFor(h.t, "garbage collection", func() error {
		if out, err := h.ronin(h.t, "", "system", "gc"); err != nil {
			return fmt.Errorf("%w: %s", err, out)
		}
		left, err := os.ReadDir(filepath.Join(h.dir, "data", "alloc"))
		if err != nil || len(left) > 0 {
			return fmt.Errorf("%d allocation directories, error %w", len(left), err)
		}
		return nil
	})
}
