// SPDX-License-Identifier: MPL-2.0

package taskrunner

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/shoenig/test/must"
	"github.com/shoenig/test/wait"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client/allocdir"
	"github.com/infrashift/openronin/client/allocrunner/interfaces"
	"github.com/infrashift/openronin/client/config"
	"github.com/infrashift/openronin/client/taskenv"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
)

// fakeIdentityRPC signs each named identity with a token that names the
// call. It rejects the identity with the name reject.
type fakeIdentityRPC struct {
	lock   sync.Mutex
	calls  int
	ttl    time.Duration
	reject string
	nodeID string
}

func (f *fakeIdentityRPC) RPC(method string, args, reply any) error {
	f.lock.Lock()
	defer f.lock.Unlock()
	req, ok := args.(*structs.IdentitySignRequest)
	resp, ok2 := reply.(*structs.IdentitySignResponse)
	if method != "Node.SignIdentities" || !ok || !ok2 {
		return errors.New("unexpected RPC " + method)
	}
	f.calls++
	f.nodeID = req.NodeID
	for _, r := range req.Identities {
		if r.IdentityName == f.reject {
			resp.Rejections = append(resp.Rejections, &structs.WorkloadIdentityRejection{WorkloadIdentityRequest: r, Reason: "no"})
			continue
		}
		resp.Signed = append(resp.Signed, &structs.SignedWorkloadIdentity{
			WorkloadIdentityRequest: r,
			JWT:                     fmt.Sprintf("%s-%d", r.IdentityName, f.calls),
			Expiration:              time.Now().Add(f.ttl),
		})
	}
	return nil
}

func (f *fakeIdentityRPC) callCount() int {
	f.lock.Lock()
	defer f.lock.Unlock()
	return f.calls
}

// testNamedIdentityHook returns an identity hook for a task with the named
// identities, and a directory for the token files.
func testNamedIdentityHook(t *testing.T, rpc config.RPCer, ids []*structs.WorkloadIdentity) (*identityHook, *TaskRunner, string) {
	t.Helper()
	alloc := mock.Alloc()
	task := alloc.Job.TaskGroups[0].Tasks[0]
	task.Identities = ids
	node := mock.Node()
	tr := &TaskRunner{
		alloc:        alloc,
		allocID:      alloc.ID,
		task:         task,
		taskName:     task.Name,
		clientConfig: &config.Config{Node: node, Region: "global"},
		envBuilder:   taskenv.NewBuilder(node, alloc, task, "global"),
		rpcClient:    rpc,
		shutdownCtx:  t.Context(),
	}
	return newIdentityHook(tr, testlog.Logger(t)), tr, t.TempDir()
}

// TestIdentityHook_NamedIdentities checks that the hook writes the token
// files, sets the environment and renews the tokens (ADR-0038).
func TestIdentityHook_NamedIdentities(t *testing.T) {
	ci.Parallel(t)

	rpc := &fakeIdentityRPC{ttl: 600 * time.Millisecond}
	ids := []*structs.WorkloadIdentity{
		{Name: "bao", Audience: []string{"openbao"}, File: true, TTL: 600 * time.Millisecond},
		{Name: "other", Audience: []string{"x"}, Env: true, TTL: time.Hour},
	}
	hook, tr, dir := testNamedIdentityHook(t, rpc, ids)
	req := &interfaces.TaskPrestartRequest{TaskDir: &allocdir.TaskDir{SecretsDir: dir}}
	must.NoError(t, hook.Prestart(t.Context(), req, &interfaces.TaskPrestartResponse{}))
	t.Cleanup(hook.Shutdown)

	must.Eq(t, tr.clientConfig.Node.ID, rpc.nodeID)
	body, err := os.ReadFile(namedIdentityPath(dir, "bao"))
	must.NoError(t, err)
	must.Eq(t, "bao-1", string(body))
	_, err = os.Stat(namedIdentityPath(dir, "other"))
	must.True(t, os.IsNotExist(err))

	env := tr.envBuilder.Build().Map()
	must.Eq(t, "other-1", env[taskenv.WorkloadToken+"_other"])
	_, ok := env[taskenv.WorkloadToken+"_bao"]
	must.False(t, ok)
	must.Eq(t, "bao-1", hook.namedToken("bao"))

	// The token of bao expires first. One third of its TTL before the
	// expiry, the hook gets new tokens and writes the file again.
	must.Wait(t, wait.InitialSuccess(wait.BoolFunc(func() bool {
		got, readErr := os.ReadFile(namedIdentityPath(dir, "bao"))
		return readErr == nil && string(got) != "bao-1"
	}), wait.Timeout(5*time.Second), wait.Gap(50*time.Millisecond)))

	// After Stop, the hook does not renew the tokens.
	must.NoError(t, hook.Stop(t.Context(), nil, nil))
	calls := rpc.callCount()
	time.Sleep(time.Second)
	must.Eq(t, calls, rpc.callCount())
}

// TestIdentityHook_NamedRejected checks that a refused identity fails the prestart
// without another try.
func TestIdentityHook_NamedRejected(t *testing.T) {
	ci.Parallel(t)

	rpc := &fakeIdentityRPC{ttl: time.Hour, reject: "bao"}
	ids := []*structs.WorkloadIdentity{{Name: "bao", Audience: []string{"openbao"}, TTL: time.Hour}}
	hook, _, dir := testNamedIdentityHook(t, rpc, ids)
	req := &interfaces.TaskPrestartRequest{TaskDir: &allocdir.TaskDir{SecretsDir: dir}}
	err := hook.Prestart(t.Context(), req, &interfaces.TaskPrestartResponse{})
	must.ErrorContains(t, err, `did not sign identity "bao"`)
	must.Eq(t, 1, rpc.callCount())

	noRPC, _, _ := testNamedIdentityHook(t, nil, ids)
	err = noRPC.Prestart(t.Context(), req, &interfaces.TaskPrestartResponse{})
	must.ErrorContains(t, err, "no server connection")
}

// TestNextIdentityRenewal checks the time of the next renewal.
func TestNextIdentityRenewal(t *testing.T) {
	ci.Parallel(t)

	now := time.Now()
	ids := []*structs.WorkloadIdentity{{Name: "a", TTL: 3 * time.Hour}, {Name: "b", TTL: 30 * time.Minute}}
	tokens := map[string]*structs.SignedWorkloadIdentity{
		"a": {Expiration: now.Add(3 * time.Hour)},
		"b": {Expiration: now.Add(30 * time.Minute)},
	}
	must.Eq(t, 20*time.Minute, nextIdentityRenewal(ids, tokens, now))
	must.Eq(t, 0, nextIdentityRenewal(ids, tokens, now.Add(time.Hour)))
	delete(tokens, "a")
	must.Eq(t, 0, nextIdentityRenewal(ids, tokens, now))
}
