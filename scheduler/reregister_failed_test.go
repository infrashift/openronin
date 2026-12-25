// SPDX-License-Identifier: MPL-2.0

package scheduler

import (
	"testing"
	"time"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/uuid"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/shoenig/test/must"
)

// reregisterCase is a harness with a job that has one failed allocation.
type reregisterCase struct {
	t       *testing.T
	h       *Harness
	factory Factory
	job     *structs.Job
	failed  *structs.Allocation
}

func newReregisterCase(t *testing.T, factory Factory, job *structs.Job) *reregisterCase {
	h := NewHarness(t)
	node := mock.Node()
	must.NoError(t, h.State.UpsertNode(structs.MsgTypeTestSetup, h.NextIndex(), node))

	tg := job.TaskGroups[0]
	tg.Count = 1
	must.NoError(t, h.State.UpsertJob(structs.MsgTypeTestSetup, h.NextIndex(), nil, job.Copy()))
	stored, err := h.State.JobByID(nil, job.Namespace, job.ID)
	must.NoError(t, err)

	failed := mock.Alloc()
	failed.Job = stored
	failed.JobID = job.ID
	failed.Namespace = job.Namespace
	failed.NodeID = node.ID
	failed.TaskGroup = tg.Name
	failed.Name = structs.AllocName(job.ID, tg.Name, 0)
	if job.Type == structs.JobTypeSysBatch {
		failed.Name = structs.AllocName(job.Name, tg.Name, 0)
	}
	failed.ClientStatus = structs.AllocClientStatusFailed
	failed.TaskStates = map[string]*structs.TaskState{tg.Tasks[0].Name: {
		State:      structs.TaskStateDead,
		Failed:     true,
		FinishedAt: time.Now(),
	}}
	must.NoError(t, h.State.UpsertAllocs(structs.MsgTypeTestSetup, h.NextIndex(), []*structs.Allocation{failed}))
	return &reregisterCase{t: t, h: h, factory: factory, job: job, failed: failed}
}

func (c *reregisterCase) process(trigger string) {
	eval := &structs.Evaluation{
		Namespace:   c.job.Namespace,
		ID:          uuid.Generate(),
		Priority:    50,
		TriggeredBy: trigger,
		JobID:       c.job.ID,
		Status:      structs.EvalStatusPending,
	}
	must.NoError(c.t, c.h.State.UpsertEvals(structs.MsgTypeTestSetup, c.h.NextIndex(), []*structs.Evaluation{eval}))
	must.NoError(c.t, c.h.Process(c.factory, eval))
}

func (c *reregisterCase) purge() {
	must.NoError(c.t, c.h.State.DeleteJob(c.h.NextIndex(), c.job.Namespace, c.job.ID))
}

func (c *reregisterCase) register(index uint64, stop bool) {
	job := c.job.Copy()
	job.Stop = stop
	must.NoError(c.t, c.h.State.UpsertJob(structs.MsgTypeTestSetup, index, nil, job))
}

// newAllocs returns the allocations of the job without the failed one.
func (c *reregisterCase) newAllocs() []*structs.Allocation {
	allocs, err := c.h.State.AllocsByJob(nil, c.job.Namespace, c.job.ID, true)
	must.NoError(c.t, err)
	var out []*structs.Allocation
	for _, alloc := range allocs {
		if alloc.ID != c.failed.ID {
			out = append(out, alloc)
		}
	}
	return out
}

func (c *reregisterCase) failedDesired() string {
	alloc, err := c.h.State.AllocByID(nil, c.failed.ID)
	must.NoError(c.t, err)
	return alloc.DesiredStatus
}

func reregisterPolicies() map[string]*structs.ReschedulePolicy {
	return map[string]*structs.ReschedulePolicy{
		"no reschedule": {Attempts: 0, Unlimited: false},
		"long delay":    {Delay: time.Hour, DelayFunction: "constant", Unlimited: true},
	}
}

// TestServiceSched_Reregister_PurgedJob makes sure that a failed allocation
// of a purged job does not count for a new job with the same ID. The purge
// evaluation does not run before the new registration here.
func TestServiceSched_Reregister_PurgedJob(t *testing.T) {
	ci.Parallel(t)

	for name, policy := range reregisterPolicies() {
		t.Run(name, func(t *testing.T) {
			job := mock.Job()
			job.TaskGroups[0].ReschedulePolicy = policy
			c := newReregisterCase(t, NewServiceScheduler, job)

			c.purge()
			c.register(c.h.NextIndex(), false)
			c.process(structs.EvalTriggerJobRegister)

			placed := c.newAllocs()
			must.Len(t, 1, placed)
			must.Eq(t, "", placed[0].PreviousAllocation)
			must.Nil(t, placed[0].RescheduleTracker)

			// The next evaluation must not place or stop an allocation.
			c.process(structs.EvalTriggerNodeUpdate)
			must.Len(t, 1, c.newAllocs())
			must.Eq(t, structs.AllocDesiredStatusRun, c.newAllocs()[0].DesiredStatus)
		})
	}
}

// TestServiceSched_Reregister_LowerIndex covers the job plan. It registers a
// job that does not exist at a fixed index, which can be lower than the index
// of the purged job.
func TestServiceSched_Reregister_LowerIndex(t *testing.T) {
	ci.Parallel(t)

	for _, tc := range []struct {
		factory Factory
		job     *structs.Job
	}{{NewServiceScheduler, mock.Job()}, {NewBatchScheduler, mock.BatchJob()}} {
		t.Run(tc.job.Type, func(t *testing.T) {
			tc.job.TaskGroups[0].ReschedulePolicy = &structs.ReschedulePolicy{}
			c := newReregisterCase(t, tc.factory, tc.job)
			c.purge()
			c.register(1, false)
			c.process(structs.EvalTriggerJobRegister)
			must.Len(t, 1, c.newAllocs())
		})
	}
}

// TestServiceSched_Reregister_StoppedJob makes sure that a job which stops
// and runs again gets a new allocation, although the last one failed.
func TestServiceSched_Reregister_StoppedJob(t *testing.T) {
	ci.Parallel(t)

	for name, policy := range reregisterPolicies() {
		t.Run(name, func(t *testing.T) {
			job := mock.Job()
			job.TaskGroups[0].ReschedulePolicy = policy
			c := newReregisterCase(t, NewServiceScheduler, job)

			c.register(c.h.NextIndex(), true)
			c.process(structs.EvalTriggerJobDeregister)
			must.Eq(t, structs.AllocDesiredStatusStop, c.failedDesired())
			alloc, err := c.h.State.AllocByID(nil, c.failed.ID)
			must.NoError(t, err)
			must.Eq(t, structs.AllocClientStatusFailed, alloc.ClientStatus)
			must.Len(t, 0, c.newAllocs())

			c.register(c.h.NextIndex(), false)
			c.process(structs.EvalTriggerJobRegister)
			must.Len(t, 1, c.newAllocs())
		})
	}
}

// TestServiceSched_FailedAllocKeepsPlace makes sure that a failed allocation
// of a job that did not stop still obeys the reschedule policy.
func TestServiceSched_FailedAllocKeepsPlace(t *testing.T) {
	ci.Parallel(t)

	job := mock.Job()
	job.TaskGroups[0].ReschedulePolicy = &structs.ReschedulePolicy{}
	c := newReregisterCase(t, NewServiceScheduler, job)

	c.process(structs.EvalTriggerNodeUpdate)
	must.Len(t, 0, c.newAllocs())

	// A new version with no change to the tasks.
	c.job.Priority++
	c.register(c.h.NextIndex(), false)
	c.process(structs.EvalTriggerJobRegister)
	must.Len(t, 0, c.newAllocs())
	must.Eq(t, structs.AllocDesiredStatusRun, c.failedDesired())
}

// TestSysBatchSched_Reregister_PurgedJob is the same check for a sysbatch
// job, which ignores a finished allocation of its own registration only.
func TestSysBatchSched_Reregister_PurgedJob(t *testing.T) {
	ci.Parallel(t)

	c := newReregisterCase(t, NewSysBatchScheduler, mock.SystemBatchJob())
	c.process(structs.EvalTriggerNodeUpdate)
	must.Len(t, 0, c.newAllocs())

	c.purge()
	c.register(c.h.NextIndex(), false)
	c.process(structs.EvalTriggerJobRegister)
	must.Len(t, 1, c.newAllocs())
}

// finish sets the client status of an allocation.
func (c *reregisterCase) finish(alloc *structs.Allocation, status string) {
	done := alloc.Copy()
	done.ClientStatus = status
	must.NoError(c.t, c.h.State.UpdateAllocsFromClient(structs.MsgTypeTestSetup, c.h.NextIndex(), []*structs.Allocation{done}))
}

// TestSysBatchSched_Reregister_StoppedJob makes sure that a sysbatch job which
// stops and runs again gets a new allocation on a node where it finished.
func TestSysBatchSched_Reregister_StoppedJob(t *testing.T) {
	ci.Parallel(t)

	for _, status := range []string{structs.AllocClientStatusComplete, structs.AllocClientStatusFailed} {
		t.Run(status, func(t *testing.T) {
			c := newReregisterCase(t, NewSysBatchScheduler, mock.SystemBatchJob())
			c.finish(c.failed, status)

			c.register(c.h.NextIndex(), true)
			c.process(structs.EvalTriggerJobDeregister)
			must.Len(t, 0, c.newAllocs())

			c.register(c.h.NextIndex(), false)
			c.process(structs.EvalTriggerJobRegister)
			placed := c.newAllocs()
			must.Len(t, 1, placed)
			must.Eq(t, c.failed.ID, placed[0].PreviousAllocation)

			// The new allocation keeps its place when it finishes, also after
			// a new version with no change to the tasks.
			c.finish(placed[0], status)
			c.process(structs.EvalTriggerNodeUpdate)
			must.Len(t, 1, c.newAllocs())
			c.job.Priority++
			c.register(c.h.NextIndex(), false)
			c.process(structs.EvalTriggerJobRegister)
			must.Len(t, 1, c.newAllocs())
		})
	}
}

// TestSysBatchSched_Reregister_NoStopEval covers a stop and a new registration
// before the scheduler runs the evaluation of the stop.
func TestSysBatchSched_Reregister_NoStopEval(t *testing.T) {
	ci.Parallel(t)

	c := newReregisterCase(t, NewSysBatchScheduler, mock.SystemBatchJob())
	c.register(c.h.NextIndex(), true)
	c.register(c.h.NextIndex(), false)
	c.process(structs.EvalTriggerJobRegister)
	must.Len(t, 1, c.newAllocs())
}

// TestSysBatchSched_FinishedAllocKeepsPlace makes sure that a sysbatch job
// which did not stop does not run again after a change outside its tasks.
func TestSysBatchSched_FinishedAllocKeepsPlace(t *testing.T) {
	ci.Parallel(t)

	c := newReregisterCase(t, NewSysBatchScheduler, mock.SystemBatchJob())
	c.job.Priority++
	c.register(c.h.NextIndex(), false)
	c.process(structs.EvalTriggerJobRegister)
	must.Len(t, 0, c.newAllocs())
}
