// SPDX-License-Identifier: MPL-2.0

package consul

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/infrashift/openmiso/api"

	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/nomad/structs/config"
)

// LoginToken is an OpenMiso token that a login made.
type LoginToken struct {
	// SecretID is the secret of the token.
	SecretID string

	// TTL is the lifetime of the token. Zero means that it does not expire.
	TTL time.Duration
}

// LoginAPI logs in to OpenMiso with the workload identity of a task
// (ADR-0046).
type LoginAPI interface {
	// Login gets a token for the JWT. OpenMiso writes meta in the
	// description of the token. An error that another try cannot repair is
	// not recoverable.
	Login(ctx context.Context, jwt string, meta map[string]string) (*LoginToken, error)

	// Refresh gives a token that Login made a new expiry time. The JWT must
	// be a new JWT of the same identity. The token keeps its secret
	// (ADR-0051). An error that another try cannot repair is not
	// recoverable: then the caller must log in again.
	Refresh(ctx context.Context, secretID, jwt string) (*LoginToken, error)

	// Logout deletes a token that Login made.
	Logout(ctx context.Context, secretID string) error
}

// loginClient is the LoginAPI of an OpenMiso agent.
type loginClient struct {
	client *api.Client
	method string
}

// NewLoginClient returns a client that logs in with the jwt auth method of
// the configuration. The client does not use the token of the configuration.
// It always uses the namespace "default", because only an auth method in that
// namespace can put a token in another namespace.
func NewLoginClient(conf *config.ConsulConfig) (LoginAPI, error) {
	return newLoginClient(conf, conf.JWTAuthMethodName())
}

// NewGatewayLoginClient returns a client that logs in with the gateway auth
// method of the configuration. A server uses it to write the configuration
// entry of a gateway (ADR-0052). As NewLoginClient, it does not use the token
// of the configuration, and it logs in at the namespace "default". Only a
// token in that namespace can have mesh:write.
func NewGatewayLoginClient(conf *config.ConsulConfig) (LoginAPI, error) {
	return newLoginClient(conf, conf.GatewayAuthMethodName())
}

// newLoginClient returns a client that logs in with the auth method.
func newLoginClient(conf *config.ConsulConfig, method string) (LoginAPI, error) {
	apiConf, err := conf.ApiConfig()
	if err != nil {
		return nil, err
	}
	apiConf.Token = ""
	apiConf.Namespace = ""
	client, err := api.NewClient(apiConf)
	if err != nil {
		return nil, err
	}
	return &loginClient{client: client, method: method}, nil
}

func (c *loginClient) Login(ctx context.Context, jwt string, meta map[string]string) (*LoginToken, error) {
	params := &api.ACLLoginParams{AuthMethod: c.method, BearerToken: jwt, Meta: meta}
	token, _, err := c.client.ACL().Login(params, (&api.WriteOptions{}).WithContext(ctx))
	if err != nil {
		err = fmt.Errorf("failed to log in to OpenMiso with the auth method %q: %w", c.method, err)
		return nil, structs.NewRecoverableError(err, !isRefused(err))
	}
	if token == nil || token.SecretID == "" {
		return nil, structs.NewRecoverableError(errors.New("the OpenMiso login returned no token"), true)
	}
	out := &LoginToken{SecretID: token.SecretID}
	if token.ExpirationTime != nil {
		// Both times come from the clock of the server.
		out.TTL = max(token.ExpirationTime.Sub(token.CreateTime), time.Second)
	}
	return out, nil
}

func (c *loginClient) Refresh(ctx context.Context, secretID, jwt string) (*LoginToken, error) {
	params := &api.ACLLoginParams{AuthMethod: c.method, BearerToken: jwt}
	opts := (&api.WriteOptions{Token: secretID}).WithContext(ctx)
	token, _, err := c.client.ACL().Refresh(params, opts)
	if err != nil {
		err = fmt.Errorf("failed to refresh the OpenMiso token with the auth method %q: %w", c.method, err)
		return nil, structs.NewRecoverableError(err, !isRefused(err))
	}
	if token == nil || token.SecretID != secretID {
		return nil, structs.NewRecoverableError(errors.New("the OpenMiso refresh returned another token"), false)
	}
	out := &LoginToken{SecretID: token.SecretID}
	if token.ExpirationTime != nil {
		// OpenMiso gives the time from the refresh to the expiry, so the
		// clock of the client does not matter.
		out.TTL = max(token.ExpirationTTL, time.Second)
	}
	return out, nil
}

func (c *loginClient) Logout(ctx context.Context, secretID string) error {
	opts := (&api.WriteOptions{Token: secretID}).WithContext(ctx)
	if _, err := c.client.ACL().Logout(opts); err != nil {
		err = fmt.Errorf("failed to log out of OpenMiso: %w", err)
		return structs.NewRecoverableError(err, !isRefused(err))
	}
	return nil
}

// isRefused tells if OpenMiso refused the request with a 4xx status, so
// another try gives the same result. The rate limit is not a refusal.
func isRefused(err error) bool {
	var status api.StatusError
	return errors.As(err, &status) && status.Code >= http.StatusBadRequest &&
		status.Code < http.StatusInternalServerError && status.Code != http.StatusTooManyRequests
}
