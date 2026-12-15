// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/hashicorp/go-memdb"
	"github.com/hashicorp/go-metrics"

	"github.com/infrashift/openronin/nomad/state"
	"github.com/infrashift/openronin/nomad/structs"
)

// rbdOperatorMetric is the name of the RPC rate metric of the RBD operator
// RPCs.
const rbdOperatorMetric = "operator"

// rbdNodesTable is the name of the node table of the state store.
const rbdNodesTable = "nodes"

// RBDClaimList returns the RBD claims with the status of their allocations
// and nodes (ADR-0045). It needs operator read access.
func (op *Operator) RBDClaimList(args *structs.RBDClaimListRequest, reply *structs.RBDClaimListResponse) error {
	callerErr := op.srv.Authenticate(op.ctx, args)
	if done, err := op.srv.forward("Operator.RBDClaimList", args, args, reply); done {
		return err
	}
	op.srv.MeasureRPCRate(rbdOperatorMetric, structs.RateMetricList, args)
	if callerErr != nil {
		return structs.ErrPermissionDenied
	}
	defer metrics.MeasureSince(rbdClientMetric("rbd_claim_list"), time.Now())

	aclObj, err := op.srv.ResolveACL(args)
	if err != nil {
		return err
	}
	if aclObj != nil && !aclObj.AllowOperatorRead() {
		return structs.ErrPermissionDenied
	}

	opts := blockingOptions{
		queryOpts: &args.QueryOptions,
		queryMeta: &reply.QueryMeta,
		run: func(ws memdb.WatchSet, store *state.StateStore) error {
			claims, err := rbdClaimStubs(ws, store, args.Prefix)
			if err != nil {
				return err
			}
			reply.Claims = claims
			index, err := rbdClaimListIndex(store)
			if err != nil {
				return err
			}
			reply.Index = index
			op.srv.setQueryMeta(&reply.QueryMeta)
			return nil
		},
	}
	return op.srv.blockingRPC(&opts)
}

// rbdClaimListIndex returns the highest index of the tables that the claim
// list reads: the claims, the allocations and the nodes. It is at least 1.
func rbdClaimListIndex(store *state.StateStore) (uint64, error) {
	index := uint64(1)
	for _, table := range [...]string{state.TableRBDClaims, state.TableAllocs, rbdNodesTable} {
		i, err := store.Index(table)
		if err != nil {
			return 0, err
		}
		index = max(index, i)
	}
	return index, nil
}

// rbdClaimStubs returns the stubs of the claims with a volume ID that starts
// with prefix.
func rbdClaimStubs(ws memdb.WatchSet, store *state.StateStore, prefix string) ([]*structs.RBDClaimStub, error) {
	iter, err := store.RBDClaims(ws)
	if err != nil {
		return nil, err
	}
	stubs := []*structs.RBDClaimStub{}
	for raw := iter.Next(); raw != nil; raw = iter.Next() {
		claim, ok := raw.(*structs.RBDClaim)
		if !ok || !strings.HasPrefix(claim.VolumeID, prefix) {
			continue
		}
		alloc, node, err := rbdClaimOwner(ws, store, claim)
		if err != nil {
			return nil, err
		}
		stubs = append(stubs, structs.NewRBDClaimStub(claim, alloc, node))
	}
	return stubs, nil
}

// rbdClaimOwner returns the allocation and the node of a claim. Each is nil
// when it does not exist.
func rbdClaimOwner(ws memdb.WatchSet, store *state.StateStore, claim *structs.RBDClaim) (*structs.Allocation, *structs.Node, error) {
	alloc, err := store.AllocByID(ws, claim.AllocID)
	if err != nil {
		return nil, nil, err
	}
	node, err := store.NodeByID(ws, claim.NodeID)
	if err != nil {
		return nil, nil, err
	}
	return alloc, node, nil
}

// RBDClaimFence marks orphaned RBD claims lost (ADR-0045). The next
// allocation on the image then breaks the lock of the old Ceph client. It
// refuses a claim that a client can still release. It needs operator write
// access.
func (op *Operator) RBDClaimFence(args *structs.RBDClaimFenceRequest, reply *structs.GenericResponse) error {
	callerErr := op.srv.Authenticate(op.ctx, args)
	if done, err := op.srv.forward("Operator.RBDClaimFence", args, args, reply); done {
		return err
	}
	op.srv.MeasureRPCRate(rbdOperatorMetric, structs.RateMetricWrite, args)
	if callerErr != nil {
		return structs.ErrPermissionDenied
	}
	defer metrics.MeasureSince(rbdClientMetric("rbd_claim_fence"), time.Now())

	aclObj, err := op.srv.ResolveACL(args)
	if err != nil {
		return err
	}
	if aclObj != nil && !aclObj.AllowOperatorWrite() {
		return structs.ErrPermissionDenied
	}
	if len(args.Claims) == 0 {
		return errors.New("missing claims")
	}
	if len(args.Claims) > structs.MaxRBDClaimVolumes {
		return fmt.Errorf("a request can fence at most %d claims", structs.MaxRBDClaimVolumes)
	}
	if ferr := checkRBDClaimsOrphaned(op.srv.State(), args.Claims); ferr != nil {
		return ferr
	}

	_, index, err := op.srv.raftApply(structs.RBDClaimFenceRequestType, args)
	if err != nil {
		op.logger.Error("rbd claim fence failed", "error", err)
		return err
	}
	reply.Index = index
	return nil
}

// checkRBDClaimsOrphaned returns an error if a claim does not exist, or if a
// client can still release it.
func checkRBDClaimsOrphaned(store *state.StateStore, keys []structs.RBDClaimKey) error {
	var errs []error
	for _, k := range keys {
		claim, err := store.RBDClaim(nil, k)
		if err != nil {
			return err
		}
		if claim == nil {
			errs = append(errs, fmt.Errorf("rbd claim of allocation %q on %q not found", k.AllocID, k.VolumeID))
			continue
		}
		alloc, node, err := rbdClaimOwner(nil, store, claim)
		if err != nil {
			return err
		}
		if !structs.RBDClaimOrphaned(alloc, node) {
			errs = append(errs, fmt.Errorf(
				"rbd claim of allocation %q on %q is not orphaned: the allocation has the status %q and its node is not down",
				k.AllocID, k.VolumeID, alloc.ClientStatus))
		}
	}
	return errors.Join(errs...)
}
