// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shoenig/test/must"
	"github.com/shoenig/test/wait"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/pointer"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/nomad/structs/config"
	"github.com/infrashift/openronin/testutil"
)

// TestVault_JWTLogin runs a task with a vault block on an agent that uses
// the JWT login (ADR-0038). A real OpenBao server and a real Vault server
// check the workload identity with the key set of the agent. The task gets a
// Vault token with the policies of the role.
func TestVault_JWTLogin(t *testing.T) {
	ci.Parallel(t)

	for _, binary := range []string{testutil.SecretsServerBinary, "vault"} {
		t.Run(binary, func(t *testing.T) {
			if _, err := exec.LookPath(binary); err != nil {
				t.Skipf("the %q binary is not on PATH", binary)
			}
			testVaultJWTLogin(t, binary)
		})
	}
}

// testVaultJWTLogin runs the JWT login test with one secrets server binary.
func testVaultJWTLogin(t *testing.T, binary string) {
	v := testutil.NewTestVaultFromPath(t, binary)
	t.Cleanup(v.Stop)

	s := makeHTTPServer(t, func(c *Config) {
		c.Vault = &config.VaultConfig{
			Enabled:         pointer.Of(true),
			Addr:            v.HTTPAddr,
			DefaultIdentity: &config.VaultIdentityConfig{Audience: []string{"openbao"}, TTL: 10 * time.Minute},
		}
	})
	t.Cleanup(s.Shutdown)
	testutil.WaitForLeader(t, s.RPC)
	configureVaultJWT(t, v, s.HTTPAddr())

	job := mock.Job()
	job.Constraints = nil
	tg := job.TaskGroups[0]
	tg.Count = 1
	tg.Constraints = nil
	tg.Networks = nil
	tg.Services = nil
	task := tg.Tasks[0]
	task.Driver = "mock_driver"
	task.Config = map[string]any{"run_for": "1m"}
	task.Services = nil
	task.Resources = &structs.Resources{CPU: 100, MemoryMB: 64}
	task.Vault = &structs.Vault{Role: "web", ChangeMode: structs.VaultChangeModeNoop}
	req := &structs.JobRegisterRequest{
		Job:          job,
		WriteRequest: structs.WriteRequest{Region: "global", Namespace: job.Namespace},
	}
	var resp structs.JobRegisterResponse
	must.NoError(t, s.RPC("Job.Register", req, &resp))

	allocDir := s.Agent.Client().GetConfig().AllocDir
	var token string
	must.Wait(t, wait.InitialSuccess(wait.BoolFunc(func() bool {
		allocs, err := s.Agent.Server().State().AllocsByJob(nil, job.Namespace, job.ID, false)
		if err != nil || len(allocs) != 1 {
			return false
		}
		path := filepath.Join(allocDir, allocs[0].ID, task.Name, "secrets", "vault_token")
		body, err := os.ReadFile(filepath.Clean(path))
		token = strings.TrimSpace(string(body))
		return err == nil && token != ""
	}), wait.Timeout(30*time.Second), wait.Gap(200*time.Millisecond)))

	lookup, err := v.Client.Auth().Token().Lookup(token)
	must.NoError(t, err)
	policies, err := lookup.TokenPolicies()
	must.NoError(t, err)
	must.SliceContains(t, policies, "web")
	meta, ok := lookup.Data["meta"].(map[string]any)
	must.True(t, ok)
	must.Eq(t, any(job.ID), meta["job"])
}

// configureVaultJWT mounts the jwt auth method at jwt-ronin with the key set
// of the agent, and makes the role "web" with the policy "web".
func configureVaultJWT(t *testing.T, v *testutil.TestVault, agentAddr string) {
	t.Helper()
	logical := v.Client.Logical()
	_, err := logical.Write("sys/auth/"+config.DefaultVaultJWTAuthPath, map[string]any{"type": "jwt"})
	must.NoError(t, err)
	_, err = logical.Write("auth/"+config.DefaultVaultJWTAuthPath+"/config", map[string]any{
		"jwks_url":           agentAddr + "/.well-known/jwks.json",
		"jwt_supported_algs": []string{"EdDSA"},
	})
	must.NoError(t, err)
	_, err = logical.Write("sys/policies/acl/web", map[string]any{
		"policy": `path "secret/data/web/*" { capabilities = ["read"] }`,
	})
	must.NoError(t, err)
	_, err = logical.Write("auth/"+config.DefaultVaultJWTAuthPath+"/role/web", map[string]any{
		"role_type":       "jwt",
		"bound_audiences": []string{"openbao"},
		"user_claim":      "nomad_job_id",
		"bound_claims":    map[string]any{"nomad_namespace": "default"},
		"claim_mappings":  map[string]any{"nomad_job_id": "job"},
		"token_policies":  []string{"web"},
		"token_ttl":       "1h",
	})
	must.NoError(t, err)
}
