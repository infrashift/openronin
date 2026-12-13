// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package fingerprint

import (
	"log/slog"
	"strings"

	"github.com/hashicorp/consul-template/signals"

	"github.com/infrashift/openronin/helper/logging"
)

// SignalFingerprint is used to fingerprint the available signals
type SignalFingerprint struct {
	StaticFingerprinter
	logger *slog.Logger
}

// NewSignalFingerprint is used to create a Signal fingerprint
func NewSignalFingerprint(logger *slog.Logger) Fingerprint {
	f := &SignalFingerprint{logger: logging.Named(logger, "signals")}
	return f
}

func (f *SignalFingerprint) Fingerprint(req *FingerprintRequest, resp *FingerprintResponse) error {
	// Build the list of available signals
	sigs := make([]string, 0, len(signals.SignalLookup))
	for signal := range signals.SignalLookup {
		sigs = append(sigs, signal)
	}

	resp.AddAttribute("os.signals", strings.Join(sigs, ","))
	resp.Detected = true
	return nil
}
