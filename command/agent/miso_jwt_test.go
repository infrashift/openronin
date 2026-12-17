// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	misoapi "github.com/infrashift/openmiso/api"
	misotest "github.com/infrashift/openmiso/sdk/testutil"
	"github.com/shoenig/test/must"
	"github.com/shoenig/test/wait"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/uuid"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/nomad/structs/config"
	"github.com/infrashift/openronin/testutil"
)

// misoTokenTTL is the MaxTokenTTL of the documents and of the example in
// dev/miso.
const misoTokenTTL = 720 * time.Hour

// TestMiso_JWTLogin runs a Connect native task on an agent that uses a real
// OpenMiso server with ACLs on (ADR-0046). OpenMiso checks the workload
// identity with the key set of the agent. The task gets a token for its
// service in the OpenMiso namespace of its group. OpenMiso deletes the token
// when the job stops.
func TestMiso_JWTLogin(t *testing.T) {
	ci.Parallel(t)

	management := uuid.Generate()
	server, err := misotest.NewTestServerConfigT(t, func(c *misotest.TestServerConfig) {
		c.ACL.Enabled = true
		c.ACL.DefaultPolicy = "deny"
		c.ACL.Tokens.InitialManagement = management
		if !testing.Verbose() {
			c.Stdout = io.Discard
			c.Stderr = io.Discard
		}
	})
	must.NoError(t, err)
	t.Cleanup(func() {
		if stopErr := server.Stop(); stopErr != nil {
			t.Logf("failed to stop the OpenMiso server: %v", stopErr)
		}
	})
	server.WaitForLeader(t)

	miso := misoClient(t, server.HTTPAddr, management)
	s := makeHTTPServer(t, func(c *Config) {
		c.Miso.Addr = server.HTTPAddr
		c.Miso.Token = agentToken(t, miso)
	})
	t.Cleanup(s.Shutdown)
	testutil.WaitForLeader(t, s.RPC)
	configureMisoJWT(t, miso, s.HTTPAddr())

	job := mock.ConnectNativeJob("host")
	job.Constraints = nil
	tg := job.TaskGroups[0]
	tg.Count = 1
	tg.Constraints = nil
	tg.Miso = &structs.Miso{Namespace: "team-a"}
	tg.Services[0].Name = "web"
	tg.Services[0].TaskName = "native_task"
	task := tg.Tasks[0]
	task.Driver = "mock_driver"
	task.Config = map[string]any{"run_for": "10m"}
	task.Resources = &structs.Resources{CPU: 100, MemoryMB: 64}
	task.LogConfig = structs.DefaultLogConfig()
	var resp structs.JobRegisterResponse
	must.NoError(t, s.RPC("Job.Register", &structs.JobRegisterRequest{
		Job:          job,
		WriteRequest: structs.WriteRequest{Region: "global", Namespace: job.Namespace},
	}, &resp))

	var secret string
	waitMiso(t, func() bool {
		allocs, stateErr := s.Agent.Server().State().AllocsByJob(nil, job.Namespace, job.ID, false)
		if stateErr != nil || len(allocs) != 1 {
			return false
		}
		path := filepath.Join(s.Agent.Client().GetConfig().AllocDir, allocs[0].ID, task.Name, "secrets", "si_token")
		body, readErr := os.ReadFile(filepath.Clean(path))
		secret = string(body)
		return readErr == nil && secret != ""
	})

	// The agent registered the service with its own token.
	waitMiso(t, func() bool {
		entries, _, healthErr := miso.Health().Service("web", "", false, &misoapi.QueryOptions{Namespace: "team-a"})
		return healthErr == nil && len(entries) == 1
	})

	taskClient := misoClient(t, server.HTTPAddr, secret)
	token, _, err := taskClient.ACL().TokenReadSelf(nil)
	must.NoError(t, err)
	must.Eq(t, "team-a", token.Namespace)
	must.Len(t, 1, token.ServiceIdentities)
	must.Eq(t, "web", token.ServiceIdentities[0].ServiceName)
	must.NotNil(t, token.ExpirationTime)
	must.Eq(t, misoTokenTTL, token.ExpirationTime.Sub(token.CreateTime).Round(time.Minute))
	must.StrContains(t, token.Description, `"task":"native_task"`)

	// The token gives access to the service web in team-a only.
	for _, tc := range []struct {
		name, namespace string
		allowed         bool
	}{{"web", "team-a", true}, {"web", "default", false}, {"api", "team-a", false}} {
		err = taskClient.Agent().ServiceRegister(&misoapi.AgentServiceRegistration{Name: tc.name, Namespace: tc.namespace})
		must.Eq(t, tc.allowed, err == nil, must.Sprintf("%s in %s: %v", tc.name, tc.namespace, err))
	}

	var stopped structs.JobDeregisterResponse
	must.NoError(t, s.RPC("Job.Deregister", &structs.JobDeregisterRequest{
		JobID:        job.ID,
		WriteRequest: structs.WriteRequest{Region: "global", Namespace: job.Namespace},
	}, &stopped))
	waitMiso(t, func() bool {
		_, _, readErr := miso.ACL().TokenRead(token.AccessorID, &misoapi.QueryOptions{Namespace: "team-a"})
		return readErr != nil
	})
}

// waitMiso waits until the condition is true.
func waitMiso(t *testing.T, condition func() bool) {
	t.Helper()
	must.Wait(t, wait.InitialSuccess(wait.BoolFunc(condition), wait.Timeout(30*time.Second), wait.Gap(200*time.Millisecond)))
}

// agentToken returns a token with the agent policy of the example in
// dev/miso.
func agentToken(t *testing.T, miso *misoapi.Client) string {
	t.Helper()
	rules, err := os.ReadFile(filepath.Join("..", "..", "dev", "miso", "agent-policy.cue"))
	must.NoError(t, err)
	policy, _, err := miso.ACL().PolicyCreate(&misoapi.ACLPolicy{Name: "ronin-agent", Rules: string(rules)}, nil)
	must.NoError(t, err)
	token, _, err := miso.ACL().TokenCreate(&misoapi.ACLToken{Policies: []*misoapi.ACLTokenPolicyLink{{ID: policy.ID}}}, nil)
	must.NoError(t, err)
	return token.SecretID
}

// misoClient returns an OpenMiso client that uses the token.
func misoClient(t *testing.T, addr, token string) *misoapi.Client {
	t.Helper()
	conf := misoapi.NewConfig()
	conf.Address = addr
	conf.Token = token
	client, err := misoapi.NewClient(conf)
	must.NoError(t, err)
	return client
}

// configureMisoJWT makes the namespace team-a, and the jwt auth method and
// the binding rule of the example in dev/miso. The auth method uses the key
// set of the agent. A token gets the service and the namespace of the Connect
// task.
func configureMisoJWT(t *testing.T, client *misoapi.Client, agentAddr string) {
	t.Helper()
	_, _, err := client.Namespaces().Create(&misoapi.Namespace{Name: "team-a"}, nil)
	must.NoError(t, err)
	body, err := os.ReadFile(filepath.Join("..", "..", "dev", "miso", "auth-method.json"))
	must.NoError(t, err)
	var method misoapi.ACLAuthMethod
	must.NoError(t, json.Unmarshal(body, &method))
	must.Eq(t, config.DefaultMisoJWTAuthMethod, method.Name)
	must.Eq(t, misoTokenTTL, method.MaxTokenTTL)
	must.Eq[any](t, []any{config.DefaultMisoAudience}, method.Config["BoundAudiences"])
	method.Config["JWKSURL"] = agentAddr + "/.well-known/jwks.json"
	_, _, err = client.ACL().AuthMethodCreate(&method, nil)
	must.NoError(t, err)
	_, _, err = client.ACL().BindingRuleCreate(&misoapi.ACLBindingRule{
		AuthMethod: config.DefaultMisoJWTAuthMethod,
		BindType:   misoapi.BindingRuleBindTypeService,
		BindName:   "${value.miso_service}",
		Selector:   `value.nomad_namespace == "default"`,
	}, nil)
	must.NoError(t, err)
}
