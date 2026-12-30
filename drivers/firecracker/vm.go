// SPDX-License-Identifier: MPL-2.0

package firecracker

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/infrashift/openronin/client/lib/cgutil"
	"github.com/infrashift/openronin/client/taskenv"
	"github.com/infrashift/openronin/drivers/shared/executor"
	"github.com/infrashift/openronin/helper/assert"
	"github.com/infrashift/openronin/plugins/drivers"
	"github.com/opencontainers/cgroups"
	"golang.org/x/sys/unix"
)

const (
	// The names of the files in the jail.
	jailKernel = "vmlinux"
	jailInitrd = "initrd"
	jailConfig = "vm.json"

	// kvmDevice is the device that Firecracker opens.
	kvmDevice = "/dev/kvm"

	// baseBootArgs give the task its log on the serial console, and end the VM
	// when the guest stops or its kernel fails.
	baseBootArgs = "console=ttyS0 reboot=k panic=-1 pci=off"

	// worldReadable is the mode of the files that the VM only reads.
	worldReadable = 0o444

	// untrustedWrite are the write permissions that a file of the operator
	// cannot have.
	untrustedWrite = 0o022

	// maxPIDs limits the threads of the helper and of Firecracker.
	maxPIDs = 256

	bytesPerMB = 1 << 20
)

// The types of the configuration file of Firecracker.
type (
	vmConfig struct {
		BootSource bootSource    `json:"boot-source"`
		Drives     []vmDrive     `json:"drives"`
		Machine    machineConfig `json:"machine-config"`
	}

	bootSource struct {
		Kernel string `json:"kernel_image_path"`
		Initrd string `json:"initrd_path,omitempty"`
		Args   string `json:"boot_args"`
	}

	vmDrive struct {
		ID       string `json:"drive_id"`
		Path     string `json:"path_on_host"`
		Root     bool   `json:"is_root_device"`
		ReadOnly bool   `json:"is_read_only"`
	}

	machineConfig struct {
		VCPUs     int   `json:"vcpu_count"`
		MemoryMiB int64 `json:"mem_size_mib"`
		SMT       bool  `json:"smt"`
	}
)

// newVMConfig returns the configuration of Firecracker for a task. The paths
// are paths in the jail. The VM has no network and no vsock device.
func newVMConfig(task *TaskConfig, drives []*drive, memoryMB int64) *vmConfig {
	assert.That(len(drives) == len(task.Drives), "each drive of the task is in the jail")
	args := baseBootArgs
	if task.BootArgs != "" {
		args += " " + task.BootArgs
	}
	c := &vmConfig{
		BootSource: bootSource{Kernel: "/" + jailKernel, Args: args},
		Drives:     make([]vmDrive, 0, len(drives)),
		Machine:    machineConfig{VCPUs: task.VCPUs, MemoryMiB: memoryMB},
	}
	if task.Initrd != "" {
		c.BootSource.Initrd = "/" + jailInitrd
	}
	for _, d := range drives {
		c.Drives = append(c.Drives, vmDrive{ID: d.Name, Path: "/" + d.Name, ReadOnly: !d.Writable})
	}
	return c
}

// fillJail puts the kernel, the initial RAM disk and the configuration in the
// jail. They stay files of root, so the VM cannot change them.
func fillJail(cfg *Config, task *TaskConfig, r *record, memoryMB int64) error {
	images := []struct{ name, to string }{{task.Kernel, jailKernel}, {task.Initrd, jailInitrd}}
	for _, img := range images {
		if img.name == "" {
			continue
		}
		src := filepath.Join(cfg.ImageDir, img.name)
		if err := checkTrusted(src); err != nil {
			return err
		}
		if err := copyFile(src, filepath.Join(r.root(), img.to)); err != nil {
			return fmt.Errorf("copy the image %s: %w", img.name, err)
		}
	}
	b, err := json.Marshal(newVMConfig(task, r.Drives, memoryMB))
	if err != nil {
		return err
	}
	path := filepath.Join(r.root(), jailConfig)
	err = os.WriteFile(path, b, worldReadable) //nolint:gosec // G306: the user of the VM reads this file.
	if err != nil {
		return err
	}
	// The umask can remove a permission.
	return os.Chmod(path, worldReadable) //nolint:gosec // G302: the user of the VM reads this file.
}

// copyFile copies the file src to the new file dst.
func copyFile(src, dst string) (err error) {
	in, err := os.Open(src) //nolint:gosec // G304: the name is from the image directory of the operator.
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, in.Close()) }()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, worldReadable) //nolint:gosec // G302, G304: the VM reads this file.
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Chmod(worldReadable), out.Close())
}

// checkTrusted returns an error when another user can change the file or
// directory path, or a directory above it. The agent runs as root, so these
// files are files of root.
func checkTrusted(path string) error {
	assert.That(filepath.IsAbs(path), "check refuses a relative path")
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	// semscope: allow(NASA-P10-02) Each turn makes the path shorter, and the loop ends at the root directory.
	for p := target; ; p = filepath.Dir(p) {
		info, err := os.Stat(p)
		if err != nil {
			return err
		}
		if !ownedByAgent(info) || info.Mode().Perm()&untrustedWrite != 0 {
			return fmt.Errorf("a user that is not root can change %s", p)
		}
		if p == "/" {
			return nil
		}
	}
}

// jailerArgs returns the arguments of the jailer. The jailer makes the mount
// namespace, changes the root directory, enters the network namespace, drops
// to the user of the VM and then becomes Firecracker. So the process that the
// executor starts is the process of the VM.
func jailerArgs(binary, base string, r *record) []string {
	assert.That(r.UID >= firstVMUID, "a VM never runs as root")
	uid := strconv.Itoa(r.UID)
	return []string{
		"--id", r.ID,
		"--exec-file", binary,
		"--uid", uid,
		"--gid", uid,
		"--chroot-base-dir", filepath.Join(base, jailsDir),
		"--netns", netNSPath(r.ID),
		"--cgroup-version", "2",
		"--",
		"--no-api",
		"--config-file", "/" + jailConfig,
		"--level", "Error",
	}
}

// vmCommand returns the command for the executor helper. TaskDir is the
// directory of the driver and not the directory of the task, so root uses no
// file of the task. The environment has only the three values that select the
// cgroup. They come from the client, because a job can set these variables.
func vmCommand(cfg *drivers.TaskConfig, cgroup, jailer string, args []string, dir string) *executor.ExecCommand {
	assert.That(filepath.IsAbs(jailer) && filepath.IsAbs(dir), "the paths are absolute")
	parent := strings.TrimPrefix(filepath.Dir(cgroup), cgutil.CgroupRoot)
	assert.That(parent != filepath.Dir(cgroup), "cgroupPath gives a cgroup below the root")
	env := []string{
		taskenv.AllocID + "=" + cfg.AllocID,
		taskenv.TaskName + "=" + cfg.Name,
		taskenv.CgroupParent + "=" + parent,
	}
	return &executor.ExecCommand{
		Cmd:                jailer,
		Args:               args,
		HostCommand:        true,
		Env:                env,
		TaskDir:            dir,
		StdoutPath:         cfg.StdoutPath,
		StderrPath:         cfg.StderrPath,
		BasicProcessCgroup: true,
		Devices: []*drivers.DeviceConfig{{
			TaskPath: kvmDevice, HostPath: kvmDevice, Permissions: "rw",
		}},
	}
}

// cgroupPath returns the cgroup that the client made for the task. It does not
// use the environment of the task, which the job controls.
func cgroupPath(cfg *drivers.TaskConfig) (string, error) {
	if cfg.Resources == nil || cfg.Resources.LinuxResources == nil {
		return "", errors.New("the client gave no cgroup for the task")
	}
	path := cfg.Resources.LinuxResources.CpusetCgroupPath
	if cfg.AllocID == "" || cfg.Name == "" || !strings.HasPrefix(path, cgutil.CgroupRoot+"/") ||
		filepath.Clean(path) != path || filepath.Base(path) != cgutil.CgroupScope(cfg.AllocID, cfg.Name) {
		return "", fmt.Errorf("%q is not the cgroup of the task", path)
	}
	return path, nil
}

// writeLimit writes to a file of the kernel in the cgroup. It never makes a
// file and never follows a link.
func writeLimit(path, value string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|unix.O_NOFOLLOW, 0) //nolint:gosec // G304: the client makes the path.
	if err != nil {
		return err
	}
	_, err = f.WriteString(value)
	return errors.Join(err, f.Close())
}

// limitCgroup sets the limits of the task before the VM starts. The memory of
// the VM, of Firecracker and of the helper counts. An error stops the start,
// because a VM with no limit can use all the memory of the host.
func limitCgroup(path string, res *drivers.Resources) error {
	mem := res.NomadResources.Memory
	limit := max(mem.MemoryMB, mem.MemoryMaxMB)
	assert.That(limit >= minMemoryMB, "checkTask refuses a smaller reservation")
	weight := cgroups.ConvertCPUSharesToCgroupV2Value(uint64(max(res.NomadResources.Cpu.CpuShares, 2)))
	limits := []struct {
		file, value string
		optional    bool
	}{
		{"memory.max", strconv.FormatInt(limit*bytesPerMB, 10), false},
		{"pids.max", strconv.Itoa(maxPIDs), false},
		{"cpu.weight", strconv.FormatUint(weight, 10), false},
		// The kernel has no swap limit when it does not count swap.
		{"memory.swap.max", "0", true},
	}
	for _, l := range limits {
		err := writeLimit(filepath.Join(path, l.file), l.value)
		if err != nil && (!l.optional || !errors.Is(err, os.ErrNotExist)) {
			return fmt.Errorf("limit the VM: %w", err)
		}
	}
	return nil
}
