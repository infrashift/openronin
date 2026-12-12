// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"fmt"

	"github.com/infrashift/openronin/nomad/structs"
)

// jobNodePoolValidatingHook is an admission hook that ensures the job has valid
// node pool configuration.
type jobNodePoolValidatingHook struct {
	srv *Server
}

func (j jobNodePoolValidatingHook) Name() string {
	return "node-pool-validation"
}

func (j jobNodePoolValidatingHook) Validate(job *structs.Job) ([]error, error) {
	poolName := job.NodePool

	pool, err := j.srv.State().NodePoolByName(nil, poolName)
	if err != nil {
		return nil, err
	}
	if pool == nil {
		return nil, fmt.Errorf("job %q is in nonexistent node pool %q", job.ID, poolName)
	}

	return nil, nil
}

// jobNodePoolMutatingHook sets the default node pool on a job that has no
// node pool.
type jobNodePoolMutatingHook struct {
	srv *Server
}

func (c jobNodePoolMutatingHook) Name() string {
	return "node-pool-mutation"
}

func (c jobNodePoolMutatingHook) Mutate(job *structs.Job) (*structs.Job, []error, error) {
	if job.NodePool == "" {
		job.NodePool = structs.NodePoolDefault
	}

	return job, nil, nil
}
