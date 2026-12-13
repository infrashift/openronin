// SPDX-License-Identifier: MPL-2.0

package smoke

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/infrashift/openronin/api"
	"github.com/shoenig/test/must"
)

// TestSmoke_OIDC logs in with the OIDC auth method against a real Ory Hydra.
// A binding rule gives the policy "oidc-<user>" to members of the group
// "admins" (ADR-0036 ${...} bind names). A user without the group gets no
// token.
func TestSmoke_OIDC(t *testing.T) {
	requireSmoke(t)
	a := startAgent(t)
	h := startHydra(t)

	redirectURI := fmt.Sprintf("http://127.0.0.1:%d/oidc/callback", freePort(t))
	c := h.createClient(t, redirectURI)

	_, err := a.client.ACLPolicies().Upsert(&api.ACLPolicy{
		Name:  "oidc-alice",
		Rules: `{"namespace": {"default": {"policy": "write"}}}`,
	}, nil)
	must.NoError(t, err)
	_, _, err = a.client.ACLAuthMethods().Create(&api.ACLAuthMethod{
		Name:          "hydra",
		Type:          api.ACLAuthMethodTypeOIDC,
		TokenLocality: "local",
		MaxTokenTTL:   time.Hour,
		Config: &api.ACLAuthMethodConfig{
			OIDCDiscoveryURL:    h.issuer,
			OIDCClientID:        c.ID,
			OIDCClientSecret:    c.Secret,
			OIDCScopes:          []string{"groups"},
			BoundAudiences:      []string{c.ID},
			AllowedRedirectURIs: []string{redirectURI},
			ClaimMappings:       map[string]string{"sub": "user"},
			ListClaimMappings:   map[string]string{"groups": "groups"},
		},
	}, nil)
	must.NoError(t, err)
	_, _, err = a.client.ACLBindingRules().Create(&api.ACLBindingRule{
		AuthMethod: "hydra",
		Selector:   `"admins" in list.groups`,
		BindType:   api.ACLBindingRuleBindTypePolicy,
		BindName:   "oidc-${value.user}",
	}, nil)
	must.NoError(t, err)

	token, err := oidcLogin(t, a, h, redirectURI, "alice", []string{"admins", "dev"})
	must.NoError(t, err)
	must.Eq(t, []string{"oidc-alice"}, token.Policies)
	must.Eq(t, "client", token.Type)

	// The token can list the jobs of the default namespace, but it cannot
	// read the operator data.
	out, err := a.ronin(t, token.SecretID, "job", "status")
	must.NoError(t, err, must.Sprint(out))
	out, err = a.ronin(t, token.SecretID, "operator", "raft", "list-peers")
	must.Error(t, err)
	must.StrContains(t, out, "Permission denied")

	_, err = oidcLogin(t, a, h, redirectURI, "bob", []string{"dev"})
	must.ErrorContains(t, err, errNoBinding.Error())
}

// oidcLogin gets an auth URL from the agent, logs in at Hydra, and completes
// the login at the agent.
func oidcLogin(t *testing.T, a *agent, h *hydra, redirectURI, subject string, groups []string) (*api.ACLToken, error) {
	t.Helper()
	nonce := randomHex(t, 16)
	anon := anonymous(t, a)
	authURL, _, err := anon.ACLAuth().GetAuthURL(&api.ACLOIDCAuthURLRequest{
		AuthMethodName: "hydra",
		RedirectURI:    redirectURI,
		ClientNonce:    nonce,
	}, nil)
	must.NoError(t, err)
	q := h.login(t, authURL.AuthURL, subject, groups)
	token, _, err := anon.ACLAuth().CompleteAuth(&api.ACLOIDCCompleteAuthRequest{
		AuthMethodName: "hydra",
		ClientNonce:    nonce,
		State:          q.Get("state"),
		Code:           q.Get("code"),
		RedirectURI:    redirectURI,
	}, nil)
	return token, err
}

// TestSmoke_JWT logs in with the JWT auth method. The login token is a JWT
// access token of the client credentials grant of Hydra. The agent checks it
// with the JWKS of Hydra.
func TestSmoke_JWT(t *testing.T) {
	requireSmoke(t)
	a := startAgent(t)
	h := startHydra(t)

	c := h.createClient(t, "http://127.0.0.1:1/unused")
	_, err := a.client.ACLPolicies().Upsert(&api.ACLPolicy{
		Name:  "workload",
		Rules: `{"namespace": {"default": {"policy": "read"}}}`,
	}, nil)
	must.NoError(t, err)
	_, _, err = a.client.ACLAuthMethods().Create(&api.ACLAuthMethod{
		Name:          "hydra-jwt",
		Type:          api.ACLAuthMethodTypeJWT,
		TokenLocality: "local",
		MaxTokenTTL:   time.Hour,
		Config: &api.ACLAuthMethodConfig{
			JWKSURL:       h.issuer + ".well-known/jwks.json",
			BoundIssuer:   []string{h.issuer},
			SigningAlgs:   []string{"RS256"},
			ClaimMappings: map[string]string{"client_id": "client"},
		},
	}, nil)
	must.NoError(t, err)
	_, _, err = a.client.ACLBindingRules().Create(&api.ACLBindingRule{
		AuthMethod: "hydra-jwt",
		Selector:   fmt.Sprintf("value.client == %q", c.ID),
		BindType:   api.ACLBindingRuleBindTypePolicy,
		BindName:   "workload",
	}, nil)
	must.NoError(t, err)

	anon := anonymous(t, a)
	jwt := h.clientCredentials(t, c)
	token, _, err := anon.ACLAuth().Login(&api.ACLLoginRequest{
		AuthMethodName: "hydra-jwt",
		LoginToken:     jwt,
	}, nil)
	must.NoError(t, err)
	must.True(t, slices.Equal([]string{"workload"}, token.Policies), must.Sprintf("policies %v", token.Policies))

	// A token of a different client matches no binding rule.
	other := h.createClient(t, "http://127.0.0.1:1/unused")
	jwt = h.clientCredentials(t, other)
	_, _, err = anon.ACLAuth().Login(&api.ACLLoginRequest{
		AuthMethodName: "hydra-jwt",
		LoginToken:     jwt,
	}, nil)
	must.ErrorContains(t, err, errNoBinding.Error())

	// A changed token fails the signature check.
	jwt = h.clientCredentials(t, c)
	jwt = jwt[:len(jwt)-4] + "AAAA"
	_, _, err = anon.ACLAuth().Login(&api.ACLLoginRequest{
		AuthMethodName: "hydra-jwt",
		LoginToken:     jwt,
	}, nil)
	must.Error(t, err)
}

// anonymous returns an API client of the agent without a token.
func anonymous(t *testing.T, a *agent) *api.Client {
	t.Helper()
	conf := api.DefaultConfig()
	conf.Address = a.addr
	conf.SecretID = ""
	c, err := api.NewClient(conf)
	must.NoError(t, err)
	c.SetSecretID("")
	return c
}
