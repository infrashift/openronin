// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"fmt"
	"time"

	"github.com/hashicorp/go-metrics"

	"github.com/infrashift/openronin/nomad/state"
	"github.com/infrashift/openronin/nomad/structs"
)

// SignIdentities signs the named identities of tasks of allocations on the
// node of the request (ADR-0038). The server signs an identity only for an
// allocation on that node with a client status that is not terminal. The reply
// gives a reason for each identity that the server does not sign.
func (n *Node) SignIdentities(args *structs.IdentitySignRequest, reply *structs.IdentitySignResponse) error {
	idErr := n.srv.Authenticate(n.ctx, args)
	if err := validateTLSCertificateLevel(n.srv, n.ctx, tlsCertificateLevelClient); err != nil {
		return err
	}
	if done, err := n.srv.forward("Node.SignIdentities", args, args, reply); done {
		return err
	}
	n.srv.MeasureRPCRate("node", structs.RateMetricRead, args)
	if idErr != nil {
		return structs.ErrPermissionDenied
	}
	defer metrics.MeasureSince(rbdClientMetric("sign_identities"), time.Now())

	if len(args.Identities) == 0 || len(args.Identities) > structs.MaxSignIdentities {
		return fmt.Errorf("a request must name 1 to %d identities", structs.MaxSignIdentities)
	}
	if err := n.authorizeNodeSecret(args.NodeID, args.AuthToken, args); err != nil {
		return err
	}
	snap, err := n.srv.State().Snapshot()
	if err != nil {
		return err
	}
	now := time.Now()
	for _, req := range args.Identities {
		claims, reason, err := namedIdentityClaims(snap, args.NodeID, req, now)
		if err != nil {
			return err
		}
		if reason != "" {
			reply.Rejections = append(reply.Rejections, &structs.WorkloadIdentityRejection{
				WorkloadIdentityRequest: req,
				Reason:                  reason,
			})
			continue
		}
		token, _, err := n.srv.encrypter.SignClaims(claims)
		if err != nil {
			return fmt.Errorf("failed to sign identity %q of task %q: %w", req.IdentityName, req.TaskName, err)
		}
		reply.Signed = append(reply.Signed, &structs.SignedWorkloadIdentity{
			WorkloadIdentityRequest: req,
			JWT:                     token,
			Expiration:              claims.ExpiresAt.Time,
		})
	}
	return nil
}

// namedIdentityClaims returns the claims of a named identity, or the reason
// why the server does not sign it. The reason for an allocation of another node is the same
// as for an allocation that does not exist. So a node cannot find out about
// the allocations of other nodes.
func namedIdentityClaims(snap *state.StateSnapshot, nodeID string, req structs.WorkloadIdentityRequest, now time.Time) (*structs.IdentityClaims, string, error) {
	alloc, err := snap.AllocByID(nil, req.AllocID)
	if err != nil {
		return nil, "", err
	}
	if alloc == nil || alloc.NodeID != nodeID || alloc.Job == nil {
		return nil, structs.IdentityRejectAllocNotFound, nil
	}
	// A task of an allocation that the server stops can still run, for
	// example a poststop task. So only a terminal client status stops the
	// signature.
	if alloc.ClientTerminalStatus() {
		return nil, structs.IdentityRejectAllocTerminal, nil
	}
	tg := alloc.Job.LookupTaskGroup(alloc.TaskGroup)
	if tg == nil {
		return nil, structs.IdentityRejectTaskNotFound, nil
	}
	task := tg.LookupTask(req.TaskName)
	if task == nil {
		return nil, structs.IdentityRejectTaskNotFound, nil
	}
	wi := task.IdentityByName(req.IdentityName)
	if wi == nil {
		return nil, structs.IdentityRejectIdentityNotFound, nil
	}
	return alloc.ToNamedIdentityClaims(alloc.Job, req.TaskName, wi, now), "", nil
}
