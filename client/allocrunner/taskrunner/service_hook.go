// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package taskrunner

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sync"

	"github.com/infrashift/openronin/client/allocrunner/interfaces"
	tinterfaces "github.com/infrashift/openronin/client/allocrunner/taskrunner/interfaces"
	"github.com/infrashift/openronin/client/misotokens"
	"github.com/infrashift/openronin/client/serviceregistration"
	"github.com/infrashift/openronin/client/taskenv"
	"github.com/infrashift/openronin/helper/logging"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/plugins/drivers"
)

var _ interfaces.TaskPoststartHook = &serviceHook{}
var _ interfaces.TaskPreKillHook = &serviceHook{}
var _ interfaces.TaskExitedHook = &serviceHook{}
var _ interfaces.TaskStopHook = &serviceHook{}
var _ interfaces.TaskUpdateHook = &serviceHook{}

const (
	taskServiceHookName = "task_services"
)

type serviceHookConfig struct {
	alloc *structs.Allocation
	task  *structs.Task

	// namespace is the Nomad or Consul namespace in which service
	// registrations will be made.
	providerNamespace string

	// serviceRegHandler is the Consul service handler. The hook uses it to register
	// and deregister services and checks.
	serviceRegHandler serviceregistration.Handler

	// Restarter is a subset of the TaskLifecycle interface
	restarter serviceregistration.WorkloadRestarter

	// tokens is the configuration of the OpenMiso tokens of the services,
	// or nil when OpenMiso has no ACLs (ADR-0050). The hook is the listener.
	serviceLogin *misotokens.Config

	logger *slog.Logger
}

type serviceHook struct {
	allocID   string
	jobID     string
	groupName string
	taskName  string
	namespace string
	restarter serviceregistration.WorkloadRestarter
	logger    *slog.Logger

	// The following fields may be updated
	driverExec tinterfaces.ScriptExecutor
	driverNet  *drivers.DriverNetwork
	canary     bool
	services   []*structs.Service
	ports      structs.AllocatedPorts
	taskEnv    *taskenv.TaskEnv

	// providerNamespace is the Nomad or Consul namespace in which service
	// registrations will be made. This field may be updated.
	providerNamespace string

	// serviceRegHandler is the Consul service handler. The hook uses it to register
	// and deregister services and checks.
	serviceRegHandler serviceregistration.Handler

	// tokens gets the OpenMiso token of each service (ADR-0050). It is nil
	// when OpenMiso has no ACLs.
	tokens *misotokens.Manager

	// initialRegistrations tracks if Poststart has completed, initializing
	// fields required in other lifecycle funcs
	initialRegistration bool

	// deregistered tracks whether deregister() has previously been called, so
	// we do not call this multiple times for a single task when not needed.
	deregistered bool

	// Since Update() may be called concurrently with any other hook all
	// hook methods must be fully serialized
	mu sync.Mutex
}

func newServiceHook(c serviceHookConfig) *serviceHook {
	h := &serviceHook{
		allocID:           c.alloc.ID,
		jobID:             c.alloc.JobID,
		groupName:         c.alloc.TaskGroup,
		taskName:          c.task.Name,
		namespace:         c.alloc.Namespace,
		providerNamespace: c.providerNamespace,
		serviceRegHandler: c.serviceRegHandler,
		services:          c.task.Services,
		restarter:         c.restarter,
		ports:             c.alloc.AllocatedResources.Shared.Ports,
	}

	if c.alloc.DeploymentStatus != nil && c.alloc.DeploymentStatus.Canary {
		h.canary = true
	}

	h.logger = logging.Named(c.logger, h.Name())
	if c.serviceLogin != nil {
		login := *c.serviceLogin
		login.Listener = h
		h.tokens = misotokens.New(&login)
	}
	return h
}

// addTokens sets the OpenMiso token of each service of the workload
// (ADR-0050). The caller holds h.mu.
func (h *serviceHook) addTokens(ctx context.Context, workload *serviceregistration.WorkloadServices) error {
	if h.tokens == nil {
		return nil
	}
	names := make([]string, 0, len(workload.Services))
	for _, s := range workload.Services {
		if !slices.Contains(names, s.Name) {
			names = append(names, s.Name)
		}
	}
	tokens, err := h.tokens.Tokens(ctx, names)
	if err != nil {
		return fmt.Errorf("failed to get the OpenMiso tokens of the task services: %w", err)
	}
	workload.Tokens = tokens
	return nil
}

// TokensRenewed registers the services again with their new tokens.
func (h *serviceHook) TokensRenewed() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.initialRegistration || h.deregistered || len(h.services) == 0 {
		return
	}
	workload := h.getWorkloadServices()
	if err := h.addTokens(context.Background(), workload); err != nil {
		h.logger.Error("failed to register the task services with their new OpenMiso tokens", "error", err)
		return
	}
	if err := h.serviceRegHandler.UpdateWorkload(workload, workload); err != nil {
		h.logger.Error("failed to register the task services with their new OpenMiso tokens", "error", err)
	}
}

// Shutdown stops the renewal of the tokens when the agent stops. The
// services keep their tokens.
func (h *serviceHook) Shutdown() {
	if h.tokens != nil {
		h.tokens.Shutdown()
	}
}

func (h *serviceHook) Name() string { return taskServiceHookName }

func (h *serviceHook) Poststart(ctx context.Context, req *interfaces.TaskPoststartRequest, _ *interfaces.TaskPoststartResponse) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	// Store the TaskEnv for interpolating now and when Updating
	h.driverExec = req.DriverExec
	h.driverNet = req.DriverNetwork
	h.taskEnv = req.TaskEnv
	h.initialRegistration = true

	// Ensure deregistered is unset.
	h.deregistered = false

	// Create task services struct with request's driver metadata
	workloadServices := h.getWorkloadServices()
	if err := h.addTokens(ctx, workloadServices); err != nil {
		return err
	}

	return h.serviceRegHandler.RegisterWorkload(workloadServices)
}

func (h *serviceHook) Update(ctx context.Context, req *interfaces.TaskUpdateRequest, _ *interfaces.TaskUpdateResponse) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.initialRegistration {
		// no op since initial registration has not finished only update hook
		// fields.
		return h.updateHookFields(req)
	}

	// Create old task services struct with request's driver metadata as it
	// can't change due to Updates
	oldWorkloadServices := h.getWorkloadServices()

	if err := h.updateHookFields(req); err != nil {
		return err
	}

	// Create new task services struct with those new values
	newWorkloadServices := h.getWorkloadServices()
	if err := h.addTokens(ctx, newWorkloadServices); err != nil {
		return err
	}

	return h.serviceRegHandler.UpdateWorkload(oldWorkloadServices, newWorkloadServices)
}

func (h *serviceHook) updateHookFields(req *interfaces.TaskUpdateRequest) error {
	// Store new updated values out of request
	canary := false
	if req.Alloc.DeploymentStatus != nil {
		canary = req.Alloc.DeploymentStatus.Canary
	}

	task := req.Alloc.LookupTask(h.taskName)
	if task == nil {
		return fmt.Errorf("task %q not found in updated alloc", h.taskName)
	}

	// Update service hook fields
	h.taskEnv = req.TaskEnv
	h.services = task.Services
	h.canary = canary
	h.ports = req.Alloc.AllocatedResources.Shared.Ports

	// An update may change the service provider, therefore we need to account
	// for how namespaces work across providers also.
	h.providerNamespace = req.Alloc.ServiceProviderNamespace()

	return nil
}

func (h *serviceHook) PreKilling(ctx context.Context, req *interfaces.TaskPreKillRequest, resp *interfaces.TaskPreKillResponse) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	// Deregister before killing task
	h.deregister()

	return nil
}

func (h *serviceHook) Exited(context.Context, *interfaces.TaskExitedRequest, *interfaces.TaskExitedResponse) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.deregister()
	return nil
}

// deregister services from Consul.
func (h *serviceHook) deregister() {
	if len(h.services) > 0 && !h.deregistered {
		workloadServices := h.getWorkloadServices()
		h.serviceRegHandler.RemoveWorkload(workloadServices)
	}
	h.initialRegistration = false
	h.deregistered = true
}

// Stop deregisters the services and deletes their OpenMiso tokens. The client
// deregisters with its own token, so the order does not matter.
func (h *serviceHook) Stop(ctx context.Context, req *interfaces.TaskStopRequest, resp *interfaces.TaskStopResponse) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.deregister()
	if h.tokens != nil {
		h.tokens.Close(ctx)
	}
	return nil
}

func (h *serviceHook) getWorkloadServices() *serviceregistration.WorkloadServices {
	// Interpolate with the task's environment
	interpolatedServices := taskenv.InterpolateServices(h.taskEnv, h.services)

	info := structs.AllocInfo{
		AllocID:   h.allocID,
		JobID:     h.jobID,
		Group:     h.groupName,
		Task:      h.taskName,
		Namespace: h.namespace,
	}

	// Create task services struct with request's driver metadata
	return &serviceregistration.WorkloadServices{
		AllocInfo:         info,
		ProviderNamespace: h.providerNamespace,
		Restarter:         h.restarter,
		Services:          interpolatedServices,
		DriverExec:        h.driverExec,
		DriverNetwork:     h.driverNet,
		Canary:            h.canary,
		Ports:             h.ports,
	}
}
