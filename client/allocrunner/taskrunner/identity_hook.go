// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package taskrunner

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"sync"

	"github.com/infrashift/openronin/client/allocrunner/interfaces"
	"github.com/infrashift/openronin/helper/logging"
	"github.com/infrashift/openronin/helper/users"
	"github.com/infrashift/openronin/nomad/structs"
)

// identityHook sets the task runner's Nomad workload identity token
// based on the signed identity stored on the Allocation

const (
	// wiTokenFile is the name of the file holding the Nomad token inside the
	// task's secret directory
	wiTokenFile = "nomad_token"
)

type identityHook struct {
	tr       *TaskRunner
	logger   *slog.Logger
	taskName string
	lock     sync.Mutex

	// tokenPath is the path in which to read and write the token
	tokenPath string

	// signer gets the tokens of the named identities (ADR-0038).
	signer *identitySigner

	// tokenDir is the directory of the token files: the secrets directory
	// of the task.
	tokenDir string

	// namedLock guards named and renewCancel.
	namedLock sync.Mutex

	// named holds the current token of each named identity.
	named map[string]*structs.SignedWorkloadIdentity

	// renewCancel stops the renewal of the named identities.
	renewCancel context.CancelFunc
}

func newIdentityHook(tr *TaskRunner, logger *slog.Logger) *identityHook {
	h := &identityHook{
		tr:       tr,
		taskName: tr.taskName,
		signer:   newIdentitySigner(tr.rpcClient, tr.clientConfig, tr.allocID, tr.taskName),
	}
	h.logger = logging.Named(logger, h.Name())
	return h
}

func (*identityHook) Name() string {
	return "identity"
}

func (h *identityHook) Prestart(ctx context.Context, req *interfaces.TaskPrestartRequest, resp *interfaces.TaskPrestartResponse) error {
	h.lock.Lock()
	defer h.lock.Unlock()
	h.tokenPath = filepath.Join(req.TaskDir.SecretsDir, wiTokenFile)
	h.tokenDir = filepath.Dir(h.tokenPath)

	if err := h.setToken(); err != nil {
		return err
	}
	return h.startNamed(ctx)
}

// Stop stops the renewal of the named identities when the task runner
// stops.
func (h *identityHook) Stop(context.Context, *interfaces.TaskStopRequest, *interfaces.TaskStopResponse) error {
	h.stopNamed()
	return nil
}

// Shutdown stops the renewal of the named identities when the client stops.
func (h *identityHook) Shutdown() {
	h.stopNamed()
}

func (h *identityHook) Update(_ context.Context, req *interfaces.TaskUpdateRequest, _ *interfaces.TaskUpdateResponse) error {
	h.lock.Lock()
	defer h.lock.Unlock()

	return h.setToken()
}

// setToken adds the Nomad token to the task's environment and writes it to a
// file if requested by the jobsepc.
func (h *identityHook) setToken() error {
	token := h.tr.alloc.SignedIdentities[h.taskName]
	if token == "" {
		return nil
	}

	h.tr.setNomadToken(token)

	if id := h.tr.task.Identity; id != nil && id.File {
		if err := h.writeToken(token); err != nil {
			return err
		}
	}

	return nil
}

// writeToken writes the given token to disk
func (h *identityHook) writeToken(token string) error {
	// Write token as owner readable only
	if err := users.WriteFileFor(h.tokenPath, []byte(token), h.tr.task.User); err != nil {
		return fmt.Errorf("failed to write nomad token: %w", err)
	}

	return nil
}
