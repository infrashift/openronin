// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"testing"

	msgpackrpc "github.com/hashicorp/net-rpc-msgpackrpc"
	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/uuid"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/testutil"
)

// TestOperator_RBDClaims checks the list and the fence of RBD claims
// (ADR-0045).
func TestOperator_RBDClaims(t *testing.T) {
	ci.Parallel(t)
	s1, root, cleanup := TestACLServer(t, func(c *Config) { c.NumSchedulers = 0 })
	t.Cleanup(cleanup)
	codec := rpcClient(t, s1)
	testutil.WaitForLeader(t, s1.RPC)
	store := s1.fsm.State()

	live, down := mock.Node(), mock.Node()
	down.Status = structs.NodeStatusDown
	must.NoError(t, store.UpsertNode(structs.MsgTypeTestSetup, 1000, live))
	must.NoError(t, store.UpsertNode(structs.MsgTypeTestSetup, 1001, down))

	running := mock.Alloc()
	running.NodeID = live.ID
	stoppedLive := mock.Alloc()
	stoppedLive.NodeID = live.ID
	stoppedLive.ClientStatus = structs.AllocClientStatusComplete
	stoppedDown := mock.Alloc()
	stoppedDown.NodeID = down.ID
	stoppedDown.ClientStatus = structs.AllocClientStatusComplete
	must.NoError(t, store.UpsertAllocs(structs.MsgTypeTestSetup, 1002,
		[]*structs.Allocation{running, stoppedLive, stoppedDown}))

	gone := uuid.Generate()
	claims := []*structs.RBDClaim{
		{VolumeID: "rbd/a", AllocID: running.ID, NodeID: live.ID},
		{VolumeID: "rbd/b", AllocID: stoppedLive.ID, NodeID: live.ID},
		{VolumeID: "rbd/c", AllocID: stoppedDown.ID, NodeID: down.ID},
		{VolumeID: "other/d", AllocID: gone, NodeID: live.ID},
	}
	latest, err := store.LatestIndex()
	must.NoError(t, err)
	must.NoError(t, store.UpsertRBDClaims(structs.MsgTypeTestSetup, latest, claims))

	reader := mock.CreatePolicyAndToken(t, store, latest+1, "op-read", mock.OperatorPolicy("read"))
	nobody := mock.CreatePolicyAndToken(t, store, latest+2, "node-read", mock.NodePolicy("read"))

	list := func(token, prefix string) ([]*structs.RBDClaimStub, error) {
		req := &structs.RBDClaimListRequest{QueryOptions: structs.QueryOptions{Region: "global", AuthToken: token, Prefix: prefix}}
		var resp structs.RBDClaimListResponse
		callErr := msgpackrpc.CallWithCodec(codec, "Operator.RBDClaimList", req, &resp)
		return resp.Claims, callErr
	}
	fence := func(token string, keys ...structs.RBDClaimKey) error {
		req := &structs.RBDClaimFenceRequest{Claims: keys, WriteRequest: structs.WriteRequest{Region: "global", AuthToken: token}}
		var resp structs.GenericResponse
		return msgpackrpc.CallWithCodec(codec, "Operator.RBDClaimFence", req, &resp)
	}

	_, err = list(nobody.SecretID, "")
	must.EqError(t, err, structs.ErrPermissionDenied.Error())
	stubs, err := list(reader.SecretID, "")
	must.NoError(t, err)
	must.SliceLen(t, 4, stubs)
	orphaned := map[string]bool{}
	for _, stub := range stubs {
		orphaned[stub.VolumeID] = stub.Orphaned
	}
	must.Eq(t, map[string]bool{"rbd/a": false, "rbd/b": false, "rbd/c": true, "other/d": true}, orphaned)

	stubs, err = list(reader.SecretID, "other/")
	must.NoError(t, err)
	must.SliceLen(t, 1, stubs)
	must.Eq(t, "", stubs[0].AllocStatus)
	must.Eq(t, structs.NodeStatusReady, stubs[0].NodeStatus)

	// The fence needs operator write access, and refuses a claim that a
	// client can still release.
	must.EqError(t, fence(reader.SecretID, claims[2].Key()), structs.ErrPermissionDenied.Error())
	err = fence(root.SecretID, claims[0].Key(), claims[1].Key(), structs.RBDClaimKey{VolumeID: "rbd/x", AllocID: gone})
	must.ErrorContains(t, err, `on "rbd/a" is not orphaned`)
	must.ErrorContains(t, err, `on "rbd/b" is not orphaned`)
	must.ErrorContains(t, err, `on "rbd/x" not found`)
	must.ErrorContains(t, fence(root.SecretID), "missing claims")

	must.NoError(t, fence(root.SecretID, claims[2].Key(), claims[3].Key()))
	for _, c := range claims {
		out, err := store.RBDClaim(nil, c.Key())
		must.NoError(t, err)
		must.Eq(t, c.VolumeID == "rbd/c" || c.VolumeID == "other/d", out.Lost, must.Sprint(c.VolumeID))
	}

	// A fence of a lost claim is not an error.
	must.NoError(t, fence(root.SecretID, claims[3].Key()))
}

func TestFSM_RBDClaimFence(t *testing.T) {
	ci.Parallel(t)
	fsm := testFSM(t)

	claim := &structs.RBDClaim{VolumeID: "rbd/a", AllocID: uuid.Generate(), NodeID: uuid.Generate()}
	must.NoError(t, fsm.State().UpsertRBDClaims(structs.MsgTypeTestSetup, 5, []*structs.RBDClaim{claim}))

	req := structs.RBDClaimFenceRequest{Claims: []structs.RBDClaimKey{claim.Key()}}
	buf, err := structs.Encode(structs.RBDClaimFenceRequestType, req)
	must.NoError(t, err)
	must.Nil(t, fsm.Apply(makeLog(buf)))

	out, err := fsm.State().RBDClaim(nil, claim.Key())
	must.NoError(t, err)
	must.True(t, out.Lost)
	must.Eq(t, uint64(5), out.CreateIndex)
}
