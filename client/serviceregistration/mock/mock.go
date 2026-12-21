// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package mock

import (
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/infrashift/openronin/client/serviceregistration"
	"github.com/infrashift/openronin/helper/assert"
	"github.com/infrashift/openronin/helper/logging"
)

// Ensure that the mock handler implements the service registration handler
// interface.
var _ serviceregistration.Handler = (*ServiceRegistrationHandler)(nil)

// ServiceRegistrationHandler is the mock implementation of the
// serviceregistration.Handler interface and can be used for testing.
type ServiceRegistrationHandler struct {
	log *slog.Logger

	// ops tracks the requested operations by the caller during the entire
	// lifecycle of the ServiceRegistrationHandler. The mutex should be used
	// whenever interacting with this.
	mu  sync.Mutex
	ops []Operation

	// AllocRegistrationsFn allows injecting return values for the
	// AllocRegistrations function.
	AllocRegistrationsFn func(allocID string) (*serviceregistration.AllocRegistration, error)
}

// NewServiceRegistrationHandler returns a ready to use
// ServiceRegistrationHandler for testing.
func NewServiceRegistrationHandler(log *slog.Logger) *ServiceRegistrationHandler {
	return &ServiceRegistrationHandler{
		ops: make([]Operation, 0, 20),
		log: logging.Named(log, "mock_service_registration"),
	}
}

func (h *ServiceRegistrationHandler) RegisterWorkload(services *serviceregistration.WorkloadServices) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	logging.Trace(h.log, "RegisterWorkload", "alloc_id", services.AllocInfo.AllocID,
		"name", services.Name(), "services", len(services.Services))

	op := newOperation("add", services.AllocInfo.AllocID, services.Name())
	op.Tokens = maps.Clone(services.Tokens)
	h.ops = append(h.ops, op)
	return nil
}

func (h *ServiceRegistrationHandler) RemoveWorkload(services *serviceregistration.WorkloadServices) {
	h.mu.Lock()
	defer h.mu.Unlock()

	logging.Trace(h.log, "RemoveWorkload", "alloc_id", services.AllocInfo.AllocID,
		"name", services.Name(), "services", len(services.Services))

	h.ops = append(h.ops, newOperation("remove", services.AllocInfo.AllocID, services.Name()))
}

func (h *ServiceRegistrationHandler) UpdateWorkload(old, newServices *serviceregistration.WorkloadServices) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	logging.Trace(h.log, "UpdateWorkload", "alloc_id", newServices.AllocInfo.AllocID, "name", newServices.Name(),
		"old_services", len(old.Services), "new_services", len(newServices.Services))

	op := newOperation("update", newServices.AllocInfo.AllocID, newServices.Name())
	op.Tokens = maps.Clone(newServices.Tokens)
	h.ops = append(h.ops, op)
	return nil
}

func (h *ServiceRegistrationHandler) AllocRegistrations(allocID string) (*serviceregistration.AllocRegistration, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	logging.Trace(h.log, "AllocRegistrations", "alloc_id", allocID)
	h.ops = append(h.ops, newOperation("alloc_registrations", allocID, ""))

	if h.AllocRegistrationsFn != nil {
		return h.AllocRegistrationsFn(allocID)
	}
	return nil, nil
}

func (h *ServiceRegistrationHandler) UpdateTTL(checkID, namespace, output, status string) error {
	// TODO(tgross): this method is here so we can implement the
	// interface but the locking we need for testing creates a lot
	// of opportunities for deadlocks in testing that will never
	// appear in live code.
	logging.Trace(h.log, "UpdateTTL", "check_id", checkID, "namespace", namespace, "status", status)
	return nil
}

// GetOps returns all stored operations within the handler.
func (h *ServiceRegistrationHandler) GetOps() []Operation {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.ops
}

// Operation represents the register/deregister operations.
type Operation struct {
	Op         string // add, remove, or update
	AllocID    string
	Name       string // task or group name
	OccurredAt time.Time

	// Tokens are the OpenMiso tokens of the services of an add or an
	// update, by service name (ADR-0050).
	Tokens map[string]string
}

// newOperation generates a new Operation for the given parameters.
func newOperation(op, allocID, name string) Operation {
	known := []string{
		"add", "remove", "update", "alloc_registrations",
		"add_group", "remove_group", "update_group", "update_ttl",
	}
	assert.That(slices.Contains(known, op), "unknown operation "+op)
	return Operation{
		Op:         op,
		AllocID:    allocID,
		Name:       name,
		OccurredAt: time.Now(),
	}
}
