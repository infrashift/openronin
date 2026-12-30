// SPDX-License-Identifier: MPL-2.0

package firecracker

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/infrashift/openronin/helper/assert"
	"github.com/infrashift/openronin/plugins/drivers"
	"golang.org/x/sys/unix"
)

const (
	// othersRead is the permission that a VM needs for a drive that it only
	// reads. The driver does not change the owner of that file.
	othersRead = 0o004

	// othersWrite is a permission that a drive cannot have when the VM only
	// reads it. The jail has a link to the file, so a VM process that an
	// attacker controls could write to it.
	othersWrite = 0o002

	// ownerReadWrite is the permission that a VM needs for a drive that it
	// writes, because the driver makes the VM the owner of that file.
	ownerReadWrite = 0o600

	// permissionBits are the mode bits that the driver restores. The setuid,
	// setgid and sticky bits are not in it.
	permissionBits = 0o777

	// writableLinks is the number of links to a writable drive that is in a
	// jail: the volume, the directory of the driver and the jail.
	writableLinks = 3
)

// drive is a disk of a VM. The driver keeps it in the record of the VM, so it
// can restore the owner after an agent restart.
type drive struct {
	Name     string
	Writable bool

	// Device and Inode identify the file.
	Device uint64
	Inode  uint64

	// UID, GID and Mode are from before the start of the VM.
	UID  uint32
	GID  uint32
	Mode uint32

	// volume and rel are the directory of the volume on the host and the path
	// of the file below it.
	volume string
	rel    string
}

// driveFile is an open drive. The descriptor has no read or write access. It
// names the file, so a later change of the path has no effect.
type driveFile struct {
	fd int
	st unix.Stat_t
}

// close closes the descriptor. It has no data that an error can lose.
func (f *driveFile) close() { closeFD(f.fd) }

// closeFD closes a descriptor that has no data. Only a wrong descriptor gives
// an error.
func closeFD(fd int) {
	err := unix.Close(fd)
	assert.That(err == nil, "the descriptor must be open")
}

// procPath is the path of the file for the calls that take no descriptor.
func (f *driveFile) procPath() string {
	assert.That(f.fd >= 0, "the drive must be open")
	return "/proc/self/fd/" + strconv.Itoa(f.fd)
}

// is returns true when f is the file of d.
func (f *driveFile) is(d *drive) bool {
	return f.st.Dev == d.Device && f.st.Ino == d.Inode
}

// findVolume returns the volume mount that has the path of the drive, and the
// path below it. With nested mounts, the longest mount path applies, as in a
// container.
func findVolume(mounts []*drivers.MountConfig, path string) (*drivers.MountConfig, string, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return nil, "", fmt.Errorf("drive %q must be an absolute path with no \"..\"", path)
	}
	var found *drivers.MountConfig
	var below string
	for _, m := range mounts {
		rel, err := filepath.Rel(filepath.Clean(m.TaskPath), path)
		if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
			continue
		}
		if found == nil || len(rel) < len(below) {
			found, below = m, rel
		}
	}
	if found == nil {
		return nil, "", fmt.Errorf("drive %q is not in a volume of the task", path)
	}
	assert.That(filepath.IsLocal(below), "the path stays below the volume")
	return found, below, nil
}

// planDrives finds the volume of each drive.
func planDrives(mounts []*drivers.MountConfig, configs []DriveConfig) ([]*drive, error) {
	assert.That(len(configs) <= maxDrives, "check refuses more drives")
	out := make([]*drive, 0, len(configs))
	for i, c := range configs {
		mount, rel, err := findVolume(mounts, c.Path)
		if err != nil {
			return nil, err
		}
		if c.Writable && mount.Readonly {
			return nil, fmt.Errorf("drive %q is writable, but its volume mount is read-only", c.Path)
		}
		out = append(out, &drive{
			Name:     "d" + strconv.Itoa(i),
			Writable: c.Writable,
			volume:   mount.HostPath,
			rel:      rel,
		})
	}
	return out, nil
}

// openBelow opens the file rel below the directory dir with openat2. The
// kernel refuses a symbolic link, a "..", and a different mount in each part
// of rel. So the owner of the volume cannot make root use a file outside it.
func openBelow(dir, rel string) (*driveFile, error) {
	assert.That(filepath.IsAbs(dir) && filepath.IsLocal(rel), "the driver makes the two paths")
	root, err := unix.Open(dir, unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open the volume: %w", err)
	}
	defer closeFD(root)
	fd, err := unix.Openat2(root, rel, &unix.OpenHow{
		Flags: unix.O_PATH | unix.O_CLOEXEC,
		Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS |
			unix.RESOLVE_NO_MAGICLINKS | unix.RESOLVE_NO_XDEV,
	})
	if err != nil {
		return nil, fmt.Errorf("open the drive %q: %w", rel, err)
	}
	f := &driveFile{fd: fd}
	if err := unix.Fstat(fd, &f.st); err != nil {
		f.close()
		return nil, fmt.Errorf("examine the drive %q: %w", rel, err)
	}
	return f, nil
}

// checkDrive returns an error when a VM cannot use the file st as a drive.
func checkDrive(st *unix.Stat_t, writable bool) error {
	switch {
	case st.Mode&unix.S_IFMT != unix.S_IFREG:
		return errors.New("a drive must be a regular file")
	case st.Size == 0:
		return errors.New("the drive is empty")
	case !writable && st.Mode&othersRead == 0:
		return errors.New("a read-only drive must be readable for all users")
	case !writable && st.Mode&othersWrite != 0:
		return errors.New("a read-only drive must not be writable for all users")
	case !writable:
		return nil
	case st.Nlink != 1:
		// A second name can be a file that this task cannot change, or a
		// drive of a different VM.
		return errors.New("a writable drive must have only one hard link")
	case st.Mode&(unix.S_ISUID|unix.S_ISGID) != 0:
		return errors.New("a writable drive cannot have the setuid or setgid bit")
	case st.Mode&ownerReadWrite != ownerReadWrite:
		return errors.New("the owner of a writable drive must have read and write permission")
	}
	return nil
}

// openDrives opens and checks each drive, and records its file and its owner.
// The caller must close the files, also after an error.
func openDrives(drives []*drive) ([]*driveFile, error) {
	files := make([]*driveFile, 0, len(drives))
	for i, d := range drives {
		f, err := openBelow(d.volume, d.rel)
		if err != nil {
			return files, err
		}
		files = append(files, f)
		if err := checkDrive(&f.st, d.Writable); err != nil {
			return files, fmt.Errorf("drive %q: %w", d.rel, err)
		}
		for _, other := range drives[:i] {
			if f.is(other) {
				return files, fmt.Errorf("drive %q is in the task two times", d.rel)
			}
		}
		d.Device, d.Inode = f.st.Dev, f.st.Ino
		d.UID, d.GID, d.Mode = f.st.Uid, f.st.Gid, f.st.Mode&permissionBits
	}
	assert.That(len(files) == len(drives), "each drive has a file")
	return files, nil
}

// link makes a hard link dst to the open file.
func (f *driveFile) link(dst string) error {
	assert.That(filepath.IsAbs(dst), "the driver makes the path")
	err := unix.Linkat(unix.AT_FDCWD, f.procPath(), unix.AT_FDCWD, dst, unix.AT_SYMLINK_FOLLOW)
	if errors.Is(err, unix.EXDEV) {
		return errors.New("the volume and chroot_base must be on the same file system")
	}
	if err != nil {
		return fmt.Errorf("link the drive: %w", err)
	}
	return nil
}

// jailDrive puts the drive in the directory root of the jail. A writable drive
// also gets a link in the directory keep, which the VM cannot reach. The user
// uid of the VM becomes its owner. The record of the VM must be on the
// disk before this call.
func jailDrive(d *drive, f *driveFile, root, keep string, uid int) error {
	assert.That(uid >= firstVMUID, "a VM has a user ID of the range")
	assert.That(f.is(d), "the file is the file of the record")
	if !d.Writable {
		return f.link(filepath.Join(root, d.Name))
	}
	for _, dir := range []string{keep, root} {
		if err := f.link(filepath.Join(dir, d.Name)); err != nil {
			return err
		}
	}
	// A second VM can pass checkDrive with the same file at the same time.
	// Then the number of links is larger here, and one or the two stop.
	var st unix.Stat_t
	if err := unix.Fstat(f.fd, &st); err != nil {
		return fmt.Errorf("examine the drive: %w", err)
	}
	if st.Nlink != writableLinks {
		return fmt.Errorf("drive %q got a different hard link during the start", d.rel)
	}
	if err := unix.Fchownat(f.fd, "", uid, uid, unix.AT_EMPTY_PATH); err != nil {
		return fmt.Errorf("give the drive to the VM: %w", err)
	}
	return nil
}

// restoreDrive gives a writable drive back to its owner, with its first mode.
// It uses the link in the directory keep, because the VM can change the names
// in its jail. No process of the VM can run. A second call does no harm.
func restoreDrive(d *drive, keep string) error {
	if !d.Writable {
		return nil
	}
	path := filepath.Join(keep, d.Name)
	fd, err := unix.Open(path, unix.O_PATH|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if errors.Is(err, os.ErrNotExist) {
		return nil // The start failed before the link, or a call restored it.
	}
	if err != nil {
		return fmt.Errorf("open the drive %s: %w", path, err)
	}
	f := &driveFile{fd: fd}
	defer f.close()
	if err := unix.Fstat(fd, &f.st); err != nil {
		return fmt.Errorf("examine the drive %s: %w", path, err)
	}
	if !f.is(d) {
		return fmt.Errorf("the drive %s is not the file of the record", path)
	}
	if err := unix.Fchownat(fd, "", int(d.UID), int(d.GID), unix.AT_EMPTY_PATH); err != nil {
		return fmt.Errorf("give the drive back: %w", err)
	}
	// The mode comes last, because a change of the owner can clear bits. This
	// also removes a mode that a VM with a fault in Firecracker set.
	if err := unix.Chmod(f.procPath(), d.Mode&permissionBits); err != nil {
		return fmt.Errorf("restore the mode of the drive: %w", err)
	}
	return nil
}
