// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"testing"
	"time"

	msgpackrpc "github.com/hashicorp/net-rpc-msgpackrpc"
	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/pointer"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/nomad/structs/config"
	"github.com/infrashift/openronin/testutil"
)

// TestJobEndpoint_Register_VaultIdentity checks the JWT login (ADR-0038). The
// server adds the identity vault_default to a task with a vault block.
func TestJobEndpoint_Register_VaultIdentity(t *testing.T) {
	ci.Parallel(t)

	s1, cleanupS1 := TestServer(t, func(c *Config) {
		c.NumSchedulers = 0 // Prevent automatic dequeue
		c.VaultConfig.Enabled = pointer.Of(true)
		c.VaultConfig.DefaultIdentity = &config.VaultIdentityConfig{Audience: []string{"openbao"}, TTL: 30 * time.Minute}
	})
	t.Cleanup(cleanupS1)
	codec := rpcClient(t, s1)
	testutil.WaitForLeader(t, s1.RPC)

	job := mock.Job()
	job.TaskGroups[0].Tasks[0].Vault = &structs.Vault{Role: "web", ChangeMode: structs.VaultChangeModeRestart}
	req := &structs.JobRegisterRequest{
		Job:          job,
		WriteRequest: structs.WriteRequest{Region: "global", Namespace: job.Namespace},
	}
	var resp structs.JobRegisterResponse
	must.NoError(t, msgpackrpc.CallWithCodec(codec, "Job.Register", req, &resp))

	stored, err := s1.fsm.State().JobByID(nil, job.Namespace, job.ID)
	must.NoError(t, err)
	task := stored.TaskGroups[0].Tasks[0]
	must.Eq(t, "web", task.Vault.Role)
	wi := task.IdentityByName(structs.WorkloadIdentityVaultName)
	must.NotNil(t, wi)
	must.Eq(t, []string{"openbao"}, wi.Audience)
	must.Eq(t, 30*time.Minute, wi.TTL)

	// A second register keeps one identity.
	must.NoError(t, msgpackrpc.CallWithCodec(codec, "Job.Register", req, &resp))
	stored, err = s1.fsm.State().JobByID(nil, job.Namespace, job.ID)
	must.NoError(t, err)
	must.SliceLen(t, 1, stored.TaskGroups[0].Tasks[0].Identities)
}

// TestJobEndpoint_Register_VaultPolicies checks that the server refuses a
// vault block with policies (ADR-0039).
func TestJobEndpoint_Register_VaultPolicies(t *testing.T) {
	ci.Parallel(t)

	s1, cleanupS1 := TestServer(t, func(c *Config) {
		c.NumSchedulers = 0 // Prevent automatic dequeue
	})
	t.Cleanup(cleanupS1)
	codec := rpcClient(t, s1)
	testutil.WaitForLeader(t, s1.RPC)
	s1.config.VaultConfig.Enabled = pointer.Of(true)

	job := mock.Job()
	job.TaskGroups[0].Tasks[0].Vault = &structs.Vault{Policies: []string{"web"}, ChangeMode: structs.VaultChangeModeRestart}
	req := &structs.JobRegisterRequest{
		Job:          job,
		WriteRequest: structs.WriteRequest{Region: "global", Namespace: job.Namespace},
	}
	var resp structs.JobRegisterResponse
	err := msgpackrpc.CallWithCodec(codec, "Job.Register", req, &resp)
	must.ErrorContains(t, err, "the vault block has policies")
}

// TestVaultDefaultIdentity checks the default TTL of the identity
// vault_default, and the default audience (ADR-0039).
func TestVaultDefaultIdentity(t *testing.T) {
	ci.Parallel(t)

	wi := vaultDefaultIdentity(&config.VaultIdentityConfig{Audience: []string{"a"}})
	must.Eq(t, structs.WorkloadIdentityVaultName, wi.Name)
	must.Eq(t, structs.WorkloadIdentityDefaultTTL, wi.TTL)

	var vconf config.VaultConfig
	wi = vaultDefaultIdentity(vconf.IdentityConfig())
	must.Eq(t, []string{config.DefaultVaultAudience}, wi.Audience)
	must.Eq(t, structs.WorkloadIdentityDefaultTTL, wi.TTL)
}
