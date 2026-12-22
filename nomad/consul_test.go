// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"errors"
	"testing"
	"time"

	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
	misologin "github.com/infrashift/openronin/client/consul"
	"github.com/infrashift/openronin/command/agent/consul"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/nomad/structs/config"
)

var _ ConsulConfigsAPI = (*consulConfigsAPI)(nil)

// gatewayJob returns a job with the gateway of the kind in the OpenMiso
// namespace, and the entry of the gateway.
func gatewayJob(kind, namespace string) (*structs.Job, *structs.GatewayConfigEntry) {
	gw := &structs.GatewayConfigEntry{Group: "web", Namespace: namespace, Service: "gw"}
	if kind == structs.GatewayKindIngress {
		gw.Ingress = new(structs.ConsulIngressConfigEntry)
	} else {
		gw.Terminating = &structs.ConsulTerminatingConfigEntry{
			Services: []*structs.ConsulLinkedService{{Name: "llm"}},
		}
	}
	job := &structs.Job{Region: "global", Namespace: "default", ID: "egress"}
	return job, gw
}

// TestConsulConfigsAPI_SetGatewayCE checks the writes without OpenMiso ACLs.
// The server writes with the token of its OpenMiso client.
func TestConsulConfigsAPI_SetGatewayCE(t *testing.T) {
	ci.Parallel(t)

	for _, kind := range []string{structs.GatewayKindIngress, structs.GatewayKindTerminating} {
		t.Run(kind, func(t *testing.T) {
			logger := testlog.Logger(t)
			configsAPI := consul.NewMockConfigsAPI(logger)
			c := NewConsulConfigsAPI(configsAPI, nil, logger)
			job, gw := gatewayJob(kind, "team-a")

			must.NoError(t, c.SetGatewayCE(t.Context(), job, gw))
			entry := configsAPI.Entry("gw")
			must.NotNil(t, entry)
			must.Eq(t, kind, entry.GetKind())
			must.Eq(t, "team-a", entry.GetNamespace())
			must.Eq(t, []string{""}, configsAPI.Tokens())

			configsAPI.SetError(errors.New("OpenMiso broke"))
			err := c.SetGatewayCE(t.Context(), job, gw)
			must.ErrorContains(t, err, `failed to write the `+kind+` config entry "gw" in the OpenMiso namespace "team-a": OpenMiso broke`)
		})
	}

	logger := testlog.Logger(t)
	configsAPI := consul.NewMockConfigsAPI(logger)
	configsAPI.SetError(errors.New("refused"))
	c := NewConsulConfigsAPI(configsAPI, nil, logger)
	job, gw := gatewayJob(structs.GatewayKindTerminating, "")
	must.ErrorContains(t, c.SetGatewayCE(t.Context(), job, gw), `in the OpenMiso namespace "default"`)

	c.Stop()
	must.ErrorContains(t, c.SetGatewayCE(t.Context(), job, gw), "client stopped")
}

// gatewayLoginFixture is a gateway login with a mock login client. It
// records the claims of each signature.
type gatewayLoginFixture struct {
	login   *misologin.MockLoginClient
	claims  []*structs.IdentityClaims
	signErr error
}

// SignClaims records the claims and returns a JWT with the gateway name,
// or signErr.
func (f *gatewayLoginFixture) SignClaims(c *structs.IdentityClaims) (jwt, keyID string, err error) {
	if f.signErr != nil {
		return "", "", f.signErr
	}
	f.claims = append(f.claims, c)
	return "jwt-" + *c.MisoGateway, "key", nil
}

func (f *gatewayLoginFixture) gatewayLogin() *GatewayLogin {
	return &GatewayLogin{
		Login:    f.login,
		Signer:   f,
		Identity: (&config.ConsulConfig{}).GatewayIdentityConfig(),
		Method:   config.DefaultMisoGatewayAuthMethod,
	}
}

// TestConsulConfigsAPI_SetGatewayCE_Login checks the writes with OpenMiso
// ACLs (ADR-0052). The server logs in with the identity of the gateway and
// writes with the login token. It logs the token out, also after a failed
// write.
func TestConsulConfigsAPI_SetGatewayCE_Login(t *testing.T) {
	ci.Parallel(t)

	logger := testlog.Logger(t)
	configsAPI := consul.NewMockConfigsAPI(logger)
	f := &gatewayLoginFixture{login: misologin.NewMockLoginClient(time.Minute)}
	c := NewConsulConfigsAPI(configsAPI, f.gatewayLogin(), logger)
	job, gw := gatewayJob(structs.GatewayKindTerminating, "team-a")

	must.NoError(t, c.SetGatewayCE(t.Context(), job, gw))
	must.Eq(t, []string{"jwt-gw"}, f.login.JWTs())
	tokens := f.login.Tokens()
	must.Len(t, 1, tokens)
	must.Eq(t, tokens, configsAPI.Tokens())
	must.Eq(t, tokens, f.login.Logouts())

	must.Len(t, 1, f.claims)
	claims := f.claims[0]
	must.Eq(t, "default", claims.Namespace)
	must.Eq(t, "egress", claims.JobID)
	must.Eq(t, "", claims.AllocationID)
	must.Eq(t, "gw", *claims.MisoGateway)
	must.Eq(t, structs.GatewayKindTerminating, *claims.MisoGatewayKind)
	must.Eq(t, "team-a", *claims.MisoNamespace)
	must.Nil(t, claims.MisoService)
	must.Eq(t, "global:default:egress:web:gw:miso_gateway", claims.Subject)
	must.Eq(t, []string{config.DefaultMisoGatewayAudience}, []string(claims.Audience))
	must.Eq(t, config.DefaultMisoGatewayTTL, claims.ExpiresAt.Sub(claims.IssuedAt.Time))

	// A failed write logs the token out.
	configsAPI.SetError(errors.New("lacks permission mesh:write"))
	must.ErrorContains(t, c.SetGatewayCE(t.Context(), job, gw), "lacks permission mesh:write")
	must.Len(t, 2, f.login.Logouts())
	must.Eq(t, f.login.Tokens(), f.login.Logouts())
}

// TestConsulConfigsAPI_SetGatewayCE_LoginFails checks that a failed
// signature or login writes nothing, and that a refused login names the auth
// method.
func TestConsulConfigsAPI_SetGatewayCE_LoginFails(t *testing.T) {
	ci.Parallel(t)

	logger := testlog.Logger(t)
	configsAPI := consul.NewMockConfigsAPI(logger)
	f := &gatewayLoginFixture{login: misologin.NewMockLoginClient(time.Minute)}
	c := NewConsulConfigsAPI(configsAPI, f.gatewayLogin(), logger)
	job, gw := gatewayJob(structs.GatewayKindIngress, "")

	f.login.FailLogins(1, misologin.NewMockRefusal("no binding rule matched"))
	err := c.SetGatewayCE(t.Context(), job, gw)
	must.ErrorContains(t, err, "no binding rule matched")
	must.ErrorContains(t, err, `a binding rule of the auth method "jwt-ronin-gateways" must give the jobs of the namespace "default" a role with mesh:write`)

	f.login.FailLogins(1, structs.NewRecoverableError(errors.New("connection refused"), true))
	err = c.SetGatewayCE(t.Context(), job, gw)
	must.ErrorContains(t, err, "connection refused")
	must.StrNotContains(t, err.Error(), "binding rule")

	f.signErr = errors.New("no keyring")
	must.ErrorContains(t, c.SetGatewayCE(t.Context(), job, gw), "failed to sign the identity of the gateway: no keyring")
	must.Len(t, 2, f.login.JWTs())

	must.Len(t, 0, configsAPI.Tokens())
	must.Nil(t, configsAPI.Entry("gw"))
	must.Len(t, 0, f.login.Logouts())
}
