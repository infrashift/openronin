// SPDX-License-Identifier: MPL-2.0

package deploymentwatcher

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/pointer"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/testutil"
	"github.com/shoenig/test/must"
	mocker "github.com/stretchr/testify/mock"
)

// TestWatcher_SetAllocHealth_Rollback_DoesNotChangeStoredJob makes sure that
// an auto revert does not change the stable job version in the state store.
// An old bug called Canonicalize on the job object that the state store owns.
func TestWatcher_SetAllocHealth_Rollback_DoesNotChangeStoredJob(t *testing.T) {
	ci.Parallel(t)
	w, m := defaultTestDeploymentWatcher(t)
	m.On("UpdateDeploymentStatus", mocker.Anything).Return(nil).Maybe()

	// The stable version has no datacenters. Canonicalize sets "*".
	j := mock.Job()
	j.Datacenters = []string{}
	j.TaskGroups[0].Update = structs.DefaultUpdateStrategy.Copy()
	j.TaskGroups[0].Update.AutoRevert = true
	j.TaskGroups[0].Update.ProgressDeadline = 0
	j.Stable = true
	d := mock.Deployment()
	d.JobID = j.ID
	d.TaskGroups["web"].AutoRevert = true
	a := mock.Alloc()
	a.DeploymentID = d.ID
	must.NoError(t, m.state.UpsertJob(structs.MsgTypeTestSetup, m.nextIndex(), nil, j))
	must.NoError(t, m.state.UpsertDeployment(m.nextIndex(), d))
	must.NoError(t, m.state.UpsertAllocs(structs.MsgTypeTestSetup, m.nextIndex(), []*structs.Allocation{a}))

	j2 := j.Copy()
	j2.Stable = false
	j2.Meta["foo"] = "bar"
	must.NoError(t, m.state.UpsertJob(structs.MsgTypeTestSetup, m.nextIndex(), nil, j2))

	stored, err := m.state.JobByIDAndVersion(nil, j.Namespace, j.ID, 0)
	must.NoError(t, err)
	must.SliceEmpty(t, stored.Datacenters)

	m.On("UpdateDeploymentAllocHealth", mocker.MatchedBy(matchDeploymentAllocHealthRequest(
		&matchDeploymentAllocHealthRequestConfig{
			DeploymentID: d.ID,
			Unhealthy:    []string{a.ID},
			Eval:         true,
			DeploymentUpdate: &structs.DeploymentStatusUpdate{
				DeploymentID:      d.ID,
				Status:            structs.DeploymentStatusFailed,
				StatusDescription: structs.DeploymentStatusDescriptionFailedAllocations,
			},
			JobVersion: pointer.Of(uint64(0)),
		}))).Return(nil)

	w.SetEnabled(true, m.state)
	testutil.WaitForResult(func() (bool, error) { return watchersCount(w) == 1, nil },
		func(err error) { t.Fatalf("the watcher has no deployment: %v", err) })

	req := &structs.DeploymentAllocHealthRequest{DeploymentID: d.ID, UnhealthyAllocationIDs: []string{a.ID}}
	var resp structs.DeploymentUpdateResponse
	must.NoError(t, w.SetAllocHealth(req, &resp))
	must.NotNil(t, resp.RevertedJobVersion)

	must.SliceEmpty(t, stored.Datacenters, must.Sprint("SetAllocHealth changed the stored job"))
}
