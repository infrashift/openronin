// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package fingerprint

import (
	"log/slog"
	"runtime"

	"github.com/infrashift/openronin/helper/logging"
)

// ArchFingerprint is used to fingerprint the architecture
type ArchFingerprint struct {
	StaticFingerprinter
	logger *slog.Logger
}

// NewArchFingerprint is used to create an OS fingerprint
func NewArchFingerprint(logger *slog.Logger) Fingerprint {
	f := &ArchFingerprint{logger: logging.Named(logger, "arch")}
	return f
}

func (f *ArchFingerprint) Fingerprint(req *FingerprintRequest, resp *FingerprintResponse) error {
	resp.AddAttribute("cpu.arch", runtime.GOARCH)
	resp.Detected = true
	return nil
}
