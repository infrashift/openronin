// SPDX-License-Identifier: MPL-2.0

package state

import (
	"testing"
	"time"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/pointer"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/shoenig/test/must"
)

// TestStateStore_UpsertScalingEvent_DoesNotChangeStoredObject makes sure that
// a new scale event does not change the object that an older snapshot
// reads. An old bug changed the stored object in place. A reader then saw
// the change, and a reader of the map at the same time could crash.
func TestStateStore_UpsertScalingEvent_DoesNotChangeStoredObject(t *testing.T) {
	ci.Parallel(t)
	store := testStateStore(t)

	event := func(count int64) *structs.ScalingEventRequest {
		return &structs.ScalingEventRequest{
			Namespace: structs.DefaultNamespace,
			JobID:     "job",
			TaskGroup: "group",
			ScalingEvent: &structs.ScalingEvent{
				Time:    time.Now().UnixNano(),
				Count:   pointer.Of(count),
				Message: "scale",
			},
		}
	}
	must.NoError(t, store.UpsertScalingEvent(100, event(100)))

	snap, err := store.Snapshot()
	must.NoError(t, err)
	before, _, err := snap.ScalingEventsByJob(nil, structs.DefaultNamespace, "job")
	must.NoError(t, err)
	must.Len(t, 1, before["group"])

	must.NoError(t, store.UpsertScalingEvent(101, event(101)))
	must.NoError(t, store.UpsertScalingEvent(102, event(102)))

	// The old snapshot must still see one event.
	again, modifyIndex, err := snap.ScalingEventsByJob(nil, structs.DefaultNamespace, "job")
	must.NoError(t, err)
	must.Len(t, 1, again["group"], must.Sprint("the old snapshot saw a later event"))
	must.Eq(t, uint64(100), modifyIndex)

	// The store has three events.
	now, _, err := store.ScalingEventsByJob(nil, structs.DefaultNamespace, "job")
	must.NoError(t, err)
	must.Len(t, 3, now["group"])
}
