// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/hashicorp/go-memdb"
	"github.com/hashicorp/go-metrics"

	"github.com/infrashift/openronin/acl"
	"github.com/infrashift/openronin/helper/uuid"
	"github.com/infrashift/openronin/nomad/state"
	"github.com/infrashift/openronin/nomad/structs"
)

const (
	// hostVolumeRateMetric is the name of the RPC rate metric of the host
	// volume endpoints.
	hostVolumeRateMetric = "host_volume"

	// hostVolumeClientTimeout is the longest time that the server waits for
	// the client. The format of a large image can take minutes.
	hostVolumeClientTimeout = 5 * time.Minute
)

// HostVolume is the RPC endpoint of the dynamic host volumes (ADR-0049).
type HostVolume struct {
	srv    *Server
	ctx    *RPCContext
	logger *slog.Logger
}

// NewHostVolumeEndpoint returns the host volume endpoint.
func NewHostVolumeEndpoint(srv *Server, ctx *RPCContext) *HostVolume {
	return &HostVolume{srv: srv, ctx: ctx, logger: srv.logger.With("endpoint", hostVolumeRateMetric)}
}

// hostVolumeMetric returns the name of the latency metric of one RPC.
func hostVolumeMetric(name string) []string {
	return []string{fsmMetricRoot, hostVolumeRateMetric, name}
}

// hostVolumeAllowed tells if the ACL has the capability op in the namespace.
func hostVolumeAllowed(aclObj *acl.ACL, namespace, op string) bool {
	return aclObj == nil || aclObj.AllowNsOp(namespace, op)
}

// hostVolumeCreateOp returns the capability that the user needs to make the
// volume. A path of the host needs a capability that no policy level gives.
func hostVolumeCreateOp(vol *structs.HostVolume) string {
	if vol != nil && vol.Backend == structs.HostVolumeBackendPath {
		return acl.NamespaceCapabilityHostVolumeRegister
	}
	return acl.NamespaceCapabilityHostVolumeCreate
}

// authorizeHostVolume checks an operation on an object that exists. If the
// token cannot read the object also, the error is the same as for an object
// that does not exist. Without this, the error tells a user about the objects
// of a different namespace.
func authorizeHostVolume(aclObj *acl.ACL, namespace, op, id string) error {
	switch {
	case hostVolumeAllowed(aclObj, namespace, op):
		return nil
	case hostVolumeAllowed(aclObj, namespace, acl.NamespaceCapabilityHostVolumeRead):
		return structs.ErrPermissionDenied
	}
	return hostVolumeNotFound(id)
}

// hostVolumeNotFound returns the error for a volume or a claim that does not
// exist.
func hostVolumeNotFound(id string) error {
	return structs.NewErrRPCCodedf(http.StatusNotFound, "%q does not exist", id)
}

// hostVolumeBadRequest returns the error for a request that is not correct.
func hostVolumeBadRequest(err error) error {
	return structs.NewErrRPCCoded(http.StatusBadRequest, err.Error())
}

// hostVolumeRaftError returns the error of a Raft request. An error with an
// index comes from the state store: the request conflicts with the state.
func hostVolumeRaftError(index uint64, err error) error {
	if index == 0 {
		return err
	}
	return structs.NewErrRPCCoded(http.StatusConflict, err.Error())
}

// Create makes a new volume on a node.
func (h *HostVolume) Create(args *structs.HostVolumeCreateRequest, reply *structs.HostVolumeCreateResponse) error {
	callerErr := h.srv.Authenticate(h.ctx, args)
	if done, err := h.srv.forward("HostVolume.Create", args, args, reply); done {
		return err
	}
	h.srv.MeasureRPCRate(hostVolumeRateMetric, structs.RateMetricWrite, args)
	if callerErr != nil {
		return structs.ErrPermissionDenied
	}
	defer metrics.MeasureSince(hostVolumeMetric("create"), time.Now())
	if args.Volume != nil && args.Volume.Backend == structs.HostVolumeBackendPath {
		return hostVolumeBadRequest(errors.New("a create request cannot use a path that exists: use register"))
	}
	return h.create(args, reply)
}

// Register makes a volume from a path that exists on a node.
func (h *HostVolume) Register(args *structs.HostVolumeCreateRequest, reply *structs.HostVolumeCreateResponse) error {
	callerErr := h.srv.Authenticate(h.ctx, args)
	if done, err := h.srv.forward("HostVolume.Register", args, args, reply); done {
		return err
	}
	h.srv.MeasureRPCRate(hostVolumeRateMetric, structs.RateMetricWrite, args)
	if callerErr != nil {
		return structs.ErrPermissionDenied
	}
	defer metrics.MeasureSince(hostVolumeMetric("register"), time.Now())
	if args.Volume != nil {
		if b := args.Volume.Backend; b != "" && b != structs.HostVolumeBackendPath {
			return hostVolumeBadRequest(errors.New("a register request cannot have a backend"))
		}
		args.Volume.Backend = structs.HostVolumeBackendPath
	}
	return h.create(args, reply)
}

// create checks the request, writes the record and then asks the client to
// make the volume. The record comes first, so the server always knows a
// volume that a client possibly made.
func (h *HostVolume) create(args *structs.HostVolumeCreateRequest, reply *structs.HostVolumeCreateResponse) error {
	if args.Volume == nil {
		return hostVolumeBadRequest(errors.New("missing volume"))
	}
	vol := args.Volume.Copy()
	if vol.Namespace == "" {
		vol.Namespace = args.RequestNamespace()
	}
	vol.Canonicalize()

	aclObj, err := h.srv.ResolveACL(args)
	if err != nil {
		return err
	}
	if !hostVolumeAllowed(aclObj, vol.Namespace, hostVolumeCreateOp(vol)) {
		return structs.ErrPermissionDenied
	}
	if vol.ID != "" {
		return hostVolumeBadRequest(errors.New("a new volume cannot have an ID"))
	}
	if cerr := vol.Check(); cerr != nil {
		return hostVolumeBadRequest(cerr)
	}
	snap, err := h.srv.State().Snapshot()
	if err != nil {
		return err
	}
	node, err := selectHostVolumeNode(snap, h.logger, vol)
	if err != nil {
		return err
	}
	vol.ID, vol.NodeID, vol.NodePool = uuid.Generate(), node.ID, node.NodePool
	vol.Deleting, vol.CreateTime = false, time.Now().UnixNano()

	_, index, err := h.srv.raftApply(structs.HostVolumeUpsertRequestType, &structs.HostVolumeUpsertRequest{Volume: vol})
	if err != nil {
		return hostVolumeRaftError(index, err)
	}
	vol.CreateIndex, vol.ModifyIndex = index, index
	if err := h.createOnClient(args.AuthToken, vol, index); err != nil {
		return err
	}
	reply.Volume = &structs.HostVolumeStub{HostVolume: vol, State: structs.HostVolumeStatePending}
	reply.Index = index
	return nil
}

// createOnClient asks the client to make the volume. If the client did not
// make it, the server deletes the record. If the server does not know the
// result, the record stays, and the user can delete the volume.
func (h *HostVolume) createOnClient(token string, vol *structs.HostVolume, index uint64) error {
	refused, err := h.callClient(clientHostVolumeCreate, token, vol, index)
	if err != nil && !hostVolumeRequestNotSent(err) {
		return fmt.Errorf("the result of the create of host volume %s on node %s is not known: "+
			"read its status, and delete it if it stays pending: %w", vol.ID, vol.NodeID, err)
	}
	if err == nil && refused == nil {
		return nil
	}
	cause := errors.Join(err, refused)
	_, _, rerr := h.srv.raftApply(structs.HostVolumeRemoveRequestType, &structs.HostVolumeRemoveRequest{VolumeID: vol.ID})
	if rerr != nil {
		rerr = fmt.Errorf("failed to delete the record of host volume %s: %w", vol.ID, rerr)
	}
	return errors.Join(fmt.Errorf("node %s did not make the host volume: %w", vol.NodeID, cause), rerr)
}

// hostVolumeRequestNotSent tells if the client did not start to work on the
// request.
func hostVolumeRequestNotSent(err error) bool {
	return structs.IsErrNoNodeConn(err) || structs.IsErrPermissionDenied(err) || structs.IsErrTokenNotFound(err) ||
		structs.IsErrUnknownMethod(err) || structs.IsErrUnknownNode(err)
}

// callClient sends the request to the client of the node. refused is the
// reason why the client did not do the request. err is an RPC error or a
// timeout.
func (h *HostVolume) callClient(method, token string, vol *structs.HostVolume, index uint64) (refused, err error) {
	type result struct {
		resp structs.ClientHostVolumeResponse
		err  error
	}
	// The channel has room for the answer, so the goroutine ends after a
	// timeout also.
	done := make(chan result, 1)
	go func() {
		var r result
		req := &structs.ClientHostVolumeRequest{
			VolumeID: vol.ID,
			Index:    index,
			QueryOptions: structs.QueryOptions{
				Region:     h.srv.Region(),
				Namespace:  vol.Namespace,
				AuthToken:  token,
				AllowStale: true,
			},
		}
		r.err = h.srv.RPC(method, req, &r.resp)
		done <- r
	}()
	timer := time.NewTimer(hostVolumeClientTimeout)
	defer timer.Stop()
	select {
	case r := <-done:
		if r.err != nil {
			return nil, r.err
		}
		if r.resp.Error != "" {
			return errors.New(r.resp.Error), nil
		}
		return nil, nil
	case <-timer.C:
		return nil, fmt.Errorf("no answer from the client in %s", hostVolumeClientTimeout)
	case <-h.srv.shutdownCh:
		return nil, errors.New("the server stops")
	}
}

// Delete deletes a volume and its data. It refuses a volume that an
// allocation uses. After an error, no allocation can use the volume, and
// the user can send the request again. With Force, it deletes only the
// record of a volume on a node that is gone.
func (h *HostVolume) Delete(args *structs.HostVolumeDeleteRequest, reply *structs.HostVolumeDeleteResponse) error {
	callerErr := h.srv.Authenticate(h.ctx, args)
	if done, err := h.srv.forward("HostVolume.Delete", args, args, reply); done {
		return err
	}
	h.srv.MeasureRPCRate(hostVolumeRateMetric, structs.RateMetricWrite, args)
	if callerErr != nil {
		return structs.ErrPermissionDenied
	}
	defer metrics.MeasureSince(hostVolumeMetric("delete"), time.Now())

	aclObj, err := h.srv.ResolveACL(args)
	if err != nil {
		return err
	}
	vol, err := h.srv.State().HostVolumeByID(nil, args.VolumeID)
	if err != nil {
		return err
	}
	if vol == nil {
		return hostVolumeNotFound(args.VolumeID)
	}
	// The namespace of the volume counts, not the namespace of the request.
	if checkErr := authorizeHostVolume(aclObj, vol.Namespace, acl.NamespaceCapabilityHostVolumeDelete, vol.ID); checkErr != nil {
		return checkErr
	}
	if checkErr := h.checkDeleteNode(vol, args.Force); checkErr != nil {
		return checkErr
	}
	_, index, err := h.srv.raftApply(structs.HostVolumeMarkRequestType, &structs.HostVolumeMarkRequest{VolumeID: vol.ID})
	if err != nil {
		return hostVolumeRaftError(index, err)
	}
	if !args.Force {
		refused, callErr := h.callClient(clientHostVolumeDelete, args.AuthToken, vol, index)
		if callErr = errors.Join(callErr, refused); callErr != nil {
			return fmt.Errorf("node %s did not delete the host volume, so send the delete again: %w", vol.NodeID, callErr)
		}
	}
	_, index, err = h.srv.raftApply(structs.HostVolumeRemoveRequestType, &structs.HostVolumeRemoveRequest{VolumeID: vol.ID})
	if err != nil {
		return err
	}
	reply.Index = index
	return nil
}

// checkDeleteNode returns an error if the status of the node does not agree
// with the kind of the delete.
func (h *HostVolume) checkDeleteNode(vol *structs.HostVolume, force bool) error {
	node, err := h.srv.State().NodeByID(nil, vol.NodeID)
	if err != nil {
		return err
	}
	gone := node == nil || node.Status == structs.NodeStatusDown
	switch {
	case force && !gone:
		return structs.NewErrRPCCodedf(http.StatusConflict, "node %s has the status %q: a forced delete is only for a node that is down or gone", vol.NodeID, node.Status)
	case !force && gone:
		return structs.NewErrRPCCodedf(http.StatusConflict, "node %s is down or gone: a forced delete removes the record and leaves the data on the node", vol.NodeID)
	}
	return nil
}

// Get returns one volume. It returns no volume if the token cannot read the
// namespace of the volume.
func (h *HostVolume) Get(args *structs.HostVolumeGetRequest, reply *structs.HostVolumeGetResponse) error {
	callerErr := h.srv.Authenticate(h.ctx, args)
	if done, err := h.srv.forward("HostVolume.Get", args, args, reply); done {
		return err
	}
	h.srv.MeasureRPCRate(hostVolumeRateMetric, structs.RateMetricRead, args)
	if callerErr != nil {
		return structs.ErrPermissionDenied
	}
	defer metrics.MeasureSince(hostVolumeMetric("get"), time.Now())
	aclObj, err := h.srv.ResolveACL(args)
	if err != nil {
		return err
	}
	return h.srv.blockingRPC(&blockingOptions{
		queryOpts: &args.QueryOptions,
		queryMeta: &reply.QueryMeta,
		run: func(ws memdb.WatchSet, store *state.StateStore) error {
			reply.Volume = nil
			vol, err := store.HostVolumeByID(ws, args.VolumeID)
			if err != nil {
				return err
			}
			if vol != nil && hostVolumeAllowed(aclObj, vol.Namespace, acl.NamespaceCapabilityHostVolumeRead) {
				stubs, err := hostVolumeStubs(ws, store, []*structs.HostVolume{vol})
				if err != nil {
					return err
				}
				reply.Volume = stubs[0]
			}
			return h.setIndex(store, &reply.QueryMeta)
		},
	})
}

// List returns the volumes of a namespace, or of each namespace that the
// token can read.
func (h *HostVolume) List(args *structs.HostVolumeListRequest, reply *structs.HostVolumeListResponse) error {
	callerErr := h.srv.Authenticate(h.ctx, args)
	if done, err := h.srv.forward("HostVolume.List", args, args, reply); done {
		return err
	}
	h.srv.MeasureRPCRate(hostVolumeRateMetric, structs.RateMetricList, args)
	if callerErr != nil {
		return structs.ErrPermissionDenied
	}
	defer metrics.MeasureSince(hostVolumeMetric("list"), time.Now())
	aclObj, err := h.srv.ResolveACL(args)
	if err != nil {
		return err
	}
	if err := hostVolumeListAllowed(aclObj, args.RequestNamespace()); err != nil {
		return err
	}
	return h.srv.blockingRPC(&blockingOptions{
		queryOpts: &args.QueryOptions,
		queryMeta: &reply.QueryMeta,
		run: func(ws memdb.WatchSet, store *state.StateStore) error {
			vols, err := store.HostVolumes(ws)
			if err != nil {
				return err
			}
			var found []*structs.HostVolume
			for _, vol := range vols {
				if hostVolumeVisible(aclObj, args.RequestNamespace(), vol.Namespace) && hostVolumeSelected(args, vol) {
					found = append(found, vol)
				}
			}
			if reply.Volumes, err = hostVolumeStubs(ws, store, found); err != nil {
				return err
			}
			return h.setIndex(store, &reply.QueryMeta)
		},
	})
}

// hostVolumeSelected tells if the volume agrees with the filters of a list
// request.
func hostVolumeSelected(args *structs.HostVolumeListRequest, vol *structs.HostVolume) bool {
	return strings.HasPrefix(vol.ID, args.Prefix) &&
		(args.NodeID == "" || vol.NodeID == args.NodeID) &&
		(args.Name == "" || vol.Name == args.Name)
}

// hostVolumeListAllowed returns an error if the token cannot list the volumes
// of the namespace. A list of all namespaces has only the permitted objects,
// so it needs no check here.
func hostVolumeListAllowed(aclObj *acl.ACL, namespace string) error {
	if namespace == structs.AllNamespacesSentinel ||
		hostVolumeAllowed(aclObj, namespace, acl.NamespaceCapabilityHostVolumeRead) {
		return nil
	}
	return structs.ErrPermissionDenied
}

// hostVolumeVisible tells if a list request for a namespace shows an object of
// the namespace owner. It always checks the namespace of the object.
func hostVolumeVisible(aclObj *acl.ACL, requested, owner string) bool {
	return (requested == structs.AllNamespacesSentinel || requested == owner) &&
		hostVolumeAllowed(aclObj, owner, acl.NamespaceCapabilityHostVolumeRead)
}

// setIndex sets the index of a reply to the highest index of the tables that
// the reads use.
func (h *HostVolume) setIndex(store *state.StateStore, meta *structs.QueryMeta) error {
	index := uint64(1)
	for _, table := range [...]string{state.TableHostVolumes, state.TableHostVolumeClaims, state.TableAllocs, rbdNodesTable} {
		i, err := store.Index(table)
		if err != nil {
			return err
		}
		index = max(index, i)
	}
	meta.Index = index
	h.srv.setQueryMeta(meta)
	return nil
}

// hostVolumeStubs returns the volumes with their states and allocations.
func hostVolumeStubs(ws memdb.WatchSet, store *state.StateStore, vols []*structs.HostVolume) ([]*structs.HostVolumeStub, error) {
	stubs := make([]*structs.HostVolumeStub, 0, len(vols))
	users := make(map[string]map[string][]string)
	for _, vol := range vols {
		node, err := store.NodeByID(ws, vol.NodeID)
		if err != nil {
			return nil, err
		}
		byVolume, ok := users[vol.NodeID]
		if !ok {
			if byVolume, err = hostVolumeUsers(ws, store, vol.NodeID); err != nil {
				return nil, err
			}
			users[vol.NodeID] = byVolume
		}
		stubs = append(stubs, &structs.HostVolumeStub{HostVolume: vol, State: vol.State(node), AllocIDs: byVolume[vol.ID]})
	}
	return stubs, nil
}

// hostVolumeUsers returns the allocations of the node that use each volume.
func hostVolumeUsers(ws memdb.WatchSet, store *state.StateStore, nodeID string) (map[string][]string, error) {
	allocs, err := store.AllocsByNode(ws, nodeID)
	if err != nil {
		return nil, err
	}
	users := make(map[string][]string)
	for _, alloc := range allocs {
		if alloc.ClientTerminalStatus() {
			continue
		}
		seen := make(map[string]struct{}, len(alloc.HostVolumeIDs))
		for _, id := range alloc.HostVolumeIDs {
			if _, ok := seen[id]; !ok {
				seen[id] = struct{}{}
				users[id] = append(users[id], alloc.ID)
			}
		}
	}
	return users, nil
}
