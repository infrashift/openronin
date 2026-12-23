// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"crypto/x509"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	metrics "github.com/hashicorp/go-metrics"
	"github.com/shoenig/test/must"
	"github.com/shoenig/test/wait"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/infrashift/openronin/helper/tlsutil"
	"github.com/infrashift/openronin/nomad/structs/config"
)

const (
	// dayDelta is more than one hour, because one day can have 23 or 25 hours
	// when the local clock changes in spring or autumn.
	dayDelta = 0.05
)

// testTLSFiles writes a new CA and a certificate that are valid for the given
// numbers of days. It returns a configuration that uses them.
func testTLSFiles(t *testing.T, caDays, certDays int) *config.TLSConfig {
	t.Helper()

	ca, caKey, err := tlsutil.GenerateCA(tlsutil.CAOpts{Days: caDays})
	must.NoError(t, err)
	signer, err := tlsutil.ParseSigner(caKey)
	must.NoError(t, err)
	cert, key, err := tlsutil.GenerateCert(tlsutil.CertOpts{
		Signer: signer, CA: ca, Name: "server.global.ronin", Days: certDays,
		DNSNames:    []string{"server.global.ronin", "localhost"},
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
	})
	must.NoError(t, err)

	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		must.NoError(t, os.WriteFile(path, []byte(content), 0o600))
		return path
	}
	return &config.TLSConfig{
		EnableHTTP: true,
		EnableRPC:  true,
		CAFile:     write("ca.pem", ca),
		CertFile:   write("cert.pem", cert),
		KeyFile:    write("key.pem", key),
	}
}

// gaugeDays returns the gauges by name, in days.
func gaugeDays(gauges []tlsExpiryGauge) map[string]float64 {
	result := make(map[string]float64, len(gauges))
	for _, g := range gauges {
		result[g.name] = float64(g.seconds) / (24 * 3600)
	}
	return result
}

func TestTLSExpiry_gauges(t *testing.T) {
	ci.Parallel(t)

	expiry := &tlsExpiry{logger: testlog.Logger(t)}
	now := time.Now()

	// No gauge without TLS.
	must.SliceEmpty(t, expiry.gauges(nil, now))
	must.SliceEmpty(t, expiry.gauges(&config.TLSConfig{}, now))

	conf := testTLSFiles(t, 100, 10)
	_, err := conf.GetKeyLoader().LoadKeyPair(conf.CertFile, conf.KeyFile)
	must.NoError(t, err)

	got := gaugeDays(expiry.gauges(conf, now))
	must.MapLen(t, 2, got)
	must.InDelta(t, 10, got[certExpiryGauge], dayDelta)
	must.InDelta(t, 100, got[caExpiryGauge], dayDelta)

	// The value is negative after the certificate expires.
	got = gaugeDays(expiry.gauges(conf, now.Add(11*24*time.Hour)))
	must.InDelta(t, -1, got[certExpiryGauge], dayDelta)
	must.InDelta(t, 89, got[caExpiryGauge], dayDelta)

	// New files have no effect before a reload.
	renewed := testTLSFiles(t, 200, 20)
	must.NoError(t, os.Rename(renewed.CAFile, conf.CAFile))
	must.NoError(t, os.Rename(renewed.CertFile, conf.CertFile))
	must.NoError(t, os.Rename(renewed.KeyFile, conf.KeyFile))
	got = gaugeDays(expiry.gauges(conf, now))
	must.InDelta(t, 10, got[certExpiryGauge], dayDelta)
	must.InDelta(t, 100, got[caExpiryGauge], dayDelta)

	// A reload makes a new configuration with the same key loader.
	reloaded := conf.Copy()
	_, err = reloaded.GetKeyLoader().LoadKeyPair(conf.CertFile, conf.KeyFile)
	must.NoError(t, err)
	got = gaugeDays(expiry.gauges(reloaded, now))
	must.InDelta(t, 20, got[certExpiryGauge], dayDelta)
	must.InDelta(t, 200, got[caExpiryGauge], dayDelta)

	// The certificate gauge stays when the agent cannot read the CA.
	noCA := reloaded.Copy()
	noCA.CAFile = filepath.Join(t.TempDir(), "missing.pem")
	must.MapContainsKeys(t, gaugeDays(expiry.gauges(noCA, now)), []string{certExpiryGauge})
	must.MapLen(t, 1, gaugeDays(expiry.gauges(noCA, now)))
}

// TestAgent_TLSExpiryMetrics checks the gauges of a real agent, before and
// after a reload.
func TestAgent_TLSExpiryMetrics(t *testing.T) {
	// Do not call ci.Parallel. Other parallel tests replace the global metrics
	// sink, and then this test reads a sink without its gauges.

	agent := NewTestAgent(t, t.Name(), func(c *Config) {
		c.TLSConfig = testTLSFiles(t, 100, 10)
	})
	defer agent.Shutdown()

	waitForDays := func(certDays, caDays float64) {
		t.Helper()
		must.Wait(t, wait.InitialSuccess(
			wait.BoolFunc(func() bool {
				got := sinkDays(agent.GetMetricsSink())
				return near(got[certExpiryGauge], certDays) && near(got[caExpiryGauge], caDays)
			}),
			wait.Timeout(4*tlsExpiryInterval),
			wait.Gap(100*time.Millisecond),
		))
	}

	waitForDays(10, 100)
	must.NoError(t, agent.Reload(&Config{TLSConfig: testTLSFiles(t, 200, 20)}))
	waitForDays(20, 200)
}

// near tells if a gauge has the expected number of days.
func near(got, want float64) bool {
	return got > want-dayDelta && got < want+dayDelta
}

// sinkDays returns the newest value of each TLS expiry gauge of the sink, in
// days. The names have no prefix of the service or the host.
func sinkDays(sink *metrics.InmemSink) map[string]float64 {
	result := make(map[string]float64, 2)
	for _, interval := range sink.Data() {
		interval.RLock()
		for name, gauge := range interval.Gauges {
			for _, want := range []string{certExpiryGauge, caExpiryGauge} {
				if strings.HasSuffix(name, want) {
					result[want] = float64(gauge.Value) / (24 * 3600)
				}
			}
		}
		interval.RUnlock()
	}
	return result
}
