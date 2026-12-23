// SPDX-License-Identifier: MPL-2.0

//go:build podman_e2e

package smoke

// This file has the bridge network check of ADR-0024. The normal test run does not
// build it. Use scripts/podman-e2e-prepare.sh, then run
// scripts/podman-e2e-run.sh as root.
//
// Environment:
//
//	RONIN_BIN          the ronin binary
//	RONIN_E2E_BUSYBOX  the busybox image in the storage of the Podman service
//	RONIN_E2E_CNI      the directory of the CNI plugins

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"github.com/infrashift/openronin/api"
	"github.com/shoenig/test/must"
)

// bridgeJob has a web server and a client in one group with a bridge network.
// The web server listens only on the loopback address. So the client can reach
// it only in the same network namespace.
const bridgeJob = `
Job: {
	ID: "bridge"
	TaskGroups: [{
		Name: "group"
		Networks: [{Mode: "bridge"}]
		Tasks: [{
			Name:   "web"
			Driver: "podman"
			Config: {
				image:   %[1]q
				command: "sh"
				args: ["-c", "echo same-namespace > /local/index.html && exec httpd -f -p 127.0.0.1:8080 -h /local"]
			}
		}, {
			Name:   "client"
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

// runningAllocs waits until each task of the allocation of each group of the
// job runs, and returns the allocation ID of each group. The status of an
// allocation changes when its first task runs. A sidecar starts before the
// other tasks, so the status alone is not enough.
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
				if allTasksRun(alloc) {
					ids[alloc.TaskGroup] = alloc.ID
				}
			case api.AllocClientStatusFailed:
				t.Fatalf("allocation %s failed: %s", alloc.ID, describe(alloc))
			}
			states = append(states, alloc.TaskGroup+" "+alloc.ClientStatus+": "+describe(alloc))
		}
		if len(ids) != groups {
			return errors.New(strings.Join(append(states, a.placementFailures(jobID)...), "\n"))
		}
		return nil
	})
	return ids
}

// allTasksRun returns true when each task of the allocation runs.
func allTasksRun(alloc *api.AllocationListStub) bool {
	for _, state := range alloc.TaskStates {
		if state.State != "running" {
			return false
		}
	}
	return len(alloc.TaskStates) > 0
}

// placementFailures returns the reasons why the scheduler did not place the
// allocations of a job.
func (a *agent) placementFailures(jobID string) []string {
	evals, _, err := a.client.Jobs().Evaluations(jobID, nil)
	if err != nil {
		return []string{err.Error()}
	}
	var reasons []string
	for _, eval := range evals {
		for group, m := range eval.FailedTGAllocs {
			reasons = append(reasons, fmt.Sprintf("group %s has no place: constraints %v, resources %v, classes %v",
				group, m.ConstraintFiltered, m.DimensionExhausted, m.ClassFiltered))
		}
	}
	return reasons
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

// TestBridgeE2E checks that Podman tasks in automatic user namespaces join the
// network namespace of their group (ADR-0024).
func TestBridgeE2E(t *testing.T) {
	image, cni := requireEnv(t, "RONIN_E2E_BUSYBOX"), requireEnv(t, "RONIN_E2E_CNI")
	label := ""
	if enforce, err := os.ReadFile("/sys/fs/selinux/enforce"); err == nil && strings.TrimSpace(string(enforce)) == "1" {
		label = "z"
	}
	a := startAgentWith(t, agentOptions{
		devFlag: "-dev",
		config: fmt.Sprintf("Client: CNIPath: %q\nPlugins: [{Name: \"podman\", Config: volumes: {enabled: true, selinuxlabel: %q}}]",
			cni, label),
		driver: "podman",
	})

	out, err := a.ronin(t, a.token, "job", "run", "-detach", a.writeFile(t, "bridge.cue", fmt.Sprintf(bridgeJob, image)))
	must.NoError(t, err, must.Sprint(out))
	// Stop the containers before the agent stops. A dev agent keeps no state,
	// so it cannot remove them later.
	t.Cleanup(func() { a.stopJob(t, "bridge") })
	allocID := a.runningAllocs(t, "bridge", 1)["group"]
	for _, task := range [...]string{"web", "client"} {
		checkNamespaces(t, allocID, task)
	}

	waitFor(t, "page of the web task", func() error {
		out, err := a.ronin(t, a.token, "alloc", "exec", "-task", "client", allocID,
			"wget", "-q", "-T", "3", "-O", "-", "http://127.0.0.1:8080/index.html")
		if err != nil {
			return fmt.Errorf("wget: %w: %s", err, out)
		}
		if strings.TrimSpace(out) != "same-namespace" {
			return fmt.Errorf("wget returned %q", out)
		}
		return nil
	})
}
