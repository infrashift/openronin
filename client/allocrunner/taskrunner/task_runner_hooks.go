// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package taskrunner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"sync"
	"time"

	"github.com/LK4D4/joincontext"
	multierror "github.com/hashicorp/go-multierror"
	"github.com/infrashift/openronin/client/allocrunner/interfaces"
	"github.com/infrashift/openronin/client/allocrunner/taskrunner/state"
	"github.com/infrashift/openronin/client/misotokens"
	"github.com/infrashift/openronin/helper/logging"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/plugins/drivers"
)

// hookResources captures the resources for the task provided by hooks.
type hookResources struct {
	Devices []*drivers.DeviceConfig
	Mounts  []*drivers.MountConfig
	sync.RWMutex
}

func (h *hookResources) setDevices(d []*drivers.DeviceConfig) {
	h.Lock()
	h.Devices = d
	h.Unlock()
}

// addDevices adds each device of d that the task does not have yet. Two
// hooks give devices: the device hook and the volume hook.
func (h *hookResources) addDevices(d []*drivers.DeviceConfig) {
	h.Lock()
	defer h.Unlock()
	for _, dev := range d {
		if !hasDevice(h.Devices, dev) {
			h.Devices = append(h.Devices, dev)
		}
	}
}

// hasDevice tells if devices has a device equal to dev.
func hasDevice(devices []*drivers.DeviceConfig, dev *drivers.DeviceConfig) bool {
	for _, d := range devices {
		if *d == *dev {
			return true
		}
	}
	return false
}

func (h *hookResources) getDevices() []*drivers.DeviceConfig {
	h.RLock()
	defer h.RUnlock()
	return h.Devices
}

func (h *hookResources) setMounts(m []*drivers.MountConfig) {
	h.Lock()
	h.Mounts = m
	h.Unlock()
}

func (h *hookResources) getMounts() []*drivers.MountConfig {
	h.RLock()
	defer h.RUnlock()
	return h.Mounts
}

// initHooks initializes the tasks hooks.
func (tr *TaskRunner) initHooks() {
	hookLogger := logging.Named(tr.logger, "task_hook")
	task := tr.Task()

	tr.logmonHookConfig = newLogMonHookConfig(task.Name, task.LogConfig, tr.taskDir.LogDir)

	// Add the hook resources
	tr.hookResources = &hookResources{}

	// Create the task directory hook. This is run first to ensure the
	// directory path exists for other hooks.
	alloc := tr.Alloc()
	tr.runnerHooks = []interfaces.TaskHook{
		newValidateHook(tr.clientConfig, hookLogger),
		newTaskDirHook(tr, hookLogger),
		newIdentityHook(tr, hookLogger),
		newLogMonHook(tr, hookLogger),
		newDispatchHook(alloc, hookLogger),
		newVolumeHook(tr, hookLogger),
		newArtifactHook(tr, tr.getter, hookLogger),
		newStatsHook(tr, tr.clientConfig.StatsCollectionInterval, hookLogger),
		newDeviceHook(tr.devicemanager, hookLogger),
		newAPIHook(tr.shutdownCtx, tr.clientConfig.APIListenerRegistrar, hookLogger),
	}

	// If Vault is enabled, add the hook
	if task.Vault != nil {
		tr.runnerHooks = append(tr.runnerHooks, newVaultHook(&vaultHookConfig{
			vaultBlock: task.Vault,
			client:     tr.vaultClient,
			events:     tr,
			lifecycle:  tr,
			updater:    tr,
			logger:     hookLogger,
			alloc:      tr.Alloc(),
			task:       tr.taskName,
			identities: tr.identitySourceFor(structs.WorkloadIdentityVaultName),
		}))
	}

	// Get the consul namespace for the TG of the allocation.
	consulNamespace := tr.alloc.MisoNamespace()

	// Identify the service registration provider, which can differ from the
	// Consul namespace depending on which provider is used.
	serviceProviderNamespace := tr.alloc.ServiceProviderNamespace()

	// A Connect task, and a task with the identity miso_default, log in to
	// OpenMiso for a token of their own (ADR-0046, ADR-0050). The hook runs
	// before the template hook, so the templates use the token. It runs only
	// when the client has an OpenMiso token, which tells that OpenMiso has
	// ACLs.
	usesMiso := task.UsesConnect() || task.IdentityByName(structs.WorkloadIdentityMisoName) != nil
	if usesMiso && tr.clientConfig.ConsulConfig.Token != "" {
		tr.runnerHooks = append(tr.runnerHooks, newSIDSHook(sidsHookConfig{
			allocID:    tr.allocID,
			task:       tr.Task(),
			client:     tr.siClient,
			identities: tr.identitySourceFor(structs.WorkloadIdentityMisoName),
			lifecycle:  tr,
			resetter:   tr,
			updater:    tr,
			logger:     hookLogger,
		}))
	}

	// If there are templates is enabled, add the hook
	if len(task.Templates) != 0 {
		tr.runnerHooks = append(tr.runnerHooks, newTemplateHook(&templateHookConfig{
			logger:          hookLogger,
			lifecycle:       tr,
			events:          tr,
			templates:       task.Templates,
			clientConfig:    tr.clientConfig,
			envBuilder:      tr.envBuilder,
			consulNamespace: consulNamespace,
		}))
	}

	// Always add the service hook. A task with no services on initial registration
	// may be updated to include services, which must be handled with this hook.
	tr.runnerHooks = append(tr.runnerHooks, newServiceHook(serviceHookConfig{
		alloc:             tr.Alloc(),
		task:              tr.Task(),
		providerNamespace: serviceProviderNamespace,
		serviceRegHandler: tr.serviceRegHandler,
		restarter:         tr,
		serviceLogin:      tr.serviceTokensConfig(hookLogger),
		logger:            hookLogger,
	}))

	// A Connect sidecar proxy or a Connect native task reads the token of
	// the sidsHook above.
	if task.UsesConnect() {
		if task.UsesConnectSidecar() {
			tr.runnerHooks = append(tr.runnerHooks,
				newEnvoyVersionHook(newEnvoyVersionHookConfig(alloc, tr.consulProxiesClient, hookLogger)),
				newEnvoyBootstrapHook(newEnvoyBootstrapHookConfig(alloc, tr.clientConfig.ConsulConfig, consulNamespace, hookLogger)),
			)
		} else if task.Kind.IsConnectNative() {
			tr.runnerHooks = append(tr.runnerHooks, newConnectNativeHook(
				newConnectNativeHookConfig(alloc, tr.clientConfig.ConsulConfig, hookLogger),
			))
		}
	}

	// Always add the script checks hook. A task with no script check hook on
	// initial registration may be updated to include script checks, which must
	// be handled with this hook.
	tr.runnerHooks = append(tr.runnerHooks, newScriptCheckHook(scriptCheckHookConfig{
		alloc:  tr.Alloc(),
		task:   tr.Task(),
		consul: tr.consulServiceClient,
		logger: hookLogger,
	}))

	// If this task driver has remote capabilities, add the remote task
	// hook.
	if tr.driverCapabilities.RemoteTasks {
		tr.runnerHooks = append(tr.runnerHooks, newRemoteTaskHook(tr, hookLogger))
	}
}

// serviceTokensConfig returns the configuration of the OpenMiso tokens of the
// task services (ADR-0050). It returns nil when the client has no OpenMiso
// token, because then OpenMiso has no ACLs. The file of the tokens is in the
// private directory of the task, which the task does not mount.
func (tr *TaskRunner) serviceTokensConfig(logger *slog.Logger) *misotokens.Config {
	if tr.clientConfig.ConsulConfig == nil || tr.clientConfig.ConsulConfig.Token == "" || tr.siClient == nil {
		return nil
	}
	return &misotokens.Config{
		AllocID:   tr.allocID,
		Task:      tr.taskName,
		Signer:    misotokens.NewSigner(tr.rpcClient, tr.clientConfig, tr.allocID, tr.taskName),
		Login:     tr.siClient,
		Logger:    logger,
		StateFile: filepath.Join(tr.taskDir.PrivateDir, "miso-service-tokens.json"),
	}
}

func (tr *TaskRunner) emitHookError(err error, hookName string) {
	var taskEvent *structs.TaskEvent
	if herr, ok := err.(*hookError); ok {
		taskEvent = herr.taskEvent
	} else {
		message := fmt.Sprintf("%s: %v", hookName, err)
		taskEvent = structs.NewTaskEvent(structs.TaskHookFailed).SetMessage(message)
	}

	tr.EmitEvent(taskEvent)
}

// errPrestartSkipped is the error of prestart when the allocation is
// terminal. The hooks did not run, so the task must not start.
//
// semscope: allow(NASA-P10-06) A sentinel error must be a package value, so callers can check it with errors.Is.
var errPrestartSkipped = errors.New("prestart hooks skipped: allocation is terminal")

// prestart runs the prestart hooks of the task runner. It returns
// errPrestartSkipped when the allocation is terminal.
func (tr *TaskRunner) prestart() error {
	// Determine if the allocation is terminal and we should avoid running
	// prestart hooks.
	if tr.shouldShutdown() {
		logging.Trace(tr.logger, "skipping prestart hooks since allocation is terminal")
		return errPrestartSkipped
	}

	if logging.IsTrace(tr.logger) {
		start := time.Now()
		logging.Trace(tr.logger, "running prestart hooks", "start", start)
		defer func() {
			end := time.Now()
			logging.Trace(tr.logger, "finished prestart hooks", "end", end, "duration", end.Sub(start))
		}()
	}

	// use a join context to allow any blocking pre-start hooks
	// to be canceled by either killCtx or shutdownCtx
	joinedCtx, joinedCancel := joincontext.Join(tr.killCtx, tr.shutdownCtx)
	defer joinedCancel()

	alloc := tr.Alloc()

	for _, hook := range tr.runnerHooks {
		pre, ok := hook.(interfaces.TaskPrestartHook)
		if !ok {
			continue
		}

		name := pre.Name()

		// Build the request
		req := interfaces.TaskPrestartRequest{
			Alloc:         alloc,
			Task:          tr.Task(),
			TaskDir:       tr.taskDir,
			TaskEnv:       tr.envBuilder.Build(),
			TaskResources: tr.taskResources,
		}

		origHookState := tr.hookState(name)
		if origHookState != nil {
			if origHookState.PrestartDone {
				logging.Trace(tr.logger, "skipping done prestart hook", "name", pre.Name())

				// Always set env vars from hooks
				if name == HookNameDevices {
					tr.envBuilder.SetDeviceHookEnv(name, origHookState.Env)
				} else {
					tr.envBuilder.SetHookEnv(name, origHookState.Env)
				}

				continue
			}

			// Give the hook it's old data
			req.PreviousState = origHookState.Data
		}

		req.VaultToken = tr.getVaultToken()
		req.MisoToken = tr.getMisoToken()

		// Time the prestart hook
		var start time.Time
		if logging.IsTrace(tr.logger) {
			start = time.Now()
			logging.Trace(tr.logger, "running prestart hook", "name", name, "start", start)
		}

		// Run the prestart hook
		var resp interfaces.TaskPrestartResponse
		if err := pre.Prestart(joinedCtx, &req, &resp); err != nil {
			tr.emitHookError(err, name)
			return structs.WrapRecoverable(fmt.Sprintf("prestart hook %q failed: %v", name, err), err)
		}

		// Store the hook state
		{
			hookState := &state.HookState{
				Data:         resp.State,
				PrestartDone: resp.Done,
				Env:          resp.Env,
			}

			// Store and persist local state if the hook state has changed
			if !hookState.Equal(origHookState) {
				tr.stateLock.Lock()
				tr.localState.Hooks[name] = hookState
				tr.stateLock.Unlock()

				if err := tr.persistLocalState(); err != nil {
					return err
				}
			}
		}

		// Store the environment variables returned by the hook
		if name == HookNameDevices {
			tr.envBuilder.SetDeviceHookEnv(name, resp.Env)
		} else {
			tr.envBuilder.SetHookEnv(name, resp.Env)
		}

		// Store the resources
		if len(resp.Devices) != 0 {
			tr.hookResources.addDevices(resp.Devices)
		}
		if len(resp.Mounts) != 0 {
			tr.hookResources.setMounts(resp.Mounts)
		}

		if logging.IsTrace(tr.logger) {
			end := time.Now()
			logging.Trace(tr.logger, "finished prestart hook", "name", name, "end", end, "duration", end.Sub(start))
		}
	}

	return nil
}

// poststart is used to run the runners poststart hooks.
func (tr *TaskRunner) poststart() error {
	if logging.IsTrace(tr.logger) {
		start := time.Now()
		logging.Trace(tr.logger, "running poststart hooks", "start", start)
		defer func() {
			end := time.Now()
			logging.Trace(tr.logger, "finished poststart hooks", "end", end, "duration", end.Sub(start))
		}()
	}

	handle := tr.getDriverHandle()
	net := handle.Network()

	// Pass the lazy handle to the hooks so even if the driver exits and we
	// launch a new one (external plugin), the handle will refresh.
	lazyHandle := NewLazyHandle(tr.shutdownCtx, tr.getDriverHandle, tr.logger)

	var merr multierror.Error
	for _, hook := range tr.runnerHooks {
		post, ok := hook.(interfaces.TaskPoststartHook)
		if !ok {
			continue
		}

		name := post.Name()
		var start time.Time
		if logging.IsTrace(tr.logger) {
			start = time.Now()
			logging.Trace(tr.logger, "running poststart hook", "name", name, "start", start)
		}

		req := interfaces.TaskPoststartRequest{
			DriverExec:    lazyHandle,
			DriverNetwork: net,
			DriverStats:   lazyHandle,
			TaskEnv:       tr.envBuilder.Build(),
		}
		var resp interfaces.TaskPoststartResponse
		if err := post.Poststart(tr.killCtx, &req, &resp); err != nil {
			tr.emitHookError(err, name)
			merr.Errors = append(merr.Errors, fmt.Errorf("poststart hook %q failed: %v", name, err))
		}

		// No need to persist as PoststartResponse is currently empty

		if logging.IsTrace(tr.logger) {
			end := time.Now()
			logging.Trace(tr.logger, "finished poststart hooks", "name", name, "end", end, "duration", end.Sub(start))
		}
	}

	return merr.ErrorOrNil()
}

// exited is used to run the exited hooks before a task is stopped.
func (tr *TaskRunner) exited() error {
	if logging.IsTrace(tr.logger) {
		start := time.Now()
		logging.Trace(tr.logger, "running exited hooks", "start", start)
		defer func() {
			end := time.Now()
			logging.Trace(tr.logger, "finished exited hooks", "end", end, "duration", end.Sub(start))
		}()
	}

	var merr multierror.Error
	for _, hook := range tr.runnerHooks {
		post, ok := hook.(interfaces.TaskExitedHook)
		if !ok {
			continue
		}

		name := post.Name()
		var start time.Time
		if logging.IsTrace(tr.logger) {
			start = time.Now()
			logging.Trace(tr.logger, "running exited hook", "name", name, "start", start)
		}

		req := interfaces.TaskExitedRequest{}
		var resp interfaces.TaskExitedResponse
		if err := post.Exited(tr.killCtx, &req, &resp); err != nil {
			tr.emitHookError(err, name)
			merr.Errors = append(merr.Errors, fmt.Errorf("exited hook %q failed: %v", name, err))
		}

		// No need to persist as TaskExitedResponse is currently empty

		if logging.IsTrace(tr.logger) {
			end := time.Now()
			logging.Trace(tr.logger, "finished exited hooks", "name", name, "end", end, "duration", end.Sub(start))
		}
	}

	return merr.ErrorOrNil()

}

// stop is used to run the stop hooks.
func (tr *TaskRunner) stop() error {
	if logging.IsTrace(tr.logger) {
		start := time.Now()
		logging.Trace(tr.logger, "running stop hooks", "start", start)
		defer func() {
			end := time.Now()
			logging.Trace(tr.logger, "finished stop hooks", "end", end, "duration", end.Sub(start))
		}()
	}

	var merr multierror.Error
	for _, hook := range tr.runnerHooks {
		post, ok := hook.(interfaces.TaskStopHook)
		if !ok {
			continue
		}

		name := post.Name()
		var start time.Time
		if logging.IsTrace(tr.logger) {
			start = time.Now()
			logging.Trace(tr.logger, "running stop hook", "name", name, "start", start)
		}

		req := interfaces.TaskStopRequest{
			TaskDir: tr.taskDir,
		}

		origHookState := tr.hookState(name)
		if origHookState != nil {
			// Give the hook data provided by prestart
			req.ExistingState = origHookState.Data
		}

		var resp interfaces.TaskStopResponse
		if err := post.Stop(tr.killCtx, &req, &resp); err != nil {
			tr.emitHookError(err, name)
			merr.Errors = append(merr.Errors, fmt.Errorf("stop hook %q failed: %v", name, err))
		}

		// Stop hooks cannot alter state and must be idempotent, so
		// unlike prestart there's no state to persist here.

		if logging.IsTrace(tr.logger) {
			end := time.Now()
			logging.Trace(tr.logger, "finished stop hook", "name", name, "end", end, "duration", end.Sub(start))
		}
	}

	return merr.ErrorOrNil()
}

// update is used to run the runners update hooks. Should only be called from
// Run(). To trigger an update, update state on the TaskRunner and call
// triggerUpdateHooks.
func (tr *TaskRunner) updateHooks() {
	if logging.IsTrace(tr.logger) {
		start := time.Now()
		logging.Trace(tr.logger, "running update hooks", "start", start)
		defer func() {
			end := time.Now()
			logging.Trace(tr.logger, "finished update hooks", "end", end, "duration", end.Sub(start))
		}()
	}

	// Prepare state needed by Update hooks
	alloc := tr.Alloc()

	// Execute Update hooks
	for _, hook := range tr.runnerHooks {
		upd, ok := hook.(interfaces.TaskUpdateHook)
		if !ok {
			continue
		}

		name := upd.Name()

		// Build the request
		req := interfaces.TaskUpdateRequest{
			VaultToken: tr.getVaultToken(),
			MisoToken:  tr.getMisoToken(),
			Alloc:      alloc,
			TaskEnv:    tr.envBuilder.Build(),
		}

		// Time the update hook
		var start time.Time
		if logging.IsTrace(tr.logger) {
			start = time.Now()
			logging.Trace(tr.logger, "running update hook", "name", name, "start", start)
		}

		// Run the update hook
		var resp interfaces.TaskUpdateResponse
		if err := upd.Update(tr.killCtx, &req, &resp); err != nil {
			tr.emitHookError(err, name)
			tr.logger.Error("update hook failed", "name", name, "error", err)
		}

		// No need to persist as TaskUpdateResponse is currently empty

		if logging.IsTrace(tr.logger) {
			end := time.Now()
			logging.Trace(tr.logger, "finished update hooks", "name", name, "end", end, "duration", end.Sub(start))
		}
	}
}

// preKill is used to run the runners preKill hooks
// preKill hooks contain logic that must be executed before
// a task is killed or restarted
func (tr *TaskRunner) preKill() {
	if logging.IsTrace(tr.logger) {
		start := time.Now()
		logging.Trace(tr.logger, "running pre kill hooks", "start", start)
		defer func() {
			end := time.Now()
			logging.Trace(tr.logger, "finished pre kill hooks", "end", end, "duration", end.Sub(start))
		}()
	}

	for _, hook := range tr.runnerHooks {
		killHook, ok := hook.(interfaces.TaskPreKillHook)
		if !ok {
			continue
		}

		name := killHook.Name()

		// Time the pre kill hook
		var start time.Time
		if logging.IsTrace(tr.logger) {
			start = time.Now()
			logging.Trace(tr.logger, "running prekill hook", "name", name, "start", start)
		}

		// Run the pre kill hook
		req := interfaces.TaskPreKillRequest{}
		var resp interfaces.TaskPreKillResponse
		if err := killHook.PreKilling(context.Background(), &req, &resp); err != nil {
			tr.emitHookError(err, name)
			tr.logger.Error("prekill hook failed", "name", name, "error", err)
		}

		// No need to persist as TaskKillResponse is currently empty

		if logging.IsTrace(tr.logger) {
			end := time.Now()
			logging.Trace(tr.logger, "finished prekill hook", "name", name, "end", end, "duration", end.Sub(start))
		}
	}
}

// shutdownHooks is called when the TaskRunner is gracefully shutdown but the
// task is not being stopped or garbage collected.
func (tr *TaskRunner) shutdownHooks() {
	for _, hook := range tr.runnerHooks {
		sh, ok := hook.(interfaces.ShutdownHook)
		if !ok {
			continue
		}

		name := sh.Name()

		// Time the update hook
		var start time.Time
		if logging.IsTrace(tr.logger) {
			start = time.Now()
			logging.Trace(tr.logger, "running shutdown hook", "name", name, "start", start)
		}

		sh.Shutdown()

		if logging.IsTrace(tr.logger) {
			end := time.Now()
			logging.Trace(tr.logger, "finished shutdown hook", "name", name, "end", end, "duration", end.Sub(start))
		}
	}
}
