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

// The last parts of the names of the FSM metrics of the admission policies.
const (
	admissionUpsertMetric = "apply_admission_policy_upsert"
	admissionDeleteMetric = "apply_admission_policy_delete"
)

// applyAdmissionPolicyUpsert writes admission policies (ADR-0044).
func (n *nomadFSM) applyAdmissionPolicyUpsert(msgType structs.MessageType, buf []byte, index uint64) interface{} {
	defer metrics.MeasureSince(append(fsmMetricPrefix(), admissionUpsertMetric), time.Now())
	var req structs.AdmissionPolicyUpsertRequest
	if err := structs.Decode(buf, &req); err != nil {
		// Each server decodes the same bytes, so each server gets this
		// error and the state stays the same on all servers.
		return fmt.Errorf("failed to decode request: %w", err)
	}
	if err := n.state.UpsertAdmissionPolicies(msgType, index, req.Policies); err != nil {
		n.logger.Error("UpsertAdmissionPolicies failed", "error", err)
		return err
	}
	return nil
}

// applyAdmissionPolicyDelete deletes admission policies.
func (n *nomadFSM) applyAdmissionPolicyDelete(msgType structs.MessageType, buf []byte, index uint64) interface{} {
	defer metrics.MeasureSince(append(fsmMetricPrefix(), admissionDeleteMetric), time.Now())
	var req structs.AdmissionPolicyDeleteRequest
	if err := structs.Decode(buf, &req); err != nil {
		return fmt.Errorf("failed to decode request: %w", err)
	}
	if err := n.state.DeleteAdmissionPolicies(msgType, index, req.Names); err != nil {
		n.logger.Error("DeleteAdmissionPolicies failed", "error", err)
		return err
	}
	return nil
}

// persistAdmissionPolicies writes each admission policy to the snapshot.
func (s *nomadSnapshot) persistAdmissionPolicies(sink raft.SnapshotSink, encoder *codec.Encoder) error {
	policies, err := s.snap.AdmissionPolicies(memdb.NewWatchSet())
	if err != nil {
		return err
	}
	for raw := policies.Next(); raw != nil; raw = policies.Next() {
		policy, ok := raw.(*structs.AdmissionPolicy)
		if !ok {
			return fmt.Errorf("admission policy table has a %T", raw)
		}
		if _, err := sink.Write([]byte{byte(AdmissionPolicySnapshot)}); err != nil {
			return err
		}
		if err := encoder.Encode(policy); err != nil {
			return err
		}
	}
	return nil
}
