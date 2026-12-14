// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/shoenig/test/must"
)

func TestFSM_RBDClaimDelete(t *testing.T) {
	ci.Parallel(t)
	fsm := testFSM(t)

	claims := []*structs.RBDClaim{
		{VolumeID: "rbd/a", AllocID: "alloc-1", NodeID: "node-1"},
		{VolumeID: "rbd/b", AllocID: "alloc-1", NodeID: "node-1"},
	}
	must.NoError(t, fsm.State().UpsertRBDClaims(structs.MsgTypeTestSetup, 10, claims))

	req := structs.RBDClaimDeleteRequest{Claims: []structs.RBDClaimKey{claims[0].Key()}}
	buf, err := structs.Encode(structs.RBDClaimDeleteRequestType, req)
	must.NoError(t, err)
	must.Nil(t, fsm.Apply(makeLog(buf)))

	left, err := fsm.State().RBDClaimsByAlloc(nil, "alloc-1")
	must.NoError(t, err)
	must.SliceLen(t, 1, left)
	must.Eq(t, "rbd/b", left[0].VolumeID)
}

func TestFSM_SnapshotRestore_RBDClaims(t *testing.T) {
	ci.Parallel(t)
	fsm := testFSM(t)

	claim := &structs.RBDClaim{VolumeID: "rbd/a", AllocID: "alloc-1", NodeID: "node-1", Namespace: "default", JobID: "db", ReadOnly: true}
	must.NoError(t, fsm.State().UpsertRBDClaims(structs.MsgTypeTestSetup, 10, []*structs.RBDClaim{claim}))

	fsm2 := testSnapshotRestore(t, fsm)
	out, err := fsm2.State().RBDClaimsByVolume(nil, "rbd/a")
	must.NoError(t, err)
	must.SliceLen(t, 1, out)
	want := claim.Copy()
	want.CreateIndex, want.ModifyIndex = 10, 10
	must.Eq(t, want, out[0])
}
