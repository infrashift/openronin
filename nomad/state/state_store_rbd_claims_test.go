// SPDX-License-Identifier: MPL-2.0

package state

import (
	"testing"

	memdb "github.com/hashicorp/go-memdb"
	"github.com/infrashift/openronin/ci"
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

	// Delete the claims of one allocation.
	txn := s.db.WriteTxn(14)
	must.NoError(t, deleteRBDClaimsByAllocTxn(txn, 14, "alloc-1"))
	must.NoError(t, txn.Commit())
	byAlloc, err = s.RBDClaimsByAlloc(nil, "alloc-1")
	must.NoError(t, err)
	must.SliceEmpty(t, byAlloc)
}
