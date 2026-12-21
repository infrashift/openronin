// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"strings"
	"time"

	"github.com/hashicorp/go-memdb"
	"github.com/hashicorp/go-metrics"

	"github.com/infrashift/openronin/acl"
	"github.com/infrashift/openronin/helper/uuid"
	"github.com/infrashift/openronin/nomad/state"
	"github.com/infrashift/openronin/nomad/structs"
)

// ListClaims returns the sticky claims of a namespace, or of each namespace
// that the token can read.
func (h *HostVolume) ListClaims(args *structs.HostVolumeClaimListRequest, reply *structs.HostVolumeClaimListResponse) error {
	callerErr := h.srv.Authenticate(h.ctx, args)
	if done, err := h.srv.forward("HostVolume.ListClaims", args, args, reply); done {
		return err
	}
	h.srv.MeasureRPCRate(hostVolumeRateMetric, structs.RateMetricList, args)
	if callerErr != nil {
		return structs.ErrPermissionDenied
	}
	defer metrics.MeasureSince(hostVolumeMetric("list_claims"), time.Now())
	aclObj, err := h.srv.ResolveACL(args)
	if err != nil {
		return err
	}
	if err := hostVolumeListAllowed(aclObj, args.RequestNamespace()); err != nil {
		return err
	}
	return h.srv.blockingRPC(&blockingOptions{
		queryOpts: &args.QueryOptions,
		queryMeta: &reply.QueryMeta,
		run: func(ws memdb.WatchSet, store *state.StateStore) error {
			claims, err := store.HostVolumeClaims(ws)
			if err != nil {
				return err
			}
			reply.Claims = []*structs.HostVolumeClaim{}
			for _, c := range claims {
				if hostVolumeVisible(aclObj, args.RequestNamespace(), c.Namespace) &&
					strings.HasPrefix(c.ID, args.Prefix) &&
					(args.JobID == "" || c.JobID == args.JobID) &&
					(args.VolumeID == "" || c.VolumeID == args.VolumeID) {
					reply.Claims = append(reply.Claims, c)
				}
			}
			return h.setIndex(store, &reply.QueryMeta)
		},
	})
}

// DeleteClaim deletes one sticky claim. The next allocation of the job can
// then get a different volume. The request also makes an evaluation, so a job
// that waits for the old volume does not wait longer.
func (h *HostVolume) DeleteClaim(args *structs.HostVolumeClaimDeleteRequest, reply *structs.GenericResponse) error {
	callerErr := h.srv.Authenticate(h.ctx, args)
	if done, err := h.srv.forward("HostVolume.DeleteClaim", args, args, reply); done {
		return err
	}
	h.srv.MeasureRPCRate(hostVolumeRateMetric, structs.RateMetricWrite, args)
	if callerErr != nil {
		return structs.ErrPermissionDenied
	}
	defer metrics.MeasureSince(hostVolumeMetric("delete_claim"), time.Now())
	aclObj, err := h.srv.ResolveACL(args)
	if err != nil {
		return err
	}
	claim, err := h.srv.State().HostVolumeClaimByID(nil, args.ClaimID)
	if err != nil {
		return err
	}
	if claim == nil {
		return hostVolumeNotFound(args.ClaimID)
	}
	// The namespace of the claim counts, not the namespace of the request.
	if checkErr := authorizeHostVolume(aclObj, claim.Namespace, acl.NamespaceCapabilityHostVolumeDelete, claim.ID); checkErr != nil {
		return checkErr
	}
	evals, err := h.claimEvals(claim)
	if err != nil {
		return err
	}
	_, index, err := h.srv.raftApply(structs.HostVolumeClaimRemoveRequestType,
		&structs.HostVolumeClaimRemoveRequest{ClaimID: claim.ID, Evals: evals})
	if err != nil {
		return err
	}
	reply.Index = index
	return nil
}

// claimEvals returns the evaluation of the job of the claim, or none if the
// job does not run.
func (h *HostVolume) claimEvals(claim *structs.HostVolumeClaim) ([]*structs.Evaluation, error) {
	job, err := h.srv.State().JobByID(nil, claim.Namespace, claim.JobID)
	if err != nil {
		return nil, err
	}
	if job == nil || job.Stopped() {
		return nil, nil
	}
	now := time.Now().UnixNano()
	return []*structs.Evaluation{{
		ID:             uuid.Generate(),
		Namespace:      job.Namespace,
		Priority:       job.Priority,
		Type:           job.Type,
		TriggeredBy:    structs.EvalTriggerJobRegister,
		JobID:          job.ID,
		JobModifyIndex: job.ModifyIndex,
		Status:         structs.EvalStatusPending,
		CreateTime:     now,
		ModifyTime:     now,
	}}, nil
}
