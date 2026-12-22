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

// DefaultMisoGatewayAuthMethod is the default name of the jwt auth method
// of the gateway entries in OpenMiso. The servers log in to it (ADR-0052).
const DefaultMisoGatewayAuthMethod = "jwt-ronin-gateways"

// DefaultMisoGatewayAudience is the default audience of the identity of a
// gateway configuration entry (ADR-0052). It is not DefaultMisoAudience. So
// a task token cannot log in to the gateway auth method. Also a gateway
// token cannot log in to the auth method of the tasks.
const DefaultMisoGatewayAudience = "openmiso-gateways"

// DefaultMisoGatewayTTL is the default TTL of the identity of a gateway
// configuration entry (ADR-0052). The server uses the token at once and then
// logs it out.
const DefaultMisoGatewayTTL = 5 * time.Minute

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

// GatewayAuthMethodName returns the name of the jwt auth method that the
// servers log in to for the configuration entry of a gateway (ADR-0052).
func (c *ConsulConfig) GatewayAuthMethodName() string {
	if c == nil || c.GatewayAuthMethod == "" {
		return DefaultMisoGatewayAuthMethod
	}
	return c.GatewayAuthMethod
}

// GatewayIdentityConfig returns the identity of the gateway entries
// (ADR-0052). It is GatewayIdentity, or the audience "openmiso-gateways"
// with a TTL of 5 minutes. A zero TTL means 5 minutes.
func (c *ConsulConfig) GatewayIdentityConfig() *MisoIdentityConfig {
	out := &MisoIdentityConfig{Audience: []string{DefaultMisoGatewayAudience}, TTL: DefaultMisoGatewayTTL}
	if c == nil || c.GatewayIdentity == nil {
		return out
	}
	if len(c.GatewayIdentity.Audience) > 0 {
		out.Audience = slices.Clone(c.GatewayIdentity.Audience)
	}
	if c.GatewayIdentity.TTL > 0 {
		out.TTL = c.GatewayIdentity.TTL
	}
	return out
}
