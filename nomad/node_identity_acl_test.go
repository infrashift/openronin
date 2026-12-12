// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"testing"
	"time"

	msgpackrpc "github.com/hashicorp/net-rpc-msgpackrpc"
	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/testutil"
	"github.com/shoenig/test/must"
)

// nodeIdentityFixture is a server with ACLs and two ready nodes. Each node
// has an allocation.
type nodeIdentityFixture struct {
	srv    *Server
	root   *structs.ACLToken
	node1  *structs.Node
	node2  *structs.Node
	alloc2 *structs.Allocation
}

func newNodeIdentityFixture(t *testing.T) *nodeIdentityFixture {
	t.Helper()
	srv, root, cleanup := TestACLServer(t, nil)
	t.Cleanup(cleanup)
	testutil.WaitForLeader(t, srv.RPC)

	store := srv.fsm.State()
	node1 := mock.Node()
	node2 := mock.Node()
	must.NoError(t, store.UpsertNode(structs.MsgTypeTestSetup, 100, node1))
	must.NoError(t, store.UpsertNode(structs.MsgTypeTestSetup, 101, node2))

	alloc2 := mock.Alloc()
	alloc2.NodeID = node2.ID
	alloc2.ClientStatus = structs.AllocClientStatusRunning
	must.NoError(t, store.UpsertJob(structs.MsgTypeTestSetup, 102, nil, alloc2.Job))
	must.NoError(t, store.UpsertAllocs(structs.MsgTypeTestSetup, 103, []*structs.Allocation{alloc2}))

	return &nodeIdentityFixture{srv: srv, root: root, node1: node1, node2: node2, alloc2: alloc2}
}

func (f *nodeIdentityFixture) call(t *testing.T, method string, args, reply any) error {
	t.Helper()
	codec := rpcClient(t, f.srv)
	return msgpackrpc.CallWithCodec(codec, method, args, reply)
}

// TestNodeSecret_NotAManagementToken makes sure that the secret ID of a node
// does not give the rights of a management token. An old bug resolved the
// secret ID of a node to a nil ACL. Endpoints read a nil ACL as "ACLs off".
func TestNodeSecret_NotAManagementToken(t *testing.T) {
	ci.Parallel(t)
	f := newNodeIdentityFixture(t)

	drain := func(nodeID, token string) error {
		req := &structs.NodeUpdateDrainRequest{
			NodeID:        nodeID,
			DrainStrategy: &structs.DrainStrategy{DrainSpec: structs.DrainSpec{Deadline: time.Minute}},
			WriteRequest:  structs.WriteRequest{Region: "global", AuthToken: token},
		}
		var resp structs.NodeDrainUpdateResponse
		return f.call(t, "Node.UpdateDrain", req, &resp)
	}

	// A node must not drain a different node.
	err := drain(f.node2.ID, f.node1.SecretID)
	must.EqError(t, err, structs.ErrPermissionDenied.Error())

	// A node can drain itself. The client does this when the operator sets
	// drain_on_shutdown.
	must.NoError(t, drain(f.node1.ID, f.node1.SecretID))

	// The secret ID of a node must not read the list of nodes.
	listReq := &structs.NodeListRequest{
		QueryOptions: structs.QueryOptions{Region: "global", AuthToken: f.node1.SecretID},
	}
	var listResp structs.NodeListResponse
	err = f.call(t, "Node.List", listReq, &listResp)
	must.EqError(t, err, structs.ErrPermissionDenied.Error())
}

// TestNode_UpdateStatus_CallerMustBeTheNode makes sure that only the node
// itself, or a management token, can change the status of a node.
func TestNode_UpdateStatus_CallerMustBeTheNode(t *testing.T) {
	ci.Parallel(t)
	f := newNodeIdentityFixture(t)

	update := func(token string) error {
		req := &structs.NodeUpdateStatusRequest{
			NodeID:       f.node2.ID,
			Status:       structs.NodeStatusDown,
			WriteRequest: structs.WriteRequest{Region: "global", AuthToken: token},
		}
		var resp structs.NodeUpdateResponse
		return f.call(t, "Node.UpdateStatus", req, &resp)
	}

	must.EqError(t, update(""), structs.ErrPermissionDenied.Error())
	must.EqError(t, update(f.node1.SecretID), structs.ErrPermissionDenied.Error())
	must.NoError(t, update(f.node2.SecretID))
	must.NoError(t, update(f.root.SecretID))
}

// TestNode_UpdateAlloc_CallerMustOwnTheAlloc makes sure that a node cannot
// change the allocations of a different node.
func TestNode_UpdateAlloc_CallerMustOwnTheAlloc(t *testing.T) {
	ci.Parallel(t)
	f := newNodeIdentityFixture(t)

	update := func(nodeID, token string) error {
		upd := f.alloc2.Copy()
		upd.NodeID = nodeID
		upd.ClientStatus = structs.AllocClientStatusFailed
		req := &structs.AllocUpdateRequest{
			Alloc:        []*structs.Allocation{upd},
			WriteRequest: structs.WriteRequest{Region: "global", AuthToken: token},
		}
		var resp structs.GenericResponse
		return f.call(t, "Node.UpdateAlloc", req, &resp)
	}

	// No token.
	must.EqError(t, update(f.node2.ID, ""), structs.ErrPermissionDenied.Error())
	// Node 1 sends an update for the allocation of node 2 in the name of
	// node 2.
	must.EqError(t, update(f.node2.ID, f.node1.SecretID), structs.ErrPermissionDenied.Error())
	// Node 1 sends an update for the allocation of node 2 in its own name.
	must.EqError(t, update(f.node1.ID, f.node1.SecretID), structs.ErrPermissionDenied.Error())

	alloc, err := f.srv.fsm.State().AllocByID(nil, f.alloc2.ID)
	must.NoError(t, err)
	must.Eq(t, structs.AllocClientStatusRunning, alloc.ClientStatus)

	// Node 2 can update its own allocation.
	must.NoError(t, update(f.node2.ID, f.node2.SecretID))
}

// TestNode_EmitEvents_CallerMustBeTheNode makes sure that a node cannot add
// events to a different node.
func TestNode_EmitEvents_CallerMustBeTheNode(t *testing.T) {
	ci.Parallel(t)
	f := newNodeIdentityFixture(t)

	emit := func(token string) error {
		req := &structs.EmitNodeEventsRequest{
			NodeEvents: map[string][]*structs.NodeEvent{
				f.node2.ID: {structs.NewNodeEvent().SetMessage("test")},
			},
			WriteRequest: structs.WriteRequest{Region: "global", AuthToken: token},
		}
		var resp structs.EmitNodeEventsResponse
		return f.call(t, "Node.EmitEvents", req, &resp)
	}

	must.EqError(t, emit(""), structs.ErrPermissionDenied.Error())
	must.EqError(t, emit(f.node1.SecretID), structs.ErrPermissionDenied.Error())
	must.NoError(t, emit(f.node2.SecretID))
}

// TestAlloc_GetAllocs_CallerMustBeANode makes sure that an anonymous caller
// cannot read allocations with the RPC that clients use.
func TestAlloc_GetAllocs_CallerMustBeANode(t *testing.T) {
	ci.Parallel(t)
	f := newNodeIdentityFixture(t)

	get := func(token string) error {
		req := &structs.AllocsGetRequest{
			AllocIDs:     []string{f.alloc2.ID},
			QueryOptions: structs.QueryOptions{Region: "global", AuthToken: token},
		}
		var resp structs.AllocsGetResponse
		return f.call(t, "Alloc.GetAllocs", req, &resp)
	}

	must.EqError(t, get(""), structs.ErrPermissionDenied.Error())
	must.NoError(t, get(f.node2.SecretID))
	must.NoError(t, get(f.root.SecretID))
}

// TestHeartbeat_InvalidateHeartbeat_ACL makes sure that the leader can still
// mark a node down with ACLs on. Node.UpdateStatus refuses callers other than
// the node, and the leader uses its management token.
func TestHeartbeat_InvalidateHeartbeat_ACL(t *testing.T) {
	ci.Parallel(t)
	f := newNodeIdentityFixture(t)

	f.srv.invalidateHeartbeat(f.node1.ID)

	out, err := f.srv.fsm.State().NodeByID(nil, f.node1.ID)
	must.NoError(t, err)
	must.True(t, out.TerminalStatus())
}

// TestHeartbeat_InvalidateHeartbeat_GCedNode makes sure that the leader does
// not crash when the heartbeat of a node expires after the garbage
// collector removed the node. An old bug read the status of the nil node.
func TestHeartbeat_InvalidateHeartbeat_GCedNode(t *testing.T) {
	ci.Parallel(t)

	srv, cleanup := TestServer(t, nil)
	t.Cleanup(cleanup)
	testutil.WaitForLeader(t, srv.RPC)

	// No node has this ID. The call must log and return.
	srv.invalidateHeartbeat("00000000-0000-0000-0000-000000000000")
}
