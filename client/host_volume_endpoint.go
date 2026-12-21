// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"time"

	"github.com/hashicorp/go-metrics"

	"github.com/infrashift/openronin/acl"
	"github.com/infrashift/openronin/nomad/structs"
)

// ClientHostVolume is the client part of the dynamic host volume RPCs
// (ADR-0049). The servers send the record of the volume from their state.
type ClientHostVolume struct { //nolint:revive // The type name is the RPC name of the endpoint.
	c *Client
}

// Create makes or registers a volume. The answer holds the reason when the
// client refuses the request.
func (h *ClientHostVolume) Create(args *structs.ClientHostVolumeRequest, reply *structs.ClientHostVolumeResponse) error {
	defer metrics.MeasureSince(hostVolumeMetric("create"), time.Now())
	op := acl.NamespaceCapabilityHostVolumeCreate
	if args.Volume != nil && args.Volume.Backend == structs.HostVolumeBackendPath {
		op = acl.NamespaceCapabilityHostVolumeRegister
	}
	if err := h.authorize(args, op); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := h.c.createHostVolume(ctx, args.Volume); err != nil {
		h.c.logger.Error("failed to make a dynamic host volume", "volume_id", args.VolumeID, "error", err)
		reply.Error = err.Error()
	}
	return nil
}

// Delete deletes a volume and its data.
func (h *ClientHostVolume) Delete(args *structs.ClientHostVolumeRequest, reply *structs.ClientHostVolumeResponse) error {
	defer metrics.MeasureSince(hostVolumeMetric("delete"), time.Now())
	if err := h.authorize(args, acl.NamespaceCapabilityHostVolumeDelete); err != nil {
		return err
	}
	if err := h.c.deleteHostVolume(args.Volume); err != nil {
		h.c.logger.Error("failed to delete a dynamic host volume", "volume_id", args.VolumeID, "error", err)
		reply.Error = err.Error()
	}
	return nil
}

// authorize checks the token of the user again.
func (h *ClientHostVolume) authorize(args *structs.ClientHostVolumeRequest, op string) error {
	aclObj, err := h.c.ResolveToken(args.AuthToken)
	if err != nil {
		return err
	}
	if args.Volume == nil || aclObj != nil && !aclObj.AllowNsOp(args.Volume.Namespace, op) {
		return structs.ErrPermissionDenied
	}
	return nil
}

// hostVolumeMetric returns the name of a metric of the endpoint.
func hostVolumeMetric(op string) []string {
	return []string{"client", "host_volume", op} //nolint:goconst // The first word of each client metric.
}
