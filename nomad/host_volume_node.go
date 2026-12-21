// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/infrashift/openronin/nomad/state"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/scheduler"
)

// selectHostVolumeNode returns the node for a new volume. If the request
// names a node, it returns that node or an error. If not, it returns the node
// of the pool that agrees with the constraints and has the smallest number of
// dynamic volumes.
func selectHostVolumeNode(snap *state.StateSnapshot, logger *slog.Logger, vol *structs.HostVolume) (*structs.Node, error) {
	ctx := scheduler.NewEvalContext(nil, snap, &structs.Plan{}, logger)
	checker := scheduler.NewConstraintChecker(ctx, vol.Constraints)

	if vol.NodeID != "" {
		return namedHostVolumeNode(snap, vol, checker)
	}
	iter, err := snap.NodesByNodePool(nil, vol.NodePool)
	if err != nil {
		return nil, err
	}
	var best *structs.Node
	fewest := 0
	reasons := make(map[string]int)
	for raw := iter.Next(); raw != nil; raw = iter.Next() {
		node, ok := raw.(*structs.Node)
		if !ok {
			return nil, fmt.Errorf("node table has a %T", raw)
		}
		reason, count, err := hostVolumeCandidate(snap, node, vol, checker)
		if err != nil {
			return nil, err
		}
		if reason != "" {
			reasons[reason]++
		} else if best == nil || count < fewest {
			best, fewest = node, count
		}
	}
	if best == nil {
		return nil, noHostVolumeNodeError(vol.NodePool, reasons)
	}
	return best, nil
}

// namedHostVolumeNode returns the node that the request names, or an error if
// it cannot hold the volume.
func namedHostVolumeNode(snap *state.StateSnapshot, vol *structs.HostVolume, checker *scheduler.ConstraintChecker) (*structs.Node, error) {
	node, err := snap.NodeByID(nil, vol.NodeID)
	if err != nil {
		return nil, err
	}
	if node == nil {
		return nil, structs.NewErrRPCCodedf(http.StatusBadRequest, "node %q does not exist", vol.NodeID)
	}
	if reason := hostVolumeNodeReason(node, vol, checker); reason != "" {
		return nil, structs.NewErrRPCCodedf(http.StatusConflict, "node %s cannot hold the host volume: %s", node.ID, reason)
	}
	return node, nil
}

// hostVolumeCandidate returns the reason why the server does not select the
// node, or the number of the dynamic volumes of the node.
func hostVolumeCandidate(snap *state.StateSnapshot, node *structs.Node, vol *structs.HostVolume, checker *scheduler.ConstraintChecker) (reason string, count int, err error) {
	if reason = hostVolumeNodeReason(node, vol, checker); reason != "" {
		return reason, 0, nil
	}
	if node.SchedulingEligibility != structs.NodeSchedulingEligible {
		return "the node is not eligible", 0, nil
	}
	vols, err := snap.HostVolumesByNode(nil, node.ID)
	if err != nil {
		return "", 0, err
	}
	if slices.ContainsFunc(vols, func(v *structs.HostVolume) bool { return v.Name == vol.Name }) {
		return fmt.Sprintf("the node has a host volume with the name %q", vol.Name), 0, nil
	}
	return "", len(vols), nil
}

// hostVolumeNodeReason returns the reason why the node cannot hold the new
// volume, or "".
func hostVolumeNodeReason(node *structs.Node, vol *structs.HostVolume, checker *scheduler.ConstraintChecker) string {
	switch {
	case node.Status != structs.NodeStatusReady:
		return "the node is not ready"
	case node.Attributes[vol.BackendAttr()] == "":
		return fmt.Sprintf("the node does not have the attribute %q", vol.BackendAttr())
	case !checker.Feasible(node):
		return "the node does not agree with the constraints"
	}
	if nv := node.HostVolumes[vol.Name]; nv != nil && nv.ID == "" {
		return fmt.Sprintf("the node has a static host volume with the name %q", vol.Name)
	}
	return ""
}

// noHostVolumeNodeError returns the error for a pool without a correct node.
func noHostVolumeNodeError(pool string, reasons map[string]int) error {
	lines := make([]string, 1, len(reasons)+1)
	lines[0] = fmt.Sprintf("no node of the pool %q can hold the host volume", pool)
	for _, reason := range slices.Sorted(maps.Keys(reasons)) {
		lines = append(lines, fmt.Sprintf("%d nodes: %s", reasons[reason], reason))
	}
	return structs.NewErrRPCCoded(http.StatusConflict, strings.Join(lines, "\n"))
}
