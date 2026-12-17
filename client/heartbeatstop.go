// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"log/slog"
	"sync"
	"time"

	"github.com/infrashift/openronin/client/allocrunner/interfaces"
	"github.com/infrashift/openronin/nomad/structs"
)

type heartbeatStop struct {
	lastOk        time.Time
	startupGrace  time.Time
	allocInterval map[string]time.Duration
	allocHookCh   chan *structs.Allocation
	getRunner     func(string) (interfaces.AllocRunner, error)
	logger        *slog.Logger
	shutdownCh    chan struct{}
	lock          *sync.RWMutex
}

func newHeartbeatStop(
	getRunner func(string) (interfaces.AllocRunner, error),
	timeout time.Duration,
	logger *slog.Logger,
	shutdownCh chan struct{}) *heartbeatStop {

	h := &heartbeatStop{
		startupGrace:  time.Now().Add(timeout),
		allocInterval: make(map[string]time.Duration),
		allocHookCh:   make(chan *structs.Allocation),
		getRunner:     getRunner,
		logger:        logger,
		shutdownCh:    shutdownCh,
		lock:          &sync.RWMutex{},
	}

	return h
}

// allocHook is called after (re)storing a new AllocRunner in the client. It registers the
// allocation to be stopped if the taskgroup is configured appropriately
func (h *heartbeatStop) allocHook(alloc *structs.Allocation) {
	tg := allocTaskGroup(alloc)
	if tg.StopAfterClientDisconnect != nil {
		h.allocHookCh <- alloc
	}
}

// shouldStop is called on a restored alloc to determine if lastOk is sufficiently in the
// past that it should be prevented from restarting
func (h *heartbeatStop) shouldStop(alloc *structs.Allocation) bool {
	tg := allocTaskGroup(alloc)
	if tg.StopAfterClientDisconnect != nil {
		return h.shouldStopAfter(time.Now(), *tg.StopAfterClientDisconnect)
	}
	return false
}

func (h *heartbeatStop) shouldStopAfter(now time.Time, interval time.Duration) bool {
	lastOk := h.getLastOk()
	if lastOk.IsZero() {
		return now.After(h.startupGrace)
	}
	return now.After(lastOk.Add(interval))
}

// heartbeatStopMaxInterval is the longest time between two checks for
// allocations to stop.
const heartbeatStopMaxInterval = 5 * time.Second

// watch is a loop that checks for allocations that should be stopped. It also manages the
// registration of allocs to be stopped in a single thread.
func (h *heartbeatStop) watch() {
	// If we never manage to successfully contact the server, we want to stop our allocs
	// after duration + start time
	h.setLastOk(time.Now())
	interval := h.checkInterval()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	// semscope: allow(NASA-P10-02) The loop runs while the client runs. It ends when shutdownCh closes.
	for {
		select {
		case alloc := <-h.allocHookCh:
			tg := allocTaskGroup(alloc)
			if tg.StopAfterClientDisconnect != nil {
				h.lock.Lock()
				h.allocInterval[alloc.ID] = *tg.StopAfterClientDisconnect
				h.lock.Unlock()
			}

		case <-ticker.C:
			h.stopExpired(time.Now())

		case <-h.shutdownCh:
			return
		}

		// Change the ticker only when the shortest interval changes. A new
		// allocation with a longer interval does not move the next check.
		if next := h.checkInterval(); next != interval {
			interval = next
			ticker.Reset(interval)
		}
	}
}

// checkInterval returns the time between two checks: the shortest stop
// interval of the allocations, at most heartbeatStopMaxInterval.
func (h *heartbeatStop) checkInterval() time.Duration {
	interval := heartbeatStopMaxInterval
	for _, t := range h.allocInterval {
		if t > 0 && t < interval {
			interval = t
		}
	}
	return interval
}

// stopExpired stops each allocation whose stop interval passed since the
// last good heartbeat. Only the watch loop calls it.
func (h *heartbeatStop) stopExpired(now time.Time) {
	for allocID, d := range h.allocInterval {
		if !h.shouldStopAfter(now, d) {
			continue
		}
		if err := h.stopAlloc(allocID); err != nil {
			h.logger.Warn("error stopping on heartbeat timeout", "alloc", allocID, "error", err)
			continue
		}
		h.lock.Lock()
		delete(h.allocInterval, allocID)
		h.lock.Unlock()
	}
}

// watches tells if the watch loop has the allocation. Only the watch loop
// writes allocInterval, and it takes the lock for each write. So it can read
// the map without the lock, but other goroutines must use this function.
func (h *heartbeatStop) watches(allocID string) bool {
	h.lock.RLock()
	defer h.lock.RUnlock()
	_, ok := h.allocInterval[allocID]
	return ok
}

// setLastOk sets the last known good heartbeat time to the current time, and persists that time to disk
func (h *heartbeatStop) setLastOk(t time.Time) {
	h.lock.Lock()
	defer h.lock.Unlock()
	h.lastOk = t
}

func (h *heartbeatStop) getLastOk() time.Time {
	h.lock.RLock()
	defer h.lock.RUnlock()
	return h.lastOk
}

// stopAlloc actually stops the allocation
func (h *heartbeatStop) stopAlloc(allocID string) error {
	runner, err := h.getRunner(allocID)
	if err != nil {
		return err
	}

	h.logger.Debug("stopping alloc for stop_after_client_disconnect", "alloc", allocID)

	runner.Destroy()
	return nil
}

func allocTaskGroup(alloc *structs.Allocation) *structs.TaskGroup {
	for _, tg := range alloc.Job.TaskGroups {
		if tg.Name == alloc.TaskGroup {
			return tg
		}
	}
	return nil
}
