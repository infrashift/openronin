// SPDX-License-Identifier: MPL-2.0

package tlsutil

import (
	"crypto/tls"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/structs/config"
	"github.com/shoenig/test/must"
)

// TestParseMinVersion_OnlyTLS12And13 checks that the agent accepts only TLS
// 1.2 and TLS 1.3 as the minimum version (GH-23551). TLS 1.2 is the default.
func TestParseMinVersion_OnlyTLS12And13(t *testing.T) {
	ci.Parallel(t)

	for name, want := range map[string]uint16{"": tls.VersionTLS12, "tls12": tls.VersionTLS12, "tls13": tls.VersionTLS13} {
		got, err := ParseMinVersion(name)
		must.NoError(t, err, must.Sprintf("version %q", name))
		must.Eq(t, want, got, must.Sprintf("version %q", name))
	}
	for _, name := range []string{"tls10", "tls11", "ssl30"} {
		_, err := ParseMinVersion(name)
		must.ErrorContains(t, err, "unsupported TLS version", must.Sprintf("version %q", name))
	}
}

// TestParseCiphers_NoWeakSuites checks that the agent refuses the TLS 1.2
// cipher suites without forward secrecy (static RSA key exchange) and the
// CBC suites (GH-23551). Only the ECDHE suites with AES-GCM or ChaCha20 stay.
func TestParseCiphers_NoWeakSuites(t *testing.T) {
	ci.Parallel(t)

	weak := []string{
		"TLS_ECDHE_RSA_WITH_AES_128_CBC_SHA256", "TLS_ECDHE_RSA_WITH_AES_128_CBC_SHA",
		"TLS_ECDHE_ECDSA_WITH_AES_128_CBC_SHA256", "TLS_ECDHE_ECDSA_WITH_AES_128_CBC_SHA",
		"TLS_ECDHE_RSA_WITH_AES_256_CBC_SHA", "TLS_ECDHE_ECDSA_WITH_AES_256_CBC_SHA",
		"TLS_RSA_WITH_AES_128_GCM_SHA256", "TLS_RSA_WITH_AES_256_GCM_SHA384",
		"TLS_RSA_WITH_AES_128_CBC_SHA256", "TLS_RSA_WITH_AES_128_CBC_SHA",
		"TLS_RSA_WITH_AES_256_CBC_SHA",
	}
	for _, suite := range weak {
		_, err := ParseCiphers(&config.TLSConfig{
			TLSCipherSuites: suite,
			CertFile:        fooclientcert,
			KeyFile:         fooclientkey,
			KeyLoader:       &config.KeyLoader{},
		})
		must.ErrorContains(t, err, "unsupported TLS cipher", must.Sprintf("suite %s", suite))
	}

	// The default list has each strong suite one time.
	got, err := ParseCiphers(&config.TLSConfig{
		CertFile:  fooclientcert,
		KeyFile:   fooclientkey,
		KeyLoader: &config.KeyLoader{},
	})
	must.NoError(t, err)
	must.Eq(t, []uint16{
		tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384,
		tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
		tls.TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305,
		tls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305,
		tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256,
		tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
	}, got)
}
