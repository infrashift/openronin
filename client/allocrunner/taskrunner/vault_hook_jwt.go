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

// vaultIdentitySource returns the signer of the task when the task has the
// identity vault_default, or nil. The servers add this identity when they
// use the JWT login for Vault.
func (tr *TaskRunner) vaultIdentitySource() identitySource {
	if tr.task.IdentityByName(structs.WorkloadIdentityVaultName) == nil {
		return nil
	}
	signer := newIdentitySigner(tr.rpcClient, tr.clientConfig, tr.allocID, tr.taskName)
	if signer == nil {
		return nil
	}
	return signer
}

// deriveOnce gets a Vault token one time. With the identity vault_default,
// the hook gets a new JWT and logs in to Vault with it. Else the servers
// make the token (the token flow of Nomad 1.6.1).
func (h *vaultHook) deriveOnce() (string, error) {
	if h.identities == nil {
		tokens, err := h.client.DeriveToken(h.alloc, []string{h.taskName})
		if err != nil {
			return "", err
		}
		return tokens[h.taskName], nil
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
