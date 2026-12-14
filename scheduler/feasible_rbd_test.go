// SPDX-License-Identifier: MPL-2.0

package scheduler

import (
	"testing"

	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/uuid"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
)

// rbdTestJob returns a service job with one allocation and one RBD writer
// volume on the image rbd/pg-data.
func rbdTestJob() *structs.Job {
	job := mock.Job()
	tg := job.TaskGroups[0]
	tg.Count = 1
	tg.Volumes = map[string]*structs.VolumeRequest{
		"data": {Name: "data", Type: structs.VolumeTypeRBD, RBD: &structs.RBDVolume{
			Pool: "rbd", Image: "pg-data", Mode: structs.RBDModeFilesystem, FSType: structs.RBDFSTypeExt4,
		}},
	}
	return job
}

// processRBDJob registers the job and processes an evaluation for it.
func processRBDJob(t *testing.T, h *Harness, job *structs.Job) *structs.Evaluation {
	must.NoError(t, h.State.UpsertJob(structs.MsgTypeTestSetup, h.NextIndex(), nil, job))
	eval := &structs.Evaluation{
		Namespace: structs.DefaultNamespace, ID: uuid.Generate(), Priority: job.Priority,
		TriggeredBy: structs.EvalTriggerJobRegister, JobID: job.ID, Status: structs.EvalStatusPending,
	}
	must.NoError(t, h.State.UpsertEvals(structs.MsgTypeTestSetup, h.NextIndex(), []*structs.Evaluation{eval}))
	must.NoError(t, h.Process(NewServiceScheduler, eval))
	return eval
}

// placedAllocs returns the allocations of the job that the plans placed.
func placedAllocs(t *testing.T, h *Harness, job *structs.Job) []*structs.Allocation {
	allocs, err := h.State.AllocsByJob(nil, job.Namespace, job.ID, false)
	must.NoError(t, err)
	return allocs
}

// TestServiceSched_RBDVolumes checks where the scheduler puts a job with an
// RBD volume (ADR-0023). It uses only a node with RBD support. It waits while
// another allocation that runs has a claim on the image.
func TestServiceSched_RBDVolumes(t *testing.T) {
	ci.Parallel(t)
	h := NewHarness(t)

	plain := mock.Node()
	must.NoError(t, h.State.UpsertNode(structs.MsgTypeTestSetup, h.NextIndex(), plain))
	ceph := mock.Node()
	ceph.Attributes[rbdVersionAttr] = "18.2.4"
	must.NoError(t, ceph.ComputeClass())
	must.NoError(t, h.State.UpsertNode(structs.MsgTypeTestSetup, h.NextIndex(), ceph))

	// The first job goes to the node with RBD support, and gets a claim.
	job1 := rbdTestJob()
	processRBDJob(t, h, job1)
	allocs1 := placedAllocs(t, h, job1)
	must.SliceLen(t, 1, allocs1)
	must.Eq(t, ceph.ID, allocs1[0].NodeID)
	claims, err := h.State.RBDClaimsByVolume(nil, "rbd/pg-data")
	must.NoError(t, err)
	must.SliceLen(t, 1, claims)
	must.Eq(t, allocs1[0].ID, claims[0].AllocID)

	// A second job with a writer on the same image cannot run while the
	// first allocation runs.
	job2 := rbdTestJob()
	eval2 := processRBDJob(t, h, job2)
	must.SliceEmpty(t, placedAllocs(t, h, job2))
	var failed *structs.AllocMetric
	for _, e := range h.Evals {
		if e.ID == eval2.ID {
			failed = e.FailedTGAllocs[job2.TaskGroups[0].Name]
		}
	}
	must.NotNil(t, failed)
	must.Positive(t, failed.ConstraintFiltered[FilterConstraintRBDClaim])
	must.Positive(t, failed.ConstraintFiltered[FilterConstraintRBD])

	// When the first allocation stops, the second job can run. Its client
	// waits for the release of the first claim.
	stop := allocs1[0].Copy()
	stop.DesiredStatus = structs.AllocDesiredStatusStop
	must.NoError(t, h.State.UpsertAllocs(structs.MsgTypeTestSetup, h.NextIndex(), []*structs.Allocation{stop}))
	processRBDJob(t, h, job2)
	allocs2 := placedAllocs(t, h, job2)
	must.SliceLen(t, 1, allocs2)
	must.Eq(t, ceph.ID, allocs2[0].NodeID)
}
