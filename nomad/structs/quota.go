// SPDX-License-Identifier: MPL-2.0

package structs

import (
	"errors"
	"fmt"
	"slices"

	"golang.org/x/crypto/blake2b"
)

// The dimensions of a quota limit (ADR-0043). An allocation metric and a
// blocked evaluation use these names.
const (
	QuotaDimensionCPU       = "cpu"
	QuotaDimensionCores     = "cores"
	QuotaDimensionMemory    = "memory"
	QuotaDimensionMemoryMax = "memory_max"
)

// QuotaLimitNone is the value of a dimension that permits no use. The value
// 0 gives no limit.
const QuotaLimitNone = -1

// maxQuotaDescriptionLength is the maximum length of a quota description.
const maxQuotaDescriptionLength = 256

// QuotaSpec is a resource quota. Namespaces name it in their Quota field.
type QuotaSpec struct {
	// Name is the unique name of the quota.
	Name string

	// Description is a text for the operator.
	Description string

	// Limit is the limit of the sum of the resources of the allocations of
	// the namespaces of the quota.
	Limit *QuotaLimit

	// Hash is the hash of the fields that the operator sets. The
	// replication to other regions compares it.
	Hash []byte

	CreateIndex uint64
	ModifyIndex uint64
}

// QuotaLimit holds a value for each dimension of a quota. A quota spec uses
// it for the limit and a quota usage uses it for the sum.
type QuotaLimit struct {
	// CPU is the CPU in MHz of the tasks that do not reserve cores.
	CPU int64

	// Cores is the number of reserved cores.
	Cores int64

	// MemoryMB is the memory of the tasks in MB.
	MemoryMB int64

	// MemoryMaxMB is the maximum memory of the tasks in MB. A task without
	// a maximum adds its MemoryMB.
	MemoryMaxMB int64
}

// QuotaUsage is the usage of a quota.
type QuotaUsage struct {
	// Name is the name of the quota.
	Name string

	// Namespaces are the namespaces that name the quota, in order.
	Namespaces []string

	// Used is the sum of the resources of the allocations that are not
	// terminal.
	Used QuotaLimit

	// Limit is a copy of the limit of the quota spec.
	Limit QuotaLimit
}

// QuotaState is a quota spec, its namespaces and the usage of each
// allocation that counts against it. The scheduler and the plan applier use
// it to apply the limit.
type QuotaState struct {
	// Spec is the quota spec.
	Spec *QuotaSpec

	// Namespaces are the namespaces that name the quota, in order.
	Namespaces []string

	// Allocs maps the ID of each allocation that is not terminal to its
	// usage.
	Allocs map[string]QuotaLimit

	// Used is the sum of the usage in Allocs.
	Used QuotaLimit
}

// Canonicalize sets an empty limit if the spec has none.
func (q *QuotaSpec) Canonicalize() {
	if q.Limit == nil {
		q.Limit = new(QuotaLimit)
	}
}

// Check returns an error if the spec is not correct.
func (q *QuotaSpec) Check() error {
	var errs []error
	if !validNamespaceName.MatchString(q.Name) {
		errs = append(errs, fmt.Errorf("invalid name %q, must match regex %s", q.Name, validNamespaceName))
	}
	if len(q.Description) > maxQuotaDescriptionLength {
		errs = append(errs, fmt.Errorf("description longer than %d", maxQuotaDescriptionLength))
	}
	if q.Limit != nil {
		errs = append(errs, q.Limit.check())
	}
	return errors.Join(errs...)
}

// check returns an error for each dimension with a value below -1.
func (l *QuotaLimit) check() error {
	var errs []error
	for _, dim := range l.dimensions() {
		if dim.value < QuotaLimitNone {
			errs = append(errs, fmt.Errorf("limit %s is %d, the minimum is %d", dim.name, dim.value, QuotaLimitNone))
		}
	}
	return errors.Join(errs...)
}

// SetHash sets and returns the hash of the fields that the operator sets.
func (q *QuotaSpec) SetHash() []byte {
	limit := QuotaLimit{}
	if q.Limit != nil {
		limit = *q.Limit
	}
	text := fmt.Sprintf("%q\x00%q\x00%d\x00%d\x00%d\x00%d",
		q.Name, q.Description, limit.CPU, limit.Cores, limit.MemoryMB, limit.MemoryMaxMB)
	sum := blake2b.Sum256([]byte(text))
	q.Hash = sum[:]
	return q.Hash
}

// Copy returns a deep copy of the spec.
func (q *QuotaSpec) Copy() *QuotaSpec {
	if q == nil {
		return nil
	}
	c := *q
	if q.Limit != nil {
		limit := *q.Limit
		c.Limit = &limit
	}
	c.Hash = slices.Clone(q.Hash)
	return &c
}

// quotaDimension is the name and the value of one dimension.
type quotaDimension struct {
	name  string
	value int64
}

// dimensions returns the dimensions of l in a fixed order.
func (l *QuotaLimit) dimensions() [4]quotaDimension {
	return [4]quotaDimension{
		{QuotaDimensionCPU, l.CPU},
		{QuotaDimensionCores, l.Cores},
		{QuotaDimensionMemory, l.MemoryMB},
		{QuotaDimensionMemoryMax, l.MemoryMaxMB},
	}
}

// Add adds each dimension of o to l.
func (l *QuotaLimit) Add(o QuotaLimit) {
	l.CPU += o.CPU
	l.Cores += o.Cores
	l.MemoryMB += o.MemoryMB
	l.MemoryMaxMB += o.MemoryMaxMB
}

// Sub subtracts each dimension of o from l.
func (l *QuotaLimit) Sub(o QuotaLimit) {
	l.CPU -= o.CPU
	l.Cores -= o.Cores
	l.MemoryMB -= o.MemoryMB
	l.MemoryMaxMB -= o.MemoryMaxMB
}

// Exceeded returns the dimensions in which the usage after a change goes
// above the limit l. A dimension with the value 0 has no limit. A change
// that does not increase the usage of a dimension does not exceed it, also
// if the usage is above the limit.
func (l *QuotaLimit) Exceeded(before, after QuotaLimit) []string {
	limits := l.dimensions()
	old := before.dimensions()
	used := after.dimensions()
	var exceeded []string
	for i, limit := range limits {
		if limit.value == 0 || used[i].value <= old[i].value {
			continue
		}
		if used[i].value > max(limit.value, 0) {
			exceeded = append(exceeded, limit.name)
		}
	}
	return exceeded
}

// QuotaUsageOfAlloc returns the usage of an allocation. A terminal
// allocation uses nothing.
func QuotaUsageOfAlloc(a *Allocation) QuotaLimit {
	var used QuotaLimit
	if a == nil || a.TerminalStatus() || a.AllocatedResources == nil {
		return used
	}
	for _, task := range a.AllocatedResources.Tasks {
		if task == nil {
			continue
		}
		if cores := len(task.Cpu.ReservedCores); cores > 0 {
			used.Cores += int64(cores)
		} else {
			used.CPU += task.Cpu.CpuShares
		}
		used.MemoryMB += task.Memory.MemoryMB
		used.MemoryMaxMB += max(task.Memory.MemoryMaxMB, task.Memory.MemoryMB)
	}
	return used
}

// QuotaUsageOfTaskGroup returns the usage of one allocation of a task group.
func QuotaUsageOfTaskGroup(tg *TaskGroup) QuotaLimit {
	var used QuotaLimit
	if tg == nil {
		return used
	}
	for _, task := range tg.Tasks {
		if task == nil || task.Resources == nil {
			continue
		}
		res := task.Resources
		if res.Cores > 0 {
			used.Cores += int64(res.Cores)
		} else {
			used.CPU += int64(res.CPU)
		}
		used.MemoryMB += int64(res.MemoryMB)
		used.MemoryMaxMB += int64(max(res.MemoryMaxMB, res.MemoryMB))
	}
	return used
}

// Usage returns the usage of the quota state as a QuotaUsage.
func (q *QuotaState) Usage() *QuotaUsage {
	usage := &QuotaUsage{
		Name:       q.Spec.Name,
		Namespaces: slices.Clone(q.Namespaces),
		Used:       q.Used,
	}
	if q.Spec.Limit != nil {
		usage.Limit = *q.Spec.Limit
	}
	return usage
}

// UsageWithPlan returns the usage of the quota after the plan. The plan
// stops or preempts the allocations in NodeUpdate and NodePreemptions, and
// adds or changes the allocations in NodeAllocation.
func (q *QuotaState) UsageWithPlan(plan *Plan) QuotaLimit {
	if plan == nil {
		return q.Used
	}
	sum := quotaPlanSum{state: q, used: q.Used, removed: make(map[string]struct{})}
	for _, allocs := range plan.NodeUpdate {
		for _, alloc := range allocs {
			sum.remove(alloc.ID)
		}
	}
	for _, allocs := range plan.NodePreemptions {
		for _, alloc := range allocs {
			sum.remove(alloc.ID)
		}
	}
	for _, allocs := range plan.NodeAllocation {
		for _, alloc := range allocs {
			sum.remove(alloc.ID)
			if slices.Contains(q.Namespaces, alloc.Namespace) {
				sum.used.Add(QuotaUsageOfAlloc(alloc))
			}
		}
	}
	return sum.used
}

// quotaPlanSum is the usage of a quota while UsageWithPlan reads a plan.
type quotaPlanSum struct {
	state   *QuotaState
	used    QuotaLimit
	removed map[string]struct{}
}

// remove subtracts the usage of an allocation of the state one time.
func (s *quotaPlanSum) remove(id string) {
	if _, done := s.removed[id]; done {
		return
	}
	if old, ok := s.state.Allocs[id]; ok {
		s.used.Sub(old)
	}
	s.removed[id] = struct{}{}
}

// QuotaSpecUpsertRequest writes quota specs.
type QuotaSpecUpsertRequest struct {
	Quotas []*QuotaSpec
	WriteRequest
}

// QuotaSpecDeleteRequest deletes quota specs.
type QuotaSpecDeleteRequest struct {
	Names []string
	WriteRequest
}

// QuotaSpecListRequest lists the quota specs.
type QuotaSpecListRequest struct {
	QueryOptions
}

// QuotaSpecListResponse holds the quota specs.
type QuotaSpecListResponse struct {
	Quotas []*QuotaSpec
	QueryMeta
}

// QuotaSpecSpecificRequest names one quota spec.
type QuotaSpecSpecificRequest struct {
	Name string
	QueryOptions
}

// SingleQuotaSpecResponse holds one quota spec or nil.
type SingleQuotaSpecResponse struct {
	Quota *QuotaSpec
	QueryMeta
}

// QuotaUsageListResponse holds the usage of each quota.
type QuotaUsageListResponse struct {
	Usages []*QuotaUsage
	QueryMeta
}

// SingleQuotaUsageResponse holds the usage of one quota or nil.
type SingleQuotaUsageResponse struct {
	Usage *QuotaUsage
	QueryMeta
}
