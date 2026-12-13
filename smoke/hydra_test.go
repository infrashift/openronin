// SPDX-License-Identifier: MPL-2.0

package smoke

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/shoenig/test/must"
)

// defaultHydraImage is the Ory Hydra image of the smoke suite. HYDRA_IMAGE
// replaces it, for example with an image of trusted-service-containers.
const defaultHydraImage = "docker.io/oryd/hydra:v26.2.0@sha256:ff67c7fb5f95074fa53374d41151713554960504b340cd3f95b09e65deaea2a9"

// hydra is a standalone Ory Hydra container with an in-memory database. It
// is the external OIDC identity provider of the smoke suite.
type hydra struct {
	issuer string
	admin  string
	http   *http.Client
}

// startHydra starts Hydra with podman and waits until it is ready. Hydra
// issues JWT access tokens. The login and consent URLs go to a closed port:
// the test accepts each login and consent with the admin API.
func startHydra(t *testing.T) *hydra {
	t.Helper()
	podman, err := exec.LookPath("podman")
	must.NoError(t, err, must.Sprint("the OIDC smoke tests need podman"))
	image := os.Getenv("HYDRA_IMAGE")
	if image == "" {
		image = defaultHydraImage
	}
	pub, adm, closed := freePort(t), freePort(t), freePort(t)
	h := &hydra{
		issuer: fmt.Sprintf("http://127.0.0.1:%d/", pub),
		admin:  fmt.Sprintf("http://127.0.0.1:%d", adm),
		http:   &http.Client{Timeout: 10 * time.Second},
	}
	name := "ronin-smoke-hydra-" + randomHex(t, 4)
	args := []string{
		"run", "-d", "--rm", "--name", name,
		"-p", fmt.Sprintf("127.0.0.1:%d:4444", pub),
		"-p", fmt.Sprintf("127.0.0.1:%d:4445", adm),
		"-e", "DSN=memory",
		"-e", "URLS_SELF_ISSUER=" + h.issuer,
		"-e", fmt.Sprintf("URLS_LOGIN=http://127.0.0.1:%d/login", closed),
		"-e", fmt.Sprintf("URLS_CONSENT=http://127.0.0.1:%d/consent", closed),
		"-e", "SECRETS_SYSTEM=" + randomHex(t, 32),
		"-e", "STRATEGIES_ACCESS_TOKEN=jwt",
		image, "serve", "all", "--dev",
	}
	out, err := exec.CommandContext(t.Context(), podman, args...).CombinedOutput() //nolint:gosec // G204: the test gives the arguments.
	must.NoError(t, err, must.Sprintf("podman run: %s", out))
	// The context of the test ends before the cleanup, so the cleanup
	// commands use their own context.
	t.Cleanup(func() {
		ctx := context.Background()
		if t.Failed() {
			logs, lerr := exec.CommandContext(ctx, podman, "logs", "--tail", "40", name).CombinedOutput() //nolint:gosec // G204: the name of the test container.
			t.Logf("hydra log (error %v):\n%s", lerr, logs)
		}
		if serr := exec.CommandContext(ctx, podman, "stop", "-t", "2", name).Run(); serr != nil { //nolint:gosec // G204: the name of the test container.
			t.Errorf("podman stop %s: %v", name, serr)
		}
	})
	waitFor(t, "hydra ready", func() error {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, h.admin+"/health/ready", http.NoBody)
		if err != nil {
			return err
		}
		resp, err := h.http.Do(req)
		if err != nil {
			return err
		}
		if cerr := resp.Body.Close(); cerr != nil {
			return cerr
		}
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("status %d", resp.StatusCode)
		}
		return nil
	})
	return h
}

// oauthClient is an OAuth2 client of Hydra.
type oauthClient struct {
	ID     string `json:"client_id"`
	Secret string `json:"client_secret"`
}

// createClient registers an OAuth2 client for the code grant and the client
// credentials grant. Hydra checks its secret with HTTP basic auth.
func (h *hydra) createClient(t *testing.T, redirectURI string) oauthClient {
	t.Helper()
	var c oauthClient
	h.adminJSON(t, http.MethodPost, "/admin/clients", map[string]any{
		"client_name":           "ronin-smoke",
		"grant_types":           []string{"authorization_code", "client_credentials"},
		"response_types":        []string{"code"},
		"redirect_uris":         []string{redirectURI},
		"scope":                 "openid groups",
		"access_token_strategy": "jwt",
	}, &c)
	must.NotEq(t, "", c.ID)
	must.NotEq(t, "", c.Secret)
	return c
}

// login does the OAuth2 code flow without a browser. It gets each redirect
// itself with a cookie jar, and accepts the login and the consent with the
// admin API. The ID token gets the groups claim. It returns the query of the
// last redirect, which has the code and the state.
func (h *hydra) login(t *testing.T, authURL, subject string, groups []string) url.Values {
	t.Helper()
	jar, err := cookiejar.New(nil)
	must.NoError(t, err)
	browser := &http.Client{
		Jar:           jar,
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	loginChallenge := redirectQuery(t, browser, authURL).Get("login_challenge")
	must.NotEq(t, "", loginChallenge)
	var accepted struct {
		RedirectTo string `json:"redirect_to"`
	}
	h.adminJSON(t, http.MethodPut, "/admin/oauth2/auth/requests/login/accept?login_challenge="+url.QueryEscape(loginChallenge),
		map[string]any{"subject": subject}, &accepted)

	consentChallenge := redirectQuery(t, browser, accepted.RedirectTo).Get("consent_challenge")
	must.NotEq(t, "", consentChallenge)
	var consent struct {
		RequestedScope    []string `json:"requested_scope"`
		RequestedAudience []string `json:"requested_access_token_audience"`
	}
	h.adminJSON(t, http.MethodGet, "/admin/oauth2/auth/requests/consent?consent_challenge="+url.QueryEscape(consentChallenge), nil, &consent)
	h.adminJSON(t, http.MethodPut, "/admin/oauth2/auth/requests/consent/accept?consent_challenge="+url.QueryEscape(consentChallenge),
		map[string]any{
			"grant_scope":                 consent.RequestedScope,
			"grant_access_token_audience": consent.RequestedAudience,
			"session":                     map[string]any{"id_token": map[string]any{"groups": groups}},
		}, &accepted)

	return redirectQuery(t, browser, accepted.RedirectTo)
}

// clientCredentials returns a JWT access token of the client.
func (h *hydra) clientCredentials(t *testing.T, c oauthClient) string {
	t.Helper()
	form := url.Values{"grant_type": {"client_credentials"}}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, h.issuer+"oauth2/token", strings.NewReader(form.Encode()))
	must.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(url.QueryEscape(c.ID), url.QueryEscape(c.Secret))
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	doJSON(t, h.http, req, &tok)
	must.Eq(t, 3, len(strings.Split(tok.AccessToken, ".")), must.Sprint("the access token must be a JWT"))
	return tok.AccessToken
}

// adminJSON sends body as JSON to the admin API and decodes the answer into
// out.
func (h *hydra) adminJSON(t *testing.T, method, path string, body, out any) {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		must.NoError(t, err)
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(t.Context(), method, h.admin+path, r)
	must.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	doJSON(t, h.http, req, out)
}

// doJSON sends req and decodes a 2xx answer into out.
func doJSON(t *testing.T, c *http.Client, req *http.Request, out any) {
	t.Helper()
	resp, err := c.Do(req)
	must.NoError(t, err)
	defer func() { must.NoError(t, resp.Body.Close()) }()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	must.NoError(t, err)
	must.True(t, resp.StatusCode/100 == 2, must.Sprintf("%s %s: status %d: %s", req.Method, req.URL.Path, resp.StatusCode, b))
	must.NoError(t, json.Unmarshal(b, out), must.Sprintf("answer: %s", b))
}

// redirectQuery gets u, but not the redirect, and returns the query of the
// Location of the redirect.
func redirectQuery(t *testing.T, c *http.Client, u string) url.Values {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, u, http.NoBody)
	must.NoError(t, err)
	resp, err := c.Do(req)
	must.NoError(t, err)
	must.NoError(t, resp.Body.Close())
	loc, err := resp.Location()
	must.NoError(t, err, must.Sprintf("GET %s: status %d, no redirect", u, resp.StatusCode))
	if e := loc.Query().Get("error"); e != "" {
		t.Fatalf("GET %s: redirect with error %s: %s", u, e, loc.Query().Get("error_description"))
	}
	return loc.Query()
}

// randomHex returns n random bytes as hex.
func randomHex(t *testing.T, n int) string {
	t.Helper()
	b := make([]byte, n)
	_, err := rand.Read(b)
	must.NoError(t, err)
	return hex.EncodeToString(b)
}

// errNoBinding is the text of the login error when no binding rule matches.
var errNoBinding = errors.New("no role or policy bindings matched")
