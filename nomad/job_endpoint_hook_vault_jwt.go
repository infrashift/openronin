// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"fmt"
	"slices"

	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/nomad/structs/config"
)

// Mutate adds the identity vault_default to each task with a vault block
// when the servers use the JWT login for Vault (ADR-0038). A task that has
// this identity keeps it.
func (h jobVaultHook) Mutate(job *structs.Job) (*structs.Job, []error, error) {
	if len(job.Vault()) == 0 || h.srv == nil || h.srv.config == nil {
		return job, nil, nil
	}
	vconf := h.srv.config.VaultConfig
	if !vconf.UsesWorkloadIdentity() {
		return job, nil, nil
	}
	for _, tg := range job.TaskGroups {
		for _, task := range tg.Tasks {
			if task.Vault == nil || task.IdentityByName(structs.WorkloadIdentityVaultName) != nil {
				continue
			}
			task.Identities = append(task.Identities, vaultDefaultIdentity(vconf.DefaultIdentity))
		}
	}
	return job, nil, nil
}

// vaultDefaultIdentity returns the identity vault_default from the server
// configuration. The job canonicalizer runs before this hook, so the hook
// sets the default TTL itself.
func vaultDefaultIdentity(conf *config.VaultIdentityConfig) *structs.WorkloadIdentity {
	ttl := conf.TTL
	if ttl == 0 {
		ttl = structs.WorkloadIdentityDefaultTTL
	}
	return &structs.WorkloadIdentity{
		Name:     structs.WorkloadIdentityVaultName,
		Audience: slices.Clone(conf.Audience),
		TTL:      ttl,
	}
}

// requireVaultPolicies returns an error when a vault block has no policy.
// Without the JWT login, the servers make a token with these policies.
func requireVaultPolicies(blocks map[string]map[string]*structs.Vault) error {
	for group, tasks := range blocks {
		for task, v := range tasks {
			if len(v.Policies) == 0 {
				return fmt.Errorf("task %q of group %q: the vault block must have policies", task, group)
			}
		}
	}
	return nil
}
