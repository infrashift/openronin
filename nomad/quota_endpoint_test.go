// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"testing"
	"time"

	msgpackrpc "github.com/hashicorp/net-rpc-msgpackrpc"
	"github.com/infrashift/openronin/acl"
	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/uuid"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/testutil"
	"github.com/shoenig/test/must"
	"github.com/shoenig/test/wait"
)

// testQuotaSpec returns a quota spec that permits the CPU of three tasks of
// the mock job.
func testQuotaSpec() *structs.QuotaSpec {
	return &structs.QuotaSpec{Name: "apps", Description: "test", Limit: &structs.QuotaLimit{CPU: 1500}}
}

func TestQuotaEndpoint_CRUD(t *testing.T) {
	ci.Parallel(t)
	s1, cleanup := TestServer(t, nil)
	defer cleanup()
	codec := rpcClient(t, s1)
	testutil.WaitForLeader(t, s1.RPC)

	upsert := &structs.QuotaSpecUpsertRequest{
		Quotas:       []*structs.QuotaSpec{testQuotaSpec()},
		WriteRequest: structs.WriteRequest{Region: "global"},
	}
	var resp structs.GenericResponse
	must.NoError(t, msgpackrpc.CallWithCodec(codec, "Quota.UpsertQuotaSpecs", upsert, &resp))
	must.Positive(t, resp.Index)

	bad := &structs.QuotaSpecUpsertRequest{
		Quotas:       []*structs.QuotaSpec{{Name: "bad", Limit: &structs.QuotaLimit{CPU: -5}}},
		WriteRequest: structs.WriteRequest{Region: "global"},
	}
	must.ErrorContains(t, msgpackrpc.CallWithCodec(codec, "Quota.UpsertQuotaSpecs", bad, &resp), "limit cpu is -5")

	list := &structs.QuotaSpecListRequest{QueryOptions: structs.QueryOptions{Region: "global"}}
	var listResp structs.QuotaSpecListResponse
	must.NoError(t, msgpackrpc.CallWithCodec(codec, "Quota.ListQuotaSpecs", list, &listResp))
	must.SliceLen(t, 1, listResp.Quotas)
	must.Eq(t, "apps", listResp.Quotas[0].Name)

	get := &structs.QuotaSpecSpecificRequest{Name: "apps", QueryOptions: structs.QueryOptions{Region: "global"}}
	var getResp structs.SingleQuotaSpecResponse
	must.NoError(t, msgpackrpc.CallWithCodec(codec, "Quota.GetQuotaSpec", get, &getResp))
	must.Eq(t, int64(1500), getResp.Quota.Limit.CPU)

	var usageResp structs.SingleQuotaUsageResponse
	must.NoError(t, msgpackrpc.CallWithCodec(codec, "Quota.GetQuotaUsage", get, &usageResp))
	must.Eq(t, structs.QuotaLimit{}, usageResp.Usage.Used)
	must.Eq(t, int64(1500), usageResp.Usage.Limit.CPU)

	var usagesResp structs.QuotaUsageListResponse
	must.NoError(t, msgpackrpc.CallWithCodec(codec, "Quota.ListQuotaUsages", list, &usagesResp))
	must.SliceLen(t, 1, usagesResp.Usages)

	del := &structs.QuotaSpecDeleteRequest{Names: []string{"apps"}, WriteRequest: structs.WriteRequest{Region: "global"}}
	must.NoError(t, msgpackrpc.CallWithCodec(codec, "Quota.DeleteQuotaSpecs", del, &resp))
	must.NoError(t, msgpackrpc.CallWithCodec(codec, "Quota.GetQuotaSpec", get, &getResp))
	must.Nil(t, getResp.Quota)
}

func TestQuotaEndpoint_ACL(t *testing.T) {
	ci.Parallel(t)
	s1, root, cleanup := TestACLServer(t, nil)
	defer cleanup()
	codec := rpcClient(t, s1)
	testutil.WaitForLeader(t, s1.RPC)

	state := s1.fsm.State()
	reader := mock.CreatePolicyAndToken(t, state, 1001, "quota-read", `{"quota": {"policy": "read"}}`)
	writer := mock.CreatePolicyAndToken(t, state, 1003, "quota-write", `{"quota": {"policy": "write"}}`)

	upsert := &structs.QuotaSpecUpsertRequest{
		Quotas:       []*structs.QuotaSpec{testQuotaSpec()},
		WriteRequest: structs.WriteRequest{Region: "global", AuthToken: reader.SecretID},
	}
	var resp structs.GenericResponse
	must.EqError(t, msgpackrpc.CallWithCodec(codec, "Quota.UpsertQuotaSpecs", upsert, &resp), structs.ErrPermissionDenied.Error())
	upsert.AuthToken = writer.SecretID
	must.NoError(t, msgpackrpc.CallWithCodec(codec, "Quota.UpsertQuotaSpecs", upsert, &resp))

	list := &structs.QuotaSpecListRequest{QueryOptions: structs.QueryOptions{Region: "global"}}
	var listResp structs.QuotaSpecListResponse
	must.EqError(t, msgpackrpc.CallWithCodec(codec, "Quota.ListQuotaSpecs", list, &listResp), structs.ErrPermissionDenied.Error())
	list.AuthToken = reader.SecretID
	must.NoError(t, msgpackrpc.CallWithCodec(codec, "Quota.ListQuotaSpecs", list, &listResp))
	must.SliceLen(t, 1, listResp.Quotas)

	del := &structs.QuotaSpecDeleteRequest{Names: []string{"apps"}, WriteRequest: structs.WriteRequest{Region: "global", AuthToken: root.SecretID}}
	must.NoError(t, msgpackrpc.CallWithCodec(codec, "Quota.DeleteQuotaSpecs", del, &resp))
	must.True(t, acl.ManagementACL.AllowQuotaWrite())
}

func TestQuota_BlockedJobRunsAfterLimitChange(t *testing.T) {
	ci.Parallel(t)
	s1, cleanup := TestServer(t, func(c *Config) { c.NumSchedulers = 1 })
	defer cleanup()
	codec := rpcClient(t, s1)
	testutil.WaitForLeader(t, s1.RPC)

	node := mock.Node()
	nodeReq := &structs.NodeRegisterRequest{Node: node, WriteRequest: structs.WriteRequest{Region: "global"}}
	var nodeResp structs.NodeUpdateResponse
	must.NoError(t, msgpackrpc.CallWithCodec(codec, "Node.Register", nodeReq, &nodeResp))

	var resp structs.GenericResponse
	upsert := &structs.QuotaSpecUpsertRequest{Quotas: []*structs.QuotaSpec{testQuotaSpec()}, WriteRequest: structs.WriteRequest{Region: "global"}}
	must.NoError(t, msgpackrpc.CallWithCodec(codec, "Quota.UpsertQuotaSpecs", upsert, &resp))
	ns := mock.Namespace()
	ns.Quota = "apps"
	nsReq := &structs.NamespaceUpsertRequest{Namespaces: []*structs.Namespace{ns}, WriteRequest: structs.WriteRequest{Region: "global"}}
	must.NoError(t, msgpackrpc.CallWithCodec(codec, "Namespace.UpsertNamespaces", nsReq, &resp))

	job := mock.Job()
	job.Namespace = ns.Name
	job.TaskGroups[0].Count = 6
	jobReq := &structs.JobRegisterRequest{Job: job, WriteRequest: structs.WriteRequest{Region: "global", Namespace: ns.Name}}
	var jobResp structs.JobRegisterResponse
	must.NoError(t, msgpackrpc.CallWithCodec(codec, "Job.Register", jobReq, &jobResp))

	// The quota permits three allocations, and a blocked evaluation names
	// the quota.
	waitQuotaAllocs(t, s1, ns.Name, job.ID, 3)
	must.Wait(t, wait.InitialSuccess(wait.BoolFunc(func() bool {
		evals, err := s1.fsm.State().EvalsByJob(nil, ns.Name, job.ID)
		must.NoError(t, err)
		for _, eval := range evals {
			if eval.Status == structs.EvalStatusBlocked && eval.QuotaLimitReached == "apps" {
				return true
			}
		}
		return false
	}), wait.Timeout(10*time.Second), wait.Gap(50*time.Millisecond)))

	// A higher limit makes the blocked evaluation ready.
	spec := testQuotaSpec()
	spec.Limit.CPU = 0
	upsert = &structs.QuotaSpecUpsertRequest{Quotas: []*structs.QuotaSpec{spec}, WriteRequest: structs.WriteRequest{Region: "global"}}
	must.NoError(t, msgpackrpc.CallWithCodec(codec, "Quota.UpsertQuotaSpecs", upsert, &resp))
	waitQuotaAllocs(t, s1, ns.Name, job.ID, 6)
}

// waitQuotaAllocs waits until the job has the number of allocations.
func waitQuotaAllocs(t *testing.T, s *Server, namespace, jobID string, count int) {
	t.Helper()
	must.Wait(t, wait.InitialSuccess(wait.BoolFunc(func() bool {
		allocs, err := s.fsm.State().AllocsByJob(nil, namespace, jobID, false)
		must.NoError(t, err)
		return len(allocs) == count
	}), wait.Timeout(10*time.Second), wait.Gap(50*time.Millisecond)))
}

func TestPlanApply_EvaluatePlanQuota(t *testing.T) {
	ci.Parallel(t)
	s1, cleanup := TestServer(t, func(c *Config) { c.NumSchedulers = 0 })
	defer cleanup()
	testutil.WaitForLeader(t, s1.RPC)
	store := s1.fsm.State()

	must.NoError(t, store.UpsertQuotaSpecs(structs.MsgTypeTestSetup, 1000, []*structs.QuotaSpec{testQuotaSpec()}))
	ns := mock.Namespace()
	ns.Quota = "apps"
	must.NoError(t, store.UpsertNamespaces(1001, []*structs.Namespace{ns}))
	job := mock.Job()
	job.Namespace = ns.Name

	plan := &structs.Plan{Job: job, NodeAllocation: map[string][]*structs.Allocation{}}
	for i := 0; i < 3; i++ {
		alloc := mock.Alloc()
		alloc.Namespace = ns.Name
		plan.NodeAllocation[alloc.NodeID] = append(plan.NodeAllocation[alloc.NodeID], alloc)
	}
	snap, err := store.Snapshot()
	must.NoError(t, err)
	over, err := evaluatePlanQuota(snap, plan)
	must.NoError(t, err)
	must.False(t, over)

	extra := mock.Alloc()
	extra.Namespace = ns.Name
	plan.NodeAllocation[extra.NodeID] = append(plan.NodeAllocation[extra.NodeID], extra)
	over, err = evaluatePlanQuota(snap, plan)
	must.NoError(t, err)
	must.True(t, over)

	// A job in a namespace without a quota is never over.
	plan.Job = mock.Job()
	over, err = evaluatePlanQuota(snap, plan)
	must.NoError(t, err)
	must.False(t, over)
}

func TestFSM_QuotaSpecs(t *testing.T) {
	ci.Parallel(t)
	fsm := testFSM(t)

	req := structs.QuotaSpecUpsertRequest{Quotas: []*structs.QuotaSpec{testQuotaSpec()}}
	buf, err := structs.Encode(structs.QuotaSpecUpsertRequestType, req)
	must.NoError(t, err)
	must.Nil(t, fsm.Apply(makeLog(buf)))

	fsm2 := testSnapshotRestore(t, fsm)
	out, err := fsm2.State().QuotaSpecByName(nil, "apps")
	must.NoError(t, err)
	must.NotNil(t, out)
	must.Eq(t, int64(1500), out.Limit.CPU)

	del := structs.QuotaSpecDeleteRequest{Names: []string{"apps"}}
	buf, err = structs.Encode(structs.QuotaSpecDeleteRequestType, del)
	must.NoError(t, err)
	must.Nil(t, fsm.Apply(makeLog(buf)))
	out, err = fsm.State().QuotaSpecByName(nil, "apps")
	must.NoError(t, err)
	must.Nil(t, out)
}

func TestFSM_AllocQuota(t *testing.T) {
	ci.Parallel(t)
	fsm := testFSM(t)
	store := fsm.State()

	must.NoError(t, store.UpsertQuotaSpecs(structs.MsgTypeTestSetup, 10, []*structs.QuotaSpec{testQuotaSpec()}))
	ns := mock.Namespace()
	ns.Quota = "apps"
	must.NoError(t, store.UpsertNamespaces(11, []*structs.Namespace{ns}))
	alloc := mock.Alloc()
	alloc.Namespace = ns.Name
	must.NoError(t, store.UpsertAllocs(structs.MsgTypeTestSetup, 12, []*structs.Allocation{alloc}))

	quota, err := fsm.allocQuota(alloc.ID)
	must.NoError(t, err)
	must.Eq(t, "apps", quota)
	quota, err = fsm.allocQuota(uuid.Generate())
	must.NoError(t, err)
	must.Eq(t, "", quota)
}
