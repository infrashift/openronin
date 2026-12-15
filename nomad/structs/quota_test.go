// SPDX-License-Identifier: MPL-2.0

package structs

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/shoenig/test/must"
)

func TestQuotaSpec_Check(t *testing.T) {
	ci.Parallel(t)

	ok := &QuotaSpec{Name: "apps", Limit: &QuotaLimit{CPU: 1000, Cores: QuotaLimitNone}}
	must.NoError(t, ok.Check())

	bad := &QuotaSpec{Name: "bad name", Limit: &QuotaLimit{MemoryMB: -2}}
	err := bad.Check()
	must.ErrorContains(t, err, "invalid name")
	must.ErrorContains(t, err, "limit memory is -2")
}

func TestQuotaSpec_HashAndCopy(t *testing.T) {
	ci.Parallel(t)

	a := &QuotaSpec{Name: "apps", Limit: &QuotaLimit{CPU: 1000}}
	b := a.Copy()
	must.Eq(t, a.SetHash(), b.SetHash())

	b.Limit.CPU = 2000
	must.Eq(t, int64(1000), a.Limit.CPU)
	must.NotEq(t, a.SetHash(), b.SetHash())
}

func TestQuotaLimit_Exceeded(t *testing.T) {
	ci.Parallel(t)

	cases := []struct {
		name   string
		limit  QuotaLimit
		before QuotaLimit
		after  QuotaLimit
		want   []string
	}{
		{"no limit", QuotaLimit{}, QuotaLimit{CPU: 10}, QuotaLimit{CPU: 1000}, nil},
		{"in limit", QuotaLimit{CPU: 1000}, QuotaLimit{CPU: 500}, QuotaLimit{CPU: 1000}, nil},
		{
			"above limit",
			QuotaLimit{CPU: 1000, MemoryMB: 100},
			QuotaLimit{CPU: 500},
			QuotaLimit{CPU: 1500, MemoryMB: 200},
			[]string{QuotaDimensionCPU, QuotaDimensionMemory},
		},
		{"none permitted", QuotaLimit{Cores: QuotaLimitNone}, QuotaLimit{}, QuotaLimit{Cores: 1}, []string{QuotaDimensionCores}},
		{"none permitted and no use", QuotaLimit{Cores: QuotaLimitNone}, QuotaLimit{}, QuotaLimit{}, nil},
		{"above limit without increase", QuotaLimit{MemoryMaxMB: 100}, QuotaLimit{MemoryMaxMB: 300}, QuotaLimit{MemoryMaxMB: 200}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			must.Eq(t, tc.want, tc.limit.Exceeded(tc.before, tc.after))
		})
	}
}

func TestQuotaUsageOf(t *testing.T) {
	ci.Parallel(t)

	alloc := &Allocation{
		ID:            "a",
		DesiredStatus: AllocDesiredStatusRun,
		ClientStatus:  AllocClientStatusRunning,
		AllocatedResources: &AllocatedResources{Tasks: map[string]*AllocatedTaskResources{
			"web": {Cpu: AllocatedCpuResources{CpuShares: 500}, Memory: AllocatedMemoryResources{MemoryMB: 256, MemoryMaxMB: 512}},
			"db":  {Cpu: AllocatedCpuResources{CpuShares: 4000, ReservedCores: []uint16{0, 1}}, Memory: AllocatedMemoryResources{MemoryMB: 128}},
		}},
	}
	must.Eq(t, QuotaLimit{CPU: 500, Cores: 2, MemoryMB: 384, MemoryMaxMB: 640}, QuotaUsageOfAlloc(alloc))

	alloc.DesiredStatus = AllocDesiredStatusStop
	must.Eq(t, QuotaLimit{}, QuotaUsageOfAlloc(alloc))

	tg := &TaskGroup{Tasks: []*Task{
		{Name: "web", Resources: &Resources{CPU: 500, MemoryMB: 256}},
		{Name: "db", Resources: &Resources{Cores: 2, MemoryMB: 128, MemoryMaxMB: 1024}},
	}}
	must.Eq(t, QuotaLimit{CPU: 500, Cores: 2, MemoryMB: 384, MemoryMaxMB: 1280}, QuotaUsageOfTaskGroup(tg))
}

func TestQuotaState_UsageWithPlan(t *testing.T) {
	ci.Parallel(t)

	one := QuotaLimit{CPU: 100, MemoryMB: 10, MemoryMaxMB: 10}
	state := &QuotaState{
		Spec:       &QuotaSpec{Name: "apps", Limit: &QuotaLimit{CPU: 1000}},
		Namespaces: []string{"a", "b"},
		Allocs:     map[string]QuotaLimit{"x": one, "y": one, "z": one},
		Used:       QuotaLimit{CPU: 300, MemoryMB: 30, MemoryMaxMB: 30},
	}
	newAlloc := func(id, namespace string, cpu int64) *Allocation {
		return &Allocation{
			ID: id, Namespace: namespace,
			DesiredStatus: AllocDesiredStatusRun, ClientStatus: AllocClientStatusPending,
			AllocatedResources: &AllocatedResources{Tasks: map[string]*AllocatedTaskResources{
				"t": {Cpu: AllocatedCpuResources{CpuShares: cpu}},
			}},
		}
	}
	plan := &Plan{
		NodeUpdate:      map[string][]*Allocation{"n1": {{ID: "x"}}},
		NodePreemptions: map[string][]*Allocation{"n1": {{ID: "y"}, {ID: "x"}}},
		NodeAllocation: map[string][]*Allocation{"n2": {
			newAlloc("z", "a", 200),
			newAlloc("new", "b", 400),
			newAlloc("other", "c", 800),
		}},
	}
	// x, y and z go away; z comes back with 200 and new adds 400. The
	// allocation of namespace c is not in the quota.
	must.Eq(t, QuotaLimit{CPU: 600}, state.UsageWithPlan(plan))
	must.Eq(t, state.Used, state.UsageWithPlan(nil))
}
