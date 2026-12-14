// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package config

import (
	"testing"
	"time"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/pointer"
	vaultapi "github.com/openbao/openbao/api/v2"
	"github.com/shoenig/test/must"
)

func TestVaultConfig_Equals(t *testing.T) {
	ci.Parallel(t)

	c1 := &VaultConfig{
		Enabled:              pointer.Of(false),
		Token:                "1",
		Role:                 "1",
		Namespace:            "1",
		AllowUnauthenticated: pointer.Of(true),
		TaskTokenTTL:         "1",
		Addr:                 "1",
		ConnectionRetryIntv:  time.Second,
		TLSCaFile:            "1",
		TLSCaPath:            "1",
		TLSCertFile:          "1",
		TLSKeyFile:           "1",
		TLSSkipVerify:        pointer.Of(true),
		TLSServerName:        "1",
	}

	c2 := &VaultConfig{
		Enabled:              pointer.Of(false),
		Token:                "1",
		Role:                 "1",
		Namespace:            "1",
		AllowUnauthenticated: pointer.Of(true),
		TaskTokenTTL:         "1",
		Addr:                 "1",
		ConnectionRetryIntv:  time.Second,
		TLSCaFile:            "1",
		TLSCaPath:            "1",
		TLSCertFile:          "1",
		TLSKeyFile:           "1",
		TLSSkipVerify:        pointer.Of(true),
		TLSServerName:        "1",
	}

	must.Equal(t, c1, c2)

	c3 := &VaultConfig{
		Enabled:              pointer.Of(true),
		Token:                "1",
		Role:                 "1",
		Namespace:            "1",
		AllowUnauthenticated: pointer.Of(true),
		TaskTokenTTL:         "1",
		Addr:                 "1",
		ConnectionRetryIntv:  time.Second,
		TLSCaFile:            "1",
		TLSCaPath:            "1",
		TLSCertFile:          "1",
		TLSKeyFile:           "1",
		TLSSkipVerify:        pointer.Of(true),
		TLSServerName:        "1",
	}

	c4 := &VaultConfig{
		Enabled:              pointer.Of(false),
		Token:                "1",
		Role:                 "1",
		Namespace:            "1",
		AllowUnauthenticated: pointer.Of(true),
		TaskTokenTTL:         "1",
		Addr:                 "1",
		ConnectionRetryIntv:  time.Second,
		TLSCaFile:            "1",
		TLSCaPath:            "1",
		TLSCertFile:          "1",
		TLSKeyFile:           "1",
		TLSSkipVerify:        pointer.Of(true),
		TLSServerName:        "1",
	}

	must.NotEqual(t, c3, c4)
}

// TestVaultConfig_ApiConfigIgnoresEnvironment checks that the client
// configuration comes only from the agent configuration (ADR-0026). The
// OpenBao client reads BAO_* and VAULT_* variables only when the caller asks
// for them.
func TestVaultConfig_ApiConfigIgnoresEnvironment(t *testing.T) {
	for _, prefix := range []string{"BAO_", "VAULT_"} {
		t.Setenv(prefix+"ADDR", "https://env.example:8200")
		t.Setenv(prefix+"TOKEN", "env-token")
		t.Setenv(prefix+"NAMESPACE", "env-namespace")
		t.Setenv(prefix+"MAX_RETRIES", "9")
	}

	c := &VaultConfig{Addr: "https://config.example:8200"}
	conf, err := c.ApiConfig()
	must.NoError(t, err)
	must.Eq(t, "https://config.example:8200", conf.Address)
	must.Eq(t, 2, conf.MaxRetries)

	client, err := vaultapi.NewClient(conf)
	must.NoError(t, err)
	must.Eq(t, "", client.Token())
	must.Eq(t, "", client.Namespace())
}

// TestVaultConfig_JWT checks the JWT settings of the Vault configuration
// (ADR-0038).
func TestVaultConfig_JWT(t *testing.T) {
	ci.Parallel(t)

	c := &VaultConfig{Enabled: pointer.Of(true)}
	must.Eq(t, DefaultVaultJWTAuthPath, c.JWTAuthBackendPath())
	must.False(t, c.UsesWorkloadIdentity())
	must.True(t, c.UsesTokenFlow())

	c.DefaultIdentity = &VaultIdentityConfig{Audience: []string{"openbao"}, TTL: time.Hour}
	c.JWTAuthPath = "jwt-a"
	must.Eq(t, "jwt-a", c.JWTAuthBackendPath())
	must.True(t, c.UsesWorkloadIdentity())
	must.False(t, c.UsesTokenFlow())
	c.Token = "t"
	must.True(t, c.UsesTokenFlow())

	cp := c.Copy()
	must.True(t, c.Equal(cp))
	cp.DefaultIdentity.Audience[0] = "vault"
	must.Eq(t, "openbao", c.DefaultIdentity.Audience[0])
	must.False(t, c.Equal(cp))
	cp = c.Copy()
	cp.JWTAuthPath = "jwt-b"
	must.False(t, c.Equal(cp))

	var none *VaultConfig
	must.False(t, none.UsesWorkloadIdentity())
	must.False(t, none.UsesTokenFlow())
}
