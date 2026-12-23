// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"log/slog"
	"strings"
	"time"

	metrics "github.com/hashicorp/go-metrics"

	"github.com/infrashift/openronin/helper/tlsutil"
	"github.com/infrashift/openronin/nomad/structs/config"
)

// tlsExpiryInterval is the time between two writes of the TLS expiry gauges.
// It is shorter than the 10-second interval of the in-memory sink, so each
// interval of /v1/metrics has the gauges.
const tlsExpiryInterval = 5 * time.Second

// These are the names of the TLS expiry gauges. The sink adds the prefix.
const (
	certExpiryGauge = "agent.tls.cert.expiration_seconds"
	caExpiryGauge   = "agent.tls.ca.expiration_seconds"
)

// tlsExpiry calculates the time until the TLS files of the agent expire. It
// uses the certificates that the agent loaded, not the files on the disk. If a
// tool renews a file and the agent does not reload, the time continues to
// decrease.
type tlsExpiry struct {
	logger *slog.Logger

	// conf is the configuration that caNotAfter comes from. A reload makes a
	// new configuration.
	conf *config.TLSConfig

	// caNotAfter is zero when the agent has no CA file that it can read.
	caNotAfter time.Time
}

// tlsExpiryGauge is the value of one gauge.
type tlsExpiryGauge struct {
	name    string
	seconds float32
}

// gauges returns the gauges for the TLS configuration at the given time. It
// returns no gauge when TLS is off.
func (e *tlsExpiry) gauges(conf *config.TLSConfig, now time.Time) []tlsExpiryGauge {
	if conf != e.conf {
		e.conf = conf
		e.caNotAfter = e.readCA(conf)
	}
	if conf == nil || (!conf.EnableHTTP && !conf.EnableRPC) {
		return nil
	}

	result := make([]tlsExpiryGauge, 0, 2)
	if cert := conf.GetKeyLoader().GetCertificate(); cert != nil {
		notAfter, err := tlsutil.CertExpiry(cert)
		if err != nil {
			e.logger.Error("failed to read the expiry time of the TLS certificate", "error", err)
		} else {
			result = append(result, tlsExpiryGauge{
				name:    certExpiryGauge,
				seconds: float32(notAfter.Sub(now).Seconds()),
			})
		}
	}
	if !e.caNotAfter.IsZero() {
		result = append(result, tlsExpiryGauge{
			name:    caExpiryGauge,
			seconds: float32(e.caNotAfter.Sub(now).Seconds()),
		})
	}
	return result
}

// readCA returns the time when the CA of the configuration expires, or the
// zero time.
func (e *tlsExpiry) readCA(conf *config.TLSConfig) time.Time {
	if conf == nil || conf.CAFile == "" {
		return time.Time{}
	}
	notAfter, err := tlsutil.CAFileExpiry(conf.CAFile)
	if err != nil {
		e.logger.Error("failed to read the expiry time of the TLS CA", "error", err)
		return time.Time{}
	}
	return notAfter
}

// emitTLSExpiry writes the TLS expiry gauges until the agent stops.
func (a *Agent) emitTLSExpiry() {
	expiry := &tlsExpiry{logger: a.logger}
	ticker := time.NewTicker(tlsExpiryInterval)
	defer ticker.Stop()

	for running := true; running; running = a.waitForTick(ticker.C) {
		for _, gauge := range expiry.gauges(a.GetConfig().TLSConfig, time.Now()) {
			metrics.SetGauge(strings.Split(gauge.name, "."), gauge.seconds)
		}
	}
}

// waitForTick waits for the next tick. It returns false when the agent stops.
func (a *Agent) waitForTick(tick <-chan time.Time) bool {
	select {
	case <-tick:
		return true
	case <-a.shutdownCh:
		return false
	}
}
