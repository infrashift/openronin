// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package scheduler

import (
	"github.com/infrashift/openronin/nomad/structs"
)

// QuotaIterator refuses each node for an allocation that makes the usage of
// the quota of the job namespace go above the limit (ADR-0043). It must be
// the last feasibility iterator, so that it sees only feasible nodes.
type QuotaIterator struct {
	ctx    Context
	source FeasibleIterator

	// quota is the state of the quota of the job namespace, or nil.
	quota *structs.QuotaState

	// exceeded holds the dimensions that one more allocation of the current
	// task group exceeds. It is empty if the allocation is in the limit.
	exceeded []string

	// reported is true after Next writes the exceeded dimensions to the
	// metrics of the current task group.
	reported bool
}

// NewQuotaIterator returns a quota iterator over the source.
func NewQuotaIterator(ctx Context, source FeasibleIterator) FeasibleIterator {
	return &QuotaIterator{ctx: ctx, source: source}
}

// SetJob reads the quota of the job namespace from the state.
func (iter *QuotaIterator) SetJob(job *structs.Job) {
	iter.quota = nil
	iter.exceeded = nil
	quota, err := iter.ctx.State().QuotaStateOfNamespace(nil, job.Namespace)
	if err != nil {
		iter.ctx.Logger().Error("failed to read the quota of the namespace",
			"namespace", job.Namespace, "error", err)
		return
	}
	if quota != nil && quota.Spec.Limit != nil {
		iter.quota = quota
	}
}

// SetTaskGroup checks one more allocation of the task group against the
// limit. The plan holds the earlier allocations and stops of this
// evaluation.
func (iter *QuotaIterator) SetTaskGroup(tg *structs.TaskGroup) {
	iter.exceeded = nil
	iter.reported = false
	if iter.quota == nil {
		return
	}
	before := iter.quota.UsageWithPlan(iter.ctx.Plan())
	after := before
	after.Add(structs.QuotaUsageOfTaskGroup(tg))
	iter.exceeded = iter.quota.Spec.Limit.Exceeded(before, after)
}

// Next returns the next node of the source, or nil if the allocation goes
// above the limit.
func (iter *QuotaIterator) Next() *structs.Node {
	if len(iter.exceeded) == 0 {
		return iter.source.Next()
	}
	if !iter.reported {
		iter.ctx.Metrics().ExhaustQuota(iter.exceeded)
		iter.ctx.Eligibility().SetQuotaLimitReached(iter.quota.Spec.Name)
		iter.reported = true
	}
	return nil
}

// Reset resets the source.
func (iter *QuotaIterator) Reset() {
	iter.source.Reset()
}
