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

// rbdClaimDeleteMetric is the last part of the name of the FSM metric of a
// claim delete.
const rbdClaimDeleteMetric = "apply_rbd_claim_delete"

// applyRBDClaimDelete deletes the RBD claims that a client releases
// (ADR-0023).
func (n *nomadFSM) applyRBDClaimDelete(msgType structs.MessageType, buf []byte, index uint64) interface{} {
	defer metrics.MeasureSince(append(fsmMetricPrefix(), rbdClaimDeleteMetric), time.Now())
	var req structs.RBDClaimDeleteRequest
	if err := structs.Decode(buf, &req); err != nil {
		// Each server decodes the same bytes, so each server gets this
		// error and the state stays the same on all servers.
		return fmt.Errorf("failed to decode request: %w", err)
	}
	if err := n.state.DeleteRBDClaims(msgType, index, req.Claims); err != nil {
		n.logger.Error("DeleteRBDClaims failed", "error", err)
		return err
	}
	return nil
}

// rbdClaimFenceMetric is the last part of the name of the FSM metric of a
// claim fence.
const rbdClaimFenceMetric = "apply_rbd_claim_fence"

// applyRBDClaimFence marks the orphaned RBD claims of an operator request
// lost (ADR-0045).
func (n *nomadFSM) applyRBDClaimFence(msgType structs.MessageType, buf []byte, index uint64) interface{} {
	defer metrics.MeasureSince(append(fsmMetricPrefix(), rbdClaimFenceMetric), time.Now())
	var req structs.RBDClaimFenceRequest
	if err := structs.Decode(buf, &req); err != nil {
		return fmt.Errorf("failed to decode request: %w", err)
	}
	if err := n.state.MarkRBDClaimsLost(msgType, index, req.Claims); err != nil {
		n.logger.Error("MarkRBDClaimsLost failed", "error", err)
		return err
	}
	return nil
}

// persistRBDClaims writes each RBD claim to the snapshot.
func (s *nomadSnapshot) persistRBDClaims(sink raft.SnapshotSink, encoder *codec.Encoder) error {
	claims, err := s.snap.RBDClaims(memdb.NewWatchSet())
	if err != nil {
		return err
	}
	for raw := claims.Next(); raw != nil; raw = claims.Next() {
		claim, ok := raw.(*structs.RBDClaim)
		if !ok {
			return fmt.Errorf("rbd claims table has a %T", raw)
		}
		if _, err := sink.Write([]byte{byte(RBDClaimSnapshot)}); err != nil {
			return err
		}
		if err := encoder.Encode(claim); err != nil {
			return err
		}
	}
	return nil
}

// The first two parts of the name of an FSM metric.
const (
	fsmMetricRoot = "nomad"
	fsmMetricPart = "fsm"
)

// fsmMetricPrefix returns the first parts of the name of an FSM metric.
func fsmMetricPrefix() []string {
	return []string{fsmMetricRoot, fsmMetricPart}
}
