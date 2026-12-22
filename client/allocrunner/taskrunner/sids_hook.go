// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package taskrunner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/infrashift/openronin/client/allocrunner/interfaces"
	ti "github.com/infrashift/openronin/client/allocrunner/taskrunner/interfaces"
	"github.com/infrashift/openronin/client/consul"
	"github.com/infrashift/openronin/helper/logging"
	"github.com/infrashift/openronin/helper/users"
	"github.com/infrashift/openronin/nomad/structs"
)

const (
	// the name of this hook, used in logs
	sidsHookName = "miso_si_token"

	// sidsBackoffBaseline is the baseline time for the backoff between two
	// tries to log in to OpenMiso.
	sidsBackoffBaseline = 5 * time.Second

	// sidsBackoffLimit is the limit of the backoff between two tries to log
	// in to OpenMiso.
	sidsBackoffLimit = 3 * time.Minute

	// sidsLoginTimeout limits the time to get a token before the task
	// starts. Without a token in this time, the start of the task fails.
	sidsLoginTimeout = 5 * time.Minute

	// sidsLogoutTimeout limits the time to delete the token of a task.
	sidsLogoutTimeout = 10 * time.Second

	// sidsRenewMargin is the maximum time between a new login and the expiry
	// of the old token.
	sidsRenewMargin = 24 * time.Hour

	// sidsTokenFile is the name of the file holding the Consul SI token inside
	// the task's secret directory
	sidsTokenFile = "si_token"

	// misoTokenFile is the name of the token file of a task that is not a
	// Connect task (ADR-0050).
	misoTokenFile = "miso_token"

	// misoLogoutDelay is the time between a new token and the logout of the
	// old token of a task that is not a Connect task. In this time the
	// templates and the task start to use the new token.
	misoLogoutDelay = time.Minute

	// sidsTokenFilePerms is the level of file permissions granted on the file
	// in the secrets directory for the task
	sidsTokenFilePerms = 0o440

	// sidsStateRenew and sidsStateExpiry are the keys of the times of the
	// token in the state of the hook.
	sidsStateRenew  = "renew_at"
	sidsStateExpiry = "expires_at"
)

type sidsHookConfig struct {
	allocID    string
	task       *structs.Task
	client     consul.LoginAPI
	identities identitySource
	lifecycle  ti.TaskLifecycle
	logger     *slog.Logger

	resetter connectHookResetter
	updater  misoTokenUpdater
}

// misoTokenUpdater gives the token of the task to the other hooks, for
// example the template hook.
type misoTokenUpdater interface {
	updatedMisoToken(token string)
}

// connectHookResetter makes the hooks that read the token file run again at
// the next start of the task.
type connectHookResetter interface {
	resetConnectHooks() error
}

// siToken is an OpenMiso token of a task. The times are zero when the token
// does not expire.
type siToken struct {
	secret    string
	renewAt   time.Time
	expiresAt time.Time
}

// newSIToken returns the token with its times. The new login is one third of
// the TTL before the expiry, but not more than sidsRenewMargin.
func newSIToken(login *consul.LoginToken, now time.Time) siToken {
	token := siToken{secret: login.SecretID}
	if login.TTL > 0 {
		token.expiresAt = now.Add(login.TTL)
		token.renewAt = token.expiresAt.Add(-min(login.TTL/3, sidsRenewMargin))
	}
	return token
}

// expired tells if the token is not valid after the time now.
func (t siToken) expired(now time.Time) bool {
	return !t.expiresAt.IsZero() && !now.Before(t.expiresAt)
}

// state returns the times of the token for the state of the hook.
func (t siToken) state() map[string]string {
	if t.expiresAt.IsZero() {
		return nil
	}
	return map[string]string{
		sidsStateRenew:  t.renewAt.Format(time.RFC3339Nano),
		sidsStateExpiry: t.expiresAt.Format(time.RFC3339Nano),
	}
}

// sidsHook gets the OpenMiso token of a task. It logs in with the identity
// miso_default, and logs out when the task stops (ADR-0046). Before the token
// expires, the hook refreshes it with a new JWT, and the token keeps its secret
// (ADR-0051). When OpenMiso refuses the refresh, the hook logs in again. Then
// it restarts a Connect task, because Envoy reads its token only at the start.
// Another task continues to run: its templates get the new token, and the task
// must read the token file again (ADR-0050).
type sidsHook struct {
	allocID    string
	task       *structs.Task
	client     consul.LoginAPI
	identities identitySource
	lifecycle  ti.TaskLifecycle
	resetter   connectHookResetter
	updater    misoTokenUpdater
	logger     *slog.Logger

	// connect tells that the task is a Connect task.
	connect bool

	// tokenFile is the name of the token file in the secrets directory.
	tokenFile string

	// loginTimeout is sidsLoginTimeout, and logoutDelay is misoLogoutDelay.
	// A test can make them shorter.
	loginTimeout time.Duration
	logoutDelay  time.Duration

	// ctx ends the renewal of the token.
	ctx    context.Context
	cancel context.CancelFunc

	// lock guards the fields below.
	lock sync.Mutex

	// current is the token in the token file.
	current siToken

	// previous is the token that current replaces, until the logout.
	previous siToken

	// started is the secret of the token at the last start of the task.
	started string

	// renewStarted tells that the renewal runs.
	renewStarted bool
}

func newSIDSHook(c sidsHookConfig) *sidsHook {
	ctx, cancel := context.WithCancel(context.Background())
	connect := c.task.UsesConnect()
	tokenFile := misoTokenFile
	if connect {
		tokenFile = sidsTokenFile
	}
	return &sidsHook{
		allocID:      c.allocID,
		task:         c.task,
		client:       c.client,
		identities:   c.identities,
		lifecycle:    c.lifecycle,
		resetter:     c.resetter,
		updater:      c.updater,
		connect:      connect,
		tokenFile:    tokenFile,
		loginTimeout: sidsLoginTimeout,
		logoutDelay:  misoLogoutDelay,
		logger:       logging.Named(c.logger, sidsHookName),
		ctx:          ctx,
		cancel:       cancel,
	}
}

func (h *sidsHook) Name() string {
	return sidsHookName
}

// Prestart writes the token file. It runs at each start of the task and after
// a restart of the agent, so it does not set Done.
func (h *sidsHook) Prestart(
	ctx context.Context,
	req *interfaces.TaskPrestartRequest,
	resp *interfaces.TaskPrestartResponse,
) error {
	h.lock.Lock()
	defer h.lock.Unlock()

	dir := req.TaskDir.SecretsDir
	if h.current.secret == "" {
		token, err := h.recoverToken(dir, req.PreviousState)
		if err != nil {
			return err
		}
		h.current = token
	}

	// The renewal replaces the token of a task that runs. The times of a
	// recovered token can be older than its last refresh, so the hook tries a
	// refresh before a new login.
	if h.current.secret != "" && h.current.expired(time.Now()) && !h.lifecycle.IsRunning() {
		h.refreshBeforeStart(ctx)
	}
	if h.current.secret == "" || (h.current.expired(time.Now()) && !h.lifecycle.IsRunning()) {
		token, err := h.loginBeforeStart(ctx)
		if err != nil {
			return err
		}
		if err := h.storeToken(dir, token); err != nil {
			h.logout(ctx, token)
			return err
		}
		h.logger.Info("got an OpenMiso token", "task", h.task.Name, "service", h.task.Kind.Value())
	}

	h.started = h.current.secret
	h.updater.updatedMisoToken(h.current.secret)
	resp.State = h.current.state()
	if !h.renewStarted && !h.current.renewAt.IsZero() {
		h.renewStarted = true
		go h.renew(dir)
	}
	return nil
}

// Stop logs out, and OpenMiso deletes the token. When the logout fails, the
// token stays until it expires.
func (h *sidsHook) Stop(ctx context.Context, req *interfaces.TaskStopRequest, _ *interfaces.TaskStopResponse) error {
	h.cancel()
	h.lock.Lock()
	defer h.lock.Unlock()

	dir := req.TaskDir.SecretsDir
	if h.current.secret == "" {
		token, err := h.recoverToken(dir, req.ExistingState)
		if err != nil {
			return err
		}
		h.current = token
	}
	h.logout(ctx, h.previous)
	h.logout(ctx, h.current)
	h.previous, h.current = siToken{}, siToken{}
	if err := os.Remove(filepath.Join(dir, h.tokenFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to remove the OpenMiso token: %w", err)
	}
	return nil
}

// Shutdown stops the renewal when the agent stops. The task keeps its token.
func (h *sidsHook) Shutdown() {
	h.cancel()
}

// storeToken writes the token file and makes the token the current token. It
// gives the token to the other hooks. The caller holds the lock.
func (h *sidsHook) storeToken(dir string, token siToken) error {
	if h.connect {
		if err := h.resetter.resetConnectHooks(); err != nil {
			return fmt.Errorf("failed to reset the Connect hooks: %w", err)
		}
	}
	if err := h.writeToken(dir, token.secret); err != nil {
		return err
	}
	h.previous, h.current = h.current, token
	h.updater.updatedMisoToken(token.secret)
	return nil
}

// writeToken replaces the token file of the task. Envoy reads the token of a
// Connect task as root. Another task reads its token as the user of the task,
// so the file has the owner of the identity files of the task.
func (h *sidsHook) writeToken(dir, token string) error {
	if h.connect {
		return writeSIToken(dir, token)
	}
	path := filepath.Join(dir, h.tokenFile)
	return replaceFile(path, users.WriteFileFor(path+newFileSuffix, []byte(token), h.task.User))
}

// writeSIToken replaces the token file of a Connect task.
func writeSIToken(dir, token string) error {
	path := filepath.Join(dir, sidsTokenFile)
	return replaceFile(path, os.WriteFile(path+newFileSuffix, []byte(token), sidsTokenFilePerms)) //nolint:gosec // G306: the mode is the same as in Nomad 1.6.1. Only the user and the group of the agent can read the file.
}

// newFileSuffix is the suffix of the new token file before the rename.
const newFileSuffix = ".new"

// replaceFile renames the new file (path with newFileSuffix) to path, after
// the caller wrote it. writeErr is the error of that write. So a reader sees
// the old file or the new file, but no part of a file.
func replaceFile(path string, writeErr error) error {
	next := path + newFileSuffix
	if writeErr != nil {
		return fmt.Errorf("failed to write the OpenMiso token: %w", errors.Join(writeErr, removeIfExists(next)))
	}
	if err := os.Rename(next, path); err != nil {
		return fmt.Errorf("failed to write the OpenMiso token: %w", errors.Join(err, os.Remove(next)))
	}
	return nil
}

// removeIfExists removes the file, if it exists.
func removeIfExists(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// recoverToken returns the token in the secrets directory of the task, with
// its times from the state of the hook. The token is empty when there is no
// file.
func (h *sidsHook) recoverToken(dir string, state map[string]string) (siToken, error) {
	body, err := os.ReadFile(filepath.Join(dir, h.tokenFile)) //nolint:gosec // G304: the path is in the secrets directory of the task.
	if errors.Is(err, os.ErrNotExist) {
		return siToken{}, nil
	}
	if err != nil {
		return siToken{}, fmt.Errorf("failed to recover SI token: %w", err)
	}
	token := siToken{secret: string(body)}
	if state[sidsStateExpiry] == "" {
		return token, nil
	}
	var renewErr, expiryErr error
	token.renewAt, renewErr = time.Parse(time.RFC3339Nano, state[sidsStateRenew])
	token.expiresAt, expiryErr = time.Parse(time.RFC3339Nano, state[sidsStateExpiry])
	if err := errors.Join(renewErr, expiryErr); err != nil {
		return siToken{}, fmt.Errorf("failed to recover the times of the SI token: %w", err)
	}
	return token, nil
}

// signJWT gets a new JWT of the identity miso_default from the servers.
func (h *sidsHook) signJWT() (string, error) {
	if h.identities == nil {
		err := errors.New("the task has no identity miso_default: the servers add it when a user registers the job")
		return "", structs.NewRecoverableError(err, false)
	}
	signed, err := h.identities.Sign([]string{structs.WorkloadIdentityMisoName})
	if err != nil {
		return "", structs.NewRecoverableError(err, !isIdentityRejected(err))
	}
	jwt := signed[structs.WorkloadIdentityMisoName]
	if jwt == nil {
		return "", structs.NewRecoverableError(errors.New("the servers returned no miso_default identity"), true)
	}
	return jwt.JWT, nil
}

// loginOnce gets a new JWT of the identity miso_default and logs in to
// OpenMiso with it.
func (h *sidsHook) loginOnce(ctx context.Context) (siToken, error) {
	jwt, err := h.signJWT()
	if err != nil {
		return siToken{}, err
	}
	meta := map[string]string{"alloc_id": h.allocID, "task": h.task.Name}
	login, err := h.client.Login(ctx, jwt, meta)
	if err != nil {
		return siToken{}, err
	}
	return newSIToken(login, time.Now()), nil
}

// refreshOnce gets a new JWT of the identity miso_default and gives the token
// a new expiry time with it (ADR-0051). The token keeps its secret.
func (h *sidsHook) refreshOnce(ctx context.Context, token siToken) (siToken, error) {
	jwt, err := h.signJWT()
	if err != nil {
		return siToken{}, err
	}
	refreshed, err := h.client.Refresh(ctx, token.secret, jwt)
	if err != nil {
		return siToken{}, err
	}
	return newSIToken(refreshed, time.Now()), nil
}

// refreshBeforeStart tries one refresh of the current token. When the refresh
// works, the token gets its new times. Else the caller logs in. The caller
// holds the lock.
func (h *sidsHook) refreshBeforeStart(ctx context.Context) {
	token, err := h.refreshOnce(ctx, h.current)
	if err != nil {
		h.logger.Info("cannot refresh the OpenMiso token before the start: log in again", "error", err, "task", h.task.Name)
		return
	}
	h.current = token
}

// loginBeforeStart logs in, and tries again after a recoverable error until
// the timeout. Another error fails the task.
func (h *sidsHook) loginBeforeStart(ctx context.Context) (siToken, error) {
	ctx, cancel := context.WithTimeout(ctx, h.loginTimeout)
	defer cancel()
	var last error
	for attempt := 0; backoff(ctx, attempt); attempt++ {
		token, err := h.loginOnce(ctx)
		if err == nil {
			return token, nil
		}
		last = err
		if !structs.IsRecoverable(err) {
			h.kill(ctx, fmt.Errorf("failed to derive SI token: %w", err))
			return siToken{}, err
		}
		h.logger.Warn("failed to get an OpenMiso token", "error", err, "task", h.task.Name)
	}
	return siToken{}, errors.Join(last, ctx.Err())
}

func (h *sidsHook) kill(ctx context.Context, reason error) {
	if err := h.lifecycle.Kill(ctx,
		structs.NewTaskEvent(structs.TaskKilling).
			SetFailsTask().
			SetDisplayMessage(reason.Error()),
	); err != nil {
		h.logger.Error("failed to kill task", "kill_reason", reason, "error", err)
	}
}

// renew replaces the token before it expires, until the hook stops.
func (h *sidsHook) renew(dir string) {
	for h.ctx.Err() == nil {
		h.lock.Lock()
		at := h.current.renewAt
		h.lock.Unlock()
		if at.IsZero() || !sleepContext(h.ctx, time.Until(at)) {
			return
		}
		if h.refreshCurrent() {
			continue
		}
		token, ok := h.loginAgain()
		if !ok {
			return
		}
		if err := h.replaceToken(dir, token); err != nil {
			h.logger.Error("failed to replace the OpenMiso token", "error", err, "task", h.task.Name)
			h.logout(h.ctx, token)
			if !sleepContext(h.ctx, identityRetryWait) {
				return
			}
			continue
		}
		if h.releasePrevious() {
			h.lock.Lock()
			h.logout(h.ctx, h.previous)
			h.previous = siToken{}
			h.lock.Unlock()
		}
	}
}

// refreshCurrent gives the current token a new expiry time (ADR-0051). After a
// recoverable error it tries again, while the token is valid. It returns false
// when the hook must log in again: OpenMiso refused the refresh, the servers
// refused the identity, or the token expired.
func (h *sidsHook) refreshCurrent() bool {
	h.lock.Lock()
	current := h.current
	h.lock.Unlock()
	for attempt := 0; backoff(h.ctx, attempt); attempt++ {
		if current.expired(time.Now()) {
			return false
		}
		token, err := h.refreshOnce(h.ctx, current)
		if err == nil {
			return h.keepRefreshed(current, token)
		}
		if !structs.IsRecoverable(err) || isIdentityRejected(err) {
			h.logger.Info("cannot refresh the OpenMiso token: log in again", "error", err, "task", h.task.Name)
			return false
		}
		h.logger.Warn("failed to refresh the OpenMiso token", "error", err, "task", h.task.Name)
	}
	return false
}

// keepRefreshed gives the current token the times of the refreshed token. The
// secret does not change, so the token file and the task do not change. It
// returns false when the hook stopped or when another token replaced it.
func (h *sidsHook) keepRefreshed(old, refreshed siToken) bool {
	h.lock.Lock()
	defer h.lock.Unlock()
	if h.ctx.Err() != nil || h.current.secret != old.secret {
		return false
	}
	h.current = refreshed
	h.logger.Debug("refreshed the OpenMiso token", "task", h.task.Name, "expires_at", refreshed.expiresAt)
	return true
}

// releasePrevious makes the task stop the use of the previous token. It
// restarts a Connect task. Another task gets the time logoutDelay to use the
// new token. It returns true when the hook can log out the previous token.
func (h *sidsHook) releasePrevious() bool {
	if h.connect {
		return h.restartTask()
	}
	return sleepContext(h.ctx, h.logoutDelay)
}

// loginAgain logs in until it has a token. The task keeps its old token in
// that time. It returns false when the hook stops, or when the servers do not
// sign the identity.
func (h *sidsHook) loginAgain() (siToken, bool) {
	for attempt := 0; backoff(h.ctx, attempt); attempt++ {
		token, err := h.loginOnce(h.ctx)
		if err == nil {
			return token, true
		}
		if isIdentityRejected(err) {
			h.logger.Info("stopped the renewal of the OpenMiso token", "reason", err)
			return siToken{}, false
		}
		h.logger.Warn("failed to replace the OpenMiso token before its expiry", "error", err, "task", h.task.Name)
	}
	return siToken{}, false
}

// replaceToken stores the token, unless the hook stopped.
func (h *sidsHook) replaceToken(dir string, token siToken) error {
	h.lock.Lock()
	defer h.lock.Unlock()
	if err := h.ctx.Err(); err != nil {
		return err
	}
	return h.storeToken(dir, token)
}

// restartTask restarts the task, because the task reads the token only at its
// start. It returns true when no process uses the old token. When the task is
// between two starts, it waits for a start with the new token.
func (h *sidsHook) restartTask() bool {
	for h.ctx.Err() == nil {
		h.lock.Lock()
		started := h.started == h.current.secret
		h.lock.Unlock()
		if started {
			return true
		}
		event := structs.NewTaskEvent(structs.TaskRestartSignal).
			SetDisplayMessage("OpenMiso: new token before the expiry of the old token")
		err := h.lifecycle.Restart(h.ctx, event, false)
		if err == nil {
			return h.ctx.Err() == nil
		}
		if !errors.Is(err, ti.ErrTaskNotRunning) {
			h.logger.Error("failed to restart the task for a new OpenMiso token", "error", err, "task", h.task.Name)
		}
		if !sleepContext(h.ctx, identityRetryWait) {
			return false
		}
	}
	return false
}

// logout deletes the token. It also works after the end of ctx, because a killed
// task must not keep its token.
func (h *sidsHook) logout(ctx context.Context, token siToken) {
	if token.secret == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sidsLogoutTimeout)
	defer cancel()
	var last error
	for attempt := 0; backoff(ctx, attempt); attempt++ {
		last = h.client.Logout(ctx, token.secret)
		if last == nil {
			return
		}
		if !structs.IsRecoverable(last) {
			break
		}
	}
	h.logger.Warn("failed to delete the OpenMiso token of the task", "error", last, "task", h.task.Name)
}

// updatedMisoToken gives the OpenMiso token of the task to the update hooks,
// for example the template hook, when the token changed (ADR-0050).
func (tr *TaskRunner) updatedMisoToken(token string) {
	if tr.setMisoToken(token) {
		tr.triggerUpdateHooks()
	}
}

// resetConnectHooks makes the hooks that read the token file run again at the
// next start of the task.
func (tr *TaskRunner) resetConnectHooks() error {
	changed := false
	tr.stateLock.Lock()
	for _, name := range []string{envoyBootstrapHookName, connectNativeHookName} {
		if old := tr.localState.Hooks[name]; old != nil && old.PrestartDone {
			next := old.Copy()
			next.PrestartDone = false
			tr.localState.Hooks[name] = next
			changed = true
		}
	}
	tr.stateLock.Unlock()
	if !changed {
		return nil
	}
	return tr.persistLocalState()
}

func backoff(ctx context.Context, attempt int) bool {
	next := computeBackoff(attempt)
	select {
	case <-ctx.Done():
		return false
	case <-time.After(next):
		return true
	}
}

func computeBackoff(attempt int) time.Duration {
	switch attempt {
	case 0:
		return 0
	case 1:
		// go fast on first retry, because a unit test should be fast
		return 100 * time.Millisecond
	default:
		wait := time.Duration(attempt) * sidsBackoffBaseline
		if wait > sidsBackoffLimit {
			wait = sidsBackoffLimit
		}
		return wait
	}
}
