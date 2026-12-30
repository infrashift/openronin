// SPDX-License-Identifier: MPL-2.0

package firecracker

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/infrashift/openronin/client/lib/nsutil"
	"github.com/infrashift/openronin/drivers/shared/executor"
	"github.com/infrashift/openronin/helper/assert"
	"golang.org/x/sys/unix"
)

const (
	// jailIDBytes is the number of bytes of the hash in a jail ID. The jailer
	// permits 64 characters.
	jailIDBytes = 16

	// The names in the directory chroot_base and in the directory of a VM.
	jailsDir     = "jails"
	recordsDir   = "vms"
	recordFile   = "record.json"
	keepDir      = "drives"
	executorLog  = "executor.out"
	netNSPrefix  = "fc-"
	rootOnlyMode = 0o700
	secretMode   = 0o600
)

// record is what the driver must undo when a VM ends. It is on the disk before
// the driver changes the owner of a drive. So an agent that starts again can
// find and undo each VM.
type record struct {
	// ID is the ID of the jail, and TaskID is the ID of the task.
	ID     string
	TaskID string

	// UID is the user ID and the group ID of the VM.
	UID int

	// Jail is the directory that the jailer uses for this VM.
	Jail string

	Drives []*drive

	// Executor identifies the helper process of the task. It is nil before
	// the helper starts.
	Executor *executor.State
}

// store has the VMs of this agent in the directory chroot_base:
//
//	vms/<id>/record.json          the record
//	vms/<id>/drives/<name>        a second link to each writable drive
//	jails/<binary>/<id>/root      the root directory of the VM
//
// Only root can read the first two.
type store struct {
	base   string
	uidMin int
	uidMax int
	logger *slog.Logger

	// lock protects the selection of a user ID and the change of the drives.
	lock sync.Mutex
}

// newStore returns the store of a valid configuration.
func newStore(cfg *Config, logger *slog.Logger) *store {
	assert.That(cfg.Enabled && cfg.UIDMin >= firstVMUID, "the configuration must be valid")
	return &store{base: cfg.ChrootBase, uidMin: cfg.UIDMin, uidMax: cfg.UIDMax, logger: logger}
}

// jailID returns the ID of the jail for a task. The same task always has the
// same jail, so the driver can remove the jail of a task that it does not know.
func jailID(taskID string) string {
	sum := sha256.Sum256([]byte(taskID))
	return hex.EncodeToString(sum[:jailIDBytes])
}

// dir is the directory of the driver for the VM id.
func (s *store) dir(id string) string {
	assert.That(len(id) == 2*jailIDBytes, "jailID makes each ID")
	return filepath.Join(s.base, recordsDir, id)
}

// keep is the directory with the second links to the writable drives.
func (s *store) keep(id string) string { return filepath.Join(s.dir(id), keepDir) }

// netNSPath is the path of the network namespace of the VM id.
func netNSPath(id string) string {
	return filepath.Join(nsutil.NetNSRunDir, netNSPrefix+id)
}

// prepare makes the two directories of the store. Only root can use them.
func (s *store) prepare() error {
	for _, d := range []string{s.base, filepath.Join(s.base, recordsDir), filepath.Join(s.base, jailsDir)} {
		if err := os.MkdirAll(d, rootOnlyMode); err != nil {
			return fmt.Errorf("make the directory for the VMs: %w", err)
		}
		info, err := os.Lstat(d)
		if err != nil {
			return err
		}
		if !info.IsDir() || info.Mode().Perm()&^rootOnlyMode != 0 {
			return fmt.Errorf("%s must be a directory with the mode 0700", d)
		}
	}
	return nil
}

// records returns each VM on the disk. A directory with no record is the rest
// of a VM that is gone, or a VM that did not start. It has no user ID.
func (s *store) records() ([]*record, error) {
	entries, err := os.ReadDir(filepath.Join(s.base, recordsDir))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := make([]*record, 0, len(entries))
	for _, e := range entries {
		if len(e.Name()) != 2*jailIDBytes {
			continue
		}
		r, err := s.read(e.Name())
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

// read returns the record of the VM id.
func (s *store) read(id string) (*record, error) {
	path := filepath.Join(s.dir(id), recordFile)
	b, err := os.ReadFile(path) //nolint:gosec // G304: the driver makes the path.
	if err != nil {
		return nil, err
	}
	r := &record{}
	if err := json.Unmarshal(b, r); err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	if r.ID != id || r.UID < firstVMUID || r.Jail == "" {
		return nil, fmt.Errorf("the record %s is not correct", path)
	}
	return r, nil
}

// write puts the record on the disk. A crash leaves the old record or the new
// record, and not a part of one.
func (s *store) write(r *record) error {
	assert.That(r.UID >= firstVMUID && r.Jail != "", "the record must be complete")
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	path := filepath.Join(s.dir(r.ID), recordFile)
	tmp, err := os.OpenFile(path+".new", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, secretMode) //nolint:gosec // G304: the driver makes the path.
	if err != nil {
		return err
	}
	_, err = tmp.Write(b)
	if err == nil {
		err = tmp.Sync()
	}
	if err = errors.Join(err, tmp.Close()); err != nil {
		return fmt.Errorf("write the record of the VM: %w", err)
	}
	return os.Rename(path+".new", path)
}

// freeUID returns a user ID that no VM on the disk has. The caller has the lock.
func (s *store) freeUID() (int, error) {
	list, err := s.records()
	if err != nil {
		return 0, fmt.Errorf("find the user IDs of the VMs: %w", err)
	}
	used := make(map[int]bool, len(list))
	for _, r := range list {
		used[r.UID] = true
	}
	for uid := s.uidMin; uid <= s.uidMax; uid++ {
		if used[uid] {
			continue
		}
		// A process with the ID is a VM that the store does not know, or a
		// mistake in the range. The two are not safe.
		pids, err := pidsOf(uid)
		if err != nil {
			return 0, err
		}
		if len(pids) == 0 {
			return uid, nil
		}
		s.logger.Warn("a process that is not a VM of this agent uses a user ID of the range", "uid", uid)
	}
	return 0, fmt.Errorf("no free user ID from %d to %d", s.uidMin, s.uidMax)
}

// create makes the record and the jail of a new VM, and moves its drives into
// the jail. After an error, the caller calls release.
func (s *store) create(taskID, binary string, drives []*drive) (*record, error) {
	assert.That(filepath.Base(binary) == binary, "the name of the binary has no directory")
	s.lock.Lock()
	defer s.lock.Unlock()
	id := jailID(taskID)
	if err := s.prepare(); err != nil {
		return nil, err
	}
	if _, err := os.Lstat(s.dir(id)); !errors.Is(err, os.ErrNotExist) {
		return nil, errors.Join(errors.New("the task has a VM that is not released"), err)
	}
	files, err := openDrives(drives)
	defer func() {
		for _, f := range files {
			f.close()
		}
	}()
	if err != nil {
		return nil, err
	}
	uid, err := s.freeUID()
	if err != nil {
		return nil, err
	}
	r := &record{
		ID: id, TaskID: taskID, UID: uid, Drives: drives,
		Jail: filepath.Join(s.base, jailsDir, binary, id),
	}
	for _, d := range []string{s.dir(id), s.keep(id), r.root()} {
		if err := os.MkdirAll(d, rootOnlyMode); err != nil {
			return nil, err
		}
	}
	if err := s.write(r); err != nil {
		return nil, err
	}
	for i, d := range drives {
		if err := jailDrive(d, files[i], r.root(), s.keep(id), uid); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// root is the root directory of the VM process.
func (r *record) root() string { return filepath.Join(r.Jail, "root") }

// release removes the VM id: its processes, its hold on the drives, its jail
// and its record. The record goes last, so the driver can do the work again
// after an error or a crash. A VM that is gone is not an error.
func (s *store) release(id string) error {
	s.lock.Lock()
	defer s.lock.Unlock()
	r, err := s.read(id)
	if errors.Is(err, os.ErrNotExist) {
		return os.RemoveAll(s.dir(id))
	}
	if err != nil {
		return err
	}
	if err := killUser(r.UID); err != nil {
		return err
	}
	var errs []error
	for _, d := range r.Drives {
		errs = append(errs, restoreDrive(d, s.keep(id)))
	}
	errs = append(errs, removeNetNS(id))
	// The jail must stay when a drive has the wrong owner. Its link can be
	// the last name of the file.
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("release the VM %s: %w", id, err)
	}
	if err := errors.Join(os.RemoveAll(r.Jail), os.RemoveAll(s.keep(id))); err != nil {
		return err
	}
	return os.RemoveAll(s.dir(id))
}

// makeNetNS makes an empty network namespace. It has only a loopback interface
// that is down.
func makeNetNS(id string) error {
	ns, err := nsutil.NewNS(netNSPrefix + id)
	if err != nil {
		return fmt.Errorf("make the network namespace of the VM: %w", err)
	}
	// The mount keeps the namespace.
	return ns.Close()
}

// removeNetNS removes the network namespace of the VM id.
func removeNetNS(id string) error {
	path := netNSPath(id)
	err := unix.Unmount(path, unix.MNT_DETACH|unix.UMOUNT_NOFOLLOW)
	if err != nil && !errors.Is(err, unix.ENOENT) && !errors.Is(err, unix.EINVAL) {
		return fmt.Errorf("unmount the network namespace: %w", err)
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// older returns true when the last change of the record is before the time t.
func (s *store) older(id string, t time.Time) bool {
	info, err := os.Stat(filepath.Join(s.dir(id), recordFile))
	return err == nil && info.ModTime().Before(t)
}
