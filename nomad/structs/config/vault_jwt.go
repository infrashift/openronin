// SPDX-License-Identifier: MPL-2.0

package config

import (
	"slices"
	"time"
)

// DefaultVaultJWTAuthPath is the default mount path of the jwt auth method
// in Vault (ADR-0038).
const DefaultVaultJWTAuthPath = "jwt-ronin"

// DefaultVaultAudience is the default audience of the identity
// vault_default (ADR-0039).
const DefaultVaultAudience = "openbao"

// VaultIdentityConfig is the identity that the servers give to each task
// with a vault block (ADR-0038).
type VaultIdentityConfig struct {
	// Audience is the list of values of the "aud" claim. The bound
	// audiences of the Vault role must have one of them.
	Audience []string

	// TTL is the time from the signature of the token to its expiry. Zero
	// means the default TTL of a named identity.
	TTL time.Duration
}

// Copy returns a copy of the identity configuration.
func (c *VaultIdentityConfig) Copy() *VaultIdentityConfig {
	if c == nil {
		return nil
	}
	return &VaultIdentityConfig{Audience: slices.Clone(c.Audience), TTL: c.TTL}
}

// Equal tells if two identity configurations are equal.
func (c *VaultIdentityConfig) Equal(o *VaultIdentityConfig) bool {
	if c == nil || o == nil {
		return c == o
	}
	return slices.Equal(c.Audience, o.Audience) && c.TTL == o.TTL
}

// IdentityConfig returns the identity that the servers give to each task
// with a vault block: DefaultIdentity, or the audience "openbao" with the
// default TTL (ADR-0039).
func (c *VaultConfig) IdentityConfig() *VaultIdentityConfig {
	if c.DefaultIdentity != nil {
		return c.DefaultIdentity
	}
	return &VaultIdentityConfig{Audience: []string{DefaultVaultAudience}}
}

// JWTAuthBackendPath returns the mount path of the jwt auth method.
func (c *VaultConfig) JWTAuthBackendPath() string {
	if c.JWTAuthPath == "" {
		return DefaultVaultJWTAuthPath
	}
	return c.JWTAuthPath
}

// vaultJWTEqual tells if the JWT settings of two configurations are equal.
func vaultJWTEqual(c, b *VaultConfig) bool {
	return c.DefaultIdentity.Equal(b.DefaultIdentity) && c.JWTAuthPath == b.JWTAuthPath
}
