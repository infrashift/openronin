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

// TestJobEndpoint_Register_OtherTokenSameSpec makes sure that a job submit
// with only a different ACL token does not make a new job version. An old
// bug compared the accessor ID of the submit token. So each submit with a new
// token made a new version and a new deployment.
func TestJobEndpoint_Register_OtherTokenSameSpec(t *testing.T) {
	ci.Parallel(t)

	s1, root, cleanupS1 := TestACLServer(t, func(c *Config) {
		c.NumSchedulers = 0 // Prevent automatic dequeue
	})
	defer cleanupS1()
	codec := rpcClient(t, s1)
	testutil.WaitForLeader(t, s1.RPC)
	state := s1.fsm.State()

	other := mock.ACLManagementToken()
	must.NoError(t, state.UpsertACLTokens(structs.MsgTypeTestSetup, 1000, []*structs.ACLToken{other}))

	job := mock.Job()
	register := func(secret string) *structs.JobRegisterResponse {
		req := &structs.JobRegisterRequest{
			Job: job.Copy(),
			WriteRequest: structs.WriteRequest{
				Region: "global", Namespace: job.Namespace, AuthToken: secret,
			},
		}
		var resp structs.JobRegisterResponse
		must.NoError(t, msgpackrpc.CallWithCodec(codec, "Job.Register", req, &resp))
		return &resp
	}

	first := register(root.SecretID)
	second := register(other.SecretID)
	must.Eq(t, first.JobModifyIndex, second.JobModifyIndex,
		must.Sprint("a submit with another token changed the job"))

	stored, err := state.JobByID(nil, job.Namespace, job.ID)
	must.NoError(t, err)
	must.Eq(t, uint64(0), stored.Version)
}
