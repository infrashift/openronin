// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"testing"

	msgpackrpc "github.com/hashicorp/net-rpc-msgpackrpc"
	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/testutil"
	"github.com/shoenig/test/must"
)

// testAdmissionPolicy returns a policy that permits only the podman driver.
func testAdmissionPolicy(level string) *structs.AdmissionPolicy {
	return &structs.AdmissionPolicy{
		Name:             "podman-only",
		Namespaces:       []string{structs.AdmissionAllNamespaces},
		EnforcementLevel: level,
		Policy:           `Job: TaskGroups: [...{Tasks: [...{Driver: "podman"}]}]`,
	}
}

func TestAdmissionCheck(t *testing.T) {
	ci.Parallel(t)

	job := mock.Job()
	job.Canonicalize()
	jobJSON, err := admissionJobJSON(job)
	must.NoError(t, err)

	// The mock job uses the exec driver.
	podman := testAdmissionPolicy(structs.AdmissionEnforcementMandatory)
	must.ErrorContains(t, admissionCheck(podman, jobJSON), "Driver")

	cases := []struct {
		name   string
		policy string
		err    string
	}{
		{"obeys", `Job: TaskGroups: [...{Tasks: [...{Driver: "exec" | "podman"}]}]`, ""},
		{"required field", `Job: Meta: team: string`, "team"},
		{"limit", `Job: TaskGroups: [...{Count: <=5}]`, "Count"},
		{"standard library and helpers", `
import "strings"

#Allowed: "podman" | "exec"
_prefix: "my-"
Job: {
	Name: strings.MaxRunes(64) & =~"^\(_prefix)"
	TaskGroups: [...{Tasks: [...{Driver: #Allowed}]}]
}`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			policy := &structs.AdmissionPolicy{Name: "test", Policy: tc.policy}
			must.NoError(t, admissionCompile(policy))
			err := admissionCheck(policy, jobJSON)
			if tc.err == "" {
				must.NoError(t, err)
				return
			}
			must.ErrorContains(t, err, tc.err)
		})
	}

	bad := &structs.AdmissionPolicy{Name: "bad", Policy: `Job: {`}
	must.Error(t, admissionCompile(bad))
}

func TestAdmissionPolicyEndpoint_Register(t *testing.T) {
	ci.Parallel(t)
	s1, cleanup := TestServer(t, func(c *Config) { c.NumSchedulers = 0 })
	defer cleanup()
	codec := rpcClient(t, s1)
	testutil.WaitForLeader(t, s1.RPC)

	upsert := &structs.AdmissionPolicyUpsertRequest{
		Policies:     []*structs.AdmissionPolicy{testAdmissionPolicy(structs.AdmissionEnforcementMandatory)},
		WriteRequest: structs.WriteRequest{Region: "global"},
	}
	var resp structs.GenericResponse
	must.NoError(t, msgpackrpc.CallWithCodec(codec, "AdmissionPolicy.UpsertPolicies", upsert, &resp))

	job := mock.Job()
	jobReq := &structs.JobRegisterRequest{Job: job, WriteRequest: structs.WriteRequest{Region: "global", Namespace: job.Namespace}}
	var jobResp structs.JobRegisterResponse
	err := msgpackrpc.CallWithCodec(codec, "Job.Register", jobReq, &jobResp)
	must.ErrorContains(t, err, `admission policy "podman-only"`)

	planReq := &structs.JobPlanRequest{Job: job, WriteRequest: structs.WriteRequest{Region: "global", Namespace: job.Namespace}}
	var planResp structs.JobPlanResponse
	err = msgpackrpc.CallWithCodec(codec, "Job.Plan", planReq, &planResp)
	must.ErrorContains(t, err, `admission policy "podman-only"`)

	// An advisory policy gives a warning, and the job continues.
	upsert.Policies = []*structs.AdmissionPolicy{testAdmissionPolicy(structs.AdmissionEnforcementAdvisory)}
	must.NoError(t, msgpackrpc.CallWithCodec(codec, "AdmissionPolicy.UpsertPolicies", upsert, &resp))
	must.NoError(t, msgpackrpc.CallWithCodec(codec, "Job.Register", jobReq, &jobResp))
	must.StrContains(t, jobResp.Warnings, `admission policy "podman-only"`)

	// A policy of another namespace does not check the job.
	other := testAdmissionPolicy(structs.AdmissionEnforcementMandatory)
	other.Namespaces = []string{"other"}
	upsert.Policies = []*structs.AdmissionPolicy{other}
	must.NoError(t, msgpackrpc.CallWithCodec(codec, "AdmissionPolicy.UpsertPolicies", upsert, &resp))
	jobResp = structs.JobRegisterResponse{}
	must.NoError(t, msgpackrpc.CallWithCodec(codec, "Job.Register", jobReq, &jobResp))
	must.Eq(t, "", jobResp.Warnings)
}

func TestAdmissionPolicyEndpoint_CRUD(t *testing.T) {
	ci.Parallel(t)
	s1, root, cleanup := TestACLServer(t, nil)
	defer cleanup()
	codec := rpcClient(t, s1)
	testutil.WaitForLeader(t, s1.RPC)
	reader := mock.CreatePolicyAndToken(t, s1.fsm.State(), 1001, "ns-write", mock.NamespacePolicy("default", "write", nil))

	policy := testAdmissionPolicy(structs.AdmissionEnforcementMandatory)
	upsert := &structs.AdmissionPolicyUpsertRequest{
		Policies:     []*structs.AdmissionPolicy{policy},
		WriteRequest: structs.WriteRequest{Region: "global", AuthToken: reader.SecretID},
	}
	var resp structs.GenericResponse
	must.EqError(t, msgpackrpc.CallWithCodec(codec, "AdmissionPolicy.UpsertPolicies", upsert, &resp), structs.ErrPermissionDenied.Error())
	upsert.AuthToken = root.SecretID
	must.NoError(t, msgpackrpc.CallWithCodec(codec, "AdmissionPolicy.UpsertPolicies", upsert, &resp))

	bad := &structs.AdmissionPolicy{Name: "bad", Namespaces: []string{"*"}, EnforcementLevel: "soft", Policy: "Job: {"}
	upsert.Policies = []*structs.AdmissionPolicy{bad}
	must.ErrorContains(t, msgpackrpc.CallWithCodec(codec, "AdmissionPolicy.UpsertPolicies", upsert, &resp), "enforcement level")
	bad.EnforcementLevel = structs.AdmissionEnforcementAdvisory
	must.ErrorContains(t, msgpackrpc.CallWithCodec(codec, "AdmissionPolicy.UpsertPolicies", upsert, &resp), "does not compile")

	list := &structs.AdmissionPolicyListRequest{QueryOptions: structs.QueryOptions{Region: "global", AuthToken: root.SecretID}}
	var listResp structs.AdmissionPolicyListResponse
	must.NoError(t, msgpackrpc.CallWithCodec(codec, "AdmissionPolicy.ListPolicies", list, &listResp))
	must.SliceLen(t, 1, listResp.Policies)

	get := &structs.AdmissionPolicySpecificRequest{Name: policy.Name, QueryOptions: structs.QueryOptions{Region: "global", AuthToken: reader.SecretID}}
	var getResp structs.SingleAdmissionPolicyResponse
	must.EqError(t, msgpackrpc.CallWithCodec(codec, "AdmissionPolicy.GetPolicy", get, &getResp), structs.ErrPermissionDenied.Error())
	get.AuthToken = root.SecretID
	must.NoError(t, msgpackrpc.CallWithCodec(codec, "AdmissionPolicy.GetPolicy", get, &getResp))
	must.Eq(t, policy.Policy, getResp.Policy.Policy)

	del := &structs.AdmissionPolicyDeleteRequest{Names: []string{policy.Name}, WriteRequest: structs.WriteRequest{Region: "global", AuthToken: root.SecretID}}
	must.NoError(t, msgpackrpc.CallWithCodec(codec, "AdmissionPolicy.DeletePolicies", del, &resp))
	must.ErrorContains(t, msgpackrpc.CallWithCodec(codec, "AdmissionPolicy.DeletePolicies", del, &resp), "not found")
}

func TestFSM_AdmissionPolicies(t *testing.T) {
	ci.Parallel(t)
	fsm := testFSM(t)

	req := structs.AdmissionPolicyUpsertRequest{Policies: []*structs.AdmissionPolicy{testAdmissionPolicy(structs.AdmissionEnforcementAdvisory)}}
	buf, err := structs.Encode(structs.AdmissionPolicyUpsertRequestType, req)
	must.NoError(t, err)
	must.Nil(t, fsm.Apply(makeLog(buf)))

	fsm2 := testSnapshotRestore(t, fsm)
	out, err := fsm2.State().AdmissionPolicyByName(nil, "podman-only")
	must.NoError(t, err)
	must.NotNil(t, out)
	must.Eq(t, structs.AdmissionEnforcementAdvisory, out.EnforcementLevel)

	del := structs.AdmissionPolicyDeleteRequest{Names: []string{"podman-only"}}
	buf, err = structs.Encode(structs.AdmissionPolicyDeleteRequestType, del)
	must.NoError(t, err)
	must.Nil(t, fsm.Apply(makeLog(buf)))
	out, err = fsm.State().AdmissionPolicyByName(nil, "podman-only")
	must.NoError(t, err)
	must.Nil(t, out)
}
