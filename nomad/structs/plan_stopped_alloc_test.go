// SPDX-License-Identifier: MPL-2.0

package structs

import (
	"testing"
	"time"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/uuid"
	"github.com/shoenig/test/must"
)

// TestPlan_AppendStoppedAlloc_DoesNotShareStates makes sure that the stopped
// copy of an allocation does not write into the AllocStates array of the
// original. An old bug appended to a shared array, so two copies overwrote
// the last state of each other.
func TestPlan_AppendStoppedAlloc_DoesNotShareStates(t *testing.T) {
	ci.Parallel(t)

	states := make([]*AllocState, 1, 4)
	states[0] = &AllocState{Field: AllocStateFieldClientStatus, Value: AllocClientStatusRunning, Time: time.Now()}
	alloc := &Allocation{ID: uuid.Generate(), NodeID: uuid.Generate(), AllocStates: states}

	p1 := &Plan{NodeUpdate: map[string][]*Allocation{}}
	p2 := &Plan{NodeUpdate: map[string][]*Allocation{}}
	p1.AppendStoppedAlloc(alloc, "stop", AllocClientStatusLost, "")
	p2.AppendStoppedAlloc(alloc, "stop", AllocClientStatusComplete, "")

	first := p1.NodeUpdate[alloc.NodeID][0].AllocStates
	must.Len(t, 2, first)
	must.Eq(t, AllocClientStatusLost, first[1].Value, must.Sprint("the second copy changed the first copy"))
	must.Len(t, 1, alloc.AllocStates)
}
