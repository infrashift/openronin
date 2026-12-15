// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"errors"
	"fmt"
	"time"

	"github.com/hashicorp/go-memdb"
	"github.com/hashicorp/go-metrics"

	"github.com/infrashift/openronin/acl"
	"github.com/infrashift/openronin/nomad/state"
	"github.com/infrashift/openronin/nomad/structs"
)

// admissionRateMetric is the name of the RPC rate metric of the admission
// policy endpoint.
const admissionRateMetric = "admission_policy"

// AdmissionPolicy is the RPC endpoint of the admission policies (ADR-0044).
// Each call needs a management token.
type AdmissionPolicy struct {
	srv *Server
	ctx *RPCContext
}

// NewAdmissionPolicyEndpoint returns the admission policy endpoint.
func NewAdmissionPolicyEndpoint(srv *Server, ctx *RPCContext) *AdmissionPolicy {
	return &AdmissionPolicy{srv: srv, ctx: ctx}
}

// admissionMetric returns the name of the latency metric of one RPC.
func admissionMetric(name string) []string {
	return []string{fsmMetricRoot, admissionRateMetric, name}
}

// admissionManagement returns ErrPermissionDenied if the ACL is not a
// management ACL.
func admissionManagement(aclObj *acl.ACL) error {
	if aclObj != nil && !aclObj.IsManagement() {
		return structs.ErrPermissionDenied
	}
	return nil
}

// UpsertPolicies writes admission policies. The servers compile the CUE
// text of each policy first.
func (a *AdmissionPolicy) UpsertPolicies(args *structs.AdmissionPolicyUpsertRequest, reply *structs.GenericResponse) error {
	callerErr := a.srv.Authenticate(a.ctx, args)
	args.Region = a.srv.config.AuthoritativeRegion
	if done, err := a.srv.forward("AdmissionPolicy.UpsertPolicies", args, args, reply); done {
		return err
	}
	a.srv.MeasureRPCRate(admissionRateMetric, structs.RateMetricWrite, args)
	if callerErr != nil {
		return structs.ErrPermissionDenied
	}
	defer metrics.MeasureSince(admissionMetric("upsert_policies"), time.Now())

	aclObj, err := a.srv.ResolveACL(args)
	if err != nil {
		return err
	}
	if aerr := admissionManagement(aclObj); aerr != nil {
		return aerr
	}
	if len(args.Policies) == 0 || len(args.Policies) > structs.MaxAdmissionPolicies {
		return fmt.Errorf("must specify between 1 and %d admission policies", structs.MaxAdmissionPolicies)
	}
	if cerr := checkAdmissionPolicies(args.Policies); cerr != nil {
		return cerr
	}
	_, index, err := a.srv.raftApply(structs.AdmissionPolicyUpsertRequestType, args)
	if err != nil {
		return err
	}
	reply.Index = index
	return nil
}

// checkAdmissionPolicies checks the fields and compiles the CUE text of
// each policy, and sets the hash.
func checkAdmissionPolicies(policies []*structs.AdmissionPolicy) error {
	var errs []error
	for _, policy := range policies {
		if policy == nil {
			errs = append(errs, errors.New("admission policy is empty"))
			continue
		}
		if cerr := policy.Check(); cerr != nil {
			errs = append(errs, fmt.Errorf("invalid admission policy %q: %w", policy.Name, cerr))
			continue
		}
		if cerr := admissionCompile(policy); cerr != nil {
			errs = append(errs, fmt.Errorf("admission policy %q does not compile: %w", policy.Name, cerr))
		}
		policy.SetHash()
	}
	return errors.Join(errs...)
}

// DeletePolicies deletes admission policies.
func (a *AdmissionPolicy) DeletePolicies(args *structs.AdmissionPolicyDeleteRequest, reply *structs.GenericResponse) error {
	callerErr := a.srv.Authenticate(a.ctx, args)
	args.Region = a.srv.config.AuthoritativeRegion
	if done, err := a.srv.forward("AdmissionPolicy.DeletePolicies", args, args, reply); done {
		return err
	}
	a.srv.MeasureRPCRate(admissionRateMetric, structs.RateMetricWrite, args)
	if callerErr != nil {
		return structs.ErrPermissionDenied
	}
	defer metrics.MeasureSince(admissionMetric("delete_policies"), time.Now())

	aclObj, err := a.srv.ResolveACL(args)
	if err != nil {
		return err
	}
	if aerr := admissionManagement(aclObj); aerr != nil {
		return aerr
	}
	if len(args.Names) == 0 || len(args.Names) > structs.MaxAdmissionPolicies {
		return fmt.Errorf("must specify between 1 and %d admission policy names", structs.MaxAdmissionPolicies)
	}
	_, index, err := a.srv.raftApply(structs.AdmissionPolicyDeleteRequestType, args)
	if err != nil {
		return err
	}
	reply.Index = index
	return nil
}

// ListPolicies lists the admission policies, with an optional name prefix.
func (a *AdmissionPolicy) ListPolicies(args *structs.AdmissionPolicyListRequest, reply *structs.AdmissionPolicyListResponse) error {
	callerErr := a.srv.Authenticate(a.ctx, args)
	if done, err := a.srv.forward("AdmissionPolicy.ListPolicies", args, args, reply); done {
		return err
	}
	a.srv.MeasureRPCRate(admissionRateMetric, structs.RateMetricList, args)
	if callerErr != nil {
		return structs.ErrPermissionDenied
	}
	defer metrics.MeasureSince(admissionMetric("list_policies"), time.Now())

	aclObj, err := a.srv.ResolveACL(args)
	if err != nil {
		return err
	}
	if aerr := admissionManagement(aclObj); aerr != nil {
		return aerr
	}
	opts := blockingOptions{
		queryOpts: &args.QueryOptions,
		queryMeta: &reply.QueryMeta,
		run: func(ws memdb.WatchSet, s *state.StateStore) error {
			policies, err := admissionPolicyList(ws, s, args.Prefix)
			if err != nil {
				return err
			}
			reply.Policies = policies
			reply.Index, err = admissionTableIndex(s)
			return err
		},
	}
	return a.srv.blockingRPC(&opts)
}

// GetPolicy returns one admission policy, or nil.
func (a *AdmissionPolicy) GetPolicy(args *structs.AdmissionPolicySpecificRequest, reply *structs.SingleAdmissionPolicyResponse) error {
	callerErr := a.srv.Authenticate(a.ctx, args)
	if done, err := a.srv.forward("AdmissionPolicy.GetPolicy", args, args, reply); done {
		return err
	}
	a.srv.MeasureRPCRate(admissionRateMetric, structs.RateMetricRead, args)
	if callerErr != nil {
		return structs.ErrPermissionDenied
	}
	defer metrics.MeasureSince(admissionMetric("get_policy"), time.Now())

	aclObj, err := a.srv.ResolveACL(args)
	if err != nil {
		return err
	}
	if aerr := admissionManagement(aclObj); aerr != nil {
		return aerr
	}
	opts := blockingOptions{
		queryOpts: &args.QueryOptions,
		queryMeta: &reply.QueryMeta,
		run: func(ws memdb.WatchSet, s *state.StateStore) error {
			policy, err := s.AdmissionPolicyByName(ws, args.Name)
			if err != nil {
				return err
			}
			reply.Policy = policy
			reply.Index, err = admissionTableIndex(s)
			return err
		},
	}
	return a.srv.blockingRPC(&opts)
}

// admissionPolicyList returns the policies with the name prefix, in order.
func admissionPolicyList(ws memdb.WatchSet, s *state.StateStore, prefix string) ([]*structs.AdmissionPolicy, error) {
	iter, err := s.AdmissionPoliciesByNamePrefix(ws, prefix)
	if err != nil {
		return nil, err
	}
	policies := []*structs.AdmissionPolicy{}
	for raw := iter.Next(); raw != nil; raw = iter.Next() {
		policy, ok := raw.(*structs.AdmissionPolicy)
		if !ok {
			return nil, fmt.Errorf("admission policy table has a %T", raw)
		}
		policies = append(policies, policy)
	}
	return policies, nil
}

// admissionTableIndex returns the index of the admission policy table, at
// least 1, so that a query that blocks can use it.
func admissionTableIndex(s *state.StateStore) (uint64, error) {
	index, err := s.Index(state.TableAdmissionPolicies)
	return max(index, 1), err
}
