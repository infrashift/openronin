// SPDX-License-Identifier: MPL-2.0

package config

import (
	"slices"
	"time"
)

// DefaultMisoJWTAuthMethod is the default name of the jwt auth method in
// OpenMiso (ADR-0046).
const DefaultMisoJWTAuthMethod = "jwt-ronin"

// DefaultMisoAudience is the default audience of the identity miso_default
// (ADR-0046).
const DefaultMisoAudience = "openmiso"

// MisoIdentityConfig is the identity that the servers give to each Connect
// task (ADR-0046).
type MisoIdentityConfig struct {
	// Audience is the list of values of the "aud" claim. The BoundAudiences
	// of the auth method must have one of them.
	Audience []string

	// TTL is the time from the signature of the token to its expiry. Zero
	// means the default TTL of a named identity.
	TTL time.Duration
}

// Copy returns a copy of the identity configuration.
func (c *MisoIdentityConfig) Copy() *MisoIdentityConfig {
	if c == nil {
		return nil
	}
	return &MisoIdentityConfig{Audience: slices.Clone(c.Audience), TTL: c.TTL}
}

// IdentityConfig returns the identity that the servers give to each Connect
// task: DefaultIdentity, or the audience "openmiso" with the default TTL.
func (c *ConsulConfig) IdentityConfig() *MisoIdentityConfig {
	if c == nil || c.DefaultIdentity == nil {
		return &MisoIdentityConfig{Audience: []string{DefaultMisoAudience}}
	}
	return c.DefaultIdentity
}

// JWTAuthMethodName returns the name of the jwt auth method.
func (c *ConsulConfig) JWTAuthMethodName() string {
	if c == nil || c.JWTAuthMethod == "" {
		return DefaultMisoJWTAuthMethod
	}
	return c.JWTAuthMethod
}
