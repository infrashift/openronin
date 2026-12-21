// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"fmt"
	"time"

	"github.com/hashicorp/go-metrics"
	"github.com/hashicorp/go-msgpack/codec"
	"github.com/hashicorp/raft"

	"github.com/infrashift/openronin/nomad/structs"
)

// The last parts of the names of the FSM metrics of the dynamic host volumes.
const (
	hostVolumeUpsertMetric      = "apply_host_volume_upsert"
	hostVolumeMarkMetric        = "apply_host_volume_mark"
	hostVolumeRemoveMetric      = "apply_host_volume_remove"
	hostVolumeClaimRemoveMetric = "apply_host_volume_claim_remove"
)

// Each server decodes the same bytes. So each server gets the same decode
// error, and the state stays the same on all servers.

// applyHostVolumeUpsert writes one dynamic host volume (ADR-0049).
func (n *nomadFSM) applyHostVolumeUpsert(msgType structs.MessageType, buf []byte, index uint64) interface{} {
	defer metrics.MeasureSince(append(fsmMetricPrefix(), hostVolumeUpsertMetric), time.Now())
	var req structs.HostVolumeUpsertRequest
	if err := structs.Decode(buf, &req); err != nil {
		return fmt.Errorf("failed to decode request: %w", err)
	}
	// A conflict of the name is an error of the user, not of the server.
	if err := n.state.UpsertHostVolume(msgType, index, req.Volume); err != nil {
		return err
	}
	return nil
}

// applyHostVolumeMark starts the delete of a dynamic host volume.
func (n *nomadFSM) applyHostVolumeMark(msgType structs.MessageType, buf []byte, index uint64) interface{} {
	defer metrics.MeasureSince(append(fsmMetricPrefix(), hostVolumeMarkMetric), time.Now())
	var req structs.HostVolumeMarkRequest
	if err := structs.Decode(buf, &req); err != nil {
		return fmt.Errorf("failed to decode request: %w", err)
	}
	if err := n.state.MarkHostVolumeDeleting(msgType, index, req.VolumeID); err != nil {
		return err
	}
	return nil
}

// applyHostVolumeRemove deletes the record of a dynamic host volume and its
// claims.
func (n *nomadFSM) applyHostVolumeRemove(msgType structs.MessageType, buf []byte, index uint64) interface{} {
	defer metrics.MeasureSince(append(fsmMetricPrefix(), hostVolumeRemoveMetric), time.Now())
	var req structs.HostVolumeRemoveRequest
	if err := structs.Decode(buf, &req); err != nil {
		return fmt.Errorf("failed to decode request: %w", err)
	}
	if err := n.state.DeleteHostVolume(msgType, index, req.VolumeID); err != nil {
		n.logger.Error("DeleteHostVolume failed", "error", err)
		return err
	}
	return nil
}

// applyHostVolumeClaimRemove deletes one sticky claim. Then it makes the
// blocked evaluations of the node ready: another job possibly waits for the
// volume.
func (n *nomadFSM) applyHostVolumeClaimRemove(msgType structs.MessageType, buf []byte, index uint64) interface{} {
	defer metrics.MeasureSince(append(fsmMetricPrefix(), hostVolumeClaimRemoveMetric), time.Now())
	var req structs.HostVolumeClaimRemoveRequest
	if err := structs.Decode(buf, &req); err != nil {
		return fmt.Errorf("failed to decode request: %w", err)
	}
	class, err := n.hostVolumeClaimNodeClass(req.ClaimID)
	if err != nil {
		return err
	}
	if err := n.state.DeleteHostVolumeClaim(msgType, index, req.ClaimID, req.Evals); err != nil {
		n.logger.Error("DeleteHostVolumeClaim failed", "error", err)
		return err
	}
	n.handleUpsertedEvals(req.Evals)
	if class != "" {
		n.blockedEvals.Unblock(class, index)
	}
	return nil
}

// hostVolumeClaimNodeClass returns the class of the node that holds the
// volume of the claim, or "".
func (n *nomadFSM) hostVolumeClaimNodeClass(claimID string) (string, error) {
	claim, err := n.state.HostVolumeClaimByID(nil, claimID)
	if err != nil || claim == nil {
		return "", err
	}
	vol, err := n.state.HostVolumeByID(nil, claim.VolumeID)
	if err != nil || vol == nil {
		return "", err
	}
	node, err := n.state.NodeByID(nil, vol.NodeID)
	if err != nil || node == nil {
		return "", err
	}
	return node.ComputedClass, nil
}

// persistHostVolumes writes the volumes and the claims to the snapshot.
func (s *nomadSnapshot) persistHostVolumes(sink raft.SnapshotSink, encoder *codec.Encoder) error {
	vols, err := s.snap.HostVolumes(nil)
	if err != nil {
		return err
	}
	for _, vol := range vols {
		if _, err = sink.Write([]byte{byte(HostVolumeSnapshot)}); err != nil {
			return err
		}
		if encErr := encoder.Encode(vol); encErr != nil {
			return encErr
		}
	}
	claims, err := s.snap.HostVolumeClaims(nil)
	if err != nil {
		return err
	}
	for _, claim := range claims {
		if _, err = sink.Write([]byte{byte(HostVolumeClaimSnapshot)}); err != nil {
			return err
		}
		if encErr := encoder.Encode(claim); encErr != nil {
			return encErr
		}
	}
	return nil
}
