// SPDX-License-Identifier: MPL-2.0

package taskrunner

import (
	"errors"

	"github.com/infrashift/openronin/nomad/structs"
)

// identitySource signs named identities of a task (ADR-0038).
type identitySource interface {
	Sign(names []string) (map[string]*structs.SignedWorkloadIdentity, error)
}

// identitySourceFor returns the signer of the task when the task has the
// named identity, or nil. The servers add vault_default to each task with a
// vault block when Vault is on, and miso_default to each Connect task.
func (tr *TaskRunner) identitySourceFor(name string) identitySource {
	if tr.task.IdentityByName(name) == nil {
		return nil
	}
	signer := newIdentitySigner(tr.rpcClient, tr.clientConfig, tr.allocID, tr.taskName)
	if signer == nil {
		return nil
	}
	return signer
}

// deriveOnce gets a Vault token one time: the hook gets a new JWT of the
// identity vault_default and logs in to Vault with it (ADR-0039). A task
// without this identity cannot get a Vault token.
func (h *vaultHook) deriveOnce() (string, error) {
	if h.identities == nil {
		err := errors.New("the task has no identity vault_default: the servers add it when Vault is on")
		return "", structs.NewRecoverableError(err, false)
	}
	signed, err := h.identities.Sign([]string{structs.WorkloadIdentityVaultName})
	if err != nil {
		return "", structs.NewRecoverableError(err, !isIdentityRejected(err))
	}
	jwt := signed[structs.WorkloadIdentityVaultName]
	if jwt == nil {
		return "", structs.NewRecoverableError(errors.New("the servers returned no vault_default identity"), true)
	}
	return h.client.LoginWithJWT(h.vaultBlock.Namespace, h.vaultBlock.Role, jwt.JWT)
}
