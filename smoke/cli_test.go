// SPDX-License-Identifier: MPL-2.0

package smoke

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/infrashift/openronin/api"
	"github.com/shoenig/test/must"
)

// TestSmoke_CLI applies CUE files with the CLI: an ACL policy (ADR-0034), a
// namespace and a node pool (ADR-0035), and a job (ADR-0032). The job uses
// ${...} values in its task config (ADR-0033). A token with the read policy
// can read the job but cannot run a job.
func TestSmoke_CLI(t *testing.T) {
	requireSmoke(t)
	a := startAgent(t)

	out, err := a.ronin(t, a.token, "acl", "policy", "apply", "readers", a.writeFile(t, "readers.cue", `
namespace: default: policy: "read"
node: policy: "read"
`))
	must.NoError(t, err, must.Sprint(out))
	policy, _, err := a.client.ACLPolicies().Info("readers", nil)
	must.NoError(t, err)
	must.EqJSON(t, `{"namespace":{"default":{"policy":"read"}},"node":{"policy":"read"}}`, policy.Rules)

	out, err = a.ronin(t, a.token, "namespace", "apply", a.writeFile(t, "ns.cue", `
Namespace: {
	Name:        "smoke"
	Description: "smoke test"
}`))
	must.NoError(t, err, must.Sprint(out))
	ns, _, err := a.client.Namespaces().Info("smoke", nil)
	must.NoError(t, err)
	must.Eq(t, "smoke test", ns.Description)

	out, err = a.ronin(t, a.token, "node", "pool", "apply", a.writeFile(t, "pool.cue", `NodePool: Name: "smoke-pool"`))
	must.NoError(t, err, must.Sprint(out))
	_, _, err = a.client.NodePools().Info("smoke-pool", nil)
	must.NoError(t, err)

	jobFile := a.writeFile(t, "job.cue", `
Job: {
	ID:   "smoke"
	Type: "batch"
	Meta: greeting: *"hello" | string @tag(greeting)
	TaskGroups: [{
		Name: "g"
		RestartPolicy: {Attempts: 0, Mode: "fail"}
		ReschedulePolicy: {Attempts: 0, Unlimited: false}
		Tasks: [{
			Name:   "echo"
			Driver: "raw_exec"
			Config: {
				command: "/bin/sh"
				args: ["-c", "echo ${RONIN_META_greeting} job=${RONIN_JOB_NAME} kernel=${attr.kernel.name}"]
			}
		}]
	}]
}`)
	out, err = a.ronin(t, a.token, "job", "run", "-detach", "-t", "greeting=smoke", jobFile)
	must.NoError(t, err, must.Sprint(out))
	allocID := a.waitAllocComplete(t, "smoke")
	out, err = a.ronin(t, a.token, "alloc", "logs", allocID, "echo")
	must.NoError(t, err, must.Sprint(out))
	must.Eq(t, "smoke job=smoke kernel=linux\n", out)

	reader, _, err := a.client.ACLTokens().Create(&api.ACLToken{Name: "reader", Type: "client", Policies: []string{"readers"}}, nil)
	must.NoError(t, err)
	out, err = a.ronin(t, reader.SecretID, "job", "status", "smoke")
	must.NoError(t, err, must.Sprint(out))
	out, err = a.ronin(t, reader.SecretID, "job", "run", "-detach", jobFile)
	must.Error(t, err)
	must.StrContains(t, out, "Permission denied")
}

// waitAllocComplete waits until the first allocation of the job completes,
// and returns its ID.
func (a *agent) waitAllocComplete(t *testing.T, jobID string) string {
	t.Helper()
	var id string
	waitFor(t, "complete allocation of "+jobID, func() error {
		allocs, _, err := a.client.Jobs().Allocations(jobID, false, nil)
		if err != nil {
			return err
		}
		if len(allocs) == 0 {
			return errors.New("no allocation")
		}
		id = allocs[0].ID
		switch allocs[0].ClientStatus {
		case "complete":
			return nil
		case "failed", "lost":
			t.Fatalf("allocation %s is %s: %s", id, allocs[0].ClientStatus, describe(allocs[0]))
		}
		return fmt.Errorf("allocation %s is %s", id, allocs[0].ClientStatus)
	})
	return id
}

// describe returns the events of each task of the allocation.
func describe(a *api.AllocationListStub) string {
	var b strings.Builder
	for name, st := range a.TaskStates {
		for _, e := range st.Events {
			fmt.Fprintf(&b, "%s: %s %s; ", name, e.Type, e.DisplayMessage)
		}
	}
	return b.String()
}
