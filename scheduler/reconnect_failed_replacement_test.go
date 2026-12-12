// SPDX-License-Identifier: MPL-2.0

package scheduler

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/shoenig/test/must"
)

// TestReconciler_Reconnect_FailedReplacement makes sure that the reconciler
// keeps an allocation that reconnects when the new allocation for it failed.
// An old bug kept a failed new allocation with a newer job version or a
// better score, and stopped the allocation that reconnects.
func TestReconciler_Reconnect_FailedReplacement(t *testing.T) {
	ci.Parallel(t)

	job := mock.Job()
	newOriginal := func(status string) *structs.Allocation {
		alloc := mock.Alloc()
		alloc.Job = job
		alloc.JobID = job.ID
		alloc.ClientStatus = status
		alloc.CreateIndex = 10
		alloc.Metrics = &structs.AllocMetric{ScoreMetaData: []*structs.NodeScoreMeta{{NormScore: 0.2}}}
		return alloc
	}
	newFailedReplacement := func(original *structs.Allocation, j *structs.Job) *structs.Allocation {
		alloc := mock.Alloc()
		alloc.Job = j
		alloc.JobID = job.ID
		alloc.Name = original.Name
		alloc.ClientStatus = structs.AllocClientStatusFailed
		alloc.CreateIndex = 20
		alloc.Metrics = &structs.AllocMetric{ScoreMetaData: []*structs.NodeScoreMeta{{NormScore: 0.9}}}
		return alloc
	}

	// A failed new allocation with a newer job version.
	newJob := job.Copy()
	newJob.Version = job.Version + 1
	original := newOriginal(structs.AllocClientStatusRunning)
	must.Eq(t, original, pickReconnectingAlloc(original, newFailedReplacement(original, newJob)),
		must.Sprint("the reconciler kept a failed replacement with a newer job version"))

	// A failed new allocation with a better score, and an original
	// allocation that does not run yet.
	original = newOriginal(structs.AllocClientStatusPending)
	replacement := newFailedReplacement(original, job)
	reconciler := NewAllocReconciler(testlog.HCLogger(t), allocUpdateFnIgnore, false, job.ID, job,
		nil, nil, nil, "", 50)
	reconnect, stop := reconciler.reconcileReconnecting(
		allocSet{original.ID: original},
		allocSet{original.ID: original, replacement.ID: replacement},
	)
	must.MapContainsKey(t, reconnect, original.ID,
		must.Sprint("the reconciler stopped the allocation that reconnects"))
	must.MapContainsKey(t, stop, replacement.ID)
	must.MapNotContainsKey(t, stop, original.ID)
}
