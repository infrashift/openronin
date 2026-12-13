// SPDX-License-Identifier: MPL-2.0

package fingerprint

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/infrashift/openronin/ci"
	"github.com/shoenig/test/must"
)

// TestEC2Metadata_Token checks the IMDSv2 flow: the client asks for one
// token and sends it with each request.
func TestEC2Metadata_Token(t *testing.T) {
	ci.Parallel(t)

	var puts atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPut && r.URL.Path == "/latest/api/token":
			puts.Add(1)
			if r.Header.Get(ec2TokenTTLHeader) == "" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			writeBody(t, w, "tok-1")
		case r.Header.Get(ec2TokenHeader) != "tok-1":
			w.WriteHeader(http.StatusUnauthorized)
		case r.URL.Path == "/latest/meta-data/ami-id":
			writeBody(t, w, "ami-1234\n")
		case r.URL.Path == "/latest/meta-data/placement/availability-zone":
			writeBody(t, w, "us-west-2a")
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	m := newEC2Metadata(ts.URL+"/latest/", time.Second)
	v, err := m.GetMetadata("ami-id")
	must.NoError(t, err)
	must.Eq(t, "ami-1234\n", v)
	v, err = m.GetMetadata("placement/availability-zone")
	must.NoError(t, err)
	must.Eq(t, "us-west-2a", v)
	must.Eq(t, int32(1), puts.Load())

	_, err = m.GetMetadata("public-ipv4")
	var status *ec2StatusError
	must.True(t, errors.As(err, &status))
	must.Eq(t, http.StatusNotFound, status.code)
}

// TestEC2Metadata_NoToken checks that the client continues with IMDSv1 when
// the token request fails with an HTTP status.
func TestEC2Metadata_NoToken(t *testing.T) {
	ci.Parallel(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPut:
			w.WriteHeader(http.StatusMethodNotAllowed)
		case r.Header.Get(ec2TokenHeader) != "":
			w.WriteHeader(http.StatusBadRequest)
		case r.URL.Path == "/latest/meta-data/instance-type":
			writeBody(t, w, "t3.micro")
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	v, err := newEC2Metadata(ts.URL+"/latest", time.Second).GetMetadata("instance-type")
	must.NoError(t, err)
	must.Eq(t, "t3.micro", v)
}

// TestEC2Metadata_NoServer checks that a connection error is an error, and
// not an HTTP status.
func TestEC2Metadata_NoServer(t *testing.T) {
	ci.Parallel(t)

	ts := httptest.NewServer(http.NotFoundHandler())
	endpoint := ts.URL + "/latest"
	ts.Close()

	_, err := newEC2Metadata(endpoint, time.Second).GetMetadata("ami-id")
	must.Error(t, err)
	var status *ec2StatusError
	must.False(t, errors.As(err, &status))
}

// writeBody writes s as the body of a test response.
func writeBody(t *testing.T, w http.ResponseWriter, s string) {
	t.Helper()
	if _, err := w.Write([]byte(s)); err != nil {
		t.Error(err)
	}
}
