// SPDX-License-Identifier: MPL-2.0

package misotokens

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/shoenig/test/must"
	"github.com/shoenig/test/wait"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client/consul"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/infrashift/openronin/nomad/structs"
)

// fakeSigner signs each service, except the service reject.
type fakeSigner struct {
	lock   sync.Mutex
	reject string
	calls  [][]string
}

func (f *fakeSigner) Sign(services []string) (map[string]*structs.SignedWorkloadIdentity, error) {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.calls = append(f.calls, slices.Clone(services))
	out := map[string]*structs.SignedWorkloadIdentity{}
	for _, name := range services {
		if name == f.reject {
			return nil, &RejectedError{Service: name, Reason: structs.IdentityRejectServiceNotFound}
		}
		out[name] = &structs.SignedWorkloadIdentity{JWT: "jwt-" + name}
	}
	return out, nil
}

// managerTest is a manager with fake clients.
type managerTest struct {
	m       *Manager
	client  *consul.MockLoginClient
	signer  *fakeSigner
	file    string
	renewed chan struct{}
}

func newManagerTest(t *testing.T, ttl time.Duration, file string) *managerTest {
	t.Helper()
	mt := &managerTest{
		client:  consul.NewMockLoginClient(ttl),
		signer:  &fakeSigner{},
		file:    file,
		renewed: make(chan struct{}, 16),
	}
	mt.m = New(&Config{
		AllocID:   "a1",
		Signer:    mt.signer,
		Login:     mt.client,
		Logger:    testlog.Logger(t),
		StateFile: file,
		Listener:  mt,
	})
	mt.m.logoutDelay = 10 * time.Millisecond
	t.Cleanup(mt.m.Shutdown)
	return mt
}

// TokensRenewed tells the test about a new token.
func (mt *managerTest) TokensRenewed() {
	mt.renewed <- struct{}{}
}

func waitFor(t *testing.T, condition func() bool) {
	t.Helper()
	must.Wait(t, wait.InitialSuccess(wait.BoolFunc(condition), wait.Timeout(20*time.Second), wait.Gap(10*time.Millisecond)))
}

// TestManager_Tokens checks the login for each service, the logout of the
// token of a service that goes away, and Close.
func TestManager_Tokens(t *testing.T) {
	ci.Parallel(t)

	file := filepath.Join(t.TempDir(), "tokens.json")
	mt := newManagerTest(t, 0, file)
	got, err := mt.m.Tokens(t.Context(), []string{"web", "api"})
	must.NoError(t, err)
	must.MapLen(t, 2, got)
	must.Eq(t, []string{"jwt-web", "jwt-api"}, mt.client.JWTs())
	must.NotEq(t, got["web"], got["api"])

	// The same services keep their tokens.
	again, err := mt.m.Tokens(t.Context(), []string{"api", "web"})
	must.NoError(t, err)
	must.Eq(t, got, again)
	must.Len(t, 2, mt.client.JWTs())

	// Only the root of the agent can read the file.
	info, err := os.Stat(file)
	must.NoError(t, err)
	must.Eq(t, os.FileMode(stateFileMode), info.Mode().Perm())

	// A service that goes away loses its token.
	_, err = mt.m.Tokens(t.Context(), []string{"web"})
	must.NoError(t, err)
	must.Eq(t, []string{got["api"]}, mt.client.Logouts())

	mt.m.Close(t.Context())
	must.Eq(t, []string{got["api"], got["web"]}, mt.client.Logouts())
	_, err = os.Stat(file)
	must.ErrorIs(t, err, os.ErrNotExist)
	_, err = mt.m.Tokens(t.Context(), []string{"web"})
	must.ErrorContains(t, err, "closed")
}

// TestManager_Recover checks that a new manager reads the tokens of the file.
// So a restart of the agent does not log in again. Close deletes the tokens.
func TestManager_Recover(t *testing.T) {
	ci.Parallel(t)

	file := filepath.Join(t.TempDir(), "tokens.json")
	first := newManagerTest(t, time.Hour, file)
	got, err := first.m.Tokens(t.Context(), []string{"web"})
	must.NoError(t, err)
	first.m.Shutdown()

	second := newManagerTest(t, time.Hour, file)
	again, err := second.m.Tokens(t.Context(), []string{"web"})
	must.NoError(t, err)
	must.Eq(t, got, again)
	must.SliceEmpty(t, second.client.JWTs())

	second.m.Close(t.Context())
	must.Eq(t, []string{got["web"]}, second.client.Logouts())
}

// TestManager_Refresh checks that the manager refreshes a token before it
// expires (ADR-0051). The token keeps its secret, so the manager does not tell
// the caller and logs out nothing. The state file gets the new times.
func TestManager_Refresh(t *testing.T) {
	ci.Parallel(t)

	file := filepath.Join(t.TempDir(), "tokens.json")
	mt := newManagerTest(t, 1500*time.Millisecond, file)
	got, err := mt.m.Tokens(t.Context(), []string{"web"})
	must.NoError(t, err)
	mt.m.lock.Lock()
	before := mt.m.tokens["web"]
	mt.m.lock.Unlock()

	// Two refreshes take more time than the TTL of the first token.
	waitFor(t, func() bool { return len(mt.client.Refreshes()) >= 2 })
	now, err := mt.m.Tokens(t.Context(), []string{"web"})
	must.NoError(t, err)
	must.Eq(t, got, now)
	must.Len(t, 1, mt.client.JWTs())
	must.SliceEmpty(t, mt.client.Logouts())
	must.Zero(t, len(mt.renewed))

	again := New(&Config{Login: mt.client, Signer: mt.signer, StateFile: file, Logger: testlog.Logger(t)})
	defer again.Shutdown()
	must.True(t, again.tokens["web"].ExpiresAt.After(before.ExpiresAt))
}

// TestManager_RefreshAgain checks that the manager tries a refresh again
// after a recoverable error, and does not log in again.
func TestManager_RefreshAgain(t *testing.T) {
	ci.Parallel(t)

	mt := newManagerTest(t, 1500*time.Millisecond, "")
	mt.client.FailRefreshes(1, structs.NewRecoverableError(errors.New("try again"), true))
	got, err := mt.m.Tokens(t.Context(), []string{"web"})
	must.NoError(t, err)
	waitFor(t, func() bool { return len(mt.client.Refreshes()) >= 1 })
	must.Eq(t, []string{got["web"]}, mt.client.Refreshes()[:1])
	must.Len(t, 1, mt.client.JWTs())
}

// TestManager_Renew checks that the manager logs in again when OpenMiso
// refuses the refresh. It replaces the token, tells the caller, and then logs
// out the old token.
func TestManager_Renew(t *testing.T) {
	ci.Parallel(t)

	mt := newManagerTest(t, 1500*time.Millisecond, "")
	mt.client.FailRefreshes(100, consul.NewMockRefusal("no refresh"))
	got, err := mt.m.Tokens(t.Context(), []string{"web"})
	must.NoError(t, err)

	select {
	case <-mt.renewed:
	case <-time.After(10 * time.Second):
		t.Fatal("the manager did not replace the token")
	}
	now, err := mt.m.Tokens(t.Context(), []string{"web"})
	must.NoError(t, err)
	must.NotEq(t, got["web"], now["web"])
	waitFor(t, func() bool { return len(mt.client.Logouts()) >= 1 })
	must.Eq(t, got["web"], mt.client.Logouts()[0])
}

// TestManager_CloseDuringDelay checks that a stop during the logout delay
// also logs out the old token.
func TestManager_CloseDuringDelay(t *testing.T) {
	ci.Parallel(t)

	mt := newManagerTest(t, 1500*time.Millisecond, "")
	mt.client.FailRefreshes(100, consul.NewMockRefusal("no refresh"))
	mt.m.logoutDelay = time.Hour
	got, err := mt.m.Tokens(t.Context(), []string{"web"})
	must.NoError(t, err)
	select {
	case <-mt.renewed:
	case <-time.After(10 * time.Second):
		t.Fatal("the manager did not replace the token")
	}
	now := mt.m.secrets([]string{"web"})
	must.NotEq(t, got["web"], now["web"])

	mt.m.Close(t.Context())
	waitFor(t, func() bool { return len(mt.client.Logouts()) == 2 })
	must.SliceContainsAll(t, []string{got["web"], now["web"]}, mt.client.Logouts())
}

// TestManager_LoginErrors checks the errors of the login.
func TestManager_LoginErrors(t *testing.T) {
	ci.Parallel(t)

	// The manager tries again after a recoverable error.
	mt := newManagerTest(t, 0, "")
	mt.client.FailLogins(1, structs.NewRecoverableError(errors.New("try again"), true))
	_, err := mt.m.Tokens(t.Context(), []string{"web"})
	must.NoError(t, err)
	must.Len(t, 2, mt.client.JWTs())

	// A refusal of OpenMiso stops the tries.
	mt = newManagerTest(t, 0, "")
	mt.client.FailLogins(1, structs.NewRecoverableError(errors.New("refused"), false))
	_, err = mt.m.Tokens(t.Context(), []string{"web"})
	must.ErrorContains(t, err, "refused")
	must.Len(t, 1, mt.client.JWTs())

	// When the servers do not sign a service, no service gets a token.
	mt = newManagerTest(t, 0, "")
	mt.signer.reject = "api"
	_, err = mt.m.Tokens(t.Context(), []string{"web", "api"})
	must.ErrorContains(t, err, "did not sign")
	must.SliceEmpty(t, mt.client.JWTs())

	// The login timeout ends the tries.
	mt = newManagerTest(t, 0, "")
	mt.m.loginTimeout = 300 * time.Millisecond
	mt.client.FailLogins(100, structs.NewRecoverableError(errors.New("try again"), true))
	_, err = mt.m.Tokens(t.Context(), []string{"web"})
	must.ErrorContains(t, err, "try again")
}

// TestNewToken checks the time of the new login.
func TestNewToken(t *testing.T) {
	ci.Parallel(t)

	now := time.Now()
	must.Eq(t, token{Secret: "a"}, newToken(&consul.LoginToken{SecretID: "a"}, now))
	for ttl, margin := range map[time.Duration]time.Duration{
		3 * time.Hour:   time.Hour,
		720 * time.Hour: renewMargin,
	} {
		got := newToken(&consul.LoginToken{SecretID: "a", TTL: ttl}, now)
		must.Eq(t, now.Add(ttl), got.ExpiresAt)
		must.Eq(t, got.ExpiresAt.Add(-margin), got.RenewAt)
	}
}
