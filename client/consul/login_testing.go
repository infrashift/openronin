// SPDX-License-Identifier: MPL-2.0

package consul

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/infrashift/openronin/helper/uuid"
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
