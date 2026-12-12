// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/shoenig/test/must"
)

// htmlError is an error message that repeats request input with HTML in it.
const htmlError = "<html><script>alert(1)</script></html> not found"

// TestHTTP_ErrorContentType checks that each API response has an explicit
// Content-Type and the nosniff header (GH-24489). Without them, Go and the
// browser detect the type from the body. Some error messages repeat request
// input, and a browser can show HTML in that input as a page.
func TestHTTP_ErrorContentType(t *testing.T) {
	ci.Parallel(t)
	s := makeHTTPServer(t, nil)
	defer s.Shutdown()

	check := func(t *testing.T, resp *httptest.ResponseRecorder, wantType string) {
		t.Helper()
		must.Eq(t, wantType, resp.Header().Get("Content-Type"))
		must.Eq(t, "nosniff", resp.Header().Get("X-Content-Type-Options"))
	}

	t.Run("wrap error", func(t *testing.T) {
		resp := httptest.NewRecorder()
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/v1/job/x", http.NoBody)
		must.NoError(t, err)
		s.Server.wrap(func(http.ResponseWriter, *http.Request) (interface{}, error) {
			return nil, CodedError(404, htmlError)
		})(resp, req)
		must.Eq(t, 404, resp.Code)
		check(t, resp, "text/plain; charset=utf-8")
	})

	t.Run("wrap JSON", func(t *testing.T) {
		resp := httptest.NewRecorder()
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/v1/job/x", http.NoBody)
		must.NoError(t, err)
		s.Server.wrap(func(http.ResponseWriter, *http.Request) (interface{}, error) {
			return map[string]string{"a": "b"}, nil
		})(resp, req)
		check(t, resp, "application/json")
	})

	t.Run("wrapNonJSON error", func(t *testing.T) {
		resp := httptest.NewRecorder()
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/v1/agent/pprof/x", http.NoBody)
		must.NoError(t, err)
		s.Server.wrapNonJSON(func(http.ResponseWriter, *http.Request) ([]byte, error) {
			return nil, errors.New(htmlError)
		})(resp, req)
		must.Eq(t, 500, resp.Code)
		check(t, resp, "text/plain; charset=utf-8")
	})

	t.Run("wrapNonJSON without a type", func(t *testing.T) {
		resp := httptest.NewRecorder()
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/v1/agent/pprof/x", http.NoBody)
		must.NoError(t, err)
		s.Server.wrapNonJSON(func(http.ResponseWriter, *http.Request) ([]byte, error) {
			return []byte(htmlError), nil
		})(resp, req)
		check(t, resp, "application/octet-stream")
	})

	t.Run("wrapNonJSON keeps the type of the handler", func(t *testing.T) {
		resp := httptest.NewRecorder()
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/v1/agent/pprof/x", http.NoBody)
		must.NoError(t, err)
		s.Server.wrapNonJSON(func(w http.ResponseWriter, _ *http.Request) ([]byte, error) {
			w.Header().Set("Content-Type", "text/plain")
			return []byte("profile"), nil
		})(resp, req)
		check(t, resp, "text/plain")
	})
}
