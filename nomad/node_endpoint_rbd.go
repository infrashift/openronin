// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"fmt"
	"time"

	"github.com/hashicorp/go-memdb"
	"github.com/hashicorp/go-metrics"

	"github.com/infrashift/openronin/nomad/state"
	"github.com/infrashift/openronin/nomad/structs"
)

// ReleaseRBDClaims deletes RBD claims of allocations on the node of the
// request (ADR-0023). A client calls it after it unmaps the images of an
// allocation. A claim that does not exist is not an error.
func (n *Node) ReleaseRBDClaims(args *structs.RBDClaimDeleteRequest, reply *structs.GenericResponse) error {
	idErr := n.srv.Authenticate(n.ctx, args)
	if err := validateTLSCertificateLevel(n.srv, n.ctx, tlsCertificateLevelClient); err != nil {
		return err
	}
	if done, err := n.srv.forward("Node.ReleaseRBDClaims", args, args, reply); done {
		return err
	}
	n.srv.MeasureRPCRate("node", structs.RateMetricWrite, args)
	if idErr != nil {
		return structs.ErrPermissionDenied
	}
	defer metrics.MeasureSince(rbdClientMetric("release_rbd_claims"), time.Now())

	if len(args.Claims) > structs.MaxRBDClaimVolumes {
		return fmt.Errorf("a request can release at most %d claims", structs.MaxRBDClaimVolumes)
	}
	if err := n.authorizeNodeSecret(args.NodeID, args.AuthToken, args); err != nil {
		return err
	}
	if err := n.checkRBDClaimsOfNode(args.NodeID, args.Claims); err != nil {
		return err
	}
	if len(args.Claims) == 0 {
		return nil
	}
	_, index, err := n.srv.raftApply(structs.RBDClaimDeleteRequestType, args)
	if err != nil {
		n.logger.Error("rbd claim release failed", "error", err)
		return err
	}
	reply.Index = index
	return nil
}

// GetRBDClaims returns the claims on the volumes of the request. The query
// waits for a change of the claim table when it has a MinQueryIndex. A client calls it before it maps an
// image, and waits until no other claim conflicts with its claim.
func (n *Node) GetRBDClaims(args *structs.RBDClaimsRequest, reply *structs.RBDClaimsResponse) error {
	idErr := n.srv.Authenticate(n.ctx, args)
	if done, err := n.srv.forward("Node.GetRBDClaims", args, args, reply); done {
		return err
	}
	n.srv.MeasureRPCRate("node", structs.RateMetricRead, args)
	if idErr != nil {
		return structs.ErrPermissionDenied
	}
	defer metrics.MeasureSince(rbdClientMetric("get_rbd_claims"), time.Now())

	if len(args.VolumeIDs) > structs.MaxRBDClaimVolumes {
		return fmt.Errorf("a request can name at most %d volumes", structs.MaxRBDClaimVolumes)
	}
	if err := n.authorizeNodeSecret(args.NodeID, args.AuthToken, args); err != nil {
		return err
	}

	opts := blockingOptions{
		queryOpts: &args.QueryOptions,
		queryMeta: &reply.QueryMeta,
		run: func(ws memdb.WatchSet, store *state.StateStore) error {
			claims := make([]*structs.RBDClaim, 0, len(args.VolumeIDs))
			for _, id := range args.VolumeIDs {
				c, err := store.RBDClaimsByVolume(ws, id)
				if err != nil {
					return err
				}
				claims = append(claims, c...)
			}
			reply.Claims = claims
			index, err := store.Index(state.TableRBDClaims)
			if err != nil {
				return err
			}
			reply.Index = max(index, 1)
			n.srv.setQueryMeta(&reply.QueryMeta)
			return nil
		},
	}
	return n.srv.blockingRPC(&opts)
}

// authorizeNodeSecret checks that the request comes from the node nodeID. With
// ACLs, AuthorizeNode checks the identity. Also, the token must be the secret
// ID of the node, as GetClientAllocs checks. Else a caller can name the node
// of another client.
func (n *Node) authorizeNodeSecret(nodeID, token string, args structs.RequestWithIdentity) error {
	if nodeID == "" {
		return fmt.Errorf("missing node ID")
	}
	if err := n.srv.AuthorizeNode(args, nodeID); err != nil {
		return err
	}
	node, err := n.srv.State().NodeByID(nil, nodeID)
	if err != nil {
		return fmt.Errorf("failed to retrieve node %s: %w", nodeID, err)
	}
	if node == nil {
		return fmt.Errorf("node %s not found", nodeID)
	}
	if token == "" || token != node.SecretID {
		return structs.ErrPermissionDenied
	}
	return nil
}

// checkRBDClaimsOfNode returns an error if a claim of the list belongs to an
// allocation on another node. A node can also delete a lost claim on a
// volume where it has a claim that is not lost: it fenced the old client.
func (n *Node) checkRBDClaimsOfNode(nodeID string, keys []structs.RBDClaimKey) error {
	store := n.srv.State()
	for _, k := range keys {
		claim, err := store.RBDClaim(nil, k)
		if err != nil {
			return err
		}
		if claim == nil || claim.NodeID == nodeID {
			continue
		}
		if !claim.Lost {
			return structs.ErrPermissionDenied
		}
		owner, err := hasLiveRBDClaim(store, nodeID, k.VolumeID)
		if err != nil {
			return err
		}
		if !owner {
			return structs.ErrPermissionDenied
		}
	}
	return nil
}

// hasLiveRBDClaim tells if the node has a claim on the volume that is not
// lost.
func hasLiveRBDClaim(store *state.StateStore, nodeID, volumeID string) (bool, error) {
	claims, err := store.RBDClaimsByVolume(nil, volumeID)
	if err != nil {
		return false, err
	}
	for _, c := range claims {
		if c.NodeID == nodeID && !c.Lost {
			return true, nil
		}
	}
	return false, nil
}

// The parts of the name of a client RPC metric.
const (
	rbdMetricRoot   = "nomad"
	rbdMetricClient = "client"
)

// rbdClientMetric returns the name of the metric of a client RPC.
func rbdClientMetric(name string) []string {
	return []string{rbdMetricRoot, rbdMetricClient, name}
}
