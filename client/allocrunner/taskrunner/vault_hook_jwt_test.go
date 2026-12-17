// SPDX-License-Identifier: MPL-2.0

package taskrunner

import (
	"errors"
	"testing"
	"time"

	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client/config"
	"github.com/infrashift/openronin/client/vaultclient"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
)

// TestVaultHook_DeriveOnceJWT checks that a task with the identity
// vault_default logs in to Vault with a new JWT each time (ADR-0038).
func TestVaultHook_DeriveOnceJWT(t *testing.T) {
	ci.Parallel(t)

	alloc := mock.Alloc()
	rpc := &fakeIdentityRPC{ttl: time.Hour}
	signer := newIdentitySigner(rpc, &config.Config{Node: mock.Node(), Region: "global"}, alloc.ID, "web")
	client := vaultclient.NewMockVaultClient()
	hook := newVaultHook(&vaultHookConfig{
		vaultBlock: &structs.Vault{Role: "web-role"},
		client:     client,
		logger:     testlog.Logger(t),
		alloc:      alloc,
		task:       "web",
		identities: signer,
	})
	t.Cleanup(hook.Shutdown)

	token, err := hook.deriveOnce()
	must.NoError(t, err)
	must.Eq(t, "web-role:vault_default-1", token)
	token, err = hook.deriveOnce()
	must.NoError(t, err)
	must.Eq(t, "web-role:vault_default-2", token)
	must.Eq(t, []string{"vault_default-1", "vault_default-2"}, client.Logins())

	// A 4xx error of Vault is not recoverable.
	client.SetLoginError(structs.NewRecoverableError(errors.New("role not found"), false))
	_, err = hook.deriveOnce()
	must.False(t, structs.IsRecoverable(err))

	// When the servers do not sign the identity, another try does not help.
	rpc.reject = structs.WorkloadIdentityVaultName
	_, err = hook.deriveOnce()
	must.ErrorContains(t, err, "did not sign")
	must.False(t, structs.IsRecoverable(err))
}

// TestVaultHook_DeriveOnceNoIdentity checks that a task without the
// identity vault_default gets no token, and that the error fails the task
// (ADR-0039).
func TestVaultHook_DeriveOnceNoIdentity(t *testing.T) {
	ci.Parallel(t)

	alloc := mock.Alloc()
	client := vaultclient.NewMockVaultClient()
	hook := newVaultHook(&vaultHookConfig{
		vaultBlock: &structs.Vault{Role: "web"},
		client:     client,
		logger:     testlog.Logger(t),
		alloc:      alloc,
		task:       "web",
	})
	t.Cleanup(hook.Shutdown)

	token, err := hook.deriveOnce()
	must.ErrorContains(t, err, "no identity vault_default")
	must.False(t, structs.IsRecoverable(err))
	must.Eq(t, "", token)
	must.SliceEmpty(t, client.Logins())
}

// TestTaskRunner_IdentitySourceFor checks that only a task with the named
// identity gets a signer.
func TestTaskRunner_IdentitySourceFor(t *testing.T) {
	ci.Parallel(t)

	alloc := mock.Alloc()
	task := alloc.Job.TaskGroups[0].Tasks[0]
	tr := &TaskRunner{
		task: task, allocID: alloc.ID, taskName: task.Name,
		clientConfig: &config.Config{Node: mock.Node(), Region: "global"},
		rpcClient:    &fakeIdentityRPC{},
	}
	must.Nil(t, tr.identitySourceFor(structs.WorkloadIdentityVaultName))
	task.Identities = []*structs.WorkloadIdentity{{Name: structs.WorkloadIdentityVaultName, Audience: []string{"a"}, TTL: time.Hour}}
	must.NotNil(t, tr.identitySourceFor(structs.WorkloadIdentityVaultName))
	tr.rpcClient = nil
	must.Nil(t, tr.identitySourceFor(structs.WorkloadIdentityVaultName))
}
