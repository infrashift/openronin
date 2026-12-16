// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package fingerprint

import (
	"log/slog"
	"maps"
	"slices"
	"strings"

	"github.com/infrashift/miso-template/signals"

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
	// Build the list of available signals. The order is always the same, so the
	// attribute of the node does not change without a reason.
	sigs := slices.Sorted(maps.Keys(signals.Lookup()))

	resp.AddAttribute("os.signals", strings.Join(sigs, ","))
	resp.Detected = true
	return nil
}
