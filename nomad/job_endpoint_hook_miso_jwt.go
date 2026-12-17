// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"slices"

	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/nomad/structs/config"
)

// jobMisoIdentityHook adds the identity miso_default to each Connect task
// (ADR-0046). It must run after jobConnectHook, because that hook adds the
// sidecar tasks and the gateway tasks.
type jobMisoIdentityHook struct {
	srv *Server
}

// Name returns the name of the hook.
func (jobMisoIdentityHook) Name() string {
	return "miso-identity"
}

// Mutate adds the identity miso_default to each Connect task. A task that
// has this identity keeps it.
func (h jobMisoIdentityHook) Mutate(job *structs.Job) (*structs.Job, []error, error) {
	if h.srv == nil || h.srv.config == nil {
		return job, nil, nil
	}
	conf := h.srv.config.ConsulConfig.IdentityConfig()
	for _, tg := range job.TaskGroups {
		for _, task := range tg.Tasks {
			if !task.UsesConnect() || task.IdentityByName(structs.WorkloadIdentityMisoName) != nil {
				continue
			}
			task.Identities = append(task.Identities, misoDefaultIdentity(conf))
		}
	}
	return job, nil, nil
}

// misoDefaultIdentity returns the identity miso_default from the server
// configuration. The job canonicalizer runs before the hook, so this function
// sets the default TTL itself.
func misoDefaultIdentity(conf *config.MisoIdentityConfig) *structs.WorkloadIdentity {
	ttl := conf.TTL
	if ttl == 0 {
		ttl = structs.WorkloadIdentityDefaultTTL
	}
	return &structs.WorkloadIdentity{
		Name:     structs.WorkloadIdentityMisoName,
		Audience: slices.Clone(conf.Audience),
		TTL:      ttl,
	}
}
