// SPDX-License-Identifier: MPL-2.0

package config

import (
	"testing"
	"time"

	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
)

// TestConsulConfig_JWT checks the defaults and the copy of the settings of
// the workload identity login to OpenMiso (ADR-0046).
func TestConsulConfig_JWT(t *testing.T) {
	ci.Parallel(t)

	var none *ConsulConfig
	must.Eq(t, DefaultMisoJWTAuthMethod, none.JWTAuthMethodName())
	must.Eq(t, []string{DefaultMisoAudience}, none.IdentityConfig().Audience)

	c := DefaultConsulConfig()
	must.Eq(t, DefaultMisoJWTAuthMethod, c.JWTAuthMethodName())
	must.Eq(t, &MisoIdentityConfig{Audience: []string{DefaultMisoAudience}}, c.IdentityConfig())

	c.JWTAuthMethod = "jwt-a"
	c.DefaultIdentity = &MisoIdentityConfig{Audience: []string{"miso"}, TTL: time.Minute}
	cp := c.Copy()
	must.Eq(t, "jwt-a", cp.JWTAuthMethodName())
	must.Eq(t, c.DefaultIdentity, cp.IdentityConfig())
	cp.DefaultIdentity.Audience[0] = "other"
	must.Eq(t, "miso", c.DefaultIdentity.Audience[0])
}
