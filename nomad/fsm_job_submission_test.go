// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/shoenig/test/must"
)

// TestFSM_SnapshotRestore_JobSubmissions makes sure that a snapshot keeps the
// source of a job. An old bug did not write the job_submission table to the
// snapshot, so a restore lost the source of each job.
func TestFSM_SnapshotRestore_JobSubmissions(t *testing.T) {
	ci.Parallel(t)

	fsm := testFSM(t)
	job := mock.Job()
	sub := &structs.JobSubmission{
		Source:        `job "example" {}`,
		Format:        "hcl2",
		VariableFlags: map[string]string{"one": "1"},
		Variables:     "two = 2",
	}
	must.NoError(t, fsm.State().UpsertJob(structs.MsgTypeTestSetup, 1000, sub, job))

	want, err := fsm.State().JobSubmission(nil, job.Namespace, job.ID, job.Version)
	must.NoError(t, err)
	must.NotNil(t, want)

	fsm2 := testSnapshotRestore(t, fsm)
	got, err := fsm2.State().JobSubmission(nil, job.Namespace, job.ID, job.Version)
	must.NoError(t, err)
	must.NotNil(t, got, must.Sprint("the restore lost the job submission"))
	must.Eq(t, want, got)
}
