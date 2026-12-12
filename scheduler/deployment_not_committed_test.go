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

// rejectAndRecord is a planner that refuses each plan and records the eval
// updates.
type rejectAndRecord struct {
	RejectPlan
	evals []*structs.Evaluation
}

func (r *rejectAndRecord) UpdateEval(eval *structs.Evaluation) error {
	r.evals = append(r.evals, eval)
	return nil
}

// TestServiceSched_RejectedPlan_NoDeploymentID makes sure that an eval does
// not refer to a deployment that the plan applier did not write. An old bug
// wrote the ID of the new deployment of the plan to the eval. It did this
// also when the plan applier refused each try of the plan.
func TestServiceSched_RejectedPlan_NoDeploymentID(t *testing.T) {
	ci.Parallel(t)

	h := NewHarness(t)
	planner := &rejectAndRecord{RejectPlan: RejectPlan{Harness: h}}
	h.Planner = planner

	node := mock.Node()
	must.NoError(t, h.State.UpsertNode(structs.MsgTypeTestSetup, h.NextIndex(), node))
	job := mock.Job()
	job.TaskGroups[0].Count = 1
	job.TaskGroups[0].Update = structs.DefaultUpdateStrategy.Copy()
	must.NoError(t, h.State.UpsertJob(structs.MsgTypeTestSetup, h.NextIndex(), nil, job))

	eval := &structs.Evaluation{
		Namespace:   structs.DefaultNamespace,
		ID:          uuid.Generate(),
		Priority:    50,
		TriggeredBy: structs.EvalTriggerJobRegister,
		JobID:       job.ID,
		Status:      structs.EvalStatusPending,
	}
	must.NoError(t, h.State.UpsertEvals(structs.MsgTypeTestSetup, h.NextIndex(), []*structs.Evaluation{eval}))
	must.NoError(t, h.Process(NewServiceScheduler, eval))

	must.SliceNotEmpty(t, planner.evals)
	last := planner.evals[len(planner.evals)-1]
	must.Eq(t, "", last.DeploymentID,
		must.Sprint("the eval refers to a deployment that is not in the state"))
}
