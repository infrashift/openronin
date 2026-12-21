// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"fmt"
	"net/rpc"
	"testing"
	"time"

	msgpackrpc "github.com/hashicorp/net-rpc-msgpackrpc"
	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/testutil"
)

// TestNodeEndpoint_RBDClaims checks the release and the query of RBD claims
// (ADR-0023). A client sends the secret of its node, so the RPCs must give the
// same results with ACLs on (F45).
func TestNodeEndpoint_RBDClaims(t *testing.T) {
	ci.Parallel(t)

	for _, acls := range []bool{false, true} {
		t.Run(fmt.Sprintf("acls=%t", acls), func(t *testing.T) { testNodeRBDClaims(t, acls) })
	}
}

func testNodeRBDClaims(t *testing.T, acls bool) {
	s1, cleanupS1 := TestServer(t, func(c *Config) {
		c.NumSchedulers = 0
		c.ACLEnabled = acls
	})
	t.Cleanup(cleanupS1)
	codec := rpcClient(t, s1)
	testutil.WaitForLeader(t, s1.RPC)

	node, other := mock.Node(), mock.Node()
	for _, n := range []*structs.Node{node, other} {
		reg := &structs.NodeRegisterRequest{Node: n, WriteRequest: structs.WriteRequest{Region: "global"}}
		var resp structs.NodeUpdateResponse
		must.NoError(t, msgpackrpc.CallWithCodec(codec, "Node.Register", reg, &resp))
	}
	mine := &structs.RBDClaim{VolumeID: "rbd/a", AllocID: "alloc-1", NodeID: node.ID}
	theirs := &structs.RBDClaim{VolumeID: "rbd/a", AllocID: "alloc-2", NodeID: other.ID, ReadOnly: true}
	// Write the claims at the last applied Raft index, so that the next Raft
	// entry (the release) has a larger index.
	latest, err := s1.fsm.State().LatestIndex()
	must.NoError(t, err)
	must.NoError(t, s1.fsm.State().UpsertRBDClaims(structs.MsgTypeTestSetup, latest, []*structs.RBDClaim{mine, theirs}))

	query := func(c rpc.ClientCodec, token string, minIndex uint64) (*structs.RBDClaimsResponse, error) {
		req := &structs.RBDClaimsRequest{
			NodeID:    node.ID,
			VolumeIDs: []string{"rbd/a"},
			QueryOptions: structs.QueryOptions{
				Region: "global", AuthToken: token, MinQueryIndex: minIndex, MaxQueryTime: 5 * time.Second,
			},
		}
		var resp structs.RBDClaimsResponse
		callErr := msgpackrpc.CallWithCodec(c, "Node.GetRBDClaims", req, &resp)
		return &resp, callErr
	}
	release := func(token string, keys ...structs.RBDClaimKey) error {
		req := &structs.RBDClaimDeleteRequest{
			NodeID: node.ID, Claims: keys,
			WriteRequest: structs.WriteRequest{Region: "global", AuthToken: token},
		}
		var resp structs.GenericResponse
		return msgpackrpc.CallWithCodec(codec, "Node.ReleaseRBDClaims", req, &resp)
	}

	// The query needs the secret of the node.
	_, err = query(codec, "wrong", 0)
	must.ErrorContains(t, err, structs.ErrPermissionDenied.Error())
	resp, err := query(codec, node.SecretID, 0)
	must.NoError(t, err)
	must.SliceLen(t, 2, resp.Claims)

	// A node cannot release the claim of another node, or use a wrong
	// secret.
	must.ErrorContains(t, release(node.SecretID, theirs.Key()), structs.ErrPermissionDenied.Error())
	must.ErrorContains(t, release(other.SecretID, mine.Key()), structs.ErrPermissionDenied.Error())

	// A query that waits wakes up when the node releases its claim. The
	// query has its own connection: one codec runs one call at a time.
	blockCodec := rpcClient(t, s1)
	done := make(chan *structs.RBDClaimsResponse, 1)
	go func() {
		r, qerr := query(blockCodec, node.SecretID, resp.Index)
		if qerr == nil {
			done <- r
		}
		close(done)
	}()
	time.Sleep(100 * time.Millisecond)
	must.NoError(t, release(node.SecretID, mine.Key(), structs.RBDClaimKey{VolumeID: "rbd/none", AllocID: "x"}))
	select {
	case r := <-done:
		must.NotNil(t, r)
		must.SliceLen(t, 1, r.Claims)
		must.Eq(t, "alloc-2", r.Claims[0].AllocID)
		must.Greater(t, resp.Index, r.Index)
	case <-time.After(5 * time.Second):
		t.Fatal("the query did not wake up")
	}

	// A second release of the same claim is not an error.
	must.NoError(t, release(node.SecretID, mine.Key()))

	// A lost claim of another node: the node can delete it only while it
	// has a claim on the volume that is not lost.
	lost := &structs.RBDClaim{VolumeID: "rbd/b", AllocID: "alloc-3", NodeID: other.ID, Lost: true}
	latest, err = s1.fsm.State().LatestIndex()
	must.NoError(t, err)
	must.NoError(t, s1.fsm.State().UpsertRBDClaims(structs.MsgTypeTestSetup, latest, []*structs.RBDClaim{lost}))
	must.ErrorContains(t, release(node.SecretID, lost.Key()), structs.ErrPermissionDenied.Error())

	owner := &structs.RBDClaim{VolumeID: "rbd/b", AllocID: "alloc-4", NodeID: node.ID}
	latest, err = s1.fsm.State().LatestIndex()
	must.NoError(t, err)
	must.NoError(t, s1.fsm.State().UpsertRBDClaims(structs.MsgTypeTestSetup, latest, []*structs.RBDClaim{owner}))
	must.NoError(t, release(node.SecretID, lost.Key()))
	gone, err := s1.fsm.State().RBDClaim(nil, lost.Key())
	must.NoError(t, err)
	must.Nil(t, gone)
}
