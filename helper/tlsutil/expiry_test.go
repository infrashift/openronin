// SPDX-License-Identifier: MPL-2.0

package tlsutil

import (
	"crypto/tls"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
)

// testCA returns a new CA certificate in PEM format that is valid for the
// given number of days.
func testCA(t *testing.T, days int) string {
	t.Helper()
	ca, _, err := GenerateCA(CAOpts{Days: days})
	must.NoError(t, err)
	return ca
}

func TestCAFileExpiry(t *testing.T) {
	ci.Parallel(t)

	long, short := testCA(t, 300), testCA(t, 20)
	shortCert, err := ParseCert(short)
	must.NoError(t, err)

	_, key, err := GeneratePrivateKey()
	must.NoError(t, err)

	cases := []struct {
		name    string
		content string
		wantErr string
	}{
		{name: "one certificate", content: short},
		{name: "the first to expire is last", content: long + short},
		{name: "the first to expire is first", content: short + long},
		{name: "other blocks and text", content: "a comment\n" + key + short},
		{name: "no certificate", content: key, wantErr: "no valid certificate"},
		{name: "empty", content: "", wantErr: "no valid certificate"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "ca.pem")
			must.NoError(t, os.WriteFile(path, []byte(tc.content), 0o600))

			got, expiryErr := CAFileExpiry(path)
			if tc.wantErr != "" {
				must.ErrorContains(t, expiryErr, tc.wantErr)
				return
			}
			must.NoError(t, expiryErr)
			must.Eq(t, shortCert.NotAfter, got)
		})
	}

	_, err = CAFileExpiry(filepath.Join(t.TempDir(), "missing.pem"))
	must.ErrorIs(t, err, os.ErrNotExist)
}

func TestCertExpiry(t *testing.T) {
	ci.Parallel(t)

	pair, err := tls.LoadX509KeyPair(
		"testdata/global-server-ronin.pem", "testdata/global-server-ronin-key.pem")
	must.NoError(t, err)
	want := time.Date(2126, time.November, 18, 5, 40, 23, 0, time.UTC)

	got, err := CertExpiry(&pair)
	must.NoError(t, err)
	must.Eq(t, want, got)

	// A key pair without a parsed leaf gives the same time.
	pair.Leaf = nil
	got, err = CertExpiry(&pair)
	must.NoError(t, err)
	must.Eq(t, want, got)

	_, err = CertExpiry(nil)
	must.Error(t, err)
	_, err = CertExpiry(&tls.Certificate{})
	must.Error(t, err)
}
