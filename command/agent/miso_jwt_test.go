// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
// dev/miso. The client refreshes the tokens before they expire (ADR-0051).
const misoTokenTTL = time.Hour

// TestMiso_JWTLogin runs a Connect native task on an agent that uses a real
// OpenMiso server with ACLs on (ADR-0046). OpenMiso checks the workload
// identity with the key set of the agent. The task gets a token for its
// service in the OpenMiso namespace of its group. OpenMiso deletes the token
// when the job stops.
func TestMiso_JWTLogin(t *testing.T) {
	ci.Parallel(t)

	miso, s, addr := startMisoAgent(t)
	job, _, secret := runNativeJob(t, s)

	// The agent registered the service with its own token.
	waitMiso(t, func() bool {
		entries, _, healthErr := miso.Health().Service("web", "", false, &misoapi.QueryOptions{Namespace: "team-a"})
		return healthErr == nil && len(entries) == 1
	})

	taskClient := misoClient(t, addr, secret)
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

// TestMiso_JWTRefresh runs a Connect native task with a MaxTokenTTL of one
// minute, the minimum of OpenMiso (ADR-0051). Before the tokens expire, the
// client refreshes the token of the task and the token of its service. The
// tokens keep their secrets, and the task does not restart.
func TestMiso_JWTRefresh(t *testing.T) {
	ci.Parallel(t)

	miso, s, addr := startMisoAgent(t)
	method, _, err := miso.ACL().AuthMethodRead(config.DefaultMisoJWTAuthMethod, nil)
	must.NoError(t, err)
	method.MaxTokenTTL = time.Minute
	_, _, err = miso.ACL().AuthMethodUpdate(method, nil)
	must.NoError(t, err)

	job, task, secret := runNativeJob(t, s)
	taskClient := misoClient(t, addr, secret)
	first, _, err := taskClient.ACL().TokenReadSelf(nil)
	must.NoError(t, err)
	must.NotNil(t, first.ExpirationTime)
	var service *misoapi.ACLTokenListEntry
	waitMiso(t, func() bool {
		service = serviceToken(t, miso, "web")
		return service != nil
	})

	// The client refreshes a token one third of the TTL before its expiry,
	// so 40 seconds after the login.
	must.Wait(t, wait.InitialSuccess(wait.BoolFunc(func() bool {
		now, _, readErr := taskClient.ACL().TokenReadSelf(nil)
		again := serviceToken(t, miso, "web")
		return readErr == nil && now.ExpirationTime.After(*first.ExpirationTime) &&
			again != nil && again.ExpirationTime.After(*service.ExpirationTime)
	}), wait.Timeout(90*time.Second), wait.Gap(time.Second)))

	now, _, err := taskClient.ACL().TokenReadSelf(nil)
	must.NoError(t, err)
	must.Eq(t, first.AccessorID, now.AccessorID)
	must.Eq(t, service.AccessorID, serviceToken(t, miso, "web").AccessorID)
	must.Eq(t, secret, readNativeToken(t, s, job, task))
	allocs, err := s.Agent.Server().State().AllocsByJob(nil, job.Namespace, job.ID, false)
	must.NoError(t, err)
	must.Len(t, 1, allocs)
	must.Zero(t, allocs[0].TaskStates[task].Restarts)
}

// serviceToken returns the login token of the service in team-a, or nil.
func serviceToken(t *testing.T, miso *misoapi.Client, name string) *misoapi.ACLTokenListEntry {
	t.Helper()
	tokens, _, err := miso.ACL().TokenListFiltered(misoapi.ACLTokenFilterOptions{ServiceName: name},
		&misoapi.QueryOptions{Namespace: "team-a"})
	must.NoError(t, err)
	for _, token := range tokens {
		if token.AuthMethod == config.DefaultMisoJWTAuthMethod && strings.Contains(token.Description, `"service":"`+name+`"`) {
			return token
		}
	}
	return nil
}

// runNativeJob registers a Connect native job with the service web in the
// OpenMiso namespace team-a. It returns the job, the name of the task and the
// token of the task, when the token file has it.
func runNativeJob(t *testing.T, s *TestAgent) (job *structs.Job, task, secret string) {
	t.Helper()
	job = mock.ConnectNativeJob("host")
	job.Constraints = nil
	tg := job.TaskGroups[0]
	tg.Count = 1
	tg.Constraints = nil
	tg.Miso = &structs.Miso{Namespace: "team-a"}
	tg.Services[0].Name = "web"
	tg.Services[0].TaskName = "native_task"
	native := tg.Tasks[0]
	native.Driver = "mock_driver"
	native.Config = map[string]any{"run_for": "10m"}
	native.Resources = &structs.Resources{CPU: 100, MemoryMB: 64}
	native.LogConfig = structs.DefaultLogConfig()
	var resp structs.JobRegisterResponse
	must.NoError(t, s.RPC("Job.Register", &structs.JobRegisterRequest{
		Job:          job,
		WriteRequest: structs.WriteRequest{Region: "global", Namespace: job.Namespace},
	}, &resp))

	waitMiso(t, func() bool {
		secret = readNativeToken(t, s, job, native.Name)
		return secret != ""
	})
	return job, native.Name, secret
}

// readNativeToken returns the token file of the task of the job, or "".
func readNativeToken(t *testing.T, s *TestAgent, job *structs.Job, task string) string {
	t.Helper()
	allocs, err := s.Agent.Server().State().AllocsByJob(nil, job.Namespace, job.ID, false)
	if err != nil || len(allocs) != 1 {
		return ""
	}
	path := filepath.Join(s.Agent.Client().GetConfig().AllocDir, allocs[0].ID, task, "secrets", "si_token")
	body, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return ""
	}
	return string(body)
}

// startMisoAgent starts a real OpenMiso server with ACLs on and an OpenRonin
// agent that uses it, with the auth method of the example in dev/miso. It
// returns an OpenMiso client with the management token, the agent and the
// address of the OpenMiso server.
func startMisoAgent(t *testing.T) (miso *misoapi.Client, s *TestAgent, addr string) {
	t.Helper()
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

	miso = misoClient(t, server.HTTPAddr, management)
	s = makeHTTPServer(t, func(c *Config) {
		c.Miso.Addr = server.HTTPAddr
		c.Miso.Token = agentToken(t, miso)
	})
	t.Cleanup(s.Shutdown)
	testutil.WaitForLeader(t, s.RPC)
	configureMisoJWT(t, miso, server.HTTPAddr, management, s.HTTPAddr())
	return miso, s, server.HTTPAddr
}

// TestMiso_JWTLoginTasks runs an ordinary task with the identity miso_default
// and an ordinary task without it (ADR-0050). The agent uses a real OpenMiso
// server with ACLs on. The token of the agent cannot read the keys.
// Only the task with the identity renders its template. The client registers
// the group service and the task service with their own tokens. OpenMiso
// deletes all the tokens when the job stops.
func TestMiso_JWTLoginTasks(t *testing.T) {
	ci.Parallel(t)

	miso, s, addr := startMisoAgent(t)
	_, err := miso.KV().Put(&misoapi.KVPair{Key: "team-a/x", Value: []byte("from-miso")}, nil)
	must.NoError(t, err)

	tmpl := func() []*structs.Template {
		return []*structs.Template{{
			EmbeddedTmpl: `{{ key "team-a/x" }}`,
			DestPath:     "local/x.txt",
			ChangeMode:   structs.TemplateChangeModeNoop,
			Perms:        "0644",
		}}
	}
	job := mock.MinJob()
	tg := job.TaskGroups[0]
	tg.Services = []*structs.Service{{Name: "grp", Provider: structs.ServiceProviderMiso}}
	reader := tg.Tasks[0]
	reader.Name = "reader"
	reader.Identities = []*structs.WorkloadIdentity{{Name: structs.WorkloadIdentityMisoName}}
	reader.Templates = tmpl()
	reader.Services = []*structs.Service{{Name: "tsk", Provider: structs.ServiceProviderMiso, TaskName: "reader"}}
	anon := reader.Copy()
	anon.Name = "anon"
	anon.Identities = nil
	anon.Services = nil
	anon.Templates = tmpl()
	tg.Tasks = append(tg.Tasks, anon)
	var resp structs.JobRegisterResponse
	must.NoError(t, s.RPC("Job.Register", &structs.JobRegisterRequest{
		Job:          job,
		WriteRequest: structs.WriteRequest{Region: "global", Namespace: job.Namespace},
	}, &resp))

	taskFile := func(task, name string) string {
		allocs, stateErr := s.Agent.Server().State().AllocsByJob(nil, job.Namespace, job.ID, false)
		if stateErr != nil || len(allocs) != 1 {
			return ""
		}
		path := filepath.Join(s.Agent.Client().GetConfig().AllocDir, allocs[0].ID, task, name)
		body, readErr := os.ReadFile(filepath.Clean(path))
		if readErr != nil {
			return ""
		}
		return string(body)
	}
	waitMiso(t, func() bool { return taskFile("reader", "local/x.txt") == "from-miso" })
	secret := taskFile("reader", "secrets/miso_token")
	must.NotEq(t, "", secret)
	token, _, err := misoClient(t, addr, secret).ACL().TokenReadSelf(nil)
	must.NoError(t, err)
	must.Len(t, 1, token.Roles)
	must.Eq(t, "default-tasks", token.Roles[0].Name)
	must.Len(t, 0, token.ServiceIdentities)

	// The client registered each service with a token of the service.
	for _, name := range []string{"grp", "tsk"} {
		waitMiso(t, func() bool {
			entries, _, catalogErr := miso.Catalog().Service(name, "", nil)
			return catalogErr == nil && len(entries) == 1
		})
		// OpenMiso filters by one value only.
		tokens, _, listErr := miso.ACL().TokenListFiltered(misoapi.ACLTokenFilterOptions{ServiceName: name}, nil)
		must.NoError(t, listErr)
		must.Len(t, 1, tokens, must.Sprintf("tokens of the service %s", name))
		must.Eq(t, config.DefaultMisoJWTAuthMethod, tokens[0].AuthMethod)
	}

	// The task without the identity has no token, and its template sends no
	// token. The anonymous token cannot read the key.
	must.Eq(t, "", taskFile("anon", "secrets/miso_token"))
	time.Sleep(2 * time.Second)
	must.Eq(t, "", taskFile("anon", "local/x.txt"))

	var stopped structs.JobDeregisterResponse
	must.NoError(t, s.RPC("Job.Deregister", &structs.JobDeregisterRequest{
		JobID:        job.ID,
		WriteRequest: structs.WriteRequest{Region: "global", Namespace: job.Namespace},
	}, &stopped))
	waitMiso(t, func() bool {
		tokens, _, listErr := miso.ACL().TokenListFiltered(misoapi.ACLTokenFilterOptions{
			AuthMethod: config.DefaultMisoJWTAuthMethod,
		}, nil)
		return listErr == nil && len(tokens) == 0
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

// misoCLI runs the miso command with args against the OpenMiso server at addr,
// with token.
func misoCLI(t *testing.T, addr, token string, args ...string) {
	t.Helper()
	misoBin, err := exec.LookPath("miso")
	must.NoError(t, err)
	cmd := exec.CommandContext(t.Context(), misoBin, args...) //nolint:gosec // G204: the test gives the arguments.
	cmd.Env = append(os.Environ(),
		"MISO_HTTP_ADDR="+addr, "MISO_HTTP_TOKEN="+token)
	out, err := cmd.CombinedOutput()
	must.NoError(t, err, must.Sprintf("miso %v: %s", args, out))
}

// configureMisoJWT makes the namespace team-a, and the jwt auth method and
// the binding rules and the role of the example in dev/miso. The auth method
// uses the key set of the agent. A Connect task or a service gets a service
// identity. An other task gets the role default-tasks.
func configureMisoJWT(t *testing.T, client *misoapi.Client, misoAddr, misoToken, agentAddr string) {
	t.Helper()
	_, _, err := client.Namespaces().Create(&misoapi.Namespace{Name: "team-a"}, nil)
	must.NoError(t, err)
	body, err := os.ReadFile(filepath.Join("..", "..", "dev", "miso", "jwt-config.json"))
	must.NoError(t, err)
	var jwtConfig map[string]any
	must.NoError(t, json.Unmarshal(body, &jwtConfig))
	must.Eq[any](t, []any{config.DefaultMisoAudience}, jwtConfig["BoundAudiences"])
	jwtConfig["JWKSURL"] = agentAddr + "/.well-known/jwks.json"
	body, err = json.Marshal(jwtConfig)
	must.NoError(t, err)
	configFile := filepath.Join(t.TempDir(), "jwt-config.json")
	must.NoError(t, os.WriteFile(configFile, body, 0o600))

	// The arguments of the command in dev/miso/README.md.
	misoCLI(t, misoAddr, misoToken, "acl", "auth-method", "create", "-type=jwt",
		"-name="+config.DefaultMisoJWTAuthMethod,
		"-description=The workload identities of the OpenRonin tasks and services",
		"-max-token-ttl=1h", "-config=@"+configFile,
		"-namespace-rule-selector=",
		"-namespace-rule-bind-namespace=${value.miso_namespace}")
	method, _, err := client.ACL().AuthMethodRead(config.DefaultMisoJWTAuthMethod, nil)
	must.NoError(t, err)
	must.Eq(t, misoTokenTTL, method.MaxTokenTTL)
	must.Eq(t, []*misoapi.ACLAuthMethodNamespaceRule{{BindNamespace: "${value.miso_namespace}"}},
		method.NamespaceRules)
	// The commands of docs/agent-configuration.md. The selectors of the two
	// rules do not match the same token.
	misoCLI(t, misoAddr, misoToken, "acl", "binding-rule", "create",
		"-method="+config.DefaultMisoJWTAuthMethod, "-bind-type=service",
		"-bind-name=${value.miso_service}",
		`-selector=value.nomad_namespace == "default" and value.miso_service != ""`)
	misoCLI(t, misoAddr, misoToken, "acl", "binding-rule", "create",
		"-method="+config.DefaultMisoJWTAuthMethod, "-bind-type=role",
		"-bind-name=${value.nomad_namespace}-tasks",
		`-selector=value.nomad_namespace == "default" and value.miso_service == ""`)
	misoCLI(t, misoAddr, misoToken, "acl", "policy", "create", "-name=default-tasks",
		"-rules=@"+filepath.Join("..", "..", "dev", "miso", "task-policy.cue"))
	misoCLI(t, misoAddr, misoToken, "acl", "role", "create", "-name=default-tasks",
		"-policy-name=default-tasks")
}

// TestMiso_GatewayConfigEntryLogin registers jobs with a
// `terminating-gateway` service on an agent that uses a real OpenMiso server
// with ACLs on (ADR-0052). No token has mesh:write. The server logs in to the
// gateway auth method with the identity of the gateway, writes the entry and
// logs the token out. The service identity gives service:write on the
// gateway, and the role gives service:write on the linked service llm
// (OpenMiso ADR-0037). OpenMiso refuses a link to another service. The server
// refuses a job in an OpenRonin namespace that the binding rules do not
// select, and the entry does not change.
func TestMiso_GatewayConfigEntryLogin(t *testing.T) {
	ci.Parallel(t)

	miso, s, addr := startMisoAgent(t)
	management := misoManagementToken(t, miso)

	gatewayJob := func(name, misoNamespace, linked string) *structs.Job {
		job := mock.ConnectTerminatingGatewayJob("host", false)
		tg := job.TaskGroups[0]
		if misoNamespace != "" {
			tg.Miso = &structs.Miso{Namespace: misoNamespace}
		}
		tg.Services[0].Name = name
		tg.Services[0].Connect.Gateway.Terminating.Services[0].Name = linked
		return job
	}
	register := func(job *structs.Job) error {
		var resp structs.JobRegisterResponse
		return s.RPC("Job.Register", &structs.JobRegisterRequest{
			Job:          job,
			WriteRequest: structs.WriteRequest{Region: "global", Namespace: job.Namespace},
		}, &resp)
	}
	gatewayTokens := func() []*misoapi.ACLTokenListEntry {
		var all []*misoapi.ACLTokenListEntry
		for _, namespace := range []string{"default", "team-a"} {
			tokens, _, listErr := miso.ACL().TokenListFiltered(misoapi.ACLTokenFilterOptions{
				AuthMethod: config.DefaultMisoGatewayAuthMethod,
			}, &misoapi.QueryOptions{Namespace: namespace})
			must.NoError(t, listErr)
			all = append(all, tokens...)
		}
		return all
	}

	// Without the gateway auth method, the server refuses the job.
	job := gatewayJob("egress", "", "llm")
	err := register(job.Copy())
	must.ErrorContains(t, err, `failed to write the terminating-gateway config entry "egress"`)
	must.ErrorContains(t, err, config.DefaultMisoGatewayAuthMethod)

	configureMisoGatewayJWT(t, miso, addr, management, s.HTTPAddr())
	must.NoError(t, register(job.Copy()))
	entry, _, err := miso.ConfigEntries().Get(misoapi.TerminatingGateway, "egress", nil)
	must.NoError(t, err)
	gateway, ok := entry.(*misoapi.TerminatingGatewayConfigEntry)
	must.True(t, ok)
	must.Len(t, 1, gateway.Services)
	must.Eq(t, "llm", gateway.Services[0].Name)
	must.Len(t, 0, gatewayTokens())

	// The role gives no right on the service db, so OpenMiso refuses the link.
	err = register(gatewayJob("egress", "", "db"))
	must.ErrorContains(t, err, `lacks permission 'service:write' on "db"`)
	after, _, err := miso.ConfigEntries().Get(misoapi.TerminatingGateway, "egress", nil)
	must.NoError(t, err)
	must.Eq(t, entry.GetModifyIndex(), after.GetModifyIndex())

	// The namespace rule puts the token in the OpenMiso namespace team-a,
	// and the role in team-a gives the right on llm there.
	must.NoError(t, register(gatewayJob("team-egress", "team-a", "llm")))
	teamEntry, _, err := miso.ConfigEntries().Get(misoapi.TerminatingGateway, "team-egress",
		&misoapi.QueryOptions{Namespace: "team-a"})
	must.NoError(t, err)
	must.Eq(t, "team-a", teamEntry.GetNamespace())
	must.Len(t, 0, gatewayTokens())

	// The binding rules select only the OpenRonin namespace default.
	other := mock.Namespace()
	var nsResp structs.GenericResponse
	must.NoError(t, s.RPC("Namespace.UpsertNamespaces", &structs.NamespaceUpsertRequest{
		Namespaces:   []*structs.Namespace{other},
		WriteRequest: structs.WriteRequest{Region: "global"},
	}, &nsResp))
	foreign := job.Copy()
	foreign.Namespace = other.Name
	err = register(foreign)
	must.ErrorContains(t, err, "a binding rule of the auth method")
	after, _, err = miso.ConfigEntries().Get(misoapi.TerminatingGateway, "egress", nil)
	must.NoError(t, err)
	must.Eq(t, entry.GetModifyIndex(), after.GetModifyIndex())
	must.Len(t, 0, gatewayTokens())
}

// misoManagementToken returns the secret of the token of the client.
func misoManagementToken(t *testing.T, miso *misoapi.Client) string {
	t.Helper()
	self, _, err := miso.ACL().TokenReadSelf(nil)
	must.NoError(t, err)
	return self.SecretID
}

// configureMisoGatewayJWT makes the gateway auth method, its binding rules
// and the role default-gateways of the example in dev/miso (ADR-0052). The
// role is in the OpenMiso namespaces default and team-a. The auth method uses
// the key set of the agent.
func configureMisoGatewayJWT(t *testing.T, client *misoapi.Client, misoAddr, misoToken, agentAddr string) {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("..", "..", "dev", "miso", "jwt-gateway-config.json"))
	must.NoError(t, err)
	var jwtConfig map[string]any
	must.NoError(t, json.Unmarshal(body, &jwtConfig))
	must.Eq[any](t, []any{config.DefaultMisoGatewayAudience}, jwtConfig["BoundAudiences"])
	jwtConfig["JWKSURL"] = agentAddr + "/.well-known/jwks.json"
	body, err = json.Marshal(jwtConfig)
	must.NoError(t, err)
	configFile := filepath.Join(t.TempDir(), "jwt-gateway-config.json")
	must.NoError(t, os.WriteFile(configFile, body, 0o600))

	// The commands of dev/miso/README.md.
	misoCLI(t, misoAddr, misoToken, "acl", "auth-method", "create", "-type=jwt",
		"-name="+config.DefaultMisoGatewayAuthMethod,
		"-description=The gateway entries of the OpenRonin jobs",
		"-max-token-ttl=5m", "-config=@"+configFile,
		"-namespace-rule-selector=",
		"-namespace-rule-bind-namespace=${value.miso_namespace}")
	method, _, err := client.ACL().AuthMethodRead(config.DefaultMisoGatewayAuthMethod, nil)
	must.NoError(t, err)
	must.Eq(t, config.DefaultMisoGatewayTTL, method.MaxTokenTTL)
	misoCLI(t, misoAddr, misoToken, "acl", "binding-rule", "create",
		"-method="+config.DefaultMisoGatewayAuthMethod, "-bind-type=service",
		"-bind-name=${value.miso_gateway}",
		`-selector=value.nomad_namespace == "default"`)
	misoCLI(t, misoAddr, misoToken, "acl", "binding-rule", "create",
		"-method="+config.DefaultMisoGatewayAuthMethod, "-bind-type=role",
		"-bind-name=${value.nomad_namespace}-gateways",
		`-selector=value.nomad_namespace == "default"`)
	for _, namespace := range []string{"default", "team-a"} {
		misoCLI(t, misoAddr, misoToken, "acl", "policy", "create", "-name=default-gateways",
			"-namespace="+namespace,
			"-rules=@"+filepath.Join("..", "..", "dev", "miso", "gateway-policy.cue"))
		misoCLI(t, misoAddr, misoToken, "acl", "role", "create", "-name=default-gateways",
			"-namespace="+namespace, "-policy-name=default-gateways")
	}
}
