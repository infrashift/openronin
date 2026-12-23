// SPDX-License-Identifier: MPL-2.0

//go:build podman_e2e

package smoke

// This file has the Connect checks of ADR-0024 with OpenMiso (ADR-0040,
// ADR-0046). The environment and the scripts are the same as for
// bridge_test.go. The miso command must be on PATH.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	misoapi "github.com/infrashift/openmiso/api"
	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/helper/uuid"
)

// connectJob has a web server and a client in two groups. Each group has its
// own network namespace. The web server listens only on the loopback address
// of its group, so the client can reach it only through the two sidecars.
// The second value is CUE text for each group.
const connectJob = `
Job: {
	ID: "connect"
	TaskGroups: [{
		Name: "server"
		%[2]s
		Networks: [{Mode: "bridge"}]
		Services: [{Name: "e2e-web", PortLabel: "8080", Connect: SidecarService: {}}]
		Tasks: [{
			Name:   "web"
			Driver: "podman"
			Config: {
				image:   %[1]q
				command: "sh"
				args: ["-c", "echo through-the-mesh > /local/index.html && exec httpd -f -p 127.0.0.1:8080 -h /local"]
			}
		}]
	}, {
		Name: "client"
		%[2]s
		Networks: [{Mode: "bridge"}]
		Services: [{
			Name: "e2e-client"
			Connect: SidecarService: Proxy: Upstreams: [{DestinationName: "e2e-web", LocalBindPort: 9090}]
		}]
		Tasks: [{
			Name:   "sleep"
			Driver: "podman"
			Config: {image: %[1]q, command: "sleep", args: ["600"]}
		}]
	}]
}`

// startMiso starts an OpenMiso dev agent on the default ports. The run script
// gives the test its own network namespace, so the ports are free. The
// token is for the check of the leader. args are more flags of the agent.
func startMiso(t *testing.T, token string, args ...string) {
	t.Helper()
	logFile, err := os.Create(filepath.Join(t.TempDir(), "miso.log"))
	must.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, "miso", append([]string{"agent", "-dev"}, args...)...) //nolint:gosec // G204: the test gives the arguments.
	cmd.Stdout, cmd.Stderr = logFile, logFile
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGINT) }
	cmd.WaitDelay = 20 * time.Second
	must.NoError(t, cmd.Start())
	t.Cleanup(func() {
		cancel()
		if werr := cmd.Wait(); werr != nil {
			t.Logf("miso stopped: %v", werr)
		}
		must.NoError(t, logFile.Close())
		if t.Failed() {
			if out, rerr := os.ReadFile(logFile.Name()); rerr == nil {
				t.Logf("miso log (last 4 KiB):\n%s", tail(out, 4096))
			}
		}
	})
	waitFor(t, "OpenMiso leader", func() error {
		peers := exec.CommandContext(t.Context(), "miso", "operator", "raft", "list-peers")
		peers.Env = append(os.Environ(), "MISO_HTTP_TOKEN="+token)
		out, err := peers.CombinedOutput()
		if err != nil {
			return fmt.Errorf("%w: %s", err, out)
		}
		return nil
	})
}

// logSidecars logs the output of each sidecar when the test failed. Podman
// writes the two output streams of a task to its stdout log.
func (a *agent) logSidecars(t *testing.T, jobID string) {
	t.Helper()
	if !t.Failed() {
		return
	}
	allocs, _, err := a.client.Jobs().Allocations(jobID, false, nil)
	if err != nil {
		t.Logf("list the allocations: %v", err)
		return
	}
	for _, alloc := range allocs {
		for task := range alloc.TaskStates {
			if !strings.HasPrefix(task, "connect-proxy-") {
				continue
			}
			cmd := exec.Command(roninBin(t), "alloc", "logs", "-address="+a.addr, "-token="+a.token, alloc.ID, task) //nolint:gosec,noctx // G204: the test gives the arguments. The context of the test ended.
			out, logErr := cmd.CombinedOutput()
			t.Logf("%s (error %v):\n%s", task, logErr, tail(out, 4096))
		}
	}
}

// connectAgent starts an agent for the Connect checks. An empty token gives
// an agent without an OpenMiso token.
func connectAgent(t *testing.T, cni, token string) *agent {
	t.Helper()
	misoToken := ""
	if token != "" {
		misoToken = fmt.Sprintf("\nMiso: Token: %q", token)
	}
	label := ""
	if enforce, err := os.ReadFile("/sys/fs/selinux/enforce"); err == nil && strings.TrimSpace(string(enforce)) == "1" {
		label = "z"
	}
	return startAgentWith(t, agentOptions{
		devFlag: "-dev-connect",
		config: fmt.Sprintf("Client: CNIPath: %q\nMiso: Addr: \"127.0.0.1:8500\"%s\nPlugins: [{Name: \"podman\", Config: volumes: {enabled: true, selinuxlabel: %q}}]",
			cni, misoToken, label),
		driver: "podman",
	})
}

// runConnectJob runs the Connect job and checks the network namespace of
// each task. It returns the allocation ID of each group.
func (a *agent) runConnectJob(t *testing.T, image, group string) map[string]string {
	t.Helper()
	out, err := a.ronin(t, a.token, "job", "run", "-detach", a.writeFile(t, "connect.cue", fmt.Sprintf(connectJob, image, group)))
	must.NoError(t, err, must.Sprint(out))
	// Stop the containers before the agent stops. A dev agent keeps no state,
	// so it cannot remove them later.
	t.Cleanup(func() { a.stopJob(t, "connect") })
	t.Cleanup(func() { a.logSidecars(t, "connect") })
	ids := a.runningAllocs(t, "connect", 2)
	for _, c := range [...]struct{ group, task string }{
		{"server", "web"},
		{"server", "connect-proxy-e2e-web"},
		{"client", "sleep"},
		{"client", "connect-proxy-e2e-client"},
	} {
		checkNamespaces(t, ids[c.group], c.task)
	}
	return ids
}

// meshPage gets the page of the web server through the two sidecars.
func (a *agent) meshPage(t *testing.T, clientAlloc string) error {
	t.Helper()
	out, err := a.ronin(t, a.token, "alloc", "exec", "-task", "sleep", clientAlloc,
		"wget", "-q", "-T", "3", "-O", "-", "http://127.0.0.1:9090/index.html")
	if err != nil {
		return fmt.Errorf("wget: %w: %s", err, out)
	}
	if strings.TrimSpace(out) != "through-the-mesh" {
		return fmt.Errorf("wget returned %q", out)
	}
	return nil
}

// TestConnectE2E checks that Connect sidecars in automatic user namespaces
// join the network namespace of their group, and that traffic goes through
// the two sidecars.
func TestConnectE2E(t *testing.T) {
	image, cni := requireEnv(t, "RONIN_E2E_BUSYBOX"), requireEnv(t, "RONIN_E2E_CNI")
	startMiso(t, "")
	a := connectAgent(t, cni, "")
	ids := a.runConnectJob(t, image, "")
	waitFor(t, "page through the sidecars", func() error { return a.meshPage(t, ids["client"]) })
}

// misoLoginTTL is the MaxTokenTTL of the auth method of TestConnectACLE2E.
// It is the minimum of OpenMiso. The client refreshes a token 20 seconds
// before it expires (ADR-0051).
const misoLoginTTL = time.Minute

// TestConnectACLE2E runs the Connect job in the OpenMiso namespace team-a
// with the ACLs of OpenMiso on (ADR-0046). Each sidecar logs in with its
// workload identity. The default policy of the intentions is deny, so an
// intention must allow the traffic. Before the tokens expire, the client
// refreshes them. The tokens keep their secrets, so the sidecars do not
// restart (ADR-0051). A change of the intention then takes effect immediately,
// also on an open connection between the sidecars (ADR-0055).
func TestConnectACLE2E(t *testing.T) {
	image, cni := requireEnv(t, "RONIN_E2E_BUSYBOX"), requireEnv(t, "RONIN_E2E_CNI")
	dir := t.TempDir()
	management := uuid.Generate()
	tokenFile := filepath.Join(dir, "management")
	must.NoError(t, os.WriteFile(tokenFile, []byte(management), 0o600))
	config := filepath.Join(dir, "miso.json")
	must.NoError(t, os.WriteFile(config, fmt.Appendf(nil,
		`{"acl": {"enabled": true, "default_policy": "deny", "tokens": {"initial_management_file": %q}}}`, tokenFile), 0o600))
	startMiso(t, management, "-config="+config)
	a := connectAgent(t, cni, management)
	miso := configureMisoLogin(t, management, a.addr)

	ids := a.runConnectJob(t, image, `Miso: Namespace: "team-a"`)
	waitFor(t, "page through the sidecars", func() error { return a.meshPage(t, ids["client"]) })
	first, services := loginTokens(t, miso)
	must.MapLen(t, 2, first)
	must.MapLen(t, 2, services)

	// The refresh gives each token a later expiry. Each token keeps its
	// accessor.
	waitFor(t, "refresh of the tokens", func() error {
		sidecars, now := loginTokens(t, miso)
		return errors.Join(refreshed(first, sidecars), refreshed(services, now))
	})
	// The sidecars work after the first expiry, without a restart.
	time.Sleep(time.Until(lastExpiry(first)) + time.Second)
	for group, task := range map[string]string{"server": "connect-proxy-e2e-web", "client": "connect-proxy-e2e-client"} {
		alloc, _, err := a.client.Allocations().Info(ids[group], nil)
		must.NoError(t, err)
		state := alloc.TaskStates[task]
		must.NotNil(t, state)
		must.Eq(t, "running", state.State)
		must.Zero(t, state.Restarts, must.Sprintf("%s restarted", task))
	}
	waitFor(t, "page through the sidecars after the refresh", func() error { return a.meshPage(t, ids["client"]) })

	// The sidecars obey a change of the intention.
	setIntention(t, miso, misoapi.IntentionActionDeny)
	waitFor(t, "no page after the deny intention", func() error {
		if err := a.meshPage(t, ids["client"]); err == nil {
			return errors.New("the client got the page")
		}
		return nil
	})
	a.checkIntentionChanges(t, miso, ids["client"])

	// The client logs out the tokens of the sidecars and of the services when
	// the job stops.
	a.stopJob(t, "connect")
	waitFor(t, "logout of the sidecars and the services", func() error {
		if sidecars, services := loginTokens(t, miso); len(sidecars)+len(services) != 0 {
			return fmt.Errorf("%d sidecar tokens and %d service tokens stay", len(sidecars), len(services))
		}
		return nil
	})
}

// intentionCycles is the number of the deny and allow cycles of
// checkIntentionChanges. Without ADR-0055, Envoy closes the open connection at
// random, so one change can be fast by chance.
const intentionCycles = 3

// intentionLimit is the maximum time from the write of an intention to its
// effect on the traffic.
const intentionLimit = 10 * time.Second

// checkIntentionChanges changes the protocol of e2e-web to http and checks
// that each change of the intention takes effect in intentionLimit. With http,
// the client sidecar keeps its connection to the server sidecar open and uses
// it for the next request. With tcp, each request opens a new connection, so
// a tcp check cannot find a slow drain in Envoy (ADR-0055).
func (a *agent) checkIntentionChanges(t *testing.T, miso *misoapi.Client, clientAlloc string) {
	t.Helper()
	_, _, err := miso.ConfigEntries().Set(&misoapi.ServiceConfigEntry{
		Kind:      misoapi.ServiceDefaults,
		Name:      "e2e-web",
		Namespace: "team-a",
		Protocol:  "http",
	}, nil)
	must.NoError(t, err)
	// Only an HTTP listener answers a denied request with the status 403.
	denied := func() error {
		pageErr := a.meshPage(t, clientAlloc)
		if pageErr == nil {
			return errors.New("the client got the page")
		}
		if !strings.Contains(pageErr.Error(), "403") {
			return fmt.Errorf("no status 403: %w", pageErr)
		}
		return nil
	}
	allowed := func() error { return a.meshPage(t, clientAlloc) }
	waitFor(t, "status 403 with the protocol http", denied)
	setIntention(t, miso, misoapi.IntentionActionAllow)
	waitFor(t, "page with the protocol http", allowed)

	for cycle := range intentionCycles {
		setIntention(t, miso, misoapi.IntentionActionDeny)
		checkEffect(t, fmt.Sprintf("deny %d", cycle+1), denied)
		setIntention(t, miso, misoapi.IntentionActionAllow)
		checkEffect(t, fmt.Sprintf("allow %d", cycle+1), allowed)
	}
}

// checkEffect calls check until it gives no error, and logs the time. It
// records a failure when the time is more than intentionLimit. The test then
// continues, so the log shows the time of each change.
func checkEffect(t *testing.T, what string, check func() error) {
	t.Helper()
	start := time.Now()
	waitFor(t, what, check)
	elapsed := time.Since(start).Round(time.Millisecond)
	t.Logf("%s: in effect after %s", what, elapsed)
	if elapsed > intentionLimit {
		t.Errorf("%s: in effect after %s, more than %s", what, elapsed, intentionLimit)
	}
}

// configureMisoLogin makes the namespace team-a, the jwt auth method, the
// binding rule and the intention from e2e-client to e2e-web. The auth method
// uses the key set of the agent. It returns a client with the management
// token.
func configureMisoLogin(t *testing.T, management, agentAddr string) *misoapi.Client {
	t.Helper()
	conf := misoapi.DefaultConfig()
	conf.Address = "127.0.0.1:8500"
	conf.Token = management
	miso, err := misoapi.NewClient(conf)
	must.NoError(t, err)
	_, _, err = miso.Namespaces().Create(&misoapi.Namespace{Name: "team-a"}, nil)
	must.NoError(t, err)
	_, _, err = miso.ACL().AuthMethodCreate(&misoapi.ACLAuthMethod{
		Name:        "jwt-ronin",
		Type:        "jwt",
		MaxTokenTTL: misoLoginTTL,
		Config: map[string]any{
			"JWKSURL":          agentAddr + "/.well-known/jwks.json",
			"JWTSupportedAlgs": []string{"EdDSA"},
			"BoundAudiences":   []string{"openmiso"},
			"ClaimMappings":    map[string]string{"miso_service": "miso_service", "miso_namespace": "miso_namespace"},
		},
		NamespaceRules: []*misoapi.ACLAuthMethodNamespaceRule{{BindNamespace: "${value.miso_namespace}"}},
	}, nil)
	must.NoError(t, err)
	_, _, err = miso.ACL().BindingRuleCreate(&misoapi.ACLBindingRule{
		AuthMethod: "jwt-ronin",
		BindType:   misoapi.BindingRuleBindTypeService,
		BindName:   "${value.miso_service}",
	}, nil)
	must.NoError(t, err)
	setIntention(t, miso, misoapi.IntentionActionAllow)
	return miso
}

// setIntention sets the action of the intention from e2e-client to e2e-web.
func setIntention(t *testing.T, miso *misoapi.Client, action misoapi.IntentionAction) {
	t.Helper()
	_, _, err := miso.ConfigEntries().Set(&misoapi.ServiceIntentionsConfigEntry{
		Kind:      misoapi.ServiceIntentions,
		Name:      "e2e-web",
		Namespace: "team-a",
		Sources:   []*misoapi.SourceIntention{{Name: "e2e-client", Namespace: "team-a", Action: action}},
	}, nil)
	must.NoError(t, err)
}

// loginTokens returns each login token in team-a, by accessor ID. The first
// map has the tokens of the sidecars. The second map has the tokens of the
// services (ADR-0050): the client writes the name of the service in the
// metadata of such a token.
func loginTokens(t *testing.T, miso *misoapi.Client) (sidecars, services map[string]*misoapi.ACLTokenListEntry) {
	t.Helper()
	tokens, _, err := miso.ACL().TokenList(&misoapi.QueryOptions{Namespace: "team-a"})
	must.NoError(t, err)
	sidecars, services = map[string]*misoapi.ACLTokenListEntry{}, map[string]*misoapi.ACLTokenListEntry{}
	for _, token := range tokens {
		if token.AuthMethod != "jwt-ronin" {
			continue
		}
		must.Len(t, 1, token.ServiceIdentities)
		if loginMeta(t, token.Description)["service"] != "" {
			services[token.AccessorID] = token
		} else {
			sidecars[token.AccessorID] = token
		}
	}
	return sidecars, services
}

// refreshed tells why the tokens of now are not the tokens of before with a
// later expiry. It returns nil when they are.
func refreshed(before, now map[string]*misoapi.ACLTokenListEntry) error {
	if len(now) != len(before) {
		return fmt.Errorf("%d tokens in place of %d", len(now), len(before))
	}
	for accessor, token := range before {
		again, ok := now[accessor]
		switch {
		case !ok:
			return fmt.Errorf("token %s of %s is gone", accessor, token.ServiceIdentities[0].ServiceName)
		case token.ExpirationTime == nil || again.ExpirationTime == nil:
			return fmt.Errorf("token %s has no expiry", accessor)
		case !again.ExpirationTime.After(*token.ExpirationTime):
			return fmt.Errorf("token %s of %s has the old expiry", accessor, token.ServiceIdentities[0].ServiceName)
		}
	}
	return nil
}

// lastExpiry returns the last expiry of the tokens.
func lastExpiry(tokens map[string]*misoapi.ACLTokenListEntry) time.Time {
	var last time.Time
	for _, token := range tokens {
		if token.ExpirationTime != nil && token.ExpirationTime.After(last) {
			last = *token.ExpirationTime
		}
	}
	return last
}

// loginMeta returns the metadata that OpenMiso writes in the description of a
// login token, after the prefix "token created via login: ".
func loginMeta(t *testing.T, description string) map[string]string {
	t.Helper()
	_, encoded, found := strings.Cut(description, ": ")
	if !found {
		return nil
	}
	var meta map[string]string
	must.NoError(t, json.Unmarshal([]byte(encoded), &meta))
	return meta
}
