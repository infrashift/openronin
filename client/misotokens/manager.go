// SPDX-License-Identifier: MPL-2.0

// Package misotokens gets the OpenMiso tokens of the services of a group or
// of a task (ADR-0050). The client registers each service with its own token.
// A token comes from a login with the identity of the service. Before a token
// expires, the manager refreshes it with a new JWT, and the token keeps its
// secret (ADR-0051). When OpenMiso refuses the refresh, the manager logs in
// again and logs out the old token. The manager keeps the tokens in a file
// that only the agent can read, so a restart of the agent can log them out
// later.
package misotokens

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/infrashift/openronin/client/consul"
	"github.com/infrashift/openronin/helper/logging"
	"github.com/infrashift/openronin/nomad/structs"
)

const (
	// loginTimeout limits the time to get the tokens before a registration.
	loginTimeout = 5 * time.Minute

	// logoutTimeout limits the time to delete one token.
	logoutTimeout = 10 * time.Second

	// renewMargin is the maximum time between a new login and the expiry of
	// the old token.
	renewMargin = 24 * time.Hour

	// logoutDelay is the time between a new token and the logout of the old
	// token. In this time the client registers the services again with the
	// new token.
	logoutDelay = time.Minute

	// backoffBaseline and backoffLimit set the time between two tries to log
	// in.
	backoffBaseline = 5 * time.Second
	backoffLimit    = 3 * time.Minute

	// stateFileMode lets only the agent read the token file.
	stateFileMode = 0o600
)

// token is the OpenMiso token of a service. The times are zero when the token
// does not expire.
type token struct {
	Secret    string    `json:"secret"`
	RenewAt   time.Time `json:"renew_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

// newToken returns the token with its times. The new login is one third of
// the TTL before the expiry, but not more than renewMargin.
func newToken(login *consul.LoginToken, now time.Time) token {
	t := token{Secret: login.SecretID}
	if login.TTL > 0 {
		t.ExpiresAt = now.Add(login.TTL)
		t.RenewAt = t.ExpiresAt.Add(-min(login.TTL/3, renewMargin))
	}
	return t
}

// expired tells if the token is not valid after the time now.
func (t token) expired(now time.Time) bool {
	return !t.ExpiresAt.IsZero() && !now.Before(t.ExpiresAt)
}

// Config is the configuration of a Manager.
type Config struct {
	// AllocID and Task name the workload in the metadata of each token.
	// Task is empty for the services of a group.
	AllocID string
	Task    string

	Signer Signer
	Login  consul.LoginAPI
	Logger *slog.Logger

	// StateFile is the file of the tokens. Empty means no file.
	StateFile string

	// Listener learns about each new token. It can be nil.
	Listener Listener
}

// Listener learns about the new tokens of the services.
type Listener interface {
	// The manager calls TokensRenewed after a new token replaces the token
	// of a service. The listener registers the services again with the tokens of
	// Tokens. The manager does not hold its lock in the call.
	TokensRenewed()
}

// Manager keeps the OpenMiso tokens of the services of one workload.
type Manager struct {
	cfg    Config
	logger *slog.Logger

	// loginTimeout and logoutDelay are the constants. A test can make them
	// shorter.
	loginTimeout time.Duration
	logoutDelay  time.Duration

	// ctx ends the renewal.
	ctx    context.Context
	cancel context.CancelFunc

	// wake tells the renewal that the tokens changed.
	wake chan struct{}

	// lock guards the fields below.
	lock     sync.Mutex
	tokens   map[string]token
	renewing bool
	closed   bool
}

// New returns a manager. It reads the tokens of the state file, if any.
func New(cfg *Config) *Manager {
	ctx, cancel := context.WithCancel(context.Background())
	m := &Manager{
		cfg:          *cfg,
		logger:       logging.Named(cfg.Logger, "miso_service_tokens"),
		loginTimeout: loginTimeout,
		logoutDelay:  logoutDelay,
		ctx:          ctx,
		cancel:       cancel,
		wake:         make(chan struct{}, 1),
		tokens:       map[string]token{},
	}
	if err := m.load(); err != nil {
		m.logger.Warn("failed to read the OpenMiso tokens of the services", "error", err, "file", cfg.StateFile)
	}
	return m
}

// Tokens returns the token of each service by name. It logs in for each
// service without a valid token, and logs out the tokens of the services
// that are not in the list. It tries again after a recoverable error until
// the login timeout.
func (m *Manager) Tokens(ctx context.Context, services []string) (map[string]string, error) {
	m.lock.Lock()
	defer m.lock.Unlock()
	if m.closed {
		return nil, errors.New("the OpenMiso tokens of the services are closed")
	}
	wanted := make(map[string]struct{}, len(services))
	for _, name := range services {
		wanted[name] = struct{}{}
	}
	for name, t := range m.tokens {
		if _, ok := wanted[name]; !ok {
			delete(m.tokens, name)
			m.logout(ctx, t)
		}
	}
	missing := m.withoutToken(services, time.Now())
	if len(missing) > 0 {
		if err := m.loginAll(ctx, missing); err != nil {
			m.persistLocked()
			return nil, err
		}
	}
	m.persistLocked()
	m.startRenewal()
	return m.secrets(services), nil
}

// Close stops the renewal, logs out each token and removes the state file.
func (m *Manager) Close(ctx context.Context) {
	m.cancel()
	m.lock.Lock()
	defer m.lock.Unlock()
	for _, name := range slices.Sorted(maps.Keys(m.tokens)) {
		m.logout(ctx, m.tokens[name])
	}
	m.tokens = map[string]token{}
	m.closed = true
	if m.cfg.StateFile == "" {
		return
	}
	if err := os.Remove(m.cfg.StateFile); err != nil && !errors.Is(err, os.ErrNotExist) {
		m.logger.Warn("failed to remove the OpenMiso tokens of the services", "error", err)
	}
}

// Shutdown stops the renewal when the agent stops. The services keep their
// tokens.
func (m *Manager) Shutdown() {
	m.cancel()
}

// withoutToken returns the services that have no valid token. The caller holds the
// lock.
func (m *Manager) withoutToken(services []string, now time.Time) []string {
	var out []string
	for _, name := range services {
		if t, ok := m.tokens[name]; !ok || t.expired(now) {
			out = append(out, name)
		}
	}
	return out
}

// secrets returns the secret of the token of each service. The caller holds
// the lock.
func (m *Manager) secrets(services []string) map[string]string {
	out := make(map[string]string, len(services))
	for _, name := range services {
		out[name] = m.tokens[name].Secret
	}
	return out
}

// loginAll logs in for each service until it has all the tokens, or until
// the timeout. A refusal ends the tries. The caller holds the lock.
func (m *Manager) loginAll(ctx context.Context, services []string) error {
	ctx, cancel := context.WithTimeout(ctx, m.loginTimeout)
	defer cancel()
	var last error
	for try := 0; backoff(ctx, try); try++ {
		got, err := m.login(ctx, services)
		for name, t := range got {
			if old, ok := m.tokens[name]; ok {
				m.logout(ctx, old)
			}
			m.tokens[name] = t
		}
		if err == nil {
			return nil
		}
		last = err
		if !structs.IsRecoverable(err) {
			return err
		}
		services = m.withoutToken(services, time.Now())
		m.logger.Warn("failed to get the OpenMiso tokens of the services", "error", err, "services", services)
	}
	return errors.Join(last, ctx.Err())
}

// login gets new JWTs for the services and logs in with each one. It returns
// the tokens that it got, also when an error stops it.
func (m *Manager) login(ctx context.Context, services []string) (map[string]token, error) {
	if m.cfg.Signer == nil {
		return nil, structs.NewRecoverableError(errors.New("the client cannot sign the identities of the services"), false)
	}
	signed, err := m.cfg.Signer.Sign(services)
	if err != nil {
		var rejected *RejectedError
		return nil, structs.NewRecoverableError(err, !errors.As(err, &rejected))
	}
	out := make(map[string]token, len(services))
	for _, name := range services {
		meta := map[string]string{"alloc_id": m.cfg.AllocID, "task": m.cfg.Task, "service": name}
		login, err := m.cfg.Login.Login(ctx, signed[name].JWT, meta)
		if err != nil {
			return out, err
		}
		out[name] = newToken(login, time.Now())
	}
	return out, nil
}

// startRenewal starts the renewal one time, and wakes it for new tokens. The
// caller holds the lock.
func (m *Manager) startRenewal() {
	if !m.renewing {
		m.renewing = true
		go m.renew()
	}
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

// renew replaces each token before it expires, until the manager stops.
func (m *Manager) renew() {
	for m.ctx.Err() == nil {
		name, at := m.next()
		if name == "" {
			if !m.wait(time.Duration(-1)) {
				return
			}
			continue
		}
		if !m.wait(max(time.Until(at), 0)) {
			return
		}
		if m.due(name) {
			m.renewOne(name)
		}
	}
}

// next returns the service whose token the manager must replace first, and
// the time of the new login. The name is empty when no token expires.
func (m *Manager) next() (string, time.Time) {
	m.lock.Lock()
	defer m.lock.Unlock()
	var name string
	var at time.Time
	for _, n := range slices.Sorted(maps.Keys(m.tokens)) {
		t := m.tokens[n]
		if !t.RenewAt.IsZero() && (name == "" || t.RenewAt.Before(at)) {
			name, at = n, t.RenewAt
		}
	}
	return name, at
}

// due tells if the manager must replace the token of the service now.
func (m *Manager) due(name string) bool {
	m.lock.Lock()
	defer m.lock.Unlock()
	t, ok := m.tokens[name]
	return ok && !t.RenewAt.IsZero() && !time.Now().Before(t.RenewAt)
}

// wait waits for the time d (a negative d means no time limit), for new
// tokens, or for the stop. It returns false at the stop.
func (m *Manager) wait(d time.Duration) bool {
	var timer <-chan time.Time
	if d >= 0 {
		t := time.NewTimer(d)
		defer t.Stop()
		timer = t.C
	}
	select {
	case <-m.ctx.Done():
		return false
	case <-m.wake:
		return true
	case <-timer:
		return true
	}
}

// renewOne refreshes the token of the service. When OpenMiso refuses the
// refresh, it logs in again, stores the new token, tells the caller, and logs
// out the old token after the delay. The service keeps its old token until the
// new login works.
func (m *Manager) renewOne(name string) {
	if m.refreshUntilExpiry(name) {
		return
	}
	got, err := m.loginUntilStop(name)
	if err != nil {
		m.lock.Lock()
		if t, ok := m.tokens[name]; ok {
			t.RenewAt = time.Time{}
			m.tokens[name] = t
		}
		m.lock.Unlock()
		m.logger.Info("stopped the renewal of the OpenMiso token of a service", "service", name, "reason", err)
		return
	}
	m.lock.Lock()
	old, ok := m.tokens[name]
	if !ok || m.closed {
		m.lock.Unlock()
		m.logout(m.ctx, got)
		return
	}
	m.tokens[name] = got
	m.persistLocked()
	m.lock.Unlock()

	if m.cfg.Listener != nil {
		m.cfg.Listener.TokensRenewed()
	}
	// The services use the new token now. A stop during the delay logs out
	// the old token at once, because Close only knows the new token.
	if !sleepContext(m.ctx, m.logoutDelay) {
		m.logger.Debug("the manager stopped in the logout delay")
	}
	m.logout(m.ctx, old)
}

// refreshUntilExpiry gives the token of the service a new expiry time
// (ADR-0051). After a recoverable error it tries again, while the token is
// valid. It returns false when the manager must log in again: OpenMiso refused
// the refresh, the servers refused the identity, or the token expired.
func (m *Manager) refreshUntilExpiry(name string) bool {
	m.lock.Lock()
	old, ok := m.tokens[name]
	m.lock.Unlock()
	if !ok {
		return true
	}
	for try := 0; backoff(m.ctx, try); try++ {
		if old.expired(time.Now()) {
			return false
		}
		got, err := m.refresh(m.ctx, name, old)
		if err == nil {
			m.keepRefreshed(name, old, got)
			return true
		}
		if !structs.IsRecoverable(err) {
			m.logger.Info("cannot refresh the OpenMiso token of a service: log in again", "service", name, "error", err)
			return false
		}
		m.logger.Warn("failed to refresh the OpenMiso token of a service", "service", name, "error", err)
	}
	return false
}

// refresh gets a new JWT for the service and refreshes its token with it.
func (m *Manager) refresh(ctx context.Context, name string, old token) (token, error) {
	if m.cfg.Signer == nil {
		return token{}, structs.NewRecoverableError(errors.New("the client cannot sign the identities of the services"), false)
	}
	signed, err := m.cfg.Signer.Sign([]string{name})
	if err != nil {
		var rejected *RejectedError
		return token{}, structs.NewRecoverableError(err, !errors.As(err, &rejected))
	}
	jwt := signed[name]
	if jwt == nil {
		return token{}, structs.NewRecoverableError(fmt.Errorf("the servers returned no identity for service %q", name), true)
	}
	got, err := m.cfg.Login.Refresh(ctx, old.Secret, jwt.JWT)
	if err != nil {
		return token{}, err
	}
	return newToken(got, time.Now()), nil
}

// keepRefreshed stores the new times of the token of the service. The secret
// does not change, so the registration of the service does not change. It
// does nothing when the manager closed or when another token replaced it.
func (m *Manager) keepRefreshed(name string, old, refreshed token) {
	m.lock.Lock()
	defer m.lock.Unlock()
	current, ok := m.tokens[name]
	if !ok || m.closed || current.Secret != old.Secret {
		return
	}
	m.tokens[name] = refreshed
	m.persistLocked()
}

// loginUntilStop logs in for the service until it gets a token. It returns
// an error when the manager stops or when the servers refuse the identity.
func (m *Manager) loginUntilStop(name string) (token, error) {
	for try := 0; backoff(m.ctx, try); try++ {
		got, err := m.login(m.ctx, []string{name})
		if err == nil {
			return got[name], nil
		}
		if !structs.IsRecoverable(err) {
			return token{}, err
		}
		m.logger.Warn("failed to replace the OpenMiso token of a service before its expiry", "service", name, "error", err)
	}
	return token{}, m.ctx.Err()
}

// logout deletes the token. It also works after the end of ctx, because a
// stopped workload must not keep its tokens.
func (m *Manager) logout(ctx context.Context, t token) {
	if t.Secret == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), logoutTimeout)
	defer cancel()
	var last error
	for try := 0; backoff(ctx, try); try++ {
		last = m.cfg.Login.Logout(ctx, t.Secret)
		if last == nil || !structs.IsRecoverable(last) {
			break
		}
	}
	if last != nil {
		m.logger.Warn("failed to delete the OpenMiso token of a service", "error", last)
	}
}

// load reads the tokens of the state file. When the file does not exist, the
// manager has no tokens.
func (m *Manager) load() error {
	if m.cfg.StateFile == "" {
		return nil
	}
	body, err := os.ReadFile(m.cfg.StateFile)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	tokens := map[string]token{}
	if err := json.Unmarshal(body, &tokens); err != nil {
		return err
	}
	m.tokens = tokens
	return nil
}

// persistLocked writes the tokens to the state file. A failure only gives a
// log line: then a restart of the agent cannot log out the tokens, and they
// stay until they expire. The caller holds the lock.
func (m *Manager) persistLocked() {
	if m.cfg.StateFile == "" {
		return
	}
	if err := writeState(m.cfg.StateFile, m.tokens); err != nil {
		m.logger.Warn("failed to write the OpenMiso tokens of the services", "error", err)
	}
}

// writeState replaces the state file with the tokens.
func writeState(path string, tokens map[string]token) error {
	body, err := json.Marshal(tokens) //nolint:gosec // G117: the file keeps the secrets on purpose, with the mode 0600, for a restart of the client.
	if err != nil {
		return err
	}
	next := path + ".new"
	if err := os.WriteFile(next, body, stateFileMode); err != nil {
		return fmt.Errorf("failed to write %s: %w", next, err)
	}
	if err := os.Rename(next, path); err != nil {
		return errors.Join(err, os.Remove(next))
	}
	return nil
}

// backoff waits before the try with the number try. It returns false when
// ctx ends.
func backoff(ctx context.Context, try int) bool {
	wait := time.Duration(0)
	switch try {
	case 0:
	case 1:
		wait = 100 * time.Millisecond
	default:
		wait = min(time.Duration(try)*backoffBaseline, backoffLimit)
	}
	return sleepContext(ctx, wait)
}

// sleepContext waits for the time d. It returns false when ctx ends first.
func sleepContext(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
