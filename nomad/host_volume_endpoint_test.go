// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client"
	"github.com/infrashift/openronin/client/config"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/testutil"
)

// hostVolumeWrite is a write request in the test region.
func hostVolumeWrite() structs.WriteRequest {
	return structs.WriteRequest{Region: "global"}
}

// createHostVolume sends a create request to one server.
func createHostVolume(s *Server, vol *structs.HostVolume) (*structs.HostVolumeStub, error) {
	var resp structs.HostVolumeCreateResponse
	err := s.RPC("HostVolume.Create", &structs.HostVolumeCreateRequest{Volume: vol, WriteRequest: hostVolumeWrite()}, &resp)
	return resp.Volume, err
}

// TestHostVolume_Forward creates and deletes volumes through each server of a
// cluster. The clients have connections to different servers, so the leader
// must forward the request to the server with the connection. Then it checks
// two creates of one name at the same time.
func TestHostVolume_Forward(t *testing.T) {
	ci.Parallel(t)
	servers := make([]*Server, 0, 3)
	for range 3 {
		s, cleanup := TestServer(t, func(c *Config) {
			c.BootstrapExpect = 3
			c.NumSchedulers = 0
		})
		t.Cleanup(cleanup)
		servers = append(servers, s)
	}
	TestJoin(t, servers...)
	testutil.WaitForLeaders(t, servers[0].RPC, servers[1].RPC, servers[2].RPC)

	nodes := make([]string, 0, len(servers))
	for _, s := range servers {
		dir := filepath.Join(t.TempDir(), "volumes")
		c, cleanup := client.TestClient(t, func(c *config.Config) {
			c.Servers = []string{s.config.RPCAddr.String()}
			c.HostVolumesDir = dir
		})
		t.Cleanup(func() { must.NoError(t, cleanup()) })
		testutil.WaitForClient(t, servers[0].RPC, c.NodeID(), c.Region())
		nodes = append(nodes, c.NodeID())
	}

	for _, s := range servers {
		for _, node := range nodes {
			vol, err := createHostVolume(s, &structs.HostVolume{Name: "data", NodeID: node})
			must.NoError(t, err)
			var resp structs.HostVolumeDeleteResponse
			must.NoError(t, s.RPC("HostVolume.Delete",
				&structs.HostVolumeDeleteRequest{VolumeID: vol.ID, WriteRequest: hostVolumeWrite()}, &resp))
		}
	}

	results := make(chan error, 2*len(servers))
	for range 2 {
		for _, s := range servers {
			go func() {
				_, err := createHostVolume(s, &structs.HostVolume{Name: "race", NodeID: nodes[0]})
				results <- err
			}()
		}
	}
	made := 0
	for range cap(results) {
		if err := <-results; err == nil {
			made++
		} else {
			must.ErrorContains(t, err, "has a host volume with the name")
		}
	}
	must.One(t, made)
}

// TestHostVolume_NodeDown checks the requests for a node without a
// connection, and the forced delete.
func TestHostVolume_NodeDown(t *testing.T) {
	ci.Parallel(t)
	s, cleanup := TestServer(t, func(c *Config) { c.NumSchedulers = 0 })
	t.Cleanup(cleanup)
	testutil.WaitForLeader(t, s.RPC)
	node := mock.Node()
	node.Attributes[structs.HostVolumeAttrDirectory] = "1"
	var reg structs.NodeUpdateResponse
	must.NoError(t, s.RPC("Node.Register", &structs.NodeRegisterRequest{Node: node, WriteRequest: hostVolumeWrite()}, &reg))
	setStatus := func(status string) {
		var resp structs.NodeUpdateResponse
		must.NoError(t, s.RPC("Node.UpdateStatus", &structs.NodeUpdateStatusRequest{
			NodeID: node.ID, Status: status, WriteRequest: hostVolumeWrite(),
		}, &resp))
	}
	setStatus(structs.NodeStatusReady)

	// The client did not get the request, so the record does not stay.
	_, err := createHostVolume(s, &structs.HostVolume{Name: "data"})
	must.ErrorContains(t, err, structs.ErrNoNodeConn.Error())
	vols, err := s.State().HostVolumes(nil)
	must.NoError(t, err)
	must.SliceEmpty(t, vols)

	vol := mock.HostVolume(node, "data")
	_, _, err = s.raftApply(structs.HostVolumeUpsertRequestType, &structs.HostVolumeUpsertRequest{Volume: vol})
	must.NoError(t, err)
	del := func(force bool) error {
		var resp structs.HostVolumeDeleteResponse
		return s.RPC("HostVolume.Delete",
			&structs.HostVolumeDeleteRequest{VolumeID: vol.ID, Force: force, WriteRequest: hostVolumeWrite()}, &resp)
	}
	must.ErrorContains(t, del(true), "forced delete is only for a node that is down")
	setStatus(structs.NodeStatusDown)
	must.ErrorContains(t, del(false), "is down or gone")
	must.NoError(t, del(true))
	vols, err = s.State().HostVolumes(nil)
	must.NoError(t, err)
	must.SliceEmpty(t, vols)
}

// TestSelectHostVolumeNode checks which node the server selects.
func TestSelectHostVolumeNode(t *testing.T) {
	ci.Parallel(t)
	s, cleanup := TestServer(t, func(c *Config) { c.NumSchedulers = 0 })
	t.Cleanup(cleanup)
	store := s.State()
	index := uint64(100)
	addNode := func(change func(*structs.Node)) *structs.Node {
		node := mock.Node()
		node.Attributes[structs.HostVolumeAttrDirectory] = "1"
		change(node)
		index++
		must.NoError(t, store.UpsertNode(structs.MsgTypeTestSetup, index, node))
		return node
	}
	addVolume := func(node *structs.Node, name string) {
		index++
		must.NoError(t, store.UpsertHostVolume(structs.MsgTypeTestSetup, index, mock.HostVolume(node, name)))
	}
	busy, free := addNode(func(*structs.Node) {}), addNode(func(*structs.Node) {})
	addNode(func(n *structs.Node) { n.Status = structs.NodeStatusDown })
	addNode(func(n *structs.Node) { n.SchedulingEligibility = structs.NodeSchedulingIneligible })
	addNode(func(n *structs.Node) { delete(n.Attributes, structs.HostVolumeAttrDirectory) })
	addNode(func(n *structs.Node) { n.Attributes["kernel.name"] = "other" })
	addVolume(busy, "one")
	addVolume(busy, "two")
	addVolume(free, "one")

	pick := func(name string) (*structs.Node, error) {
		vol := &structs.HostVolume{Name: name, Constraints: []*structs.Constraint{
			{LTarget: "${attr.kernel.name}", RTarget: "linux", Operand: "="},
		}}
		vol.Canonicalize()
		snap, err := store.Snapshot()
		if err != nil {
			return nil, err
		}
		return selectHostVolumeNode(snap, slog.New(slog.DiscardHandler), vol)
	}
	node, err := pick("new")
	must.NoError(t, err)
	must.Eq(t, free.ID, node.ID)
	_, err = pick("one")
	must.ErrorContains(t, err, "2 nodes: the node has a host volume with the name")
	must.ErrorContains(t, err, "1 nodes: the node is not eligible")
	addVolume(free, "three")
	addVolume(free, "four")
	node, err = pick("new")
	must.NoError(t, err)
	must.Eq(t, busy.ID, node.ID)
}
