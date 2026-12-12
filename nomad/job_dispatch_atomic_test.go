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

// TestJobEndpoint_Dispatch_EvalWithJob makes sure that Dispatch writes the
// dispatched job and its eval in one Raft entry. An old bug used two
// entries. When the server failed between them, the job had no eval and
// did not run.
func TestJobEndpoint_Dispatch_EvalWithJob(t *testing.T) {
	ci.Parallel(t)

	s1, cleanupS1 := TestServer(t, func(c *Config) {
		c.NumSchedulers = 0 // Prevent automatic dequeue
	})
	defer cleanupS1()
	codec := rpcClient(t, s1)
	testutil.WaitForLeader(t, s1.RPC)
	state := s1.fsm.State()

	job := mock.BatchJob()
	job.ParameterizedJob = &structs.ParameterizedJobConfig{}
	must.NoError(t, state.UpsertJob(structs.MsgTypeTestSetup, 400, nil, job))

	req := &structs.JobDispatchRequest{
		JobID:        job.ID,
		WriteRequest: structs.WriteRequest{Region: "global", Namespace: job.Namespace},
	}
	var resp structs.JobDispatchResponse
	must.NoError(t, msgpackrpc.CallWithCodec(codec, "Job.Dispatch", req, &resp))
	must.NotEq(t, "", resp.EvalID)
	must.Eq(t, resp.JobCreateIndex, resp.EvalCreateIndex,
		must.Sprint("the job and the eval are in different Raft entries"))

	eval, err := state.EvalByID(nil, resp.EvalID)
	must.NoError(t, err)
	must.NotNil(t, eval)
	must.Eq(t, resp.DispatchedJobID, eval.JobID)
	must.Eq(t, resp.JobCreateIndex, eval.CreateIndex)
	must.Eq(t, resp.JobCreateIndex, eval.JobModifyIndex)
}
