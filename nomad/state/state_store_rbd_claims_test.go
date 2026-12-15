// SPDX-License-Identifier: MPL-2.0

package state

import (
	"testing"

	memdb "github.com/hashicorp/go-memdb"
	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/shoenig/test/must"
)

func TestStateStore_RBDClaims(t *testing.T) {
	ci.Parallel(t)
	s := testStateStore(t)

	writer := &structs.RBDClaim{VolumeID: "rbd/a", AllocID: "alloc-1", NodeID: "node-1", Namespace: "default", JobID: "db"}
	reader := &structs.RBDClaim{VolumeID: "rbd/a2", AllocID: "alloc-1", NodeID: "node-1", ReadOnly: true}
	other := &structs.RBDClaim{VolumeID: "rbd/a", AllocID: "alloc-2", NodeID: "node-2"}
	must.NoError(t, s.UpsertRBDClaims(structs.MsgTypeTestSetup, 10, []*structs.RBDClaim{writer, reader}))
	must.NoError(t, s.UpsertRBDClaims(structs.MsgTypeTestSetup, 11, []*structs.RBDClaim{other}))

	// The volume index does not match a volume ID that only starts with
	// the ID: "rbd/a2" is not a claim on "rbd/a".
	byVolume, err := s.RBDClaimsByVolume(nil, "rbd/a")
	must.NoError(t, err)
	must.SliceLen(t, 2, byVolume)

	byAlloc, err := s.RBDClaimsByAlloc(nil, "alloc-1")
	must.NoError(t, err)
	must.SliceLen(t, 2, byAlloc)

	// An upsert keeps the create index.
	must.NoError(t, s.UpsertRBDClaims(structs.MsgTypeTestSetup, 12, []*structs.RBDClaim{writer}))
	byAlloc, err = s.RBDClaimsByAlloc(nil, "alloc-1")
	must.NoError(t, err)
	for _, c := range byAlloc {
		if c.VolumeID == "rbd/a" {
			must.Eq(t, uint64(10), c.CreateIndex)
			must.Eq(t, uint64(12), c.ModifyIndex)
		}
	}
	idx, err := s.Index(TableRBDClaims)
	must.NoError(t, err)
	must.Eq(t, uint64(12), idx)

	// A delete fires the watch of the volume. A claim that does not exist
	// is not an error.
	ws := memdb.NewWatchSet()
	_, err = s.RBDClaimsByVolume(ws, "rbd/a")
	must.NoError(t, err)
	must.NoError(t, s.DeleteRBDClaims(structs.MsgTypeTestSetup, 13, []structs.RBDClaimKey{
		writer.Key(), {VolumeID: "rbd/none", AllocID: "x"},
	}))
	must.True(t, watchFired(ws))
	byVolume, err = s.RBDClaimsByVolume(nil, "rbd/a")
	must.NoError(t, err)
	must.SliceLen(t, 1, byVolume)
	must.Eq(t, "alloc-2", byVolume[0].AllocID)

	// Mark the claims of one allocation as lost.
	txn := s.db.WriteTxn(14)
	must.NoError(t, markRBDClaimsLostTxn(txn, 14, "alloc-2"))
	must.NoError(t, txn.Commit())
	byAlloc, err = s.RBDClaimsByAlloc(nil, "alloc-2")
	must.NoError(t, err)
	must.SliceLen(t, 1, byAlloc)
	must.True(t, byAlloc[0].Lost)
	must.Eq(t, uint64(14), byAlloc[0].ModifyIndex)
}

// rbdAlloc returns a mock allocation whose group has one RBD writer volume.
func rbdAlloc() *structs.Allocation {
	alloc := mock.Alloc()
	tg := alloc.Job.LookupTaskGroup(alloc.TaskGroup)
	tg.Volumes = map[string]*structs.VolumeRequest{
		"data": {Name: "data", Type: structs.VolumeTypeRBD, RBD: &structs.RBDVolume{Pool: "rbd", Image: "pg-data"}},
	}
	return alloc
}

// TestStateStore_UpsertAllocs_RBDClaims checks the claims of new, updated,
// terminal and lost allocations (ADR-0023).
func TestStateStore_UpsertAllocs_RBDClaims(t *testing.T) {
	ci.Parallel(t)
	s := testStateStore(t)

	alloc := rbdAlloc()
	must.NoError(t, s.UpsertJob(structs.MsgTypeTestSetup, 900, nil, alloc.Job))
	must.NoError(t, s.UpsertAllocs(structs.MsgTypeTestSetup, 1000, []*structs.Allocation{alloc}))
	claims, err := s.RBDClaimsByAlloc(nil, alloc.ID)
	must.NoError(t, err)
	must.SliceLen(t, 1, claims)
	must.Eq(t, "rbd/pg-data", claims[0].VolumeID)
	must.Eq(t, alloc.NodeID, claims[0].NodeID)
	must.Eq(t, uint64(1000), claims[0].CreateIndex)

	// An update of the allocation does not change the claim.
	upd := alloc.Copy()
	upd.DesiredStatus = structs.AllocDesiredStatusStop
	must.NoError(t, s.UpsertAllocs(structs.MsgTypeTestSetup, 1001, []*structs.Allocation{upd}))
	claims, err = s.RBDClaimsByAlloc(nil, alloc.ID)
	must.NoError(t, err)
	must.SliceLen(t, 1, claims)
	must.Eq(t, uint64(1000), claims[0].ModifyIndex)

	// The server marks the allocation lost: the claim becomes lost.
	lost := upd.Copy()
	lost.ClientStatus = structs.AllocClientStatusLost
	must.NoError(t, s.UpsertAllocs(structs.MsgTypeTestSetup, 1002, []*structs.Allocation{lost}))
	claims, err = s.RBDClaimsByAlloc(nil, alloc.ID)
	must.NoError(t, err)
	must.SliceLen(t, 1, claims)
	must.True(t, claims[0].Lost)
	must.Eq(t, uint64(1002), claims[0].ModifyIndex)

	// A new allocation that is already terminal gets no claim.
	done := rbdAlloc()
	done.Job = alloc.Job
	done.JobID = alloc.JobID
	done.DesiredStatus = structs.AllocDesiredStatusStop
	done.ClientStatus = structs.AllocClientStatusComplete
	must.NoError(t, s.UpsertAllocs(structs.MsgTypeTestSetup, 1003, []*structs.Allocation{done}))
	claims, err = s.RBDClaimsByAlloc(nil, done.ID)
	must.NoError(t, err)
	must.SliceEmpty(t, claims)

	// An allocation without RBD volumes gets no claim.
	plain := mock.Alloc()
	must.NoError(t, s.UpsertJob(structs.MsgTypeTestSetup, 1004, nil, plain.Job))
	must.NoError(t, s.UpsertAllocs(structs.MsgTypeTestSetup, 1005, []*structs.Allocation{plain}))
	// Only the lost claim of the first allocation is in the table.
	all, err := s.RBDClaims(nil)
	must.NoError(t, err)
	first, ok := all.Next().(*structs.RBDClaim)
	must.True(t, ok)
	must.Eq(t, alloc.ID, first.AllocID)
	must.Nil(t, all.Next())
}

func TestStateStore_MarkRBDClaimsLost(t *testing.T) {
	ci.Parallel(t)
	s := testStateStore(t)

	a := &structs.RBDClaim{VolumeID: "rbd/a", AllocID: "alloc-1", NodeID: "node-1"}
	b := &structs.RBDClaim{VolumeID: "rbd/a", AllocID: "alloc-2", NodeID: "node-1", ReadOnly: true}
	must.NoError(t, s.UpsertRBDClaims(structs.MsgTypeTestSetup, 10, []*structs.RBDClaim{a, b}))

	missing := structs.RBDClaimKey{VolumeID: "rbd/z", AllocID: "alloc-9"}
	must.NoError(t, s.MarkRBDClaimsLost(structs.MsgTypeTestSetup, 11, []structs.RBDClaimKey{a.Key(), missing}))

	out, err := s.RBDClaim(nil, a.Key())
	must.NoError(t, err)
	must.True(t, out.Lost)
	must.Eq(t, uint64(10), out.CreateIndex)
	must.Eq(t, uint64(11), out.ModifyIndex)
	out, err = s.RBDClaim(nil, b.Key())
	must.NoError(t, err)
	must.False(t, out.Lost)
	index, err := s.Index(TableRBDClaims)
	must.NoError(t, err)
	must.Eq(t, uint64(11), index)

	// A claim that is already lost keeps its ModifyIndex.
	must.NoError(t, s.MarkRBDClaimsLost(structs.MsgTypeTestSetup, 12, []structs.RBDClaimKey{a.Key()}))
	out, err = s.RBDClaim(nil, a.Key())
	must.NoError(t, err)
	must.Eq(t, uint64(11), out.ModifyIndex)
}
