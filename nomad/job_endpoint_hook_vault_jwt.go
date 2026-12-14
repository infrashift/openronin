// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"slices"

	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/nomad/structs/config"
)

// Mutate adds the identity vault_default to each task with a vault block
// when Vault is on (ADR-0038, ADR-0039). A task that has this identity keeps
// it.
func (h jobVaultHook) Mutate(job *structs.Job) (*structs.Job, []error, error) {
	if len(job.Vault()) == 0 || h.srv == nil || h.srv.config == nil {
		return job, nil, nil
	}
	vconf := h.srv.config.VaultConfig
	if !vconf.IsEnabled() {
		return job, nil, nil
	}
	for _, tg := range job.TaskGroups {
		for _, task := range tg.Tasks {
			if task.Vault == nil || task.IdentityByName(structs.WorkloadIdentityVaultName) != nil {
				continue
			}
			task.Identities = append(task.Identities, vaultDefaultIdentity(vconf.IdentityConfig()))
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
