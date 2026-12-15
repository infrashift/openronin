// SPDX-License-Identifier: MPL-2.0

package scheduler

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/uuid"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/shoenig/test/must"
)

// testQuotaHarness returns a harness with 10 nodes and a namespace with a
// quota that permits the CPU of three tasks of the mock job.
func testQuotaHarness(t *testing.T) (*Harness, *structs.Namespace) {
	h := NewHarness(t)
	for i := 0; i < 10; i++ {
		must.NoError(t, h.State.UpsertNode(structs.MsgTypeTestSetup, h.NextIndex(), mock.Node()))
	}
	spec := &structs.QuotaSpec{Name: "apps", Limit: &structs.QuotaLimit{CPU: 1500}}
	must.NoError(t, h.State.UpsertQuotaSpecs(structs.MsgTypeTestSetup, h.NextIndex(), []*structs.QuotaSpec{spec}))
	ns := mock.Namespace()
	ns.Quota = spec.Name
	must.NoError(t, h.State.UpsertNamespaces(h.NextIndex(), []*structs.Namespace{ns}))
	return h, ns
}

// testQuotaEval writes the job and returns an evaluation that registers it.
func testQuotaEval(t *testing.T, h *Harness, job *structs.Job) *structs.Evaluation {
	must.NoError(t, h.State.UpsertJob(structs.MsgTypeTestSetup, h.NextIndex(), nil, job))
	eval := &structs.Evaluation{
		Namespace:   job.Namespace,
		ID:          uuid.Generate(),
		Priority:    job.Priority,
		TriggeredBy: structs.EvalTriggerJobRegister,
		JobID:       job.ID,
		Status:      structs.EvalStatusPending,
	}
	must.NoError(t, h.State.UpsertEvals(structs.MsgTypeTestSetup, h.NextIndex(), []*structs.Evaluation{eval}))
	return eval
}

func TestQuotaIterator_ServiceJob(t *testing.T) {
	ci.Parallel(t)
	h, ns := testQuotaHarness(t)

	job := mock.Job()
	job.Namespace = ns.Name
	eval := testQuotaEval(t, h, job)
	must.NoError(t, h.Process(NewServiceScheduler, eval))

	// Three tasks of 500 MHz fit in the limit of 1500 MHz.
	must.SliceLen(t, 1, h.Plans)
	var planned int
	for _, allocs := range h.Plans[0].NodeAllocation {
		planned += len(allocs)
	}
	must.Eq(t, 3, planned)

	// The scheduler names the dimension and creates a blocked evaluation
	// of the quota.
	must.SliceLen(t, 1, h.Evals)
	failed := h.Evals[0].FailedTGAllocs["web"]
	must.NotNil(t, failed)
	must.SliceContains(t, failed.QuotaExhausted, structs.QuotaDimensionCPU)
	must.SliceLen(t, 1, h.CreateEvals)
	must.Eq(t, "apps", h.CreateEvals[0].QuotaLimitReached)
	must.Eq(t, structs.EvalStatusBlocked, h.CreateEvals[0].Status)
}

func TestQuotaIterator_CountsExistingAllocs(t *testing.T) {
	ci.Parallel(t)
	h, ns := testQuotaHarness(t)

	// Two allocations of another job in the namespace use 1000 MHz.
	other := mock.Job()
	other.Namespace = ns.Name
	must.NoError(t, h.State.UpsertJob(structs.MsgTypeTestSetup, h.NextIndex(), nil, other))
	var allocs []*structs.Allocation
	for i := 0; i < 2; i++ {
		alloc := mock.Alloc()
		alloc.Namespace = ns.Name
		alloc.Job = other
		alloc.JobID = other.ID
		allocs = append(allocs, alloc)
	}
	must.NoError(t, h.State.UpsertAllocs(structs.MsgTypeTestSetup, h.NextIndex(), allocs))

	job := mock.Job()
	job.Namespace = ns.Name
	eval := testQuotaEval(t, h, job)
	must.NoError(t, h.Process(NewServiceScheduler, eval))

	must.SliceLen(t, 1, h.Plans)
	var planned int
	for _, placed := range h.Plans[0].NodeAllocation {
		planned += len(placed)
	}
	must.Eq(t, 1, planned)
}

func TestQuotaIterator_NamespaceWithoutQuota(t *testing.T) {
	ci.Parallel(t)
	h, _ := testQuotaHarness(t)

	job := mock.Job()
	eval := testQuotaEval(t, h, job)
	must.NoError(t, h.Process(NewServiceScheduler, eval))

	must.SliceLen(t, 1, h.Plans)
	var planned int
	for _, placed := range h.Plans[0].NodeAllocation {
		planned += len(placed)
	}
	must.Eq(t, 10, planned)
	must.SliceEmpty(t, h.CreateEvals)
}
