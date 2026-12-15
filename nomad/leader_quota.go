// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"bytes"
	"context"

	"golang.org/x/time/rate"

	"github.com/infrashift/openronin/nomad/state"
	"github.com/infrashift/openronin/nomad/structs"
)

// replicateQuotaSpecs copies the quota specs from the authoritative region
// to this region (ADR-0043).
func (s *Server) replicateQuotaSpecs(stopCh chan struct{}) {
	req := structs.QuotaSpecListRequest{
		QueryOptions: structs.QueryOptions{
			Region:     s.config.AuthoritativeRegion,
			AllowStale: true,
		},
	}
	limiter := rate.NewLimiter(replicationRateLimit, int(replicationRateLimit))
	s.logger.Debug("starting quota spec replication from authoritative region", "region", req.Region)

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
		index, err := s.replicateQuotaSpecsOnce(&req)
		if err != nil {
			s.logger.Error("failed to replicate quota specs", "error", err)
			if !s.replicationBackoffContinue(stopCh) {
				return
			}
			continue
		}
		// The next list blocks until the remote index changes.
		req.MinQueryIndex = index
	}
}

// replicateQuotaSpecsOnce lists the remote quota specs and applies the
// difference. It returns the index of the remote list.
func (s *Server) replicateQuotaSpecsOnce(req *structs.QuotaSpecListRequest) (uint64, error) {
	var resp structs.QuotaSpecListResponse
	req.AuthToken = s.ReplicationToken()
	if err := s.forwardRegion(s.config.AuthoritativeRegion, "Quota.ListQuotaSpecs", req, &resp); err != nil {
		return 0, err
	}
	remove, update, err := diffQuotaSpecs(s.State(), req.MinQueryIndex, resp.Quotas)
	if err != nil {
		return 0, err
	}
	// Write the new specs first: a namespace can name a new quota in place
	// of an old one.
	if len(update) > 0 {
		args := &structs.QuotaSpecUpsertRequest{Quotas: update}
		if _, _, err := s.raftApply(structs.QuotaSpecUpsertRequestType, args); err != nil {
			return 0, err
		}
	}
	if len(remove) > 0 && s.replicationCanDelete("quota specs") {
		args := &structs.QuotaSpecDeleteRequest{Names: remove}
		if _, _, err := s.raftApply(structs.QuotaSpecDeleteRequestType, args); err != nil {
			return 0, err
		}
	}
	return resp.Index, nil
}

// diffQuotaSpecs compares the local and the remote quota specs. It returns
// the names of the local specs that the remote region does not have, and
// the remote specs that are new or changed.
func diffQuotaSpecs(store *state.StateStore, minIndex uint64, remote []*structs.QuotaSpec) ([]string, []*structs.QuotaSpec, error) {
	local := make(map[string][]byte)
	iter, err := store.QuotaSpecs(nil)
	if err != nil {
		return nil, nil, err
	}
	for raw := iter.Next(); raw != nil; raw = iter.Next() {
		if spec, ok := raw.(*structs.QuotaSpec); ok {
			local[spec.Name] = spec.Hash
		}
	}
	var update []*structs.QuotaSpec
	seen := make(map[string]struct{}, len(remote))
	for _, spec := range remote {
		seen[spec.Name] = struct{}{}
		hash, ok := local[spec.Name]
		if !ok || (spec.ModifyIndex > minIndex && !bytes.Equal(hash, spec.Hash)) {
			update = append(update, spec)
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
