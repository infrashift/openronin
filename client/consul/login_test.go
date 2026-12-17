// SPDX-License-Identifier: MPL-2.0

package consul

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/nomad/structs/config"
)

var _ LoginAPI = (*MockLoginClient)(nil)

// TestLoginClient checks the requests of the login client, and which errors
// are recoverable.
func TestLoginClient(t *testing.T) {
	ci.Parallel(t)

	var body struct {
		AuthMethod, BearerToken string
		Meta                    map[string]string
	}
	var path, query, token string
	status, reply := http.StatusOK, ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, query, token = r.URL.Path, r.URL.RawQuery, r.Header.Get("X-Miso-Token")
		if path == "/v1/acl/login" {
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
		}
		w.WriteHeader(status)
		if _, err := w.Write([]byte(reply)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)

	conf := config.DefaultConsulConfig()
	conf.Addr = server.Listener.Addr().String()
	conf.Token = "agent-token"
	conf.Namespace = "banana"
	client, err := NewLoginClient(conf)
	must.NoError(t, err)

	reply = `{"SecretID":"s1","CreateTime":"2020-01-01T00:00:00Z","ExpirationTime":"2020-01-01T01:00:00Z"}`
	out, err := client.Login(t.Context(), "jwt", map[string]string{"task": "web"})
	must.NoError(t, err)
	must.Eq(t, &LoginToken{SecretID: "s1", TTL: time.Hour}, out)
	must.Eq(t, "/v1/acl/login", path)
	must.Eq(t, config.DefaultMisoJWTAuthMethod, body.AuthMethod)
	must.Eq(t, "jwt", body.BearerToken)
	must.Eq(t, map[string]string{"task": "web"}, body.Meta)

	// The login uses no token and the namespace "default".
	must.Eq(t, "", token)
	must.Eq(t, "", query)

	reply = `{"SecretID":"s2","CreateTime":"2020-01-01T00:00:00Z"}`
	out, err = client.Login(t.Context(), "jwt", nil)
	must.NoError(t, err)
	must.Eq(t, &LoginToken{SecretID: "s2"}, out)

	must.NoError(t, client.Logout(t.Context(), "s1"))
	must.Eq(t, "/v1/acl/logout", path)
	must.Eq(t, "s1", token)

	for code, recoverable := range map[int]bool{
		http.StatusForbidden:           false,
		http.StatusUnauthorized:        false,
		http.StatusTooManyRequests:     true,
		http.StatusInternalServerError: true,
	} {
		status, reply = code, "refused"
		_, err = client.Login(t.Context(), "jwt", nil)
		must.ErrorContains(t, err, "refused")
		must.Eq(t, recoverable, structs.IsRecoverable(err), must.Sprintf("status %d", code))
	}
}
