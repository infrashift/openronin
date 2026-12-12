// SPDX-License-Identifier: MPL-2.0

package scheduler

import (
	"sort"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/pointer"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/infrashift/openronin/helper/uuid"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/shoenig/test/must"
)

// TestReconciler_Destructive_FixesDuplicateIndexes makes sure that a job
// update gives unique names to the allocations of a group. Two of the three
// allocations have the same index, and no allocation has index 2. An old bug
// kept the duplicate name in the update, so no allocation got index 2.
func TestReconciler_Destructive_FixesDuplicateIndexes(t *testing.T) {
	ci.Parallel(t)

	job := mock.Job()
	job.TaskGroups[0].Count = 3
	tgName := job.TaskGroups[0].Name

	allocs := make([]*structs.Allocation, 0, 3)
	for _, idx := range []uint{0, 0, 1} {
		alloc := mock.Alloc()
		alloc.Job = job
		alloc.JobID = job.ID
		alloc.NodeID = uuid.Generate()
		alloc.Name = structs.AllocName(job.ID, tgName, idx)
		allocs = append(allocs, alloc)
	}

	reconciler := NewAllocReconciler(testlog.HCLogger(t), allocUpdateFnDestructive, false, job.ID, job,
		nil, allocs, nil, "", 50)
	r := reconciler.Compute()

	must.Len(t, 3, r.destructiveUpdate)
	names := destructiveResultsToNames(r.destructiveUpdate)
	sort.Strings(names)
	must.Eq(t, []string{
		structs.AllocName(job.ID, tgName, 0),
		structs.AllocName(job.ID, tgName, 1),
		structs.AllocName(job.ID, tgName, 2),
	}, names)
}

// TestReconciler_Destructive_FixesDuplicateIndexes_MaxParallel makes sure
// that an update with max_parallel = 1 also removes a duplicate name. The
// update replaces one allocation at a time. The new allocation for a
// duplicate gets the free index, also when the other allocation with the same
// name waits for a later step.
func TestReconciler_Destructive_FixesDuplicateIndexes_MaxParallel(t *testing.T) {
	ci.Parallel(t)

	job := mock.Job()
	job.TaskGroups[0].Count = 3
	job.TaskGroups[0].Update = noCanaryUpdate.Copy()
	job.TaskGroups[0].Update.MaxParallel = 1
	tgName := job.TaskGroups[0].Name

	allocs := make([]*structs.Allocation, 0, 3)
	for _, idx := range []uint{0, 0, 1} {
		alloc := mock.Alloc()
		alloc.Job = job
		alloc.JobID = job.ID
		alloc.NodeID = uuid.Generate()
		alloc.Name = structs.AllocName(job.ID, tgName, idx)
		alloc.DeploymentStatus = &structs.AllocDeploymentStatus{Healthy: pointer.Of(true)}
		allocs = append(allocs, alloc)
	}

	reconciler := NewAllocReconciler(testlog.HCLogger(t), allocUpdateFnDestructive, false, job.ID, job,
		nil, allocs, nil, "", 50)
	r := reconciler.Compute()

	must.Len(t, 1, r.destructiveUpdate)
	must.Eq(t, structs.AllocName(job.ID, tgName, 2), r.destructiveUpdate[0].placeName)
}
