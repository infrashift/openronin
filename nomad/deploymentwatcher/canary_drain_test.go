// SPDX-License-Identifier: MPL-2.0

package deploymentwatcher

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/pointer"
	"github.com/infrashift/openronin/helper/uuid"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/shoenig/test/must"
)

// TestCanariesReady_DrainedCanary makes sure that a canary that a node drain
// stopped does not stop the watcher from a promote. The drained canary keeps
// its healthy status, and the new canary for it is healthy too. An old bug
// counted both and needed an exact match with the number of canaries, so the
// watcher did not promote the deployment.
func TestCanariesReady_DrainedCanary(t *testing.T) {
	ci.Parallel(t)

	canary := func(desired, client string, healthy bool) *structs.AllocListStub {
		return &structs.AllocListStub{
			ID:            uuid.Generate(),
			DesiredStatus: desired,
			ClientStatus:  client,
			DeploymentStatus: &structs.AllocDeploymentStatus{
				Canary:  true,
				Healthy: pointer.Of(healthy),
			},
		}
	}
	drained := canary(structs.AllocDesiredStatusStop, structs.AllocClientStatusComplete, true)
	newCanary := canary(structs.AllocDesiredStatusRun, structs.AllocClientStatusRunning, true)
	dstate := &structs.DeploymentState{
		DesiredCanaries: 1,
		PlacedCanaries:  []string{drained.ID, newCanary.ID},
	}
	allocs := []*structs.AllocListStub{drained, newCanary}
	must.True(t, canariesReady(dstate, allocs),
		must.Sprint("a drained canary stopped the promote"))

	// The new canary is not healthy yet.
	newCanary.DeploymentStatus.Healthy = pointer.Of(false)
	must.False(t, canariesReady(dstate, allocs))
}
