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
// It is the minimum of OpenMiso. The client logs in again 20 seconds before
// the token expires, and then restarts the sidecar.
const misoLoginTTL = time.Minute

// TestConnectACLE2E runs the Connect job in the OpenMiso namespace team-a
// with the ACLs of OpenMiso on (ADR-0046). Each sidecar logs in with its
// workload identity. The default policy of the intentions is deny, so an
// intention must allow the traffic. Before the token expires, the client
// logs in again and restarts the sidecar with the new token.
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

	// The new login replaces each token and restarts each sidecar.
	waitFor(t, "new tokens of the sidecars", func() error {
		now, _ := loginTokens(t, miso)
		for accessor := range now {
			if _, old := first[accessor]; old {
				return fmt.Errorf("token %s of %s stays", accessor, now[accessor])
			}
		}
		if len(now) != 2 {
			return fmt.Errorf("tokens: %v", now)
		}
		return nil
	})
	// The client logs out the old token when the restart starts. The server
	// gets the count of the restart a short time later.
	for group, task := range map[string]string{"server": "connect-proxy-e2e-web", "client": "connect-proxy-e2e-client"} {
		waitFor(t, "restart of "+task, func() error {
			alloc, _, err := a.client.Allocations().Info(ids[group], nil)
			if err != nil {
				return err
			}
			state := alloc.TaskStates[task]
			if state == nil || state.Restarts == 0 || state.State != "running" {
				return fmt.Errorf("%s: %+v", task, state)
			}
			return nil
		})
	}
	waitFor(t, "page through the sidecars after the new login", func() error { return a.meshPage(t, ids["client"]) })

	// The sidecars obey a change of the intention.
	setIntention(t, miso, misoapi.IntentionActionDeny)
	waitFor(t, "no page after the deny intention", func() error {
		if err := a.meshPage(t, ids["client"]); err == nil {
			return errors.New("the client got the page")
		}
		return nil
	})

	// The client logs out the tokens of the sidecars and of the services when
	// the job stops.
	a.stopJob(t, "connect")
	waitFor(t, "logout of the sidecars and the services", func() error {
		if sidecars, services := loginTokens(t, miso); len(sidecars)+len(services) != 0 {
			return fmt.Errorf("sidecar tokens: %v, service tokens: %v", sidecars, services)
		}
		return nil
	})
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

// loginTokens returns the service of each login token in team-a, by accessor
// ID. The first map has the tokens of the sidecars. The second map has the
// tokens of the services (ADR-0050): the client writes the name of the service
// in the metadata of such a token.
func loginTokens(t *testing.T, miso *misoapi.Client) (sidecars, services map[string]string) {
	t.Helper()
	tokens, _, err := miso.ACL().TokenList(&misoapi.QueryOptions{Namespace: "team-a"})
	must.NoError(t, err)
	sidecars, services = map[string]string{}, map[string]string{}
	for _, token := range tokens {
		if token.AuthMethod != "jwt-ronin" {
			continue
		}
		must.Len(t, 1, token.ServiceIdentities)
		name := token.ServiceIdentities[0].ServiceName
		if loginMeta(t, token.Description)["service"] != "" {
			services[token.AccessorID] = name
		} else {
			sidecars[token.AccessorID] = name
		}
	}
	return sidecars, services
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
