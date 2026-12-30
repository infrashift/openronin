// SPDX-License-Identifier: MPL-2.0

package firecracker

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"

	"github.com/infrashift/openronin/helper/assert"
	"github.com/infrashift/openronin/plugins/drivers"
)

const (
	// maxDrives is the number of virtio-mmio slots that the driver gives to
	// the drives of a VM.
	maxDrives = 16

	// maxVCPUs is the limit of Firecracker.
	maxVCPUs = 32

	// maxBootArgs is the limit for the boot arguments of a task. The kernel
	// has a limit of 2048 bytes for the full command line.
	maxBootArgs = 1024

	// firstVMUID is the lowest user ID that a VM can have. The lower IDs are
	// for the users of the host and for the dynamic users of systemd.
	firstVMUID = 65536

	// maxVMUIDs is the largest number of user IDs in the range.
	maxVMUIDs = 65536

	// The default range is in the part that systemd documents as not used, and
	// below the usual start of the subordinate IDs.
	defaultUIDMin = 70000
	defaultUIDMax = 70999

	// fixedMemoryMB and memoryShare are the memory that the VM does not get.
	// The executor helper, Firecracker and the page tables of the VM use it.
	fixedMemoryMB = 64
	memoryShare   = 64

	// minMemoryMB is the smallest memory that a task can reserve.
	minMemoryMB = 192
)

var (
	// errDisabled is the result of each call when the driver is off.
	// semscope: allow(NASA-P10-06) A sentinel error must be a package value, so callers can check it with errors.Is.
	errDisabled = errors.New("the firecracker driver is disabled on this agent: set enabled in the plugin configuration")

	// imageName is a file name in the image directory: one path component
	// that does not start with a dot.
	// semscope: allow(NASA-P10-06) The expression is constant and compiles one time.
	imageName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
)

// Config is the plugin configuration.
type Config struct {
	// Enabled permits tasks on this agent. The default is false.
	Enabled bool `codec:"enabled"`

	// Firecracker and Jailer are the paths of the two binaries. They must
	// have the same version.
	Firecracker string `codec:"firecracker"`
	Jailer      string `codec:"jailer"`

	// ImageDir holds the kernels and the initial RAM disks that a task can
	// name.
	ImageDir string `codec:"image_dir"`

	// ChrootBase is the directory for the jails. It must be on the file
	// system of the volumes, because a jail has hard links to the drives.
	ChrootBase string `codec:"chroot_base"`

	// UIDMin and UIDMax are the range of the user IDs. Each VM has its own
	// ID. No other process of the host can use the range.
	UIDMin int `codec:"uid_min"`
	UIDMax int `codec:"uid_max"`
}

// newDefaultConfig returns the plugin configuration with its defaults
// (ADR-0033).
func newDefaultConfig() *Config {
	return &Config{
		Firecracker: "/usr/local/bin/firecracker",
		Jailer:      "/usr/local/bin/jailer",
		ImageDir:    "/usr/local/share/firecracker",
		UIDMin:      defaultUIDMin,
		UIDMax:      defaultUIDMax,
	}
}

// check returns an error when the driver cannot use the configuration. A
// disabled driver needs no other setting.
func (c *Config) check() error {
	if !c.Enabled {
		return nil
	}
	paths := []struct{ name, value string }{
		{"firecracker", c.Firecracker},
		{"jailer", c.Jailer},
		{"image_dir", c.ImageDir},
		{"chroot_base", c.ChrootBase},
	}
	for _, p := range paths {
		if !filepath.IsAbs(p.value) || filepath.Clean(p.value) != p.value || p.value == "/" {
			return fmt.Errorf("%s must be an absolute path with no \"..\": %q", p.name, p.value)
		}
	}
	if c.UIDMin < firstVMUID || c.UIDMax < c.UIDMin || c.UIDMax-c.UIDMin >= maxVMUIDs {
		return fmt.Errorf("uid_min and uid_max must give 1 to %d IDs from %d up: %d to %d",
			maxVMUIDs, firstVMUID, c.UIDMin, c.UIDMax)
	}
	assert.That(c.UIDMin > 0, "a VM never runs as root")
	return nil
}

// TaskConfig is the driver configuration of a task.
type TaskConfig struct {
	// Kernel and Initrd are file names in the image directory of the agent.
	Kernel string `codec:"kernel" ronin:"required"`
	Initrd string `codec:"initrd"`

	// BootArgs is text for the end of the kernel command line.
	BootArgs string `codec:"boot_args"`

	// VCPUs is the number of virtual CPUs.
	VCPUs int `codec:"vcpus"`

	// Drives are the disks of the VM, in the order /dev/vda, /dev/vdb.
	Drives []DriveConfig `codec:"drives"`
}

// DriveConfig is one disk of a VM.
type DriveConfig struct {
	// Path is a file in a volume of the task. A task in a container
	// sees the file at the same path.
	Path string `codec:"path" ronin:"required"`

	// Writable lets the VM write to the drive. The default is false.
	Writable bool `codec:"writable"`
}

// newDefaultTaskConfig returns the task configuration with its defaults
// (ADR-0033).
func newDefaultTaskConfig() *TaskConfig {
	return &TaskConfig{VCPUs: 1}
}

// check returns an error when the driver refuses the task configuration.
func (t *TaskConfig) check() error {
	if !imageName.MatchString(t.Kernel) {
		return fmt.Errorf("kernel must be a file name in the image directory: %q", t.Kernel)
	}
	if t.Initrd != "" && !imageName.MatchString(t.Initrd) {
		return fmt.Errorf("initrd must be a file name in the image directory: %q", t.Initrd)
	}
	if t.VCPUs < 1 || t.VCPUs > maxVCPUs {
		return fmt.Errorf("vcpus must be 1 to %d: %d", maxVCPUs, t.VCPUs)
	}
	if len(t.Drives) > maxDrives {
		return fmt.Errorf("a VM has at most %d drives, not %d", maxDrives, len(t.Drives))
	}
	if len(t.BootArgs) > maxBootArgs {
		return fmt.Errorf("boot_args has a limit of %d bytes", maxBootArgs)
	}
	for _, r := range t.BootArgs {
		if r < ' ' || r > '~' {
			return errors.New("boot_args must be printable ASCII")
		}
	}
	return nil
}

// checkTask returns an error when the task asks for something that this driver
// does not give. A silent difference could make a job less isolated than its
// author thinks.
func checkTask(cfg *drivers.TaskConfig) error {
	assert.That(cfg != nil, "the task configuration must be set")
	switch {
	case cfg.AllocID == "" || cfg.Name == "":
		return errors.New("the task has no allocation ID or no name")
	case cfg.User != "":
		return errors.New("the driver selects the user of a VM: remove User from the task")
	case len(cfg.Devices) != 0:
		return errors.New("a VM cannot use devices or volumes in block mode")
	case cfg.NetworkIsolation != nil:
		return errors.New("a VM has no network: remove the network of the group")
	case cfg.Resources == nil || cfg.Resources.NomadResources == nil:
		return errors.New("the task has no resources")
	case cfg.Resources.NomadResources.Memory.MemoryMB < minMemoryMB:
		return fmt.Errorf("a VM needs a memory reservation of %d MB or more", minMemoryMB)
	}
	return nil
}

// guestMemoryMB returns the memory of the VM for a task that reserves
// reservedMB. The rest is for the processes that run the VM.
func guestMemoryMB(reservedMB int64) int64 {
	assert.That(reservedMB >= minMemoryMB, "checkTask refuses less memory")
	guest := reservedMB - fixedMemoryMB - reservedMB/memoryShare
	assert.That(guest > 0 && guest < reservedMB, "the VM gets a part of the reservation")
	return guest
}
