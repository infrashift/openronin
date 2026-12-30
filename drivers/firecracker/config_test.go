// SPDX-License-Identifier: MPL-2.0

package firecracker

import (
	"strings"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/pluginutils/confdecode"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/plugins/drivers"
	"github.com/shoenig/test/must"
)

// validConfig returns a configuration that check accepts.
func validConfig() *Config {
	c := newDefaultConfig()
	c.Enabled = true
	c.ChrootBase = "/var/lib/ronin/firecracker"
	return c
}

func TestConfig_Validate(t *testing.T) {
	ci.Parallel(t)
	must.NoError(t, newDefaultConfig().check()) // Disabled, so nothing to check.
	must.NoError(t, validConfig().check())

	cases := map[string]struct {
		change func(*Config)
		want   string
	}{
		"no chroot base":     {func(c *Config) { c.ChrootBase = "" }, "chroot_base"},
		"chroot base root":   {func(c *Config) { c.ChrootBase = "/" }, "chroot_base"},
		"relative jailer":    {func(c *Config) { c.Jailer = "jailer" }, "jailer"},
		"dots in image dir":  {func(c *Config) { c.ImageDir = "/usr/../tmp" }, "image_dir"},
		"root in the range":  {func(c *Config) { c.UIDMin = 0 }, "uid_min"},
		"host users":         {func(c *Config) { c.UIDMin, c.UIDMax = 1000, 2000 }, "uid_min"},
		"the user nobody":    {func(c *Config) { c.UIDMin = 65534 }, "uid_min"},
		"range is backwards": {func(c *Config) { c.UIDMax = c.UIDMin - 1 }, "uid_min"},
		"range is too large": {func(c *Config) { c.UIDMax = c.UIDMin + maxVMUIDs }, "uid_min"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			c := validConfig()
			tc.change(c)
			must.ErrorContains(t, c.check(), tc.want)
		})
	}
}

func TestTaskConfig_Decode(t *testing.T) {
	ci.Parallel(t)
	got := newDefaultTaskConfig()
	must.NoError(t, confdecode.Decode(map[string]any{
		"kernel":    "vmlinux-6.18.55",
		"boot_args": "quiet",
		"drives": []any{
			map[string]any{"path": "/disks/a"},
			map[string]any{"path": "/disks/b", "writable": true},
		},
	}, got))
	must.Eq(t, &TaskConfig{
		Kernel: "vmlinux-6.18.55", BootArgs: "quiet", VCPUs: 1,
		Drives: []DriveConfig{{Path: "/disks/a"}, {Path: "/disks/b", Writable: true}},
	}, got)

	// A job that asks for a function that the driver does not have must fail.
	for _, key := range []string{"network", "vsock", "api_socket", "seccomp_filter", "args"} {
		err := confdecode.Decode(map[string]any{"kernel": "k", key: "x"}, newDefaultTaskConfig())
		must.ErrorContains(t, err, key)
	}
	must.Error(t, confdecode.Decode(map[string]any{}, newDefaultTaskConfig()))
}

func TestTaskConfig_Validate(t *testing.T) {
	ci.Parallel(t)
	good := func() *TaskConfig { return &TaskConfig{Kernel: "vmlinux", Initrd: "initrd.cpio", VCPUs: 2} }
	must.NoError(t, good().check())
	cases := map[string]func(*TaskConfig){
		"no kernel":          func(c *TaskConfig) { c.Kernel = "" },
		"path to a kernel":   func(c *TaskConfig) { c.Kernel = "../vmlinux" },
		"absolute kernel":    func(c *TaskConfig) { c.Kernel = "/etc/shadow" },
		"hidden kernel":      func(c *TaskConfig) { c.Kernel = ".." },
		"path to an initrd":  func(c *TaskConfig) { c.Initrd = "a/b" },
		"kernel is an arg":   func(c *TaskConfig) { c.Kernel = "--no-seccomp" },
		"no vcpus":           func(c *TaskConfig) { c.VCPUs = 0 },
		"too many vcpus":     func(c *TaskConfig) { c.VCPUs = maxVCPUs + 1 },
		"too many drives":    func(c *TaskConfig) { c.Drives = make([]DriveConfig, maxDrives+1) },
		"long boot args":     func(c *TaskConfig) { c.BootArgs = strings.Repeat("a", maxBootArgs+1) },
		"line in boot args":  func(c *TaskConfig) { c.BootArgs = "a\nb" },
		"NUL in boot args":   func(c *TaskConfig) { c.BootArgs = "a\x00b" },
		"UTF-8 in boot args": func(c *TaskConfig) { c.BootArgs = "é" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			c := good()
			change(c)
			must.Error(t, c.check())
		})
	}
}

// taskWithMemory returns a task that checkTask accepts for a large memory.
func taskWithMemory(mb int64) *drivers.TaskConfig {
	return &drivers.TaskConfig{AllocID: "a", Name: "vm", Resources: &drivers.Resources{NomadResources: &structs.AllocatedTaskResources{
		Memory: structs.AllocatedMemoryResources{MemoryMB: mb},
	}}}
}

func TestCheckTask(t *testing.T) {
	ci.Parallel(t)
	must.NoError(t, checkTask(taskWithMemory(minMemoryMB)))
	cases := map[string]func(*drivers.TaskConfig){
		"user":         func(c *drivers.TaskConfig) { c.User = "root" },
		"device":       func(c *drivers.TaskConfig) { c.Devices = []*drivers.DeviceConfig{{HostPath: "/dev/sda"}} },
		"network":      func(c *drivers.TaskConfig) { c.NetworkIsolation = &drivers.NetworkIsolationSpec{} },
		"no name":      func(c *drivers.TaskConfig) { c.Name = "" },
		"no resources": func(c *drivers.TaskConfig) { c.Resources = nil },
		"low memory":   func(c *drivers.TaskConfig) { c.Resources.NomadResources.Memory.MemoryMB = minMemoryMB - 1 },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			c := taskWithMemory(1024)
			change(c)
			must.Error(t, checkTask(c))
		})
	}
}

func TestGuestMemoryMB(t *testing.T) {
	ci.Parallel(t)
	must.Eq(t, 125, guestMemoryMB(minMemoryMB))
	must.Eq(t, 944, guestMemoryMB(1024))
	must.Eq(t, 16064, guestMemoryMB(16384))
}
