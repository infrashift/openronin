// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"github.com/infrashift/openronin/nomad/state"
	"github.com/infrashift/openronin/nomad/structs"
)

// refreshIndex returns the index to which the scheduler refreshes its state:
// the maximum of the indexes of the allocation and node tables.
func refreshIndex(snap *state.StateSnapshot) (uint64, error) {
	allocIndex, err := snap.Index("allocs")
	if err != nil {
		return 0, err
	}
	nodeIndex, err := snap.Index("nodes")
	if err != nil {
		return 0, err
	}
	return maxUint64(nodeIndex, allocIndex), nil
}

// evaluatePlanQuota returns true if the plan makes the usage of the quota of
// the job namespace go above the limit. The
// scheduler did the same check on an older state, so another plan can have
// used the quota since then (ADR-0043).
func evaluatePlanQuota(snap *state.StateSnapshot, plan *structs.Plan) (bool, error) {
	if plan == nil || plan.Job == nil {
		return false, nil
	}
	quota, err := snap.QuotaStateOfNamespace(nil, plan.Job.Namespace)
	if err != nil || quota == nil || quota.Spec.Limit == nil {
		return false, err
	}
	after := quota.UsageWithPlan(plan)
	return len(quota.Spec.Limit.Exceeded(quota.Used, after)) > 0, nil
}
