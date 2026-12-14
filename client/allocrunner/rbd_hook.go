// SPDX-License-Identifier: MPL-2.0

package allocrunner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"github.com/infrashift/openronin/client/allocrunner/interfaces"
	"github.com/infrashift/openronin/client/config"
	"github.com/infrashift/openronin/client/rbd"
	"github.com/infrashift/openronin/helper/logging"
	"github.com/infrashift/openronin/nomad/structs"
)

const (
	// rbdClaimsWait is the longest time of one query that waits for a
	// change of the claims.
	rbdClaimsWait = 30 * time.Second

	// rbdRetryWait is the time between two queries after an RPC error.
	rbdRetryWait = 5 * time.Second

	// rbdReleaseTimeout is the longest time of the release of one volume.
	rbdReleaseTimeout = 5 * time.Minute
)

// rbdManager prepares and releases RBD images. The tests use a fake.
type rbdManager interface {
	Prepare(ctx context.Context, v *rbd.Volume) (string, error)
	Release(ctx context.Context, v *rbd.Volume) error
}

// rbdHook prepares the RBD volumes of an allocation before its tasks start,
// and releases them after its tasks stop (ADR-0023). Before it maps an
// image, it waits until no other allocation has a claim that conflicts.
type rbdHook struct {
	alloc   *structs.Allocation
	logger  *slog.Logger
	rpc     config.RPCer
	mgr     rbdManager
	node    *structs.Node
	region  string
	volumes []*rbd.Volume

	ctx    context.Context
	cancel context.CancelFunc
}

// newRBDHook returns the RBD hook of alloc. mgr is nil when the client has
// no Ceph configuration.
func newRBDHook(logger *slog.Logger, alloc *structs.Allocation, rpc config.RPCer, mgr rbdManager, conf *config.Config) *rbdHook {
	ctx, cancel := context.WithCancel(context.Background())
	h := &rbdHook{
		alloc:   alloc,
		rpc:     rpc,
		mgr:     mgr,
		node:    conf.Node,
		region:  conf.Region,
		volumes: rbdVolumes(alloc, conf.StateDir),
		ctx:     ctx,
		cancel:  cancel,
	}
	h.logger = logging.Named(logger, h.Name())
	return h
}

// rbdVolumes returns the RBD volumes of the task group of alloc, sorted by
// name.
func rbdVolumes(alloc *structs.Allocation, stateDir string) []*rbd.Volume {
	if alloc.Job == nil {
		return nil
	}
	tg := alloc.Job.LookupTaskGroup(alloc.TaskGroup)
	if tg == nil {
		return nil
	}
	var vols []*rbd.Volume
	for name, req := range tg.Volumes {
		if req.Type != structs.VolumeTypeRBD || req.RBD == nil {
			continue
		}
		vols = append(vols, &rbd.Volume{
			Name:     name,
			ID:       req.RBDVolumeID(alloc.Name),
			Target:   rbd.MountPath(stateDir, alloc.ID, name),
			ReadOnly: req.ReadOnly,
			Block:    req.RBD.Mode == structs.RBDModeBlock,
			FSType:   req.RBD.FSType,
			MakeFS:   req.RBD.MakeFS,
		})
	}
	sort.Slice(vols, func(i, j int) bool { return vols[i].Name < vols[j].Name })
	return vols
}

func (*rbdHook) Name() string {
	return "rbd"
}

// Prerun waits for the claims and prepares each RBD volume.
func (h *rbdHook) Prerun() error {
	if len(h.volumes) == 0 {
		return nil
	}
	if h.mgr == nil {
		return errors.New("the task group has rbd volumes, and this client has no Ceph configuration")
	}
	for _, v := range h.volumes {
		lost, err := h.waitForClaims(v)
		if err != nil {
			return err
		}
		v.Fence = len(lost) > 0
		if v.Fence {
			h.logger.Warn("breaking the locks of a lost allocation on an rbd image", "volume", v.Name, "image", v.ID)
		}
		if _, err := h.mgr.Prepare(h.ctx, v); err != nil {
			return err
		}
		h.logger.Info("prepared rbd volume", "volume", v.Name, "image", v.ID, "path", v.Target)
		if len(lost) > 0 {
			// After the fence, the lost claims have no use. A failure is not
			// an error of the allocation.
			if err := h.releaseClaims(lost); err != nil {
				h.logger.Warn("failed to delete lost rbd claims", "volume", v.Name, "error", err)
			}
		}
	}
	return nil
}

// waitForClaims returns when no other allocation has a claim on v that
// conflicts, or when the hook stops. It returns the lost claims of other
// allocations on v.
func (h *rbdHook) waitForClaims(v *rbd.Volume) ([]structs.RBDClaimKey, error) {
	var index uint64
	for h.ctx.Err() == nil {
		req := &structs.RBDClaimsRequest{
			NodeID:    h.node.ID,
			VolumeIDs: []string{v.ID},
			QueryOptions: structs.QueryOptions{
				Region:        h.region,
				AuthToken:     h.node.SecretID,
				MinQueryIndex: index,
				MaxQueryTime:  rbdClaimsWait,
				AllowStale:    true,
			},
		}
		var resp structs.RBDClaimsResponse
		if err := h.rpc.RPC("Node.GetRBDClaims", req, &resp); err != nil {
			h.logger.Warn("failed to read rbd claims", "volume", v.Name, "error", err)
			h.sleep(rbdRetryWait)
			continue
		}
		holder := conflictingClaim(resp.Claims, h.alloc.ID, v.ReadOnly)
		if holder == "" {
			return lostClaims(resp.Claims, h.alloc.ID), nil
		}
		if resp.Index != index {
			h.logger.Info("waiting for the release of an rbd claim", "volume", v.Name, "image", v.ID, "alloc", holder)
		}
		index = resp.Index
	}
	return nil, fmt.Errorf("rbd volume %s: %w", v.Name, h.ctx.Err())
}

// lostClaims returns the keys of the lost claims of other allocations.
func lostClaims(claims []*structs.RBDClaim, allocID string) []structs.RBDClaimKey {
	var keys []structs.RBDClaimKey
	for _, c := range claims {
		if c.Lost && c.AllocID != allocID {
			keys = append(keys, c.Key())
		}
	}
	return keys
}

// conflictingClaim returns the allocation of a claim that conflicts with a
// claim of allocID, or "".
func conflictingClaim(claims []*structs.RBDClaim, allocID string, readOnly bool) string {
	for _, c := range claims {
		if c.AllocID != allocID && !c.Lost && structs.RBDClaimsConflict(readOnly, c.ReadOnly) {
			return c.AllocID
		}
	}
	return ""
}

// sleep waits for d or until the hook stops.
func (h *rbdHook) sleep(d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-h.ctx.Done():
	}
}

// Update stops the wait for the claims when the server stops the
// allocation.
func (h *rbdHook) Update(req *interfaces.RunnerUpdateRequest) error {
	if req.Alloc != nil && req.Alloc.ServerTerminalStatus() {
		h.cancel()
	}
	return nil
}

// Postrun releases each RBD volume. The client releases the claims only
// when it unmapped each image: if not, the image keeps its claims, and no
// other allocation can map it.
func (h *rbdHook) Postrun() error {
	if len(h.volumes) == 0 || h.mgr == nil {
		return nil
	}
	h.cancel()
	var errs []error
	keys := make([]structs.RBDClaimKey, 0, len(h.volumes))
	for _, v := range h.volumes {
		ctx, cancel := context.WithTimeout(context.Background(), rbdReleaseTimeout)
		err := h.mgr.Release(ctx, v)
		cancel()
		if err != nil {
			errs = append(errs, err)
			continue
		}
		keys = append(keys, structs.RBDClaimKey{VolumeID: v.ID, AllocID: h.alloc.ID})
	}
	if len(keys) > 0 {
		errs = append(errs, h.releaseClaims(keys))
	}
	return errors.Join(errs...)
}

// releaseClaims deletes the claims of keys on the servers.
func (h *rbdHook) releaseClaims(keys []structs.RBDClaimKey) error {
	req := &structs.RBDClaimDeleteRequest{
		NodeID: h.node.ID,
		Claims: keys,
		WriteRequest: structs.WriteRequest{
			Region:    h.region,
			AuthToken: h.node.SecretID,
		},
	}
	var resp structs.GenericResponse
	if err := h.rpc.RPC("Node.ReleaseRBDClaims", req, &resp); err != nil {
		return fmt.Errorf("failed to release rbd claims: %w", err)
	}
	return nil
}

// Shutdown stops the wait for the claims when the agent stops.
func (h *rbdHook) Shutdown() {
	h.cancel()
}

// Destroy stops the wait for the claims.
func (h *rbdHook) Destroy() error {
	h.cancel()
	return nil
}
