// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"fmt"

	"github.com/infrashift/openronin/nomad/structs"
)

// jobVaultHook is an job registration admission controller for Vault blocks.
type jobVaultHook struct {
	srv *Server
}

func (jobVaultHook) Name() string {
	return "vault"
}

// The servers must have Vault on when the job has a vault block, and no vault
// block can have policies. A task logs in to Vault with its workload
// identity, and the Vault role sets the policies (ADR-0039).
func (h jobVaultHook) Validate(job *structs.Job) ([]error, error) {
	blocks := job.Vault()
	if len(blocks) == 0 {
		return nil, nil
	}
	if !h.srv.config.VaultConfig.IsEnabled() {
		return nil, fmt.Errorf("Vault not enabled but used in the job")
	}
	return nil, refuseVaultPolicies(blocks)
}

// refuseVaultPolicies returns an error for the first task with a vault block
// that has policies. The role of the jwt auth method sets the policies.
func refuseVaultPolicies(blocks map[string]map[string]*structs.Vault) error {
	for group, tasks := range blocks {
		for task, v := range tasks {
			if len(v.Policies) > 0 {
				return fmt.Errorf("task %q in group %q: the vault block has policies; "+
					"set the policies in the Vault role and give the role in the vault block (ADR-0039)", task, group)
			}
		}
	}
	return nil
}
