// SPDX-License-Identifier: MPL-2.0

//go:build podman_e2e

package smoke

// This file has the Connect check of ADR-0024. The normal test run does not
// build it. Use scripts/podman-e2e-prepare.sh, then run
// scripts/podman-e2e-run.sh as root.
//
// Environment:
//
//	RONIN_BIN          the ronin binary
//	RONIN_E2E_BUSYBOX  the busybox image in the storage of the Podman service
//	RONIN_E2E_CNI      the directory of the CNI plugins

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/infrashift/openronin/api"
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

// requireEnv returns the value of the environment variable name.
func requireEnv(t *testing.T, name string) string {
	t.Helper()
	v := os.Getenv(name)
	must.NotEq(t, "", v, must.Sprintf("set %s", name))
	return v
}

// startConsul starts a Consul dev agent on the default ports. The run script
// gives the test its own network namespace, so the ports are free.
func startConsul(t *testing.T) {
	t.Helper()
	logFile, err := os.Create(filepath.Join(t.TempDir(), "consul.log"))
	must.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, "consul", "agent", "-dev")
	cmd.Stdout, cmd.Stderr = logFile, logFile
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGINT) }
	cmd.WaitDelay = 20 * time.Second
	must.NoError(t, cmd.Start())
	t.Cleanup(func() {
		cancel()
		if werr := cmd.Wait(); werr != nil {
			t.Logf("consul stopped: %v", werr)
		}
		must.NoError(t, logFile.Close())
	})
	waitFor(t, "Consul leader", func() error {
		out, err := exec.CommandContext(t.Context(), "consul", "operator", "raft", "list-peers").CombinedOutput()
		if err != nil {
			return fmt.Errorf("%w: %s", err, out)
		}
		return nil
	})
}

// runningAllocs waits until the allocation of each group of the job runs,
// and returns the allocation ID of each group.
func (a *agent) runningAllocs(t *testing.T, jobID string, groups int) map[string]string {
	t.Helper()
	ids := map[string]string{}
	waitFor(t, "running allocations of "+jobID, func() error {
		allocs, _, err := a.client.Jobs().Allocations(jobID, false, nil)
		if err != nil {
			return err
		}
		states := make([]string, 0, len(allocs))
		clear(ids)
		for _, alloc := range allocs {
			switch alloc.ClientStatus {
			case api.AllocClientStatusRunning:
				ids[alloc.TaskGroup] = alloc.ID
			case api.AllocClientStatusFailed:
				t.Fatalf("allocation %s failed: %s", alloc.ID, describe(alloc))
			}
			states = append(states, alloc.TaskGroup+" "+alloc.ClientStatus+": "+describe(alloc))
		}
		if len(ids) != groups {
			return errors.New(strings.Join(states, "\n"))
		}
		return nil
	})
	return ids
}

// stopJob stops the job and waits until its allocations are complete.
func (a *agent) stopJob(t *testing.T, jobID string) {
	t.Helper()
	_, _, err := a.client.Jobs().Deregister(jobID, false, nil)
	must.NoError(t, err)
	waitFor(t, "end of "+jobID, func() error {
		allocs, _, err := a.client.Jobs().Allocations(jobID, false, nil)
		if err != nil {
			return err
		}
		for _, alloc := range allocs {
			if alloc.ClientStatus == api.AllocClientStatusRunning || alloc.ClientStatus == api.AllocClientStatusPending {
				return fmt.Errorf("allocation %s is %s", alloc.ID, alloc.ClientStatus)
			}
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

// containerPid returns the host process ID of a container.
func containerPid(t *testing.T, name string) int {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "podman", "--remote", "--url", "unix:///run/podman/podman.sock", //nolint:gosec // G204: the test gives the arguments.
		"inspect", "--format", "{{.State.Pid}}", name).CombinedOutput()
	must.NoError(t, err, must.Sprintf("podman inspect: %s", out))
	pid, err := strconv.Atoi(strings.TrimSpace(string(out)))
	must.NoError(t, err)
	must.Positive(t, pid, must.Sprintf("the container %s is not running", name))
	return pid
}

// checkNamespaces checks that a container is in the network namespace of its
// group, and that root in the container is not root on the host.
func checkNamespaces(t *testing.T, allocID, task string) {
	t.Helper()
	pid := containerPid(t, task+"-"+allocID)
	got, err := os.Stat(fmt.Sprintf("/proc/%d/ns/net", pid))
	must.NoError(t, err)
	want, err := os.Stat("/var/run/netns/" + allocID)
	must.NoError(t, err)
	must.True(t, os.SameFile(want, got), must.Sprintf("%s is not in the network namespace of its group", task))

	text, err := os.ReadFile(fmt.Sprintf("/proc/%d/uid_map", pid))
	must.NoError(t, err)
	f := strings.Fields(string(text))
	must.GreaterEq(t, 3, len(f), must.Sprintf("uid_map: %q", text))
	t.Logf("%s: process %d, uid_map %v", task, pid, f[:3])
	must.Eq(t, "0", f[0])
	must.NotEq(t, "0", f[1], must.Sprintf("root in %s is root on the host", task))
}

// TestConnectE2E checks that Connect sidecars in automatic user namespaces
// join the network namespace of their group, and that traffic goes through
// the two sidecars.
func TestConnectE2E(t *testing.T) {
	image, cni := requireEnv(t, "RONIN_E2E_BUSYBOX"), requireEnv(t, "RONIN_E2E_CNI")
	startConsul(t)
	label := ""
	if enforce, err := os.ReadFile("/sys/fs/selinux/enforce"); err == nil && strings.TrimSpace(string(enforce)) == "1" {
		label = "z"
	}
	a := startAgentWith(t, agentOptions{
		devFlag: "-dev-connect",
		config: fmt.Sprintf("Client: CNIPath: %q\nPlugins: [{Name: \"podman\", Config: volumes: {enabled: true, selinuxlabel: %q}}]",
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
