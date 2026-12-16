// SPDX-License-Identifier: MPL-2.0

//go:build podman_e2e

package smoke

// This file has the Connect check of ADR-0024 with OpenMiso (ADR-0040). The
// environment and the scripts are the same as for bridge_test.go. The miso
// command must be on PATH.

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/shoenig/test/must"
)

// connectJob has a web server and a client in two groups. Each group has its
// own network namespace. The web server listens only on the loopback address
// of its group, so the client can reach it only through the two sidecars.
const connectJob = `
Job: {
	ID: "connect"
	TaskGroups: [{
		Name: "server"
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
// gives the test its own network namespace, so the ports are free.
func startMiso(t *testing.T) {
	t.Helper()
	logFile, err := os.Create(filepath.Join(t.TempDir(), "miso.log"))
	must.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, "miso", "agent", "-dev")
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
	})
	waitFor(t, "OpenMiso leader", func() error {
		out, err := exec.CommandContext(t.Context(), "miso", "operator", "raft", "list-peers").CombinedOutput()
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

// TestConnectE2E checks that Connect sidecars in automatic user namespaces
// join the network namespace of their group, and that traffic goes through
// the two sidecars.
func TestConnectE2E(t *testing.T) {
	image, cni := requireEnv(t, "RONIN_E2E_BUSYBOX"), requireEnv(t, "RONIN_E2E_CNI")
	startMiso(t)
	label := ""
	if enforce, err := os.ReadFile("/sys/fs/selinux/enforce"); err == nil && strings.TrimSpace(string(enforce)) == "1" {
		label = "z"
	}
	a := startAgentWith(t, agentOptions{
		devFlag: "-dev-connect",
		config: fmt.Sprintf("Client: CNIPath: %q\nConsul: Addr: \"127.0.0.1:8500\"\nPlugins: [{Name: \"podman\", Config: volumes: {enabled: true, selinuxlabel: %q}}]",
			cni, label),
		driver: "podman",
	})

	out, err := a.ronin(t, a.token, "job", "run", "-detach", a.writeFile(t, "connect.cue", fmt.Sprintf(connectJob, image)))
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

	waitFor(t, "page through the sidecars", func() error {
		out, err := a.ronin(t, a.token, "alloc", "exec", "-task", "sleep", ids["client"],
			"wget", "-q", "-T", "3", "-O", "-", "http://127.0.0.1:9090/index.html")
		if err != nil {
			return fmt.Errorf("wget: %w: %s", err, out)
		}
		if strings.TrimSpace(out) != "through-the-mesh" {
			return fmt.Errorf("wget returned %q", out)
		}
		return nil
	})
}
