// SPDX-License-Identifier: MPL-2.0

package allocrunner

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/infrashift/openronin/client/allocrunner/interfaces"
	"github.com/infrashift/openronin/nomad/structs"
)

// hostVolumeManager records which allocations use the dynamic host volumes.
// The tests use a fake.
type hostVolumeManager interface {
	Reserve(ctx context.Context, volumeID, allocID string, write bool) error
	Release(allocID string) error
}

// hostVolumeHook records that an allocation uses its dynamic host volumes
// (ADR-0049). Before the tasks start, it waits until the last writer of a
// single-writer volume stops. After the tasks stop, it releases the volumes.
type hostVolumeHook struct {
	alloc  *structs.Allocation
	mgr    hostVolumeManager
	ctx    context.Context
	cancel context.CancelFunc
}

// newHostVolumeHook returns the host volume hook of alloc.
func newHostVolumeHook(alloc *structs.Allocation, mgr hostVolumeManager) *hostVolumeHook {
	ctx, cancel := context.WithCancel(context.Background())
	return &hostVolumeHook{alloc: alloc, mgr: mgr, ctx: ctx, cancel: cancel}
}

// Name returns the name of the hook.
func (*hostVolumeHook) Name() string {
	return "host_volumes"
}

// Prerun waits for each dynamic volume of the allocation.
func (h *hostVolumeHook) Prerun() error {
	if len(h.alloc.HostVolumeIDs) == 0 {
		return nil
	}
	tg := h.alloc.Job.LookupTaskGroup(h.alloc.TaskGroup)
	if h.mgr == nil || tg == nil {
		return errors.New("this client cannot use the dynamic host volumes of the allocation")
	}
	for _, name := range slices.Sorted(maps.Keys(h.alloc.HostVolumeIDs)) {
		req := tg.Volumes[name]
		write := req == nil || !req.ReadOnly
		if err := h.mgr.Reserve(h.ctx, h.alloc.HostVolumeIDs[name], h.alloc.ID, write); err != nil {
			return fmt.Errorf("host volume %q: %w", name, err)
		}
	}
	return nil
}

// Update stops the wait when the server stops the allocation.
func (h *hostVolumeHook) Update(req *interfaces.RunnerUpdateRequest) error {
	if req.Alloc != nil && req.Alloc.ServerTerminalStatus() {
		h.cancel()
	}
	return nil
}

// Postrun releases the volumes after the tasks stopped.
func (h *hostVolumeHook) Postrun() error {
	h.cancel()
	if len(h.alloc.HostVolumeIDs) == 0 || h.mgr == nil {
		return nil
	}
	return h.mgr.Release(h.alloc.ID)
}

// Shutdown stops the wait when the agent stops. The allocation keeps its
// volumes, because its tasks still run.
func (h *hostVolumeHook) Shutdown() {
	h.cancel()
}

// Destroy stops the wait.
func (h *hostVolumeHook) Destroy() error {
	h.cancel()
	return nil
}
