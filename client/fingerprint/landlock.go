// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package fingerprint

import (
	"fmt"
	"log/slog"

	"github.com/shoenig/go-landlock"

	"github.com/infrashift/openronin/helper/logging"
)

const (
	landlockKey = "kernel.landlock"
)

// LandlockFingerprint is used to fingerprint the kernel landlock feature.
type LandlockFingerprint struct {
	StaticFingerprinter
	logger   *slog.Logger
	detector func() (int, error)
}

// NewLandlockFingerprint returns the fingerprint of the Landlock version of
// the kernel.
func NewLandlockFingerprint(logger *slog.Logger) Fingerprint {
	return &LandlockFingerprint{
		logger:   logging.Named(logger, "landlock"),
		detector: landlock.Detect,
	}
}

func (f *LandlockFingerprint) Fingerprint(_ *FingerprintRequest, resp *FingerprintResponse) error {
	version, err := f.detector()
	if err != nil {
		f.logger.Warn("failed to fingerprint kernel landlock feature", "error", err)
		version = 0
	}
	switch version {
	case 0:
		// do not set any attribute
	default:
		v := fmt.Sprintf("v%d", version)
		resp.AddAttribute(landlockKey, v)
	}
	return nil
}
