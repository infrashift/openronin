// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"fmt"
	"time"

	"github.com/hashicorp/go-memdb"
	"github.com/hashicorp/go-metrics"
	"github.com/hashicorp/go-msgpack/codec"
	"github.com/hashicorp/raft"

	"github.com/infrashift/openronin/nomad/structs"
)

// The last parts of the names of the FSM metrics of the quota specs.
const (
	quotaSpecUpsertMetric = "apply_quota_spec_upsert"
	quotaSpecDeleteMetric = "apply_quota_spec_delete"
)

// allocQuota returns the name of the quota of the namespace of the
// allocation, or an empty string (ADR-0043).
func (n *nomadFSM) allocQuota(allocID string) (string, error) {
	alloc, err := n.state.AllocByID(nil, allocID)
	if err != nil || alloc == nil {
		return "", err
	}
	ns, err := n.state.NamespaceByName(nil, alloc.Namespace)
	if err != nil || ns == nil {
		return "", err
	}
	return ns.Quota, nil
}

// unblockQuotasOfPlan makes the blocked evaluations of each quota of a
// stopped or preempted allocation of the plan ready.
func (n *nomadFSM) unblockQuotasOfPlan(req *structs.ApplyPlanResultsRequest, index uint64) {
	ids := make([]string, 0, len(req.AllocsStopped)+len(req.AllocsPreempted))
	for _, diff := range req.AllocsStopped {
		ids = append(ids, diff.ID)
	}
	for _, diff := range req.AllocsPreempted {
		ids = append(ids, diff.ID)
	}
	quotas := make(map[string]struct{})
	for _, id := range ids {
		quota, err := n.allocQuota(id)
		if err != nil {
			n.logger.Error("looking up quota associated with alloc failed", "alloc_id", id, "error", err)
			continue
		}
		if quota != "" {
			quotas[quota] = struct{}{}
		}
	}
	for quota := range quotas {
		n.blockedEvals.UnblockQuota(quota, index)
	}
}

// applyQuotaSpecUpsert writes quota specs. A blocked evaluation of a quota
// becomes ready, because the limit can be higher now.
func (n *nomadFSM) applyQuotaSpecUpsert(msgType structs.MessageType, buf []byte, index uint64) interface{} {
	defer metrics.MeasureSince(append(fsmMetricPrefix(), quotaSpecUpsertMetric), time.Now())
	var req structs.QuotaSpecUpsertRequest
	if err := structs.Decode(buf, &req); err != nil {
		// Each server decodes the same bytes, so each server gets this
		// error and the state stays the same on all servers.
		return fmt.Errorf("failed to decode request: %w", err)
	}
	if err := n.state.UpsertQuotaSpecs(msgType, index, req.Quotas); err != nil {
		n.logger.Error("UpsertQuotaSpecs failed", "error", err)
		return err
	}
	for _, spec := range req.Quotas {
		n.blockedEvals.UnblockQuota(spec.Name, index)
	}
	return nil
}

// applyQuotaSpecDelete deletes quota specs.
func (n *nomadFSM) applyQuotaSpecDelete(msgType structs.MessageType, buf []byte, index uint64) interface{} {
	defer metrics.MeasureSince(append(fsmMetricPrefix(), quotaSpecDeleteMetric), time.Now())
	var req structs.QuotaSpecDeleteRequest
	if err := structs.Decode(buf, &req); err != nil {
		return fmt.Errorf("failed to decode request: %w", err)
	}
	if err := n.state.DeleteQuotaSpecs(msgType, index, req.Names); err != nil {
		n.logger.Error("DeleteQuotaSpecs failed", "error", err)
		return err
	}
	return nil
}

// persistQuotaSpecs writes each quota spec to the snapshot.
func (s *nomadSnapshot) persistQuotaSpecs(sink raft.SnapshotSink, encoder *codec.Encoder) error {
	specs, err := s.snap.QuotaSpecs(memdb.NewWatchSet())
	if err != nil {
		return err
	}
	for raw := specs.Next(); raw != nil; raw = specs.Next() {
		spec, ok := raw.(*structs.QuotaSpec)
		if !ok {
			return fmt.Errorf("quota spec table has a %T", raw)
		}
		if _, err := sink.Write([]byte{byte(QuotaSpecSnapshot)}); err != nil {
			return err
		}
		if err := encoder.Encode(spec); err != nil {
			return err
		}
	}
	return nil
}
