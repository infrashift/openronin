// SPDX-License-Identifier: MPL-2.0

// Package rbd maps, formats and mounts Ceph RBD images for allocations
// (ADR-0023). Each operation is safe to do again after an agent restart.
package rbd

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/nomad/structs/config"
)

const (
	// commandTimeout is the longest time that one command can run.
	commandTimeout = 2 * time.Minute

	// outputMaxBytes is the most output that the manager keeps from one
	// command.
	outputMaxBytes = 64 * 1024

	// blkidNoMatch is the exit code of blkid when the device has no file
	// system.
	blkidNoMatch = 2

	// devicePrefix is the start of the path of a mapped RBD device.
	devicePrefix = "/dev/rbd"

	// mountDirMode is the mode of the directories of the mount paths.
	mountDirMode = 0o700

	toolBlkid = "blkid"
)

// Volume is one RBD image of an allocation.
type Volume struct {
	// Name is the name of the volume in the task group.
	Name string
	// ID is "pool/image", with the allocation suffix for a PerAlloc volume.
	ID string
	// Target is the path where the manager mounts the file system.
	Target   string
	ReadOnly bool
	Block    bool
	FSType   string
	MakeFS   bool
	// Fence is true when the server marked a claim of another allocation on
	// the image as lost. Then the manager breaks each lock on the image
	// before it maps the image. The break blocklists the old Ceph client.
	Fence bool
}

// Result is the output and the exit code of a command.
type Result struct {
	Out  string
	Code int
}

// Commands runs the Ceph tools and the file system tools.
type Commands interface {
	// Run runs the program at path with args. It returns an error only
	// when the program did not start or did not stop in time.
	Run(ctx context.Context, path string, args ...string) (Result, error)
	// Find returns the path of the system program name.
	Find(name string) (string, error)
}

// Mounter mounts and unmounts file systems, and locks images on this host.
type Mounter interface {
	Mount(device, target, fsType string, readOnly bool) error
	Unmount(target string) error
	Mounted(target string) (bool, error)
	// DeviceMounted tells if a path of this host has a mount of device.
	DeviceMounted(device string) (bool, error)
	// Lock holds a lock on the file path until the close of the result.
	// Other agents on the host can see the lock.
	Lock(path string) (io.Closer, error)
}

// Manager prepares and releases RBD images on this client.
type Manager struct {
	conf    *config.CephConfig
	lockDir string
	cmds    Commands
	mnt     Mounter
}

// NewManager returns a manager that runs the Ceph tools of conf and the
// mount system calls of this host. It keeps its lock files in stateDir.
func NewManager(conf *config.CephConfig, stateDir string) *Manager {
	return &Manager{
		conf:    conf.WithDefaults(),
		lockDir: filepath.Join(stateDir, "rbd", "locks"),
		cmds:    hostCommands{},
		mnt:     hostMounter{},
	}
}

// lockImage locks the image id on this host. Two readers on one host share
// one mapping, so a release must not unmap the image while a prepare uses
// it.
func (m *Manager) lockImage(id string) (io.Closer, error) {
	if err := os.MkdirAll(m.lockDir, mountDirMode); err != nil {
		return nil, err
	}
	return m.mnt.Lock(filepath.Join(m.lockDir, hex.EncodeToString([]byte(id))+".lock"))
}

// MountPath returns the path where the client mounts the volume of the
// allocation. The task runner gives this path to the task driver.
func MountPath(stateDir, allocID, volume string) string {
	return filepath.Join(stateDir, "rbd", allocID, volume)
}

// Prepare maps the image of v, makes a file system if v asks for one and the
// image has none, and mounts it at v.Target. In block mode, it maps the image
// and puts a symbolic link to the device at v.Target. It returns the path of
// the device.
func (m *Manager) Prepare(ctx context.Context, v *Volume) (string, error) {
	lock, err := m.lockImage(v.ID)
	if err != nil {
		return "", fmt.Errorf("rbd volume %s: %w", v.Name, err)
	}
	dev, err := m.prepare(ctx, v)
	return dev, errors.Join(err, lock.Close())
}

// prepare does the steps of Prepare while the manager holds the lock.
func (m *Manager) prepare(ctx context.Context, v *Volume) (string, error) {
	dev, err := m.mappedDevice(ctx, v.ID)
	if err != nil {
		return "", err
	}
	if dev == "" {
		if dev, err = m.fenceAndMap(ctx, v); err != nil {
			return "", err
		}
	}
	if v.Block {
		return dev, linkDevice(v, dev)
	}
	if err := m.ensureFS(ctx, v, dev); err != nil {
		return "", err
	}
	return dev, m.mount(v, dev)
}

// Release unmounts the file system of v and unmaps its image. It does
// nothing for a step that is already done. It does not unmap an image that
// another allocation on this host has mounted.
func (m *Manager) Release(ctx context.Context, v *Volume) error {
	lock, err := m.lockImage(v.ID)
	if err != nil {
		return fmt.Errorf("rbd volume %s: %w", v.Name, err)
	}
	return errors.Join(m.release(ctx, v), lock.Close())
}

// release does the steps of Release while the manager holds the lock.
func (m *Manager) release(ctx context.Context, v *Volume) error {
	if v.Block {
		if err := os.Remove(v.Target); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("rbd volume %s: %w", v.Name, err)
		}
	} else if err := m.unmount(v); err != nil {
		return err
	}
	dev, err := m.mappedDevice(ctx, v.ID)
	if err != nil || dev == "" {
		return err
	}
	inUse, err := m.mnt.DeviceMounted(dev)
	if err != nil || inUse || m.deviceLinked(dev) {
		return err
	}
	res, err := m.cmds.Run(ctx, m.conf.RBDPath, "device", "unmap", dev)
	if err != nil {
		return err
	}
	if res.Code != 0 {
		return fmt.Errorf("rbd device unmap %s: exit code %d: %s", dev, res.Code, strings.TrimSpace(res.Out))
	}
	return nil
}

// linkDevice puts a symbolic link to dev at the target of v. It replaces a
// link to another device, for example after a restart of the host.
func linkDevice(v *Volume, dev string) error {
	if err := os.MkdirAll(filepath.Dir(v.Target), mountDirMode); err != nil {
		return fmt.Errorf("rbd volume %s: %w", v.Name, err)
	}
	if old, err := os.Readlink(v.Target); err == nil && old == dev {
		return nil
	}
	if err := os.Remove(v.Target); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("rbd volume %s: %w", v.Name, err)
	}
	if err := os.Symlink(dev, v.Target); err != nil {
		return fmt.Errorf("rbd volume %s: %w", v.Name, err)
	}
	return nil
}

// deviceLinked tells if a link of another allocation in block mode points to
// dev. Two readers in block mode share one mapping.
func (m *Manager) deviceLinked(dev string) bool {
	links, err := filepath.Glob(filepath.Join(filepath.Dir(m.lockDir), "*", "*"))
	if err != nil {
		return false
	}
	for _, link := range links {
		if target, err := os.Readlink(link); err == nil && target == dev {
			return true
		}
	}
	return false
}

// unmount unmounts the file system of v and removes its mount path.
func (m *Manager) unmount(v *Volume) error {
	mounted, err := m.mnt.Mounted(v.Target)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("rbd volume %s: %w", v.Name, err)
	}
	if mounted {
		if err := m.mnt.Unmount(v.Target); err != nil {
			return fmt.Errorf("rbd volume %s: unmount %s: %w", v.Name, v.Target, err)
		}
	}
	if err := os.Remove(v.Target); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("rbd volume %s: %w", v.Name, err)
	}
	return nil
}

// mappedImage is one entry of "rbd device list --format json".
type mappedImage struct {
	Pool      string `json:"pool"`
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Snap      string `json:"snap"`
	Device    string `json:"device"`
}

// mappedDevice returns the device of the image id ("pool/image") if this
// host has it mapped, or "".
func (m *Manager) mappedDevice(ctx context.Context, id string) (string, error) {
	res, err := m.cmds.Run(ctx, m.conf.RBDPath, "device", "list", "--format", "json")
	if err != nil {
		return "", err
	}
	if res.Code != 0 {
		return "", fmt.Errorf("rbd device list: exit code %d: %s", res.Code, strings.TrimSpace(res.Out))
	}
	return findDevice(res.Out, id)
}

// findDevice returns the device of the image id in the output of
// "rbd device list --format json", or "".
func findDevice(out, id string) (string, error) {
	var images []mappedImage
	if strings.TrimSpace(out) != "" {
		if err := json.Unmarshal([]byte(out), &images); err != nil {
			return "", fmt.Errorf("rbd device list: %w", err)
		}
	}
	pool, image, ok := strings.Cut(id, "/")
	if !ok {
		return "", fmt.Errorf("rbd volume ID %q has no pool", id)
	}
	for _, img := range images {
		head := img.Snap == "" || img.Snap == "-"
		if img.Pool == pool && img.Name == image && img.Namespace == "" && head {
			return img.Device, nil
		}
	}
	return "", nil
}

// fenceAndMap breaks the old locks if v asks for a fence, and maps the
// image of v.
func (m *Manager) fenceAndMap(ctx context.Context, v *Volume) (string, error) {
	if v.Fence {
		if err := m.breakLocks(ctx, v.ID); err != nil {
			return "", err
		}
	}
	return m.mapImage(ctx, v)
}

// imageLock is one lock of "rbd lock ls --format json".
type imageLock struct {
	ID      string `json:"id"`
	Locker  string `json:"locker"`
	Address string `json:"address"`
}

// authArgs returns the arguments that give the Ceph user and its keys.
func (m *Manager) authArgs() []string {
	return []string{"--id", m.conf.User, "--keyring", m.conf.KeyringFile, "-c", m.conf.ConfigFile}
}

// breakLocks removes each lock on the image id. With the default Ceph
// setting rbd_blocklist_on_break_lock, "rbd lock rm" blocklists the client
// of the lock, so the old client cannot write to the image again.
func (m *Manager) breakLocks(ctx context.Context, id string) error {
	args := append([]string{"lock", "ls", "--format", "json"}, m.authArgs()...)
	res, err := m.cmds.Run(ctx, m.conf.RBDPath, append(args, id)...)
	if err != nil {
		return err
	}
	if res.Code != 0 {
		return fmt.Errorf("rbd lock ls %s: exit code %d: %s", id, res.Code, strings.TrimSpace(res.Out))
	}
	locks, err := parseLocks(res.Out)
	if err != nil {
		return fmt.Errorf("rbd lock ls %s: %w", id, err)
	}
	for _, l := range locks {
		rmArgs := append(append([]string{"lock", "rm"}, m.authArgs()...), id, l.ID, l.Locker)
		res, err := m.cmds.Run(ctx, m.conf.RBDPath, rmArgs...)
		if err != nil {
			return err
		}
		if res.Code != 0 {
			return fmt.Errorf("rbd lock rm %s %s: exit code %d: %s", id, l.Locker, res.Code, strings.TrimSpace(res.Out))
		}
	}
	return nil
}

// parseLocks reads the output of "rbd lock ls --format json". New Ceph
// releases give a list. Old releases give an object with the lock IDs as
// keys.
func parseLocks(out string) ([]imageLock, error) {
	out = strings.TrimSpace(out)
	if out == "" {
		return nil, nil
	}
	var list []imageLock
	if err := json.Unmarshal([]byte(out), &list); err == nil {
		return list, nil
	}
	var byID map[string]imageLock
	if err := json.Unmarshal([]byte(out), &byID); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	list = make([]imageLock, 0, len(ids))
	for _, id := range ids {
		l := byID[id]
		l.ID = id
		list = append(list, l)
	}
	return list, nil
}

// mapImage maps the image of v. A writer gets an exclusive lock, so a second
// host cannot map the image for writes.
func (m *Manager) mapImage(ctx context.Context, v *Volume) (string, error) {
	args := []string{"device", "map"}
	if v.ReadOnly {
		args = append(args, "--read-only")
	} else {
		args = append(args, "--exclusive")
	}
	args = append(append(args, m.authArgs()...), v.ID)
	res, err := m.cmds.Run(ctx, m.conf.RBDPath, args...)
	if err != nil {
		return "", err
	}
	out := strings.TrimSpace(res.Out)
	if res.Code != 0 {
		return "", fmt.Errorf("rbd device map %s: exit code %d: %s", v.ID, res.Code, out)
	}
	dev := mappedDeviceLine(out)
	if !strings.HasPrefix(dev, devicePrefix) || strings.ContainsAny(dev, " \t") {
		return "", fmt.Errorf("rbd device map %s: unknown output %q", v.ID, out)
	}
	return dev, nil
}

// mappedDeviceLine returns the last line of the output of "rbd device map".
// The output has the standard output and the standard error of rbd. The
// device is on the last line. Lines before it can have warnings, for
// example "rbd: warning: image already mapped as /dev/rbd0".
func mappedDeviceLine(out string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// ensureFS makes a file system on dev when v asks for one and dev has none.
func (m *Manager) ensureFS(ctx context.Context, v *Volume, dev string) error {
	blkid, err := m.cmds.Find(toolBlkid)
	if err != nil {
		return err
	}
	res, err := m.cmds.Run(ctx, blkid, "-p", "-o", "value", "-s", "TYPE", dev)
	if err != nil {
		return err
	}
	switch {
	case res.Code == 0:
		return nil
	case res.Code != blkidNoMatch:
		return fmt.Errorf("blkid %s: exit code %d: %s", dev, res.Code, strings.TrimSpace(res.Out))
	case !v.MakeFS || v.ReadOnly:
		return fmt.Errorf("rbd volume %s: image %s has no file system; set make_fs on a writer", v.Name, v.ID)
	}
	return m.makeFS(ctx, v, dev)
}

// makeFS makes a file system of the type of v on dev.
func (m *Manager) makeFS(ctx context.Context, v *Volume, dev string) error {
	if v.FSType != structs.RBDFSTypeExt4 && v.FSType != structs.RBDFSTypeXFS {
		return fmt.Errorf("rbd volume %s: file system type %q is not supported", v.Name, v.FSType)
	}
	mkfs, err := m.cmds.Find("mkfs." + v.FSType)
	if err != nil {
		return err
	}
	res, err := m.cmds.Run(ctx, mkfs, dev)
	if err != nil {
		return err
	}
	if res.Code != 0 {
		return fmt.Errorf("mkfs.%s %s: exit code %d: %s", v.FSType, dev, res.Code, strings.TrimSpace(res.Out))
	}
	return nil
}

// mount mounts dev at the target of v if it is not mounted there.
func (m *Manager) mount(v *Volume, dev string) error {
	if err := os.MkdirAll(v.Target, mountDirMode); err != nil {
		return fmt.Errorf("rbd volume %s: %w", v.Name, err)
	}
	mounted, err := m.mnt.Mounted(v.Target)
	if err != nil {
		return fmt.Errorf("rbd volume %s: %w", v.Name, err)
	}
	if mounted {
		return nil
	}
	if err := m.mnt.Mount(dev, v.Target, v.FSType, v.ReadOnly); err != nil {
		return fmt.Errorf("rbd volume %s: mount %s at %s: %w", v.Name, dev, v.Target, err)
	}
	return nil
}
