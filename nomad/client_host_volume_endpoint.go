// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"context"
	"net/http"
	"time"

	"github.com/infrashift/openronin/acl"
	"github.com/infrashift/openronin/nomad/structs"
)

const (
	clientHostVolumeCreate = "ClientHostVolume.Create"
	clientHostVolumeDelete = "ClientHostVolume.Delete"

	// clientHostVolumeStateWait is the longest time that a server waits for
	// the record of the volume in its state.
	clientHostVolumeStateWait = 10 * time.Second
)

// ClientHostVolume sends the volume requests to the client of a node
// (ADR-0049). It is a different endpoint than HostVolume because the node
// possibly has its connection to a different server. A user can also call it.
// So it sends only a record of its own state, and it sends a delete only for
// a volume with a delete that started.
type ClientHostVolume struct {
	srv *Server
}

// Create asks the client to make or to register the volume.
func (c *ClientHostVolume) Create(args *structs.ClientHostVolumeRequest, reply *structs.ClientHostVolumeResponse) error {
	return c.send(clientHostVolumeCreate, args, reply)
}

// Delete asks the client to delete the volume.
func (c *ClientHostVolume) Delete(args *structs.ClientHostVolumeRequest, reply *structs.ClientHostVolumeResponse) error {
	return c.send(clientHostVolumeDelete, args, reply)
}

// send checks the token and sends the request to the node of the volume.
func (c *ClientHostVolume) send(method string, args *structs.ClientHostVolumeRequest, reply *structs.ClientHostVolumeResponse) error {
	// Without this, the leader and the server that has the connection of the
	// node send the request to each other again and again.
	args.AllowStale = true

	callerErr := c.srv.Authenticate(nil, args)
	if done, err := c.srv.forward(method, args, args, reply); done {
		return err
	}
	c.srv.MeasureRPCRate(hostVolumeRateMetric, structs.RateMetricWrite, args)
	if callerErr != nil {
		return structs.ErrPermissionDenied
	}
	aclObj, err := c.srv.ResolveACL(args)
	if err != nil {
		return err
	}
	vol, err := c.record(args.VolumeID, args.Index)
	if err != nil {
		return err
	}
	op := acl.NamespaceCapabilityHostVolumeDelete
	if method == clientHostVolumeCreate {
		op = hostVolumeCreateOp(vol)
	}
	if err := authorizeHostVolume(aclObj, vol.Namespace, op, vol.ID); err != nil {
		return err
	}
	if vol.Deleting != (method == clientHostVolumeDelete) {
		return structs.NewErrRPCCoded(http.StatusConflict, "the state of the host volume does not agree with the request")
	}
	args.Volume = vol
	return c.srv.forwardClientRPC(method, vol.NodeID, args, reply)
}

// record returns the record of the volume when the state has the index.
func (c *ClientHostVolume) record(id string, index uint64) (*structs.HostVolume, error) {
	ctx, cancel := context.WithTimeout(c.srv.shutdownCtx, clientHostVolumeStateWait)
	defer cancel()
	snap, err := c.srv.State().SnapshotMinIndex(ctx, index)
	if err != nil {
		return nil, err
	}
	vol, err := snap.HostVolumeByID(nil, id)
	if err != nil {
		return nil, err
	}
	if vol == nil {
		return nil, hostVolumeNotFound(id)
	}
	return vol.Copy(), nil
}
