// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package taskrunner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/shoenig/test/must"
	"github.com/shoenig/test/wait"
	"golang.org/x/sys/unix"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client/allocdir"
	"github.com/infrashift/openronin/client/allocrunner/interfaces"
	ti "github.com/infrashift/openronin/client/allocrunner/taskrunner/interfaces"
	"github.com/infrashift/openronin/client/config"
	consulapi "github.com/infrashift/openronin/client/consul"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
)

var (
	_ interfaces.TaskPrestartHook = (*sidsHook)(nil)
	_ interfaces.TaskStopHook     = (*sidsHook)(nil)
	_ interfaces.ShutdownHook     = (*sidsHook)(nil)
	_ interfaces.TaskPrestartHook = (*tokenReaderHook)(nil)
)

// fakeLifecycle counts the calls of a hook. The function onRestart, if not
// nil, gives the result of a restart.
type fakeLifecycle struct {
	lock      sync.Mutex
	running   bool
	kills     []string
	restarts  int
	resets    int
	tokens    []string
	onRestart func() error
}

func (f *fakeLifecycle) updatedMisoToken(token string) {
	f.lock.Lock()
	defer f.lock.Unlock()
	if len(f.tokens) == 0 || f.tokens[len(f.tokens)-1] != token {
		f.tokens = append(f.tokens, token)
	}
}

func (f *fakeLifecycle) updatedTokens() []string {
	f.lock.Lock()
	defer f.lock.Unlock()
	return append([]string(nil), f.tokens...)
}

func (f *fakeLifecycle) Restart(context.Context, *structs.TaskEvent, bool) error {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.restarts++
	if f.onRestart != nil {
		return f.onRestart()
	}
	return nil
}

func (f *fakeLifecycle) Signal(*structs.TaskEvent, string) error { return nil }

func (f *fakeLifecycle) Kill(_ context.Context, event *structs.TaskEvent) error {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.kills = append(f.kills, event.DisplayMessage)
	return nil
}

func (f *fakeLifecycle) IsRunning() bool {
	f.lock.Lock()
	defer f.lock.Unlock()
	return f.running
}

func (f *fakeLifecycle) resetConnectHooks() error {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.resets++
	return nil
}

func (f *fakeLifecycle) restartCount() int {
	f.lock.Lock()
	defer f.lock.Unlock()
	return f.restarts
}

// sidsTest is a hook of a Connect sidecar with fake clients.
type sidsTest struct {
	hook      *sidsHook
	client    *consulapi.MockLoginClient
	rpc       *fakeIdentityRPC
	lifecycle *fakeLifecycle
	secrets   string
}

// newSIDSTest returns a hook of a Connect sidecar whose tokens have the TTL.
// The hook uses the secrets directory.
func newSIDSTest(t *testing.T, ttl time.Duration, secrets string) *sidsTest {
	t.Helper()
	name := structs.ConnectProxyPrefix + "-web"
	return newTokenHookTest(t, ttl, secrets, &structs.Task{Name: name, Kind: structs.NewTaskKind(structs.ConnectProxyPrefix, "web")})
}

// newTokenHookTest returns a hook of the task whose tokens have the TTL. The
// hook uses the secrets directory.
func newTokenHookTest(t *testing.T, ttl time.Duration, secrets string, task *structs.Task) *sidsTest {
	t.Helper()
	s := &sidsTest{
		client:    consulapi.NewMockLoginClient(ttl),
		rpc:       &fakeIdentityRPC{ttl: time.Hour},
		lifecycle: &fakeLifecycle{},
		secrets:   secrets,
	}
	s.hook = newSIDSHook(sidsHookConfig{
		allocID:    "a1",
		task:       task,
		client:     s.client,
		identities: newIdentitySigner(s.rpc, &config.Config{Node: mock.Node(), Region: "global"}, "a1", task.Name),
		lifecycle:  s.lifecycle,
		resetter:   s.lifecycle,
		updater:    s.lifecycle,
		logger:     testlog.Logger(t),
	})
	t.Cleanup(s.hook.Shutdown)
	return s
}

// prestart runs Prestart with the state of the hook, and returns the new
// state.
func (s *sidsTest) prestart(t *testing.T, state map[string]string) (map[string]string, error) {
	t.Helper()
	req := &interfaces.TaskPrestartRequest{TaskDir: &allocdir.TaskDir{SecretsDir: s.secrets}, PreviousState: state}
	resp := &interfaces.TaskPrestartResponse{}
	err := s.hook.Prestart(t.Context(), req, resp)
	must.False(t, resp.Done)
	return resp.State, err
}

func (s *sidsTest) stop(t *testing.T, ctx context.Context) {
	t.Helper()
	req := &interfaces.TaskStopRequest{TaskDir: &allocdir.TaskDir{SecretsDir: s.secrets}}
	must.NoError(t, s.hook.Stop(ctx, req, &interfaces.TaskStopResponse{}))
}

// readSIToken returns the token in the secrets directory, or "".
func readSIToken(t *testing.T, secrets string) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Clean(filepath.Join(secrets, sidsTokenFile)))
	if !errors.Is(err, os.ErrNotExist) {
		must.NoError(t, err)
	}
	return string(body)
}

// waitFor waits until the condition is true.
func waitFor(t *testing.T, condition func() bool) {
	t.Helper()
	must.Wait(t, wait.InitialSuccess(wait.BoolFunc(condition), wait.Timeout(20*time.Second), wait.Gap(10*time.Millisecond)))
}

// TestSIDSHook_LoginLogout checks that the hook logs in one time with the
// identity miso_default, and logs out when the task stops.
func TestSIDSHook_LoginLogout(t *testing.T) {
	ci.Parallel(t)

	s := newSIDSTest(t, 0, t.TempDir())
	state, err := s.prestart(t, nil)
	must.NoError(t, err)
	must.MapEmpty(t, state)
	must.Eq(t, []string{"miso_default-1"}, s.client.JWTs())
	token := readSIToken(t, s.secrets)
	must.Eq(t, s.client.Tokens(), []string{token})

	// The next start uses the same token.
	_, err = s.prestart(t, state)
	must.NoError(t, err)
	must.Len(t, 1, s.client.JWTs())

	// The context of a killed task ended. The hook logs out in each
	// case, and only one time.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	s.stop(t, ctx)
	s.stop(t, ctx)
	must.Eq(t, []string{token}, s.client.Logouts())
	must.Eq(t, "", readSIToken(t, s.secrets))
}

// TestSIDSHook_Recover checks the hook after a restart of the agent.
func TestSIDSHook_Recover(t *testing.T) {
	ci.Parallel(t)

	first := newSIDSTest(t, time.Hour, t.TempDir())
	state, err := first.prestart(t, nil)
	must.NoError(t, err)
	must.MapLen(t, 2, state)
	token := readSIToken(t, first.secrets)
	first.hook.Shutdown()
	must.SliceEmpty(t, first.client.Logouts())

	// The new hook uses the token of the file, with the same times.
	second := newSIDSTest(t, time.Hour, first.secrets)
	second.lifecycle.running = true
	again, err := second.prestart(t, state)
	must.NoError(t, err)
	must.Eq(t, state, again)
	must.SliceEmpty(t, second.client.JWTs())
	must.Eq(t, token, second.hook.current.secret)

	// A stop without a start also deletes the token of the file.
	third := newSIDSTest(t, time.Hour, first.secrets)
	third.stop(t, t.Context())
	must.Eq(t, []string{token}, third.client.Logouts())
}

// TestSIDSHook_RecoverExpired checks a token that expired while the agent did
// not run. A task that does not run gets a new token before its start. The
// renewal replaces the token of a task that runs.
func TestSIDSHook_RecoverExpired(t *testing.T) {
	ci.Parallel(t)

	old := time.Now().Add(-time.Minute)
	state := siToken{secret: "old", renewAt: old, expiresAt: old}.state()
	for _, running := range []bool{false, true} {
		s := newSIDSTest(t, time.Hour, t.TempDir())
		s.lifecycle.running = running
		must.NoError(t, writeSIToken(s.secrets, "old"))
		_, err := s.prestart(t, state)
		must.NoError(t, err)
		if running {
			waitFor(t, func() bool { return s.lifecycle.restartCount() == 1 })
		}
		waitFor(t, func() bool { return len(s.client.Tokens()) == 1 })
		must.Eq(t, s.client.Tokens()[0], readSIToken(t, s.secrets))
		must.Eq(t, running, s.lifecycle.restartCount() == 1)
	}

	// The hook does not use a file with a state that it cannot read.
	s := newSIDSTest(t, time.Hour, t.TempDir())
	must.NoError(t, writeSIToken(s.secrets, "old"))
	_, err := s.prestart(t, map[string]string{sidsStateExpiry: "no time"})
	must.ErrorContains(t, err, "failed to recover the times")
}

// TestSIDSHook_RecoverRefresh checks a token whose times in the state are
// older than its last refresh. Before the start, the hook refreshes the token,
// and does not log in again (ADR-0051).
func TestSIDSHook_RecoverRefresh(t *testing.T) {
	ci.Parallel(t)

	first := newSIDSTest(t, time.Hour, t.TempDir())
	_, err := first.prestart(t, nil)
	must.NoError(t, err)
	token := readSIToken(t, first.secrets)
	first.hook.Shutdown()

	old := time.Now().Add(-time.Minute)
	second := newSIDSTest(t, time.Hour, first.secrets)
	second.client, second.hook.client = first.client, first.client
	state, err := second.prestart(t, siToken{secret: token, renewAt: old, expiresAt: old}.state())
	must.NoError(t, err)
	must.Eq(t, []string{token}, first.client.Tokens())
	must.Eq(t, []string{token}, first.client.Refreshes())
	must.Eq(t, token, readSIToken(t, first.secrets))
	expiry, err := time.Parse(time.RFC3339Nano, state[sidsStateExpiry])
	must.NoError(t, err)
	must.True(t, expiry.After(time.Now()))
	must.Zero(t, second.lifecycle.resets)
}

// TestSIDSHook_Refresh checks that the hook refreshes the token of a Connect
// task before it expires (ADR-0051). The token keeps its secret, so the task
// does not restart, and the hook logs out nothing.
func TestSIDSHook_Refresh(t *testing.T) {
	ci.Parallel(t)

	s := newSIDSTest(t, 1500*time.Millisecond, t.TempDir())
	_, err := s.prestart(t, nil)
	must.NoError(t, err)
	token := readSIToken(t, s.secrets)
	first := s.hook.current

	// Two refreshes take more time than the TTL of the first token.
	waitFor(t, func() bool { return len(s.client.Refreshes()) >= 2 })
	must.Eq(t, []string{token}, s.client.Tokens())
	must.Eq(t, token, readSIToken(t, s.secrets))
	must.SliceEmpty(t, s.client.Logouts())
	must.Zero(t, s.lifecycle.restartCount())
	must.Eq(t, 1, s.lifecycle.resets)
	s.hook.lock.Lock()
	current := s.hook.current
	s.hook.lock.Unlock()
	must.Eq(t, token, current.secret)
	must.True(t, current.expiresAt.After(first.expiresAt))
}

// TestSIDSHook_Renew checks that the hook logs in again when OpenMiso refuses
// the refresh. It replaces the token, restarts the task, and then deletes the
// old token.
func TestSIDSHook_Renew(t *testing.T) {
	ci.Parallel(t)

	s := newSIDSTest(t, 1500*time.Millisecond, t.TempDir())
	s.client.FailRefreshes(100, consulapi.NewMockRefusal("no refresh"))
	_, err := s.prestart(t, nil)
	must.NoError(t, err)
	must.Eq(t, 1, s.lifecycle.resets)
	old := readSIToken(t, s.secrets)

	// The old token works until the restart. The first two logins fail, and
	// the second error is one that fails the task before a start.
	s.client.FailLogins(2, structs.NewRecoverableError(errors.New("refused"), false))
	s.lifecycle.lock.Lock()
	s.lifecycle.onRestart = func() error {
		must.SliceEmpty(t, s.client.Logouts())
		return nil
	}
	s.lifecycle.lock.Unlock()
	s.hook.lock.Lock()
	s.hook.current.renewAt = time.Now()
	s.hook.lock.Unlock()

	waitFor(t, func() bool { return len(s.client.Logouts()) >= 1 })
	must.Eq(t, old, s.client.Logouts()[0])
	must.Positive(t, s.lifecycle.restartCount())
	must.NotEq(t, old, readSIToken(t, s.secrets))
	must.SliceEmpty(t, s.lifecycle.kills)
}

// TestSIDSHook_RenewBetweenStarts checks a new token for a task that is
// between two starts. The next start uses the new token, so the hook does not
// restart the task.
func TestSIDSHook_RenewBetweenStarts(t *testing.T) {
	ci.Parallel(t)

	s := newSIDSTest(t, time.Hour, t.TempDir())
	_, err := s.prestart(t, nil)
	must.NoError(t, err)
	old := s.hook.current
	s.lifecycle.onRestart = func() error { return ti.ErrTaskNotRunning }

	must.NoError(t, s.hook.replaceToken(s.secrets, siToken{secret: "new"}))
	done := make(chan bool, 1)
	go func() { done <- s.hook.restartTask() }()
	waitFor(t, func() bool { return s.lifecycle.restartCount() == 1 })
	must.Eq(t, old, s.hook.previous)
	_, err = s.prestart(t, nil)
	must.NoError(t, err)
	select {
	case ok := <-done:
		must.True(t, ok)
	case <-time.After(3 * identityRetryWait):
		t.Fatal("the hook did not see the new start")
	}
	must.Eq(t, 1, s.lifecycle.restartCount())

	// A stop before the logout of the old token deletes both tokens.
	s.stop(t, t.Context())
	must.Eq(t, []string{old.secret, "new"}, s.client.Logouts())
	must.ErrorIs(t, s.hook.replaceToken(s.secrets, old), context.Canceled)
}

// TestSIDSHook_LoginErrors checks the errors before the first start.
func TestSIDSHook_LoginErrors(t *testing.T) {
	ci.Parallel(t)

	// The hook tries again after a recoverable error.
	s := newSIDSTest(t, 0, t.TempDir())
	s.client.FailLogins(1, structs.NewRecoverableError(errors.New("try again"), true))
	_, err := s.prestart(t, nil)
	must.NoError(t, err)
	must.Eq(t, []string{"miso_default-1", "miso_default-2"}, s.client.JWTs())
	must.SliceEmpty(t, s.lifecycle.kills)

	// When OpenMiso refuses the login, the task fails.
	s = newSIDSTest(t, 0, t.TempDir())
	s.client.FailLogins(1, structs.NewRecoverableError(errors.New("refused"), false))
	_, err = s.prestart(t, nil)
	must.ErrorContains(t, err, "refused")
	must.Eq(t, []string{"failed to derive SI token: refused"}, s.lifecycle.kills)

	// When the servers do not sign the identity, the task fails.
	s = newSIDSTest(t, 0, t.TempDir())
	s.rpc.reject = structs.WorkloadIdentityMisoName
	_, err = s.prestart(t, nil)
	must.ErrorContains(t, err, "did not sign")
	must.Len(t, 1, s.lifecycle.kills)

	// A task of an old job has no identity.
	s = newSIDSTest(t, 0, t.TempDir())
	s.hook.identities = nil
	_, err = s.prestart(t, nil)
	must.ErrorContains(t, err, "no identity miso_default")
	must.Len(t, 1, s.lifecycle.kills)

	// The start fails after the timeout, and the error has the cause.
	s = newSIDSTest(t, 0, t.TempDir())
	s.hook.loginTimeout = 50 * time.Millisecond
	s.client.FailLogins(100, structs.NewRecoverableError(errors.New("try again"), true))
	_, err = s.prestart(t, nil)
	must.ErrorIs(t, err, context.DeadlineExceeded)
	must.ErrorContains(t, err, "try again")
	must.SliceEmpty(t, s.lifecycle.kills)
}

// TestSIDSHook_FileErrors checks a secrets directory without access.
func TestSIDSHook_FileErrors(t *testing.T) {
	ci.Parallel(t)
	if unix.Geteuid() == 0 {
		t.Skip("root has access to each file")
	}

	s := newSIDSTest(t, 0, t.TempDir())
	must.NoError(t, os.Chmod(s.secrets, 0o500)) //nolint:gosec // G302: a directory needs the execute permission.
	_, err := s.prestart(t, nil)
	must.ErrorContains(t, err, "failed to write the OpenMiso token")
	must.Eq(t, s.client.Tokens(), s.client.Logouts())

	must.NoError(t, os.Chmod(s.secrets, 0o000))
	_, err = s.prestart(t, nil)
	must.ErrorContains(t, err, "failed to recover SI token")
}

// TestNewSIToken checks the time of the new login.
func TestNewSIToken(t *testing.T) {
	ci.Parallel(t)

	now := time.Now()
	must.Eq(t, siToken{secret: "a"}, newSIToken(&consulapi.LoginToken{SecretID: "a"}, now))
	must.MapEmpty(t, siToken{secret: "a"}.state())
	for ttl, margin := range map[time.Duration]time.Duration{
		3 * time.Hour:   time.Hour,
		720 * time.Hour: sidsRenewMargin,
	} {
		token := newSIToken(&consulapi.LoginToken{SecretID: "a", TTL: ttl}, now)
		must.Eq(t, now.Add(ttl), token.expiresAt)
		must.Eq(t, now.Add(ttl-margin), token.renewAt)
		must.False(t, token.expired(token.renewAt))
		must.True(t, token.expired(token.expiresAt))
	}
}

func TestSIDSHook_computeBackoff(t *testing.T) {
	ci.Parallel(t)

	for attempt, expected := range []time.Duration{
		0, 100 * time.Millisecond, 10 * time.Second, 15 * time.Second, 20 * time.Second,
	} {
		must.Eq(t, expected, computeBackoff(attempt))
	}
	must.Eq(t, sidsBackoffLimit, computeBackoff(1000))
}

func TestSIDSHook_backoff(t *testing.T) {
	ci.Parallel(t)

	must.True(t, backoff(t.Context(), 0))
	ctx, cancel := context.WithTimeout(t.Context(), 1)
	defer cancel()
	must.False(t, backoff(ctx, 1000))
}

// tokenReaderHook takes the place of the Envoy bootstrap hook. It reads the
// token file and sets Done, so it runs again only after a reset.
type tokenReaderHook struct {
	lock   sync.Mutex
	tokens []string
}

func (*tokenReaderHook) Name() string { return envoyBootstrapHookName }

func (h *tokenReaderHook) Prestart(_ context.Context, req *interfaces.TaskPrestartRequest, resp *interfaces.TaskPrestartResponse) error {
	body, err := os.ReadFile(filepath.Join(req.TaskDir.SecretsDir, sidsTokenFile))
	if err != nil {
		return err
	}
	h.lock.Lock()
	defer h.lock.Unlock()
	h.tokens = append(h.tokens, string(body))
	resp.Done = true
	return nil
}

func (h *tokenReaderHook) read() []string {
	h.lock.Lock()
	defer h.lock.Unlock()
	return append([]string(nil), h.tokens...)
}

// connectTaskRunner returns a task runner for a Connect sidecar that runs for
// the time. Its client has an OpenMiso token, which turns the hook on. Its
// OpenMiso tokens have the TTL.
func connectTaskRunner(t *testing.T, runFor string, ttl time.Duration) (*TaskRunner, *consulapi.MockLoginClient, *tokenReaderHook) {
	t.Helper()
	alloc := mock.BatchConnectAlloc()
	tg := alloc.Job.TaskGroups[0]
	tg.RestartPolicy = &structs.RestartPolicy{Mode: structs.RestartPolicyModeFail}
	task := tg.Tasks[0]
	task.Config = map[string]any{"run_for": runFor}
	task.KillTimeout = time.Second
	task.Identities = []*structs.WorkloadIdentity{{
		Name: structs.WorkloadIdentityMisoName, Audience: []string{"openmiso"}, TTL: time.Hour,
	}}
	conf, cleanup := testTaskRunnerConfig(t, alloc, task.Name)
	t.Cleanup(cleanup)
	miso := conf.ClientConfig.ConsulConfig.Copy()
	miso.Token = "agent-token"
	conf.ClientConfig.ConsulConfig = miso
	conf.RPCClient = &fakeIdentityRPC{ttl: time.Hour}
	client := consulapi.NewMockLoginClient(ttl)
	conf.ConsulSI = client

	tr, err := NewTaskRunner(conf)
	must.NoError(t, err)
	reader := &tokenReaderHook{}
	replaced := false
	for i, hook := range tr.runnerHooks {
		if _, ok := hook.(*envoyBootstrapHook); ok {
			tr.runnerHooks[i], replaced = reader, true
		}
	}
	must.True(t, replaced)
	t.Cleanup(func() {
		if err := tr.Kill(context.Background(), structs.NewTaskEvent("cleanup")); err != nil {
			t.Log(err)
		}
	})
	return tr, client, reader
}

// TestTaskRunner_MisoLogin checks that a Connect task gets its token before
// its start, and that OpenMiso deletes the token after the task.
func TestTaskRunner_MisoLogin(t *testing.T) {
	ci.Parallel(t)

	tr, client, reader := connectTaskRunner(t, "0s", 0)
	client.FailLogins(1, structs.NewRecoverableError(errors.New("try again"), true))
	go tr.Run()
	waitFor(t, func() bool { return tr.TaskState().State == structs.TaskStateDead })
	must.False(t, tr.TaskState().Failed)
	must.Len(t, 1, client.Tokens())
	must.Eq(t, client.Tokens(), reader.read())

	must.NoError(t, tr.Kill(t.Context(), structs.NewTaskEvent("end")))
	must.Eq(t, client.Tokens(), client.Logouts())
}

// TestTaskRunner_MisoLoginRefused checks that a refused login fails the task.
func TestTaskRunner_MisoLoginRefused(t *testing.T) {
	ci.Parallel(t)

	tr, client, reader := connectTaskRunner(t, "0s", 0)
	client.FailLogins(1, structs.NewRecoverableError(errors.New("refused"), false))
	go tr.Run()
	waitFor(t, func() bool { return tr.TaskState().State == structs.TaskStateDead })
	state := tr.TaskState()
	must.True(t, state.Failed)
	must.Eq(t, "failed to derive SI token: refused", state.Events[2].DisplayMessage)
	must.SliceEmpty(t, reader.read())
}

// TestTaskRunner_MisoTokenRefresh checks that a Connect task keeps its token
// and does not restart when the hook refreshes the token (ADR-0051).
func TestTaskRunner_MisoTokenRefresh(t *testing.T) {
	ci.Parallel(t)

	tr, client, reader := connectTaskRunner(t, "1m", 1500*time.Millisecond)
	go tr.Run()
	waitFor(t, func() bool { return len(client.Refreshes()) >= 2 })
	must.Eq(t, client.Tokens(), reader.read())
	must.Len(t, 1, client.Tokens())
	must.Zero(t, tr.TaskState().Restarts)
	must.SliceEmpty(t, client.Logouts())

	must.NoError(t, tr.Kill(t.Context(), structs.NewTaskEvent("end")))
	must.Eq(t, client.Tokens(), client.Logouts())
}

// TestTaskRunner_MisoTokenRestart checks that a task restarts with a new
// token before the old token expires, when OpenMiso refuses the refresh. The
// restart policy permits no restart after a failure. The hook that reads the
// token runs again, although it set Done.
func TestTaskRunner_MisoTokenRestart(t *testing.T) {
	ci.Parallel(t)

	tr, client, reader := connectTaskRunner(t, "1m", 1500*time.Millisecond)
	client.FailRefreshes(100, consulapi.NewMockRefusal("no refresh"))
	go tr.Run()
	waitFor(t, func() bool { return len(reader.read()) >= 2 })
	read := reader.read()
	must.Eq(t, client.Tokens()[:2], read[:2])
	must.NotEq(t, read[0], read[1])
	waitFor(t, func() bool { return len(client.Logouts()) >= 1 })
	must.Eq(t, read[0], client.Logouts()[0])
	must.False(t, tr.TaskState().Failed)

	must.NoError(t, tr.Kill(t.Context(), structs.NewTaskEvent("end")))
	must.SliceContainsAll(t, client.Tokens(), client.Logouts())
}

// readTaskToken returns the token file of a task that is not a Connect task,
// or "".
func readTaskToken(t *testing.T, secrets string) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Clean(filepath.Join(secrets, misoTokenFile)))
	if !errors.Is(err, os.ErrNotExist) {
		must.NoError(t, err)
	}
	return string(body)
}

// TestSIDSHook_OrdinaryTask checks the token of a task that is not a Connect
// task (ADR-0050). The hook writes miso_token and gives the token to the
// other hooks. When OpenMiso refuses the refresh, a new token does not restart
// the task, and the hook logs out the old token after the delay.
func TestSIDSHook_OrdinaryTask(t *testing.T) {
	ci.Parallel(t)

	s := newTokenHookTest(t, 1500*time.Millisecond, t.TempDir(), &structs.Task{Name: "app"})
	s.client.FailRefreshes(100, consulapi.NewMockRefusal("no refresh"))
	s.hook.logoutDelay = 10 * time.Millisecond
	_, err := s.prestart(t, nil)
	must.NoError(t, err)
	old := s.client.Tokens()[0]
	must.Eq(t, "", readSIToken(t, s.secrets))
	must.Eq(t, old, s.lifecycle.updatedTokens()[0])
	must.Zero(t, s.lifecycle.resets)

	// The renewal starts one third of the TTL before the expiry.
	waitFor(t, func() bool { return len(s.client.Logouts()) >= 1 })
	must.Eq(t, old, s.client.Logouts()[0])
	updated := s.lifecycle.updatedTokens()
	must.SliceLen(t, 2, updated[:2])
	must.NotEq(t, old, updated[1])
	must.Zero(t, s.lifecycle.restartCount())
	must.Zero(t, s.lifecycle.resets)

	s.stop(t, t.Context())
	must.Eq(t, s.client.Tokens(), s.client.Logouts())
	must.Eq(t, "", readTaskToken(t, s.secrets))
}
