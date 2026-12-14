// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package config

import (
	"time"

	vault "github.com/openbao/openbao/api/v2"
)

const (
	// DefaultVaultConnectRetryIntv is the retry interval between trying to
	// connect to Vault
	DefaultVaultConnectRetryIntv = 30 * time.Second
)

// VaultConfig contains the configuration information necessary to
// communicate with Vault. A task logs in to Vault with the JWT of its
// workload identity, and the client renews the token (ADR-0039).
type VaultConfig struct {
	// Enabled enables or disables Vault support.
	Enabled *bool

	// Namespace sets the Vault namespace used for all calls against the
	// Vault API. If this is unset, then Nomad does not use Vault namespaces.
	Namespace string `mapstructure:"namespace"`

	// Addr is the address of the local Vault agent. This should be a complete
	// URL such as "http://vault.example.com"
	Addr string

	// ConnectionRetryIntv is the interval to wait before re-attempting to
	// connect to Vault.
	ConnectionRetryIntv time.Duration

	// TLSCaFile is the path to a PEM-encoded CA cert file to use to verify the
	// Vault server SSL certificate.
	TLSCaFile string

	// TLSCaFile is the path to a directory of PEM-encoded CA cert files to
	// verify the Vault server SSL certificate.
	TLSCaPath string

	// TLSCertFile is the path to the certificate for Vault communication
	TLSCertFile string

	// TLSKeyFile is the path to the private key for Vault communication
	TLSKeyFile string

	// TLSSkipVerify enables or disables SSL verification
	TLSSkipVerify *bool

	// TLSServerName, if set, is used to set the SNI host when connecting via TLS.
	TLSServerName string

	// DefaultIdentity is the audience and the TTL of the identity
	// "vault_default" that the servers give to each task with a vault
	// block (ADR-0038). Without it, the audience is "openbao" and the TTL
	// is 1 hour (ADR-0039).
	DefaultIdentity *VaultIdentityConfig

	// JWTAuthPath is the mount path of the jwt auth method in Vault. A
	// client logs in at auth/<JWTAuthPath>/login. The default is
	// "jwt-ronin".
	JWTAuthPath string
}

// DefaultVaultConfig returns the canonical defaults for the Nomad
// `vault` configuration.
func DefaultVaultConfig() *VaultConfig {
	return &VaultConfig{
		Addr:                "https://vault.service.consul:8200",
		ConnectionRetryIntv: DefaultVaultConnectRetryIntv,
	}
}

// IsEnabled returns whether the config enables Vault integration
func (c *VaultConfig) IsEnabled() bool {
	return c.Enabled != nil && *c.Enabled
}

// ApiConfig returns a Vault configuration for the OpenBao client module.
//
// NewConfig of the OpenBao client reads no BAO_* or VAULT_* environment
// variable, and the client from it reads no token or namespace from the
// environment. So the agent configuration alone sets the client (ADR-0026).
func (c *VaultConfig) ApiConfig() (*vault.Config, error) {
	conf := vault.NewConfig()
	if conf.Error != nil {
		return nil, conf.Error
	}
	tlsConf := &vault.TLSConfig{
		CACert:        c.TLSCaFile,
		CAPath:        c.TLSCaPath,
		ClientCert:    c.TLSCertFile,
		ClientKey:     c.TLSKeyFile,
		TLSServerName: c.TLSServerName,
	}
	if c.TLSSkipVerify != nil {
		tlsConf.Insecure = *c.TLSSkipVerify
	} else {
		tlsConf.Insecure = false
	}

	if err := conf.ConfigureTLS(tlsConf); err != nil {
		return nil, err
	}

	conf.Address = c.Addr
	return conf, nil
}

// Copy returns a copy of this Vault config.
func (c *VaultConfig) Copy() *VaultConfig {
	if c == nil {
		return nil
	}

	nc := new(VaultConfig)
	*nc = *c
	nc.DefaultIdentity = c.DefaultIdentity.Copy()
	return nc
}

// Equal compares two Vault configurations and returns a boolean indicating
// if they are equal.
func (c *VaultConfig) Equal(b *VaultConfig) bool {
	if c == nil && b != nil {
		return false
	}
	if c != nil && b == nil {
		return false
	}

	if c.Enabled == nil || b.Enabled == nil {
		if c.Enabled != b.Enabled {
			return false
		}
	} else if *c.Enabled != *b.Enabled {
		return false
	}

	if c.Namespace != b.Namespace {
		return false
	}
	if c.Addr != b.Addr {
		return false
	}
	if c.ConnectionRetryIntv.Nanoseconds() != b.ConnectionRetryIntv.Nanoseconds() {
		return false
	}
	if c.TLSCaFile != b.TLSCaFile {
		return false
	}
	if c.TLSCaPath != b.TLSCaPath {
		return false
	}
	if c.TLSCertFile != b.TLSCertFile {
		return false
	}
	if c.TLSKeyFile != b.TLSKeyFile {
		return false
	}

	if c.TLSSkipVerify == nil || b.TLSSkipVerify == nil {
		if c.TLSSkipVerify != b.TLSSkipVerify {
			return false
		}
	} else if *c.TLSSkipVerify != *b.TLSSkipVerify {
		return false
	}

	if c.TLSServerName != b.TLSServerName {
		return false
	}

	return vaultJWTEqual(c, b)
}
