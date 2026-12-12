// SPDX-License-Identifier: MPL-2.0

package deploymentwatcher

import (
	"testing"
	"time"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/state"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/shoenig/test/must"
)

// TestDeploymentWatcher_PausedNoDeadlineFail makes sure that the progress
// deadline does not fail a paused deployment, and that a resume gives the
// groups a new deadline. An old bug failed a paused deployment when its
// deadline passed. A resume also kept the old deadline, so the deployment
// failed directly after the resume.
func TestDeploymentWatcher_PausedNoDeadlineFail(t *testing.T) {
	ci.Parallel(t)

	store := state.TestStateStore(t)
	j := mock.Job()
	must.NoError(t, store.UpsertJob(structs.MsgTypeTestSetup, 100, nil, j))

	d := mock.Deployment()
	d.JobID = j.ID
	d.Status = structs.DeploymentStatusPaused
	past := time.Now().Add(-time.Minute)
	d.TaskGroups["web"].DesiredTotal = 2
	d.TaskGroups["web"].ProgressDeadline = 10 * time.Minute
	d.TaskGroups["web"].RequireProgressBy = past
	must.NoError(t, store.UpsertDeployment(101, d))

	w := &deploymentWatcher{state: store, deploymentID: d.ID, j: j}
	fail, _, err := w.shouldFail()
	must.NoError(t, err)
	must.False(t, fail, must.Sprint("the deadline failed a paused deployment"))

	must.NoError(t, store.UpdateDeploymentStatus(structs.MsgTypeTestSetup, 102,
		&structs.DeploymentStatusUpdateRequest{DeploymentUpdate: &structs.DeploymentStatusUpdate{
			DeploymentID: d.ID,
			Status:       structs.DeploymentStatusRunning,
		}}))
	resumed, err := store.DeploymentByID(nil, d.ID)
	must.NoError(t, err)
	must.True(t, resumed.TaskGroups["web"].RequireProgressBy.After(time.Now().Add(5*time.Minute)),
		must.Sprint("the resume kept the old progress deadline"))
}
