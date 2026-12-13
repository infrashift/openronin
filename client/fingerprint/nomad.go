// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package fingerprint

import (
	"log/slog"

	"github.com/infrashift/openronin/helper/logging"
)

// NomadFingerprint is used to fingerprint the Nomad version
type NomadFingerprint struct {
	StaticFingerprinter
	logger *slog.Logger
}

// NewNomadFingerprint is used to create a Nomad fingerprint
func NewNomadFingerprint(logger *slog.Logger) Fingerprint {
	f := &NomadFingerprint{logger: logging.Named(logger, "ronin")}
	return f
}

func (f *NomadFingerprint) Fingerprint(req *FingerprintRequest, resp *FingerprintResponse) error {
	resp.AddAttribute("ronin.advertise.address", req.Node.HTTPAddr)
	resp.AddAttribute("ronin.version", req.Config.Version.VersionNumber())
	resp.AddAttribute("ronin.revision", req.Config.Version.Revision)
	resp.Detected = true
	return nil
}
