// SPDX-License-Identifier: MPL-2.0

package firecracker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/infrashift/openronin/drivers/shared/executor"
	"github.com/infrashift/openronin/helper/assert"
	"github.com/infrashift/openronin/plugins/drivers"
)

// taskHandle is a VM that this agent started or found again.
type taskHandle struct {
	id     string
	vms    *store
	exec   executor.Executor
	helper *executor.Helper
	logger *slog.Logger
	config *drivers.TaskConfig
	pid    int

	startedAt time.Time

	// done closes when the VM is gone and its drives are back.
	done chan struct{}

	// lock protects the fields below.
	lock        sync.RWMutex
	state       drivers.TaskState
	completedAt time.Time
	exit        *drivers.ExitResult
}

// newTaskHandle returns the handle of a VM. Its loop run is not active.
func newTaskHandle(cfg *drivers.TaskConfig, id string, vms *store, exec executor.Executor, helper *executor.Helper, logger *slog.Logger) *taskHandle {
	assert.That(cfg != nil && vms != nil && exec != nil && helper != nil, "a VM has a task, a store and a helper")
	return &taskHandle{
		id: id, vms: vms, exec: exec, helper: helper, logger: logger, config: cfg,
		startedAt: time.Now().Round(time.Millisecond),
		done:      make(chan struct{}),
		state:     drivers.TaskStateRunning,
	}
}

// run waits for the end of the VM, gives the drives back and then publishes
// the result. So a user of the result disk never sees a file of the VM user.
func (h *taskHandle) run() {
	defer close(h.done)
	ps, err := h.exec.Wait(context.Background())
	exit := &drivers.ExitResult{}
	state, completed := drivers.TaskStateExited, time.Now()
	if err != nil {
		state = drivers.TaskStateUnknown
		exit.Err = fmt.Errorf("wait for the VM: %w", err)
	} else {
		exit.ExitCode, exit.Signal, completed = ps.ExitCode, ps.Signal, ps.Time
		exit.OOMKilled = h.oomKilled()
	}
	if err := h.vms.release(h.id); err != nil {
		h.logger.Error("failed to release a VM", "jail_id", h.id, "error", err)
		exit.Err = errors.Join(exit.Err, err)
	}
	h.lock.Lock()
	defer h.lock.Unlock()
	h.state, h.completedAt, h.exit = state, completed, exit
}

// oomKilled returns true when the kernel stopped a process of the task because
// of the memory limit.
func (h *taskHandle) oomKilled() bool {
	path, err := cgroupPath(h.config)
	if err != nil {
		return false
	}
	b, err := os.ReadFile(filepath.Join(path, "memory.events")) //nolint:gosec // G304: the driver makes the path.
	if err != nil {
		return false
	}
	for line := range strings.Lines(string(b)) {
		key, value, found := strings.Cut(strings.TrimSpace(line), " ")
		if found && key == "oom_kill" {
			return value != "0"
		}
	}
	return false
}

// active returns true until the result of the VM is ready.
func (h *taskHandle) active() bool {
	h.lock.RLock()
	defer h.lock.RUnlock()
	return h.state == drivers.TaskStateRunning
}

// result returns the exit result. The caller waits for done first.
func (h *taskHandle) result() *drivers.ExitResult {
	h.lock.RLock()
	defer h.lock.RUnlock()
	assert.That(h.exit != nil, "the result is ready when done closes")
	return h.exit.Copy()
}

// status returns the status for InspectTask.
func (h *taskHandle) status() *drivers.TaskStatus {
	h.lock.RLock()
	defer h.lock.RUnlock()
	return &drivers.TaskStatus{
		ID:          h.config.ID,
		Name:        h.config.Name,
		State:       h.state,
		StartedAt:   h.startedAt,
		CompletedAt: h.completedAt,
		ExitResult:  h.exit,
		DriverAttributes: map[string]string{
			"pid":     strconv.Itoa(h.pid),
			"jail_id": h.id,
		},
	}
}

// stop stops the VM process and each other process in its cgroup.
func (h *taskHandle) stop() error {
	if err := h.exec.Shutdown("", 0); err != nil && !h.helper.Exited() {
		return fmt.Errorf("stop the VM: %w", err)
	}
	return nil
}

// kill stops the VM and its helper. After that, release stops each
// process that remains.
func (h *taskHandle) kill() {
	if h.helper.Exited() {
		return
	}
	if err := h.stop(); err != nil {
		h.logger.Error("failed to stop a VM", "jail_id", h.id, "error", err)
	}
	h.helper.Kill()
}

// taskStore has the handle of each task.
type taskStore struct {
	lock    sync.RWMutex
	handles map[string]*taskHandle
}

func newTaskStore() *taskStore {
	return &taskStore{handles: make(map[string]*taskHandle)}
}

func (s *taskStore) get(id string) (*taskHandle, bool) {
	s.lock.RLock()
	defer s.lock.RUnlock()
	h, ok := s.handles[id]
	return h, ok
}

func (s *taskStore) set(id string, h *taskHandle) {
	assert.That(id != "" && h != nil, "a task has an ID and a handle")
	s.lock.Lock()
	defer s.lock.Unlock()
	s.handles[id] = h
}

func (s *taskStore) remove(id string) {
	s.lock.Lock()
	defer s.lock.Unlock()
	delete(s.handles, id)
}
