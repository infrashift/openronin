// SPDX-License-Identifier: MPL-2.0

package consul

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/infrashift/openronin/helper/uuid"
	"github.com/infrashift/openronin/nomad/structs"
)

// MockLoginClient is a LoginAPI for tests. Each login makes a new token.
type MockLoginClient struct {
	lock    sync.Mutex
	ttl     time.Duration
	err     error
	errs    int
	jwts    []string
	tokens  []string
	logouts []string

	// refreshes has the token of each refresh that worked. refreshErr and
	// refreshErrs make the next refreshes fail.
	refreshes   []string
	refreshErr  error
	refreshErrs int
}

// errMockRefreshRefused is the error of a refresh of a token that the mock
// does not know, or that it logged out.
var errMockRefreshRefused = NewMockRefusal("the token does not exist") // semscope: allow(NASA-P10-06) a sentinel error of the mock

// NewMockRefusal returns an error that is not recoverable, as a 4xx reply of
// OpenMiso.
func NewMockRefusal(msg string) error {
	return structs.NewRecoverableError(errors.New(msg), false)
}

// NewMockLoginClient returns a client that makes tokens with the TTL.
func NewMockLoginClient(ttl time.Duration) *MockLoginClient {
	return &MockLoginClient{ttl: ttl}
}

// FailLogins makes the next count logins fail with the error.
func (m *MockLoginClient) FailLogins(count int, err error) {
	m.lock.Lock()
	defer m.lock.Unlock()
	m.errs, m.err = count, err
}

// Login records the JWT and returns a new token, or the error.
func (m *MockLoginClient) Login(ctx context.Context, jwt string, _ map[string]string) (*LoginToken, error) {
	m.lock.Lock()
	defer m.lock.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.jwts = append(m.jwts, jwt)
	if m.errs > 0 {
		m.errs--
		return nil, m.err
	}
	token := uuid.Generate()
	m.tokens = append(m.tokens, token)
	return &LoginToken{SecretID: token, TTL: m.ttl}, nil
}

// FailRefreshes makes the next count refreshes fail with the error.
func (m *MockLoginClient) FailRefreshes(count int, err error) {
	m.lock.Lock()
	defer m.lock.Unlock()
	m.refreshErrs, m.refreshErr = count, err
}

// Refresh records the token and returns it with the TTL. It refuses a token
// that no login made, and a token after its logout.
func (m *MockLoginClient) Refresh(ctx context.Context, secretID, jwt string) (*LoginToken, error) {
	m.lock.Lock()
	defer m.lock.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if jwt == "" {
		return nil, NewMockRefusal("the refresh has no JWT")
	}
	if m.refreshErrs > 0 {
		m.refreshErrs--
		return nil, m.refreshErr
	}
	if !slices.Contains(m.tokens, secretID) || slices.Contains(m.logouts, secretID) {
		return nil, errMockRefreshRefused
	}
	m.refreshes = append(m.refreshes, secretID)
	return &LoginToken{SecretID: secretID, TTL: m.ttl}, nil
}

// Refreshes returns the token of each refresh that worked.
func (m *MockLoginClient) Refreshes() []string {
	m.lock.Lock()
	defer m.lock.Unlock()
	return slices.Clone(m.refreshes)
}

// Logout records the token.
func (m *MockLoginClient) Logout(ctx context.Context, secretID string) error {
	m.lock.Lock()
	defer m.lock.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	m.logouts = append(m.logouts, secretID)
	return nil
}

// JWTs returns the JWT of each login.
func (m *MockLoginClient) JWTs() []string {
	m.lock.Lock()
	defer m.lock.Unlock()
	return slices.Clone(m.jwts)
}

// Tokens returns the token of each successful login.
func (m *MockLoginClient) Tokens() []string {
	m.lock.Lock()
	defer m.lock.Unlock()
	return slices.Clone(m.tokens)
}

// Logouts returns the token of each logout.
func (m *MockLoginClient) Logouts() []string {
	m.lock.Lock()
	defer m.lock.Unlock()
	return slices.Clone(m.logouts)
}
