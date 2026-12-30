// SPDX-License-Identifier: MPL-2.0

// Package firecracker is the driver for microVMs (ADR-0056). Each task is one
// Firecracker VM under the jailer, with its own user ID, its own root
// directory and no network.
package firecracker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/infrashift/openronin/drivers/shared/eventer"
	"github.com/infrashift/openronin/drivers/shared/executor"
	"github.com/infrashift/openronin/helper/assert"
	"github.com/infrashift/openronin/helper/logging"
	"github.com/infrashift/openronin/helper/pluginutils/loader"
	"github.com/infrashift/openronin/plugins/base"
	"github.com/infrashift/openronin/plugins/drivers"
)

const (
	pluginName    = "firecracker"
	pluginVersion = "0.1.0"

	// taskHandleVersion is the version of the state that this driver writes.
	taskHandleVersion = 1

	// reapPeriod is the time between two searches for VMs with no task. It is
	// also the lowest age of such a VM, so a task that starts is safe.
	reapPeriod = 5 * time.Minute

	// stopLimit is the longest time that DestroyTask waits for the end of a VM.
	stopLimit = 30 * time.Second
)

var (
	// PluginID identifies the driver in the plugin catalog.
	// semscope: allow(NASA-P10-06) The plugin catalog registers this value at start.
	PluginID = loader.PluginID{Name: pluginName, PluginType: base.PluginTypeDriver} //nolint:gochecknoglobals // The plugin catalog registers it.

	// PluginConfig makes the driver for the plugin catalog.
	// semscope: allow(NASA-P10-06) The plugin catalog registers this value at start.
	PluginConfig = &loader.InternalPluginConfig{ //nolint:gochecknoglobals // The plugin catalog registers it.
		Config:  map[string]any{},
		Factory: func(ctx context.Context, l *slog.Logger) any { return NewDriver(ctx, l) },
	}

	// semscope: allow(NASA-P10-06) A sentinel error must be a package value, so callers can check it with errors.Is.
	errNoSignal = errors.New("a VM of the firecracker driver gets no signals")
	// semscope: allow(NASA-P10-06) A sentinel error must be a package value, so callers can check it with errors.Is.
	errNoExec = errors.New("the firecracker driver cannot run a command in a VM")

	// semscope: allow(NASA-P10-06) The compiler checks the interface here. The line has no value at run time.
	_ drivers.DriverPlugin = (*Driver)(nil)
)

// TaskState is the state of a task in its handle. The record in chroot_base
// has the state that release needs.
type TaskState struct {
	Executor   *executor.State
	TaskConfig *drivers.TaskConfig
	PID        int
	StartedAt  time.Time
}

// Driver runs each task as a Firecracker VM.
type Driver struct {
	eventer *eventer.Eventer
	tasks   *taskStore
	ctx     context.Context
	logger  *slog.Logger

	// lock protects config and store.
	lock   sync.RWMutex
	config *Config
	store  *store

	reaper sync.Once
}

// NewDriver returns a driver that stops its work when ctx ends. The VMs
// continue to run.
func NewDriver(ctx context.Context, logger *slog.Logger) drivers.DriverPlugin {
	logger = logging.Named(logger, pluginName)
	return &Driver{
		eventer: eventer.NewEventer(ctx, logger),
		tasks:   newTaskStore(),
		ctx:     ctx,
		logger:  logger,
		config:  newDefaultConfig(),
	}
}

// PluginInfo describes the driver.
func (*Driver) PluginInfo() (*base.PluginInfoResponse, error) {
	return &base.PluginInfoResponse{
		Type:              base.PluginTypeDriver,
		PluginApiVersions: []string{drivers.ApiVersion010},
		PluginVersion:     pluginVersion,
		Name:              pluginName,
	}, nil
}

// NewConfig returns the plugin configuration with its defaults.
func (*Driver) NewConfig() any { return newDefaultConfig() }

// NewTaskConfig returns the task configuration with its defaults.
func (*Driver) NewTaskConfig() any { return newDefaultTaskConfig() }

// SetConfig sets the plugin configuration.
func (d *Driver) SetConfig(cfg *base.Config) error {
	config := newDefaultConfig()
	if len(cfg.PluginConfig) != 0 {
		if err := base.MsgPackDecode(cfg.PluginConfig, config); err != nil {
			return err
		}
	}
	if err := config.check(); err != nil {
		return fmt.Errorf("the configuration of the firecracker driver: %w", err)
	}
	d.lock.Lock()
	defer d.lock.Unlock()
	d.config = config
	if config.Enabled {
		d.store = newStore(config, d.logger)
		d.reaper.Do(func() { go d.reapLoop() })
	}
	return nil
}

// settings returns the configuration and the store. The store is nil when the
// driver was never enabled.
func (d *Driver) settings() (*Config, *store) {
	d.lock.RLock()
	defer d.lock.RUnlock()
	assert.That(d.config != nil, "NewDriver sets the configuration")
	return d.config, d.store
}

// Capabilities describes the functions of the driver. The volume mounts tell
// the driver where the drives are. The VM does not see them as directories.
func (*Driver) Capabilities() (*drivers.Capabilities, error) {
	return &drivers.Capabilities{
		SendSignals:       false,
		Exec:              false,
		FSIsolation:       drivers.FSIsolationImage,
		NetIsolationModes: []drivers.NetIsolationMode{drivers.NetIsolationModeNone},
		MountConfigs:      drivers.MountConfigSupportAll,
	}, nil
}

// StartTask starts the VM of a task.
func (d *Driver) StartTask(cfg *drivers.TaskConfig) (*drivers.TaskHandle, *drivers.DriverNetwork, error) {
	config, vms := d.settings()
	if !config.Enabled {
		return nil, nil, errDisabled
	}
	if _, ok := d.tasks.get(cfg.ID); ok {
		return nil, nil, fmt.Errorf("the task %q runs", cfg.ID)
	}
	task := newDefaultTaskConfig()
	if err := cfg.DecodeDriverConfig(task); err != nil {
		return nil, nil, fmt.Errorf("the driver configuration of the task: %w", err)
	}
	if err := errors.Join(task.check(), checkTask(cfg)); err != nil {
		return nil, nil, err
	}
	drives, err := planDrives(cfg.Mounts, task.Drives)
	if err != nil {
		return nil, nil, err
	}
	err = d.removeEarlier(vms, cfg)
	if err != nil {
		return nil, nil, err
	}
	h, err := d.startVM(config, vms, cfg, task, drives)
	if err != nil {
		return nil, nil, errors.Join(err, vms.release(jailID(cfg.ID)))
	}
	handle := drivers.NewTaskHandle(taskHandleVersion)
	handle.Config = cfg
	state := &TaskState{Executor: h.helper.State(), TaskConfig: cfg, PID: h.pid, StartedAt: h.startedAt}
	if err := handle.SetDriverState(state); err != nil {
		h.kill()
		return nil, nil, errors.Join(err, vms.release(h.id))
	}
	d.tasks.set(cfg.ID, h)
	go h.run()
	return handle, nil, nil
}

// startVM makes the jail and starts the VM. After an error no process of the
// VM runs, and the caller releases the rest.
func (d *Driver) startVM(config *Config, vms *store, cfg *drivers.TaskConfig, task *TaskConfig, drives []*drive) (*taskHandle, error) {
	bins, err := resolveBinaries(config)
	if err != nil {
		return nil, err
	}
	cgroup, err := cgroupPath(cfg)
	if err != nil {
		return nil, err
	}
	r, err := vms.create(cfg.ID, filepath.Base(bins.firecracker), drives)
	if err != nil {
		return nil, err
	}
	memory := guestMemoryMB(cfg.Resources.NomadResources.Memory.MemoryMB)
	err = fillJail(config, task, r, memory)
	if err != nil {
		return nil, err
	}
	err = makeNetNS(r.ID)
	if err != nil {
		return nil, err
	}
	err = limitCgroup(cgroup, cfg.Resources)
	if err != nil {
		return nil, err
	}
	logger := d.logger.With("task_name", cfg.Name, "alloc_id", cfg.AllocID)
	exec, helper, err := executor.CreateExecutor(logger, &executor.Config{
		LogFile: filepath.Join(vms.dir(r.ID), executorLog), LogLevel: "debug",
	})
	if err != nil {
		return nil, err
	}
	h := newTaskHandle(cfg, r.ID, vms, exec, helper, logger)
	r.Executor = helper.State()
	err = vms.write(r)
	if err != nil {
		helper.Kill()
		return nil, err
	}
	command := vmCommand(cfg, cgroup, bins.jailer, jailerArgs(bins.firecracker, vms.base, r), vms.dir(r.ID))
	ps, err := exec.Launch(command)
	if err != nil {
		helper.Kill()
		return nil, fmt.Errorf("start the jailer: %w", err)
	}
	assert.That(ps.Pid > 0, "a process that runs has an ID")
	h.pid = ps.Pid
	logger.Info("started a VM", "jail_id", r.ID, "uid", r.UID, "pid", ps.Pid, "memory_mb", memory)
	return h, nil
}

// RecoverTask finds the VM of a task again after a start of the agent. After
// an error, the client calls DestroyTask, which removes the VM.
func (d *Driver) RecoverTask(handle *drivers.TaskHandle) error {
	if handle == nil || handle.Config == nil {
		return errors.New("the handle of the task is not complete")
	}
	if _, ok := d.tasks.get(handle.Config.ID); ok {
		return nil
	}
	_, vms := d.settings()
	if vms == nil {
		return errDisabled
	}
	var state TaskState
	if err := handle.GetDriverState(&state); err != nil {
		return fmt.Errorf("read the state of the task: %w", err)
	}
	id := jailID(handle.Config.ID)
	if _, err := vms.read(id); err != nil {
		return fmt.Errorf("find the VM of the task: %w", err)
	}
	logger := d.logger.With("task_name", handle.Config.Name, "alloc_id", handle.Config.AllocID)
	exec, helper, err := executor.ReattachToExecutor(state.Executor, logger)
	if err != nil {
		return fmt.Errorf("find the helper of the task: %w", err)
	}
	h := newTaskHandle(handle.Config, id, vms, exec, helper, logger)
	h.pid, h.startedAt = state.PID, state.StartedAt
	d.tasks.set(handle.Config.ID, h)
	go h.run()
	return nil
}

// WaitTask gives the result of the task when the VM is gone and each drive has
// its first owner again.
func (d *Driver) WaitTask(ctx context.Context, taskID string) (<-chan *drivers.ExitResult, error) {
	h, ok := d.tasks.get(taskID)
	if !ok {
		return nil, drivers.ErrTaskNotFound
	}
	ch := make(chan *drivers.ExitResult)
	go func() {
		defer close(ch)
		select {
		case <-ctx.Done():
			return
		case <-d.ctx.Done():
			return
		case <-h.done:
		}
		select {
		case <-ctx.Done():
		case <-d.ctx.Done():
		case ch <- h.result():
		}
	}()
	return ch, nil
}

// StopTask stops the VM. It ignores the time and the signal, because
// Firecracker has no API socket here and cannot ask the guest to stop.
func (d *Driver) StopTask(taskID string, _ time.Duration, _ string) error {
	h, ok := d.tasks.get(taskID)
	if !ok {
		return drivers.ErrTaskNotFound
	}
	return h.stop()
}

// DestroyTask removes the VM of a task. It also removes a VM that this agent
// could not recover.
func (d *Driver) DestroyTask(taskID string, force bool) error {
	h, ok := d.tasks.get(taskID)
	if !ok {
		if _, vms := d.settings(); vms != nil {
			if err := d.removeLost(vms, jailID(taskID)); err != nil {
				return err
			}
		}
		return drivers.ErrTaskNotFound
	}
	if h.active() && !force {
		return errors.New("the VM runs, so the driver does not remove it")
	}
	h.kill()
	select {
	case <-h.done:
	case <-time.After(stopLimit):
		return errors.New("the VM does not stop")
	}
	// The release after the end of the VM can fail. This is the second try.
	// The client does not call again after an error. The task goes in each case,
	// so the reaper finds a VM with no task and tries again.
	err := h.vms.release(h.id)
	d.tasks.remove(taskID)
	return err
}

// InspectTask returns the status of a task.
func (d *Driver) InspectTask(taskID string) (*drivers.TaskStatus, error) {
	h, ok := d.tasks.get(taskID)
	if !ok {
		return nil, drivers.ErrTaskNotFound
	}
	return h.status(), nil
}

// TaskStats gives the resource usage of the VM process each interval.
func (d *Driver) TaskStats(ctx context.Context, taskID string, interval time.Duration) (<-chan *drivers.TaskResourceUsage, error) {
	h, ok := d.tasks.get(taskID)
	if !ok {
		return nil, drivers.ErrTaskNotFound
	}
	return h.exec.Stats(ctx, interval)
}

// TaskEvents gives the events of the driver.
func (d *Driver) TaskEvents(ctx context.Context) (<-chan *drivers.TaskEvent, error) {
	return d.eventer.TaskEvents(ctx)
}

// SignalTask returns an error.
func (*Driver) SignalTask(_, _ string) error { return errNoSignal }

// ExecTask returns an error.
func (*Driver) ExecTask(_ string, _ []string, _ time.Duration) (*drivers.ExecTaskResult, error) {
	return nil, errNoExec
}

// reapLoop removes the VMs with no task until the driver stops. Such a VM is
// there after the agent lost its state.
func (d *Driver) reapLoop() {
	ticker := time.NewTicker(reapPeriod)
	defer ticker.Stop()
	// semscope: allow(NASA-P10-02) The loop ends when the driver stops.
	for {
		select {
		case <-d.ctx.Done():
			return
		case <-ticker.C:
			d.reap(time.Now().Add(-reapPeriod))
		}
	}
}

// reap removes each VM that has no task and a record from before the time t.
func (d *Driver) reap(t time.Time) {
	_, vms := d.settings()
	assert.That(vms != nil, "only an enabled driver looks for VMs")
	list, err := vms.records()
	if err != nil {
		d.logger.Error("failed to list the VMs", "error", err)
		return
	}
	for _, r := range list {
		// The record of a finished task is there only when its release failed.
		if h, ok := d.tasks.get(r.TaskID); (ok && h.active()) || !vms.older(r.ID, t) {
			continue
		}
		d.logger.Warn("removing a VM with no task", "jail_id", r.ID, "task_id", r.TaskID)
		if err := d.removeLost(vms, r.ID); err != nil {
			d.logger.Error("failed to remove a VM with no task", "jail_id", r.ID, "error", err)
		}
	}
}

// removeEarlier removes the VMs of earlier starts of the same task. The client
// starts a task again only after the end of the earlier start, and each start
// has its own ID. After a crash of the agent during a start, the client does
// not know that VM, but the VM has the drives.
func (d *Driver) removeEarlier(vms *store, cfg *drivers.TaskConfig) error {
	assert.That(cfg.AllocID != "" && cfg.Name != "", "checkTask refuses a task with no name")
	list, err := vms.records()
	if err != nil {
		return fmt.Errorf("find the earlier VMs of the task: %w", err)
	}
	for _, r := range list {
		if r.TaskID == cfg.ID || !strings.HasPrefix(r.TaskID, cfg.AllocID+"/"+cfg.Name+"/") {
			continue
		}
		if h, ok := d.tasks.get(r.TaskID); ok && h.active() {
			return fmt.Errorf("an earlier VM of the task runs: %s", r.TaskID)
		}
		if err := d.removeLost(vms, r.ID); err != nil {
			return fmt.Errorf("remove an earlier VM of the task: %w", err)
		}
	}
	return nil
}

// removeLost removes a VM that has no handle, with its helper process.
func (d *Driver) removeLost(vms *store, id string) error {
	r, err := vms.read(id)
	if err == nil && r.Executor != nil {
		// The helper is usually gone. release stops the VM in each case.
		if exec, helper, err := executor.ReattachToExecutor(r.Executor, d.logger); err == nil {
			if err := exec.Shutdown("", 0); err != nil {
				d.logger.Warn("failed to stop the VM with its helper", "jail_id", id, "error", err)
			}
			helper.Kill()
		}
	}
	return vms.release(id)
}
