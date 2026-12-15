// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"bytes"
	"context"

	"golang.org/x/time/rate"

	"github.com/infrashift/openronin/nomad/state"
	"github.com/infrashift/openronin/nomad/structs"
)

// replicateAdmissionPolicies copies the admission policies from the
// authoritative region to this region (ADR-0044).
func (s *Server) replicateAdmissionPolicies(stopCh chan struct{}) {
	req := structs.AdmissionPolicyListRequest{
		QueryOptions: structs.QueryOptions{
			Region:     s.config.AuthoritativeRegion,
			AllowStale: true,
		},
	}
	limiter := rate.NewLimiter(replicationRateLimit, int(replicationRateLimit))
	s.logger.Debug("starting admission policy replication from authoritative region", "region", req.Region)

	// semscope: allow(NASA-P10-02) Replication runs while this server is the leader. The loop ends when stopCh closes.
	for {
		select {
		case <-stopCh:
			return
		default:
		}
		if err := limiter.Wait(context.Background()); err != nil {
			return
		}
		index, err := s.replicateAdmissionPoliciesOnce(&req)
		if err != nil {
			s.logger.Error("failed to replicate admission policies", "error", err)
			if !s.replicationBackoffContinue(stopCh) {
				return
			}
			continue
		}
		// The next list blocks until the remote index changes.
		req.MinQueryIndex = index
	}
}

// replicateAdmissionPoliciesOnce lists the remote policies and applies the
// difference. It returns the index of the remote list.
func (s *Server) replicateAdmissionPoliciesOnce(req *structs.AdmissionPolicyListRequest) (uint64, error) {
	var resp structs.AdmissionPolicyListResponse
	req.AuthToken = s.ReplicationToken()
	if err := s.forwardRegion(s.config.AuthoritativeRegion, "AdmissionPolicy.ListPolicies", req, &resp); err != nil {
		return 0, err
	}
	remove, update, err := diffAdmissionPolicies(s.State(), req.MinQueryIndex, resp.Policies)
	if err != nil {
		return 0, err
	}
	// Delete first: the cluster has a maximum number of policies.
	if len(remove) > 0 && s.replicationCanDelete("admission policies") {
		args := &structs.AdmissionPolicyDeleteRequest{Names: remove}
		if _, _, err := s.raftApply(structs.AdmissionPolicyDeleteRequestType, args); err != nil {
			return 0, err
		}
	}
	if len(update) > 0 {
		args := &structs.AdmissionPolicyUpsertRequest{Policies: update}
		if _, _, err := s.raftApply(structs.AdmissionPolicyUpsertRequestType, args); err != nil {
			return 0, err
		}
	}
	return resp.Index, nil
}

// diffAdmissionPolicies compares the local and the remote policies. It
// returns the names of the local policies that the remote region does not
// have, and the remote policies that are new or changed.
func diffAdmissionPolicies(store *state.StateStore, minIndex uint64, remote []*structs.AdmissionPolicy) ([]string, []*structs.AdmissionPolicy, error) {
	local := make(map[string][]byte)
	iter, err := store.AdmissionPolicies(nil)
	if err != nil {
		return nil, nil, err
	}
	for raw := iter.Next(); raw != nil; raw = iter.Next() {
		if policy, ok := raw.(*structs.AdmissionPolicy); ok {
			local[policy.Name] = policy.Hash
		}
	}
	var update []*structs.AdmissionPolicy
	seen := make(map[string]struct{}, len(remote))
	for _, policy := range remote {
		seen[policy.Name] = struct{}{}
		hash, ok := local[policy.Name]
		if !ok || (policy.ModifyIndex > minIndex && !bytes.Equal(hash, policy.Hash)) {
			update = append(update, policy)
		}
	}
	var remove []string
	for name := range local {
		if _, ok := seen[name]; !ok {
			remove = append(remove, name)
		}
	}
	return remove, update, nil
}
