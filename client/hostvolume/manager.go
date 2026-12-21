// SPDX-License-Identifier: MPL-2.0

// Package hostvolume makes, restores and deletes the dynamic host volumes of
// a client (ADR-0049). It also makes sure that a new writer does not start
// before the last writer of a volume stops.
package hostvolume

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"path/filepath"
	"sync"

	"github.com/infrashift/openronin/client/blockfs"
	cstructs "github.com/infrashift/openronin/client/structs"
	"github.com/infrashift/openronin/helper"
	"github.com/infrashift/openronin/nomad/structs"
)

// StateDB keeps the volumes over a restart of the agent.
type StateDB interface {
	PutHostVolumes(map[string]*cstructs.HostVolumeState) error
	GetHostVolumes() (map[string]*cstructs.HostVolumeState, error)
}

// Mounter does the disk operations of the volumes. The tests use a fake.
type Mounter interface {
	Allocate(path string, size int64) error
	MountImage(image, target, fsType string) error
	Unmount(target string) error
	Mounted(target string) (bool, error)
	MountsBelow(dir string) ([]string, error)
}

// Config is the configuration of a manager.
type Config struct {
	// Dir is the directory of the volumes that the client makes.
	Dir string

	// RegisterPaths has the directories that a registered volume can be in.
	// Without an entry, the client refuses each registered volume.
	RegisterPaths []string
}

// Manager holds the dynamic host volumes of one client.
type Manager struct {
	conf   Config
	logger *slog.Logger
	db     StateDB
	cmds   blockfs.Commands
	mnt    Mounter

	// opLock makes the creates and the deletes run one at a time.
	opLock sync.Mutex

	// lock protects the fields below. A create does not hold it while it
	// makes a file system.
	lock    sync.Mutex
	volumes map[string]*cstructs.HostVolumeState

	// failed has the volumes that Restore could not make ready. It is not in
	// the state database, so the next restart tries them again.
	failed map[string]struct{}

	// changed closes when a holder releases a volume, or when a volume
	// changes.
	changed chan struct{}
}

// NewManager returns a manager with the volumes of the state database.
// Restore makes the volumes ready.
func NewManager(logger *slog.Logger, conf Config, db StateDB) (*Manager, error) {
	vols, err := db.GetHostVolumes()
	if err != nil {
		return nil, fmt.Errorf("failed to read the dynamic host volumes: %w", err)
	}
	if vols == nil {
		vols = make(map[string]*cstructs.HostVolumeState)
	}
	return &Manager{
		conf:    conf,
		logger:  logger.With("component", "host_volumes"),
		db:      db,
		cmds:    blockfs.HostCommands{},
		mnt:     blockfs.HostMounter{},
		volumes: vols,
		failed:  make(map[string]struct{}),
		changed: make(chan struct{}),
	}, nil
}

// copyState returns a copy of one volume.
func copyState(st *cstructs.HostVolumeState) *cstructs.HostVolumeState {
	n := *st
	n.Volume = st.Volume.Copy()
	n.Holders = maps.Clone(st.Holders)
	return &n
}

// save writes the volumes to the state database and wakes the allocations
// that wait. The caller holds lock.
func (m *Manager) save() error {
	out := make(map[string]*cstructs.HostVolumeState, len(m.volumes))
	for id, st := range m.volumes {
		out[id] = copyState(st)
	}
	close(m.changed)
	m.changed = make(chan struct{})
	if err := m.db.PutHostVolumes(out); err != nil {
		return fmt.Errorf("failed to save the dynamic host volumes: %w", err)
	}
	return nil
}

// Restore makes each volume ready after a restart of the agent or the host.
// A volume that fails is not ready, and the scheduler does not use it. Its
// data does not change, and the next restart tries it again.
func (m *Manager) Restore() {
	m.lock.Lock()
	defer m.lock.Unlock()
	for id, st := range m.volumes {
		if !st.Ready {
			m.logger.Warn("a dynamic host volume is not complete: delete it", "volume_id", id, "name", st.Volume.Name)
			continue
		}
		if err := m.restore(st); err != nil {
			m.logger.Error("failed to restore a dynamic host volume", "volume_id", id, "name", st.Volume.Name, "error", err)
			m.failed[id] = struct{}{}
		}
	}
}

// usable tells if a task can use the volume. The caller holds lock.
func (m *Manager) usable(id string) bool {
	st := m.volumes[id]
	_, failed := m.failed[id]
	return st != nil && st.Ready && !failed
}

// Volumes returns the volumes that a task can use, by name.
func (m *Manager) Volumes() map[string]*structs.ClientHostVolumeConfig {
	m.lock.Lock()
	defer m.lock.Unlock()
	out := make(map[string]*structs.ClientHostVolumeConfig, len(m.volumes))
	for id, st := range m.volumes {
		if m.usable(id) {
			out[st.Volume.Name] = &structs.ClientHostVolumeConfig{
				Name:     st.Volume.Name,
				Path:     st.Path,
				ReadOnly: st.Volume.AccessMode == structs.HostVolumeReaderOnly,
				ID:       id,
			}
		}
	}
	return out
}

// HasName tells if the client holds a volume with the name, also when the
// volume is not ready.
func (m *Manager) HasName(name string) bool {
	m.lock.Lock()
	defer m.lock.Unlock()
	return m.byName(name) != nil
}

// byName returns the volume with the name, or nil. The caller holds lock.
func (m *Manager) byName(name string) *cstructs.HostVolumeState {
	for _, st := range m.volumes {
		if st.Volume.Name == name {
			return st
		}
	}
	return nil
}

// Create makes the volume, or registers its path. It is safe to do again
// with the same volume. After an error, the client does not keep the volume.
func (m *Manager) Create(ctx context.Context, vol *structs.HostVolume) error {
	if err := checkVolume(vol); err != nil {
		return err
	}
	m.opLock.Lock()
	defer m.opLock.Unlock()

	done, err := m.startCreate(vol)
	if err != nil || done {
		return err
	}
	path, err := m.make(ctx, vol)
	if err != nil {
		cleanErr := m.remove(vol)
		m.lock.Lock()
		defer m.lock.Unlock()
		if cleanErr == nil {
			delete(m.volumes, vol.ID)
		}
		return errors.Join(err, cleanErr, m.save())
	}
	m.lock.Lock()
	defer m.lock.Unlock()
	st := m.volumes[vol.ID]
	st.Path, st.Ready = path, true
	m.logger.Info("made a dynamic host volume", "volume_id", vol.ID, "name", vol.Name, "backend", vol.Backend)
	return m.save()
}

// checkVolume checks the volume again on the client. The ID becomes a part of
// a path, so it must be a UUID.
func checkVolume(vol *structs.HostVolume) error {
	if vol == nil {
		return errors.New("missing volume")
	}
	if !helper.IsUUID(vol.ID) {
		return fmt.Errorf("invalid volume ID %q", vol.ID)
	}
	// The server sets the pool of the node that it selected.
	check := vol.Copy()
	check.NodePool, check.Constraints = "", nil
	return check.Check()
}

// startCreate saves the volume before the first change of the disk. So the
// client can delete a volume that it did not complete. done is true when the
// volume is ready.
func (m *Manager) startCreate(vol *structs.HostVolume) (done bool, err error) {
	m.lock.Lock()
	defer m.lock.Unlock()

	if st := m.volumes[vol.ID]; st != nil {
		if st.Volume.Name != vol.Name || st.Volume.Namespace != vol.Namespace {
			return false, fmt.Errorf("volume %s has a different name or namespace on this node", vol.ID)
		}
		if st.Ready && !m.usable(vol.ID) {
			return false, fmt.Errorf("volume %s failed to restore: read the log of the client", vol.ID)
		}
		return st.Ready, nil
	}
	if old := m.byName(vol.Name); old != nil {
		if err := m.forget(old); err != nil {
			return false, err
		}
	}
	m.volumes[vol.ID] = &cstructs.HostVolumeState{Volume: vol.Copy()}
	return false, m.save()
}

// forget removes an old volume from the client. The servers permit a name one
// time on a node, so they do not know a volume with the same name and a
// different ID. A forced delete of the old volume causes this. The data of
// the old volume stays on the disk. The caller holds lock.
func (m *Manager) forget(old *cstructs.HostVolumeState) error {
	if len(old.Holders) > 0 {
		return fmt.Errorf("allocations use the old volume %s with the name %q", old.Volume.ID, old.Volume.Name)
	}
	if old.Volume.Backend == structs.HostVolumeBackendImage {
		if err := m.unmountImage(old.Volume.ID); err != nil {
			return err
		}
	}
	m.logger.Warn("the servers do not know a dynamic host volume, so the client does not use it now: its data stays on the disk",
		"volume_id", old.Volume.ID, "name", old.Volume.Name, "path", m.dataPath(old.Volume))
	delete(m.volumes, old.Volume.ID)
	delete(m.failed, old.Volume.ID)
	return nil
}

// Delete deletes the volume and its data. It does not change the data of a
// registered path. A volume that the client does not know is not an error.
func (m *Manager) Delete(vol *structs.HostVolume) error {
	if vol == nil {
		return errors.New("missing volume")
	}
	m.opLock.Lock()
	defer m.opLock.Unlock()

	known, err := m.startDelete(vol)
	if err != nil || known == nil {
		return err
	}
	if err := m.remove(known); err != nil {
		return err
	}
	m.lock.Lock()
	defer m.lock.Unlock()
	delete(m.volumes, known.ID)
	delete(m.failed, known.ID)
	m.logger.Info("deleted a dynamic host volume", "volume_id", known.ID, "name", known.Name, "backend", known.Backend)
	return m.save()
}

// startDelete makes the volume not ready and returns the record of the
// client. It returns nil if the client does not know the volume.
func (m *Manager) startDelete(vol *structs.HostVolume) (*structs.HostVolume, error) {
	m.lock.Lock()
	defer m.lock.Unlock()
	st := m.volumes[vol.ID]
	switch {
	case st == nil:
		return nil, nil
	case st.Volume.Namespace != vol.Namespace:
		return nil, fmt.Errorf("volume %s has a different namespace on this node", vol.ID)
	case len(st.Holders) > 0:
		return nil, fmt.Errorf("%d allocations on the node use the volume %s", len(st.Holders), vol.ID)
	}
	st.Ready = false
	return st.Volume.Copy(), m.save()
}

// Reserve records that the allocation uses the volume. It waits while a
// different allocation writes a single-writer volume. The scheduler places
// the new writer when the server stops the last writer, but the last writer
// possibly still runs. A second call for one allocation returns immediately,
// for example after a restart of the agent.
func (m *Manager) Reserve(ctx context.Context, volumeID, allocID string, write bool) error {
	last := ""
	for ctx.Err() == nil {
		wait, holder, err := m.tryReserve(volumeID, allocID, write)
		if err != nil || holder == "" {
			return err
		}
		if last == "" {
			m.logger.Info("waiting for the last writer of a host volume", "volume_id", volumeID, "alloc_id", allocID, "holder", holder)
		}
		last = holder
		select {
		case <-wait:
		case <-ctx.Done():
		}
	}
	return fmt.Errorf("allocation %s writes the host volume %s: %w", last, volumeID, ctx.Err())
}

// tryReserve records the allocation, or returns the allocation that stops it
// and a channel that closes at the next change.
func (m *Manager) tryReserve(volumeID, allocID string, write bool) (changed <-chan struct{}, holder string, err error) {
	m.lock.Lock()
	defer m.lock.Unlock()
	st := m.volumes[volumeID]
	if !m.usable(volumeID) {
		return nil, "", fmt.Errorf("host volume %s is not ready on this node", volumeID)
	}
	if write && st.Volume.AccessMode == structs.HostVolumeReaderOnly {
		return nil, "", fmt.Errorf("host volume %s permits only readers", volumeID)
	}
	if write && st.Volume.AccessMode == structs.HostVolumeSingleWriter {
		for id, writes := range st.Holders {
			if id != allocID && writes {
				return m.changed, id, nil
			}
		}
	}
	if old, ok := st.Holders[allocID]; ok && (old || !write) {
		return nil, "", nil
	}
	if st.Holders == nil {
		st.Holders = make(map[string]bool)
	}
	st.Holders[allocID] = write
	return nil, "", m.save()
}

// Release records that the allocation does not use its volumes now.
func (m *Manager) Release(allocID string) error {
	m.lock.Lock()
	defer m.lock.Unlock()
	return m.release(map[string]struct{}{allocID: {}})
}

// Prune releases the volumes of the allocations that the client does not
// have. The client calls it one time after it restored its allocations.
func (m *Manager) Prune(allocs map[string]struct{}) error {
	m.lock.Lock()
	defer m.lock.Unlock()
	gone := make(map[string]struct{})
	for _, st := range m.volumes {
		for id := range st.Holders {
			if _, ok := allocs[id]; !ok {
				gone[id] = struct{}{}
			}
		}
	}
	return m.release(gone)
}

// release removes the allocations from each volume. The caller holds lock.
func (m *Manager) release(allocIDs map[string]struct{}) error {
	count := 0
	for _, st := range m.volumes {
		for id := range allocIDs {
			if _, ok := st.Holders[id]; ok {
				delete(st.Holders, id)
				count++
			}
		}
	}
	if count == 0 {
		return nil
	}
	return m.save()
}

// volumeDir is the directory of a directory volume, and the mount point of an
// image volume.
func (m *Manager) volumeDir(id string) string {
	return filepath.Join(m.conf.Dir, id)
}

// imagePath is the file of an image volume.
func (m *Manager) imagePath(id string) string {
	return filepath.Join(m.conf.Dir, id+".img")
}

// dataPath is the path that holds the data of the volume on the disk.
func (m *Manager) dataPath(vol *structs.HostVolume) string {
	switch vol.Backend {
	case structs.HostVolumeBackendPath:
		return vol.Path
	case structs.HostVolumeBackendImage:
		return m.imagePath(vol.ID)
	}
	return m.volumeDir(vol.ID)
}
