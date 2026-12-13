// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package fingerprint

import "log/slog"

type BridgeFingerprint struct {
	StaticFingerprinter

	logger *slog.Logger
}

// NewBridgeFingerprint returns the fingerprint of the bridge network mode.
func NewBridgeFingerprint(logger *slog.Logger) Fingerprint {
	return &BridgeFingerprint{logger: logger}
}
