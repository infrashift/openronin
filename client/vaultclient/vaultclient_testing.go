// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package vaultclient

import (
	"sync"

	vaultapi "github.com/openbao/openbao/api/v2"
)

// MockVaultClient is used for testing the vaultclient integration and is safe
// for concurrent access.
type MockVaultClient struct {
	// stoppedTokens tracks the tokens that have stopped renewing
	stoppedTokens []string

	// renewTokens are the tokens that have been renewed and their error
	// channels
	renewTokens map[string]chan error

	// renewTokenErrors is used to return an error when the RenewToken is called
	// with the given token
	renewTokenErrors map[string]error

	// loginErr is the error of LoginWithJWT.
	loginErr error

	// loginErrs are the errors of the next calls of LoginWithJWT, in
	// order. They come before loginErr.
	loginErrs []error

	// loginToken is the token of LoginWithJWT, when it is not empty.
	loginToken string

	// loginGate holds LoginWithJWT until the channel closes, when it is
	// not nil.
	loginGate <-chan struct{}

	// logins records the JWT of each call of LoginWithJWT.
	logins []string

	mu sync.Mutex
}

// NewMockVaultClient returns a MockVaultClient for the tests.
func NewMockVaultClient() *MockVaultClient { return &MockVaultClient{} }

func (vc *MockVaultClient) RenewToken(token string, interval int) (<-chan error, error) {
	vc.mu.Lock()
	defer vc.mu.Unlock()

	if err, ok := vc.renewTokenErrors[token]; ok {
		return nil, err
	}

	renewCh := make(chan error)
	if vc.renewTokens == nil {
		vc.renewTokens = make(map[string]chan error, 10)
	}
	vc.renewTokens[token] = renewCh
	return renewCh, nil
}

func (vc *MockVaultClient) SetRenewTokenError(token string, err error) {
	vc.mu.Lock()
	defer vc.mu.Unlock()

	if vc.renewTokenErrors == nil {
		vc.renewTokenErrors = make(map[string]error, 10)
	}

	vc.renewTokenErrors[token] = err
}

func (vc *MockVaultClient) StopRenewToken(token string) error {
	vc.mu.Lock()
	defer vc.mu.Unlock()

	vc.stoppedTokens = append(vc.stoppedTokens, token)
	return nil
}

func (vc *MockVaultClient) Start() {}

// LoginWithJWT records the JWT. It waits for the gate of SetLoginGate. It
// returns the next error of SetLoginErrors, the error of SetLoginError, the
// token of SetLoginToken, or a token that names the role and the JWT.
func (vc *MockVaultClient) LoginWithJWT(_, role, jwt string) (string, error) {
	vc.mu.Lock()
	gate := vc.loginGate
	vc.mu.Unlock()
	if gate != nil {
		<-gate
	}

	vc.mu.Lock()
	defer vc.mu.Unlock()
	vc.logins = append(vc.logins, jwt)
	if len(vc.loginErrs) > 0 {
		err := vc.loginErrs[0]
		vc.loginErrs = vc.loginErrs[1:]
		return "", err
	}
	if vc.loginErr != nil {
		return "", vc.loginErr
	}
	if vc.loginToken != "" {
		return vc.loginToken, nil
	}
	return role + ":" + jwt, nil
}

// SetLoginError sets the error of LoginWithJWT.
func (vc *MockVaultClient) SetLoginError(err error) {
	vc.mu.Lock()
	defer vc.mu.Unlock()
	vc.loginErr = err
}

// SetLoginErrors sets the errors of the next calls of LoginWithJWT.
func (vc *MockVaultClient) SetLoginErrors(errs ...error) {
	vc.mu.Lock()
	defer vc.mu.Unlock()
	vc.loginErrs = append([]error(nil), errs...)
}

// SetLoginToken sets the token of LoginWithJWT.
func (vc *MockVaultClient) SetLoginToken(token string) {
	vc.mu.Lock()
	defer vc.mu.Unlock()
	vc.loginToken = token
}

// SetLoginGate makes LoginWithJWT wait until gate closes.
func (vc *MockVaultClient) SetLoginGate(gate <-chan struct{}) {
	vc.mu.Lock()
	defer vc.mu.Unlock()
	vc.loginGate = gate
}

// Logins returns the JWT of each call of LoginWithJWT.
func (vc *MockVaultClient) Logins() []string {
	vc.mu.Lock()
	defer vc.mu.Unlock()
	return append([]string(nil), vc.logins...)
}

func (vc *MockVaultClient) Stop() {}

func (vc *MockVaultClient) GetConsulACL(string, string) (*vaultapi.Secret, error) { return nil, nil }

// StoppedTokens tracks the tokens that have stopped renewing
func (vc *MockVaultClient) StoppedTokens() []string {
	vc.mu.Lock()
	defer vc.mu.Unlock()
	return vc.stoppedTokens
}

// RenewTokens are the tokens that have been renewed and their error
// channels
func (vc *MockVaultClient) RenewTokens() map[string]chan error {
	vc.mu.Lock()
	defer vc.mu.Unlock()
	return vc.renewTokens
}

// RenewTokenErrors is used to return an error when the RenewToken is called
// with the given token
func (vc *MockVaultClient) RenewTokenErrors() map[string]error {
	vc.mu.Lock()
	defer vc.mu.Unlock()
	return vc.renewTokenErrors
}
