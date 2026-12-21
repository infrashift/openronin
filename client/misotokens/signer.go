// SPDX-License-Identifier: MPL-2.0

package misotokens

import (
	"fmt"

	"github.com/infrashift/openronin/client/config"
	"github.com/infrashift/openronin/nomad/structs"
)

// Signer gets the signed tokens of the identities of OpenMiso services.
type Signer interface {
	// Sign returns the signed token of each service by name. When the
	// servers do not sign a service, the error is a RejectedError.
	Sign(services []string) (map[string]*structs.SignedWorkloadIdentity, error)
}

// RejectedError tells that the servers did not sign the identity of a
// service. Another try gives the same result.
type RejectedError struct {
	Service string
	Reason  string
}

func (e *RejectedError) Error() string {
	return fmt.Sprintf("the servers did not sign the identity of service %q: %s", e.Service, e.Reason)
}

// rpcSigner signs the identities of the services of a group, or of a task
// when task is not empty, with the RPC Node.SignIdentities.
type rpcSigner struct {
	rpc     config.RPCer
	node    *structs.Node
	region  string
	allocID string
	task    string
}

// NewSigner returns a signer for the services of the group of the
// allocation (task is empty) or of the task. It returns nil without an RPC
// client or a node.
func NewSigner(rpc config.RPCer, conf *config.Config, allocID, task string) Signer {
	if rpc == nil || conf == nil || conf.Node == nil {
		return nil
	}
	return &rpcSigner{rpc: rpc, node: conf.Node, region: conf.Region, allocID: allocID, task: task}
}

func (s *rpcSigner) Sign(services []string) (map[string]*structs.SignedWorkloadIdentity, error) {
	if len(services) == 0 || len(services) > structs.MaxSignIdentities {
		return nil, fmt.Errorf("a request must name 1 to %d services", structs.MaxSignIdentities)
	}
	reqs := make([]structs.WorkloadIdentityRequest, 0, len(services))
	for _, name := range services {
		reqs = append(reqs, structs.WorkloadIdentityRequest{
			AllocID:      s.allocID,
			TaskName:     s.task,
			IdentityName: structs.WorkloadIdentityMisoServiceName,
			ServiceName:  name,
		})
	}
	req := &structs.IdentitySignRequest{
		NodeID:     s.node.ID,
		Identities: reqs,
		QueryOptions: structs.QueryOptions{
			Region:     s.region,
			AuthToken:  s.node.SecretID,
			AllowStale: true,
		},
	}
	var resp structs.IdentitySignResponse
	if err := s.rpc.RPC("Node.SignIdentities", req, &resp); err != nil {
		return nil, fmt.Errorf("failed to sign the identities of the services: %w", err)
	}
	if len(resp.Rejections) > 0 {
		r := resp.Rejections[0]
		return nil, &RejectedError{Service: r.ServiceName, Reason: r.Reason}
	}
	out := make(map[string]*structs.SignedWorkloadIdentity, len(resp.Signed))
	for _, signed := range resp.Signed {
		out[signed.ServiceName] = signed
	}
	if len(out) != len(services) {
		return nil, fmt.Errorf("got %d of %d service identities", len(out), len(services))
	}
	return out, nil
}
