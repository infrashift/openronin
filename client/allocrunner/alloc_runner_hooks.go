// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package allocrunner

import (
	"fmt"
	"log/slog"
	"path/filepath"
	"time"

	multierror "github.com/hashicorp/go-multierror"

	"github.com/infrashift/openronin/client/allocrunner/interfaces"
	clientconfig "github.com/infrashift/openronin/client/config"
	"github.com/infrashift/openronin/client/hostvolume"
	"github.com/infrashift/openronin/client/misotokens"
	"github.com/infrashift/openronin/client/rbd"
	"github.com/infrashift/openronin/client/taskenv"
	"github.com/infrashift/openronin/helper/logging"
	"github.com/infrashift/openronin/nomad/structs"
)

// allocHealthSetter is a shim to allow the alloc health watcher hook to set
// and clear the alloc health without full access to the alloc runner state
type allocHealthSetter struct {
	ar *allocRunner
}

// HasHealth returns true if a deployment status is already set.
func (a *allocHealthSetter) HasHealth() bool {
	a.ar.stateLock.Lock()
	defer a.ar.stateLock.Unlock()
	return a.ar.state.DeploymentStatus.HasHealth()
}

// ClearHealth allows the health watcher hook to clear the alloc's deployment
// health if the deployment id changes. It does not update the server as the
// status is only cleared when already receiving an update from the server.
//
// Only for use by health hook.
func (a *allocHealthSetter) ClearHealth() {
	a.ar.stateLock.Lock()
	a.ar.state.ClearDeploymentStatus()
	a.ar.persistDeploymentStatus(nil)
	a.ar.stateLock.Unlock()
}

// SetHealth allows the health watcher hook to set the alloc's
// deployment/migration health and emit task events.
//
// Only for use by health hook.
func (a *allocHealthSetter) SetHealth(healthy, isDeploy bool, trackerTaskEvents map[string]*structs.TaskEvent) {
	// Updating alloc deployment state is tricky because it may be nil, but
	// if it's not then we need to maintain the values of Canary and
	// ModifyIndex as they're only mutated by the server.
	a.ar.stateLock.Lock()
	a.ar.state.SetDeploymentStatus(time.Now(), healthy)
	a.ar.persistDeploymentStatus(a.ar.state.DeploymentStatus)
	terminalDesiredState := a.ar.Alloc().ServerTerminalStatus()
	a.ar.stateLock.Unlock()

	// If deployment is unhealthy emit task events explaining why
	if !healthy && isDeploy && !terminalDesiredState {
		for task, event := range trackerTaskEvents {
			if tr, ok := a.ar.tasks[task]; ok {
				// Append but don't emit event since the server
				// will be updated below
				tr.AppendEvent(event)
			}
		}
	}

	// Gather the state of the other tasks
	states := make(map[string]*structs.TaskState, len(a.ar.tasks))
	for name, tr := range a.ar.tasks {
		states[name] = tr.TaskState()
	}

	// Build the client allocation
	calloc := a.ar.clientAlloc(states)

	// Update the server
	a.ar.stateUpdater.AllocStateUpdated(calloc)

	// Broadcast client alloc to listeners
	a.ar.allocBroadcaster.Send(calloc)
}

// initRunnerHooks initializes the runners hooks.
func (ar *allocRunner) initRunnerHooks(config *clientconfig.Config) error {
	hookLogger := logging.Named(ar.logger, "runner_hook")

	// create health setting shim
	hs := &allocHealthSetter{ar}

	// create network isolation setting shim
	ns := &allocNetworkIsolationSetter{ar: ar}

	// build the network manager
	nm, err := newNetworkManager(ar.Alloc(), ar.driverManager)
	if err != nil {
		return fmt.Errorf("failed to configure network manager: %v", err)
	}

	// create network configurator
	nc, err := newNetworkConfigurator(hookLogger, ar.Alloc(), config)
	if err != nil {
		return fmt.Errorf("failed to initialize network configurator: %v", err)
	}

	// Create a new taskenv.Builder which is used by hooks that mutate them to
	// build new taskenv.TaskEnv.
	newEnvBuilder := func() *taskenv.Builder {
		return taskenv.NewBuilder(config.Node, ar.Alloc(), nil, config.Region).
			SetAllocDir(ar.allocDir.AllocDir)
	}

	// Create a taskenv.TaskEnv which is used for read only purposes by the
	// newNetworkHook.
	builtTaskEnv := newEnvBuilder().Build()

	// Create the alloc directory hook. This is run first to ensure the
	// directory path exists for other hooks.
	alloc := ar.Alloc()
	ar.runnerHooks = []interfaces.RunnerHook{
		newAllocDirHook(hookLogger, ar.allocDir),
		newCgroupHook(ar.Alloc(), ar.cpusetManager),
		newUpstreamAllocsHook(hookLogger, ar.prevAllocWatcher),
		newDiskMigrationHook(hookLogger, ar.prevAllocMigrator, ar.allocDir),
		newRBDHook(hookLogger, alloc, ar.rpcClient, newRBDManager(config), config),
		newHostVolumeHook(alloc, hostVolumeManagerOf(ar.hostVolumes)),
		newAllocHealthWatcherHook(hookLogger, alloc, newEnvBuilder, hs, ar.Listener(), ar.consulClient),
		newNetworkHook(hookLogger, ns, alloc, nm, nc, ar, builtTaskEnv),
		newGroupServiceHook(groupServiceHookConfig{
			alloc:             alloc,
			providerNamespace: alloc.ServiceProviderNamespace(),
			serviceRegHandler: ar.serviceRegHandler,
			restarter:         ar,
			taskEnvBuilder:    newEnvBuilder(),
			networkStatus:     ar,
			logger:            hookLogger,
			shutdownDelayCtx:  ar.shutdownDelayCtx,
			serviceLogin:      ar.serviceTokensConfig(config, alloc.ID, hookLogger),
		}),
		newConsulGRPCSocketHook(hookLogger, alloc, ar.allocDir, config.ConsulConfig, config.Node.Attributes),
		newConsulHTTPSocketHook(hookLogger, alloc, ar.allocDir, config.ConsulConfig),
	}
	if config.ExtraAllocHooks != nil {
		ar.runnerHooks = append(ar.runnerHooks, config.ExtraAllocHooks...)
	}

	return nil
}

// serviceTokensConfig returns the configuration of the OpenMiso tokens of the
// group services (ADR-0050). It returns nil when the client has no OpenMiso
// token, because then OpenMiso has no ACLs. Only the agent can read the file
// of the tokens: it is in the root of the allocation directory, which no task
// mounts.
func (ar *allocRunner) serviceTokensConfig(config *clientconfig.Config, allocID string, logger *slog.Logger) *misotokens.Config {
	if config.ConsulConfig == nil || config.ConsulConfig.Token == "" || ar.sidsClient == nil {
		return nil
	}
	return &misotokens.Config{
		AllocID:   allocID,
		Signer:    misotokens.NewSigner(ar.rpcClient, config, allocID, ""),
		Login:     ar.sidsClient,
		Logger:    logger,
		StateFile: filepath.Join(ar.allocDir.AllocDir, "miso-service-tokens.json"),
	}
}

// prerun is used to run the runners prerun hooks.
func (ar *allocRunner) prerun() error {
	if logging.IsTrace(ar.logger) {
		start := time.Now()
		logging.Trace(ar.logger, "running pre-run hooks", "start", start)
		defer func() {
			end := time.Now()
			logging.Trace(ar.logger, "finished pre-run hooks", "end", end, "duration", end.Sub(start))
		}()
	}

	for _, hook := range ar.runnerHooks {
		pre, ok := hook.(interfaces.RunnerPrerunHook)
		if !ok {
			continue
		}

		name := pre.Name()
		var start time.Time
		if logging.IsTrace(ar.logger) {
			start = time.Now()
			logging.Trace(ar.logger, "running pre-run hook", "name", name, "start", start)
		}

		if err := pre.Prerun(); err != nil {
			return fmt.Errorf("pre-run hook %q failed: %v", name, err)
		}

		if logging.IsTrace(ar.logger) {
			end := time.Now()
			logging.Trace(ar.logger, "finished pre-run hook", "name", name, "end", end, "duration", end.Sub(start))
		}
	}

	return nil
}

// update runs the alloc runner update hooks. Update hooks are run
// asynchronously with all other alloc runner operations.
func (ar *allocRunner) update(update *structs.Allocation) error {
	if logging.IsTrace(ar.logger) {
		start := time.Now()
		logging.Trace(ar.logger, "running update hooks", "start", start)
		defer func() {
			end := time.Now()
			logging.Trace(ar.logger, "finished update hooks", "end", end, "duration", end.Sub(start))
		}()
	}

	req := &interfaces.RunnerUpdateRequest{
		Alloc: update,
	}

	var merr multierror.Error
	for _, hook := range ar.runnerHooks {
		h, ok := hook.(interfaces.RunnerUpdateHook)
		if !ok {
			continue
		}

		name := h.Name()
		var start time.Time
		if logging.IsTrace(ar.logger) {
			start = time.Now()
			logging.Trace(ar.logger, "running update hook", "name", name, "start", start)
		}

		if err := h.Update(req); err != nil {
			merr.Errors = append(merr.Errors, fmt.Errorf("update hook %q failed: %v", name, err))
		}

		if logging.IsTrace(ar.logger) {
			end := time.Now()
			logging.Trace(ar.logger, "finished update hooks", "name", name, "end", end, "duration", end.Sub(start))
		}
	}

	return merr.ErrorOrNil()
}

// postrun runs the postrun hooks of the runner. It runs each hook, also
// after a hook fails, and returns the errors as a multierror. A failed
// teardown of the network must not stop the group services hook, which logs
// out the OpenMiso tokens of the services.
func (ar *allocRunner) postrun() error {
	if logging.IsTrace(ar.logger) {
		start := time.Now()
		logging.Trace(ar.logger, "running post-run hooks", "start", start)
		defer func() {
			end := time.Now()
			logging.Trace(ar.logger, "finished post-run hooks", "end", end, "duration", end.Sub(start))
		}()
	}

	var merr multierror.Error
	for _, hook := range ar.runnerHooks {
		post, ok := hook.(interfaces.RunnerPostrunHook)
		if !ok {
			continue
		}

		name := post.Name()
		var start time.Time
		if logging.IsTrace(ar.logger) {
			start = time.Now()
			logging.Trace(ar.logger, "running post-run hook", "name", name, "start", start)
		}

		if err := post.Postrun(); err != nil {
			merr.Errors = append(merr.Errors, fmt.Errorf("post-run hook %q failed: %w", name, err))
		}

		if logging.IsTrace(ar.logger) {
			end := time.Now()
			logging.Trace(ar.logger, "finished post-run hooks", "name", name, "end", end, "duration", end.Sub(start))
		}
	}

	return merr.ErrorOrNil()
}

// destroy is used to run the runners destroy hooks. All hooks are run and
// errors are returned as a multierror.
func (ar *allocRunner) destroy() error {
	if logging.IsTrace(ar.logger) {
		start := time.Now()
		logging.Trace(ar.logger, "running destroy hooks", "start", start)
		defer func() {
			end := time.Now()
			logging.Trace(ar.logger, "finished destroy hooks", "end", end, "duration", end.Sub(start))
		}()
	}

	var merr multierror.Error
	for _, hook := range ar.runnerHooks {
		h, ok := hook.(interfaces.RunnerDestroyHook)
		if !ok {
			continue
		}

		name := h.Name()
		var start time.Time
		if logging.IsTrace(ar.logger) {
			start = time.Now()
			logging.Trace(ar.logger, "running destroy hook", "name", name, "start", start)
		}

		if err := h.Destroy(); err != nil {
			merr.Errors = append(merr.Errors, fmt.Errorf("destroy hook %q failed: %v", name, err))
		}

		if logging.IsTrace(ar.logger) {
			end := time.Now()
			logging.Trace(ar.logger, "finished destroy hooks", "name", name, "end", end, "duration", end.Sub(start))
		}
	}

	return merr.ErrorOrNil()
}

func (ar *allocRunner) preKillHooks() {
	for _, hook := range ar.runnerHooks {
		pre, ok := hook.(interfaces.RunnerPreKillHook)

		if !ok {
			continue
		}

		name := pre.Name()
		var start time.Time
		if logging.IsTrace(ar.logger) {
			start = time.Now()
			logging.Trace(ar.logger, "running alloc pre shutdown hook", "name", name, "start", start)
		}

		pre.PreKill()

		if logging.IsTrace(ar.logger) {
			end := time.Now()
			logging.Trace(ar.logger, "finished alloc pre shutdown hook", "name", name, "end", end, "duration", end.Sub(start))
		}
	}
}

// shutdownHooks calls graceful shutdown hooks for when the agent is exiting.
func (ar *allocRunner) shutdownHooks() {
	for _, hook := range ar.runnerHooks {
		sh, ok := hook.(interfaces.ShutdownHook)
		if !ok {
			continue
		}

		name := sh.Name()
		var start time.Time
		if logging.IsTrace(ar.logger) {
			start = time.Now()
			logging.Trace(ar.logger, "running shutdown hook", "name", name, "start", start)
		}

		sh.Shutdown()

		if logging.IsTrace(ar.logger) {
			end := time.Now()
			logging.Trace(ar.logger, "finished shutdown hooks", "name", name, "end", end, "duration", end.Sub(start))
		}
	}
}

func (ar *allocRunner) taskRestartHooks() {
	for _, hook := range ar.runnerHooks {
		re, ok := hook.(interfaces.RunnerTaskRestartHook)
		if !ok {
			continue
		}

		name := re.Name()
		var start time.Time
		if logging.IsTrace(ar.logger) {
			start = time.Now()
			logging.Trace(ar.logger, "running alloc task restart hook",
				"name", name, "start", start)
		}

		re.PreTaskRestart()

		if logging.IsTrace(ar.logger) {
			end := time.Now()
			logging.Trace(ar.logger, "finished alloc task restart hook",
				"name", name, "end", end, "duration", end.Sub(start))
		}
	}
}

// hostVolumeManagerOf returns the manager in the interface, or nil when the
// client has no manager. A nil *hostvolume.Manager in the interface is not
// nil.
func hostVolumeManagerOf(mgr *hostvolume.Manager) hostVolumeManager {
	if mgr == nil {
		return nil
	}
	return mgr
}

// newRBDManager returns the RBD manager of the client, or nil when the
// client has no Ceph configuration. A nil *rbd.Manager in the interface is
// not nil, so the function returns the interface.
func newRBDManager(conf *clientconfig.Config) rbdManager {
	if conf.Ceph == nil {
		return nil
	}
	return rbd.NewManager(conf.Ceph, conf.StateDir)
}
