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

// quotaRateMetric is the name of the RPC rate metric of the quota endpoint.
const quotaRateMetric = "quota"

// maxQuotaSpecsPerRequest is the maximum number of quota specs that one
// write request can hold.
const maxQuotaSpecsPerRequest = 64

// Quota is the RPC endpoint of the quota specs and their usage (ADR-0043).
type Quota struct {
	srv *Server
	ctx *RPCContext
}

// NewQuotaEndpoint returns the quota endpoint.
func NewQuotaEndpoint(srv *Server, ctx *RPCContext) *Quota {
	return &Quota{srv: srv, ctx: ctx}
}

// quotaMetric returns the name of the latency metric of one RPC.
func quotaMetric(name string) []string {
	return []string{fsmMetricRoot, quotaRateMetric, name}
}

// quotaRead returns ErrPermissionDenied if the ACL cannot read quotas.
func quotaRead(aclObj *acl.ACL) error {
	if aclObj != nil && !aclObj.AllowQuotaRead() {
		return structs.ErrPermissionDenied
	}
	return nil
}

// UpsertQuotaSpecs writes quota specs. The authoritative region keeps the
// specs, and the other regions copy them.
func (q *Quota) UpsertQuotaSpecs(args *structs.QuotaSpecUpsertRequest, reply *structs.GenericResponse) error {
	callerErr := q.srv.Authenticate(q.ctx, args)
	args.Region = q.srv.config.AuthoritativeRegion
	if done, err := q.srv.forward("Quota.UpsertQuotaSpecs", args, args, reply); done {
		return err
	}
	q.srv.MeasureRPCRate(quotaRateMetric, structs.RateMetricWrite, args)
	if callerErr != nil {
		return structs.ErrPermissionDenied
	}
	defer metrics.MeasureSince(quotaMetric("upsert_quota_specs"), time.Now())

	aclObj, err := q.srv.ResolveACL(args)
	if err != nil {
		return err
	}
	if aclObj != nil && !aclObj.AllowQuotaWrite() {
		return structs.ErrPermissionDenied
	}
	if len(args.Quotas) == 0 || len(args.Quotas) > maxQuotaSpecsPerRequest {
		return fmt.Errorf("must specify between 1 and %d quota specs", maxQuotaSpecsPerRequest)
	}
	if cerr := checkQuotaSpecs(args.Quotas); cerr != nil {
		return cerr
	}
	_, index, err := q.srv.raftApply(structs.QuotaSpecUpsertRequestType, args)
	if err != nil {
		return err
	}
	reply.Index = index
	return nil
}

// checkQuotaSpecs sets the defaults and the hash of each spec, and returns
// an error for each spec that is not correct.
func checkQuotaSpecs(specs []*structs.QuotaSpec) error {
	var errs []error
	for _, spec := range specs {
		if spec == nil {
			errs = append(errs, errors.New("quota spec is empty"))
			continue
		}
		spec.Canonicalize()
		if verr := spec.Check(); verr != nil {
			errs = append(errs, fmt.Errorf("invalid quota %q: %w", spec.Name, verr))
		}
		spec.SetHash()
	}
	return errors.Join(errs...)
}

// DeleteQuotaSpecs deletes quota specs. The state store refuses to delete
// a quota that a namespace names.
func (q *Quota) DeleteQuotaSpecs(args *structs.QuotaSpecDeleteRequest, reply *structs.GenericResponse) error {
	callerErr := q.srv.Authenticate(q.ctx, args)
	args.Region = q.srv.config.AuthoritativeRegion
	if done, err := q.srv.forward("Quota.DeleteQuotaSpecs", args, args, reply); done {
		return err
	}
	q.srv.MeasureRPCRate(quotaRateMetric, structs.RateMetricWrite, args)
	if callerErr != nil {
		return structs.ErrPermissionDenied
	}
	defer metrics.MeasureSince(quotaMetric("delete_quota_specs"), time.Now())

	aclObj, err := q.srv.ResolveACL(args)
	if err != nil {
		return err
	}
	if aclObj != nil && !aclObj.AllowQuotaWrite() {
		return structs.ErrPermissionDenied
	}
	if len(args.Names) == 0 || len(args.Names) > maxQuotaSpecsPerRequest {
		return fmt.Errorf("must specify between 1 and %d quota names", maxQuotaSpecsPerRequest)
	}
	_, index, err := q.srv.raftApply(structs.QuotaSpecDeleteRequestType, args)
	if err != nil {
		return err
	}
	reply.Index = index
	return nil
}

// ListQuotaSpecs lists the quota specs, with an optional name prefix.
func (q *Quota) ListQuotaSpecs(args *structs.QuotaSpecListRequest, reply *structs.QuotaSpecListResponse) error {
	callerErr := q.srv.Authenticate(q.ctx, args)
	if done, err := q.srv.forward("Quota.ListQuotaSpecs", args, args, reply); done {
		return err
	}
	q.srv.MeasureRPCRate(quotaRateMetric, structs.RateMetricList, args)
	if callerErr != nil {
		return structs.ErrPermissionDenied
	}
	defer metrics.MeasureSince(quotaMetric("list_quota_specs"), time.Now())

	aclObj, err := q.srv.ResolveACL(args)
	if err != nil {
		return err
	}
	if err := quotaRead(aclObj); err != nil {
		return err
	}
	opts := blockingOptions{
		queryOpts: &args.QueryOptions,
		queryMeta: &reply.QueryMeta,
		run: func(ws memdb.WatchSet, s *state.StateStore) error {
			specs, err := quotaSpecList(ws, s, args.Prefix)
			if err != nil {
				return err
			}
			reply.Quotas = specs
			reply.Index, err = quotaTableIndex(s)
			return err
		},
	}
	return q.srv.blockingRPC(&opts)
}

// GetQuotaSpec returns one quota spec, or nil.
func (q *Quota) GetQuotaSpec(args *structs.QuotaSpecSpecificRequest, reply *structs.SingleQuotaSpecResponse) error {
	callerErr := q.srv.Authenticate(q.ctx, args)
	if done, err := q.srv.forward("Quota.GetQuotaSpec", args, args, reply); done {
		return err
	}
	q.srv.MeasureRPCRate(quotaRateMetric, structs.RateMetricRead, args)
	if callerErr != nil {
		return structs.ErrPermissionDenied
	}
	defer metrics.MeasureSince(quotaMetric("get_quota_spec"), time.Now())

	aclObj, err := q.srv.ResolveACL(args)
	if err != nil {
		return err
	}
	if err := quotaRead(aclObj); err != nil {
		return err
	}
	opts := blockingOptions{
		queryOpts: &args.QueryOptions,
		queryMeta: &reply.QueryMeta,
		run: func(ws memdb.WatchSet, s *state.StateStore) error {
			spec, err := s.QuotaSpecByName(ws, args.Name)
			if err != nil {
				return err
			}
			reply.Quota = spec
			reply.Index, err = quotaTableIndex(s)
			return err
		},
	}
	return q.srv.blockingRPC(&opts)
}

// ListQuotaUsages returns the usage of each quota, with an optional name
// prefix. The usage of this region only.
func (q *Quota) ListQuotaUsages(args *structs.QuotaSpecListRequest, reply *structs.QuotaUsageListResponse) error {
	callerErr := q.srv.Authenticate(q.ctx, args)
	if done, err := q.srv.forward("Quota.ListQuotaUsages", args, args, reply); done {
		return err
	}
	q.srv.MeasureRPCRate(quotaRateMetric, structs.RateMetricList, args)
	if callerErr != nil {
		return structs.ErrPermissionDenied
	}
	defer metrics.MeasureSince(quotaMetric("list_quota_usages"), time.Now())

	aclObj, err := q.srv.ResolveACL(args)
	if err != nil {
		return err
	}
	if err := quotaRead(aclObj); err != nil {
		return err
	}
	opts := blockingOptions{
		queryOpts: &args.QueryOptions,
		queryMeta: &reply.QueryMeta,
		run: func(ws memdb.WatchSet, s *state.StateStore) error {
			usages, err := quotaUsageList(ws, s, args.Prefix)
			if err != nil {
				return err
			}
			reply.Usages = usages
			reply.Index, err = quotaUsageIndex(s)
			return err
		},
	}
	return q.srv.blockingRPC(&opts)
}

// GetQuotaUsage returns the usage of one quota, or nil.
func (q *Quota) GetQuotaUsage(args *structs.QuotaSpecSpecificRequest, reply *structs.SingleQuotaUsageResponse) error {
	callerErr := q.srv.Authenticate(q.ctx, args)
	if done, err := q.srv.forward("Quota.GetQuotaUsage", args, args, reply); done {
		return err
	}
	q.srv.MeasureRPCRate(quotaRateMetric, structs.RateMetricRead, args)
	if callerErr != nil {
		return structs.ErrPermissionDenied
	}
	defer metrics.MeasureSince(quotaMetric("get_quota_usage"), time.Now())

	aclObj, err := q.srv.ResolveACL(args)
	if err != nil {
		return err
	}
	if err := quotaRead(aclObj); err != nil {
		return err
	}
	opts := blockingOptions{
		queryOpts: &args.QueryOptions,
		queryMeta: &reply.QueryMeta,
		run: func(ws memdb.WatchSet, s *state.StateStore) error {
			quota, err := s.QuotaStateByName(ws, args.Name)
			if err != nil {
				return err
			}
			reply.Usage = nil
			if quota != nil {
				reply.Usage = quota.Usage()
			}
			reply.Index, err = quotaUsageIndex(s)
			return err
		},
	}
	return q.srv.blockingRPC(&opts)
}

// quotaSpecList returns the quota specs with the name prefix, in order.
func quotaSpecList(ws memdb.WatchSet, s *state.StateStore, prefix string) ([]*structs.QuotaSpec, error) {
	iter, err := s.QuotaSpecsByNamePrefix(ws, prefix)
	if err != nil {
		return nil, err
	}
	specs := []*structs.QuotaSpec{}
	for raw := iter.Next(); raw != nil; raw = iter.Next() {
		spec, ok := raw.(*structs.QuotaSpec)
		if !ok {
			return nil, fmt.Errorf("quota spec table has a %T", raw)
		}
		specs = append(specs, spec)
	}
	return specs, nil
}

// quotaUsageList returns the usage of each quota with the name prefix, in
// order.
func quotaUsageList(ws memdb.WatchSet, s *state.StateStore, prefix string) ([]*structs.QuotaUsage, error) {
	specs, err := quotaSpecList(ws, s, prefix)
	if err != nil {
		return nil, err
	}
	usages := make([]*structs.QuotaUsage, 0, len(specs))
	for _, spec := range specs {
		quota, err := s.QuotaStateByName(ws, spec.Name)
		if err != nil {
			return nil, err
		}
		if quota != nil {
			usages = append(usages, quota.Usage())
		}
	}
	return usages, nil
}

// quotaTableIndex returns the index of the quota spec table, at least 1, so
// that a query that blocks can use it.
func quotaTableIndex(s *state.StateStore) (uint64, error) {
	index, err := s.Index(state.TableQuotaSpecs)
	return max(index, 1), err
}

// quotaUsageIndex returns the highest index of the tables that change a
// usage, at least 1.
func quotaUsageIndex(s *state.StateStore) (uint64, error) {
	var highest uint64 = 1
	for _, table := range []string{state.TableQuotaSpecs, state.TableNamespaces, state.TableAllocs} {
		index, err := s.Index(table)
		if err != nil {
			return 0, err
		}
		highest = max(highest, index)
	}
	return highest, nil
}
