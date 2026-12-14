// SPDX-License-Identifier: MPL-2.0

package vaultclient

import (
	"errors"
	"fmt"
	"net/http"

	vaultapi "github.com/openbao/openbao/api/v2"

	"github.com/infrashift/openronin/nomad/structs"
)

// LoginWithJWT logs in to the jwt auth method at
// auth/<JWTAuthPath>/login with the JWT of a workload identity (ADR-0038).
// It returns the Vault token. When role is empty, Vault uses the default
// role of the auth method. A 4xx response is an error that the client does
// not try again, because another try gives the same result.
func (c *vaultClient) LoginWithJWT(namespace, role, jwt string) (string, error) {
	if !c.config.IsEnabled() {
		return "", errors.New("vault client not enabled")
	}
	if !c.isRunning() {
		return "", errors.New("vault client is not running")
	}
	client, err := c.client.Clone()
	if err != nil {
		return "", fmt.Errorf("failed to copy the vault client: %w", err)
	}
	client.ClearToken()
	if namespace != "" {
		client.SetNamespace(namespace)
	}
	path := "auth/" + c.config.JWTAuthBackendPath() + "/login"
	secret, err := client.Logical().Write(path, map[string]any{"role": role, "jwt": jwt})
	if err != nil {
		return "", loginError(err)
	}
	if secret == nil || secret.Auth == nil || secret.Auth.ClientToken == "" {
		return "", structs.NewRecoverableError(errors.New("the vault login returned no token"), true)
	}
	return secret.Auth.ClientToken, nil
}

// loginError marks a login error as recoverable unless Vault refused the
// request with a 4xx status.
func loginError(err error) error {
	err = fmt.Errorf("failed to log in to vault with a workload identity: %w", err)
	var resp *vaultapi.ResponseError
	if errors.As(err, &resp) && resp.StatusCode >= http.StatusBadRequest && resp.StatusCode < http.StatusInternalServerError {
		return structs.NewRecoverableError(err, false)
	}
	return structs.NewRecoverableError(err, true)
}
