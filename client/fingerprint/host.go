// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package fingerprint

import (
	"log/slog"
	"runtime"

	"github.com/shirou/gopsutil/v3/host"

	"github.com/infrashift/openronin/helper/logging"
)

// HostFingerprint is used to fingerprint the host
type HostFingerprint struct {
	StaticFingerprinter
	logger *slog.Logger
}

// NewHostFingerprint is used to create a Host fingerprint
func NewHostFingerprint(logger *slog.Logger) Fingerprint {
	f := &HostFingerprint{logger: logging.Named(logger, "host")}
	return f
}

func (f *HostFingerprint) Fingerprint(req *FingerprintRequest, resp *FingerprintResponse) error {
	hostInfo, err := host.Info()
	if err != nil {
		f.logger.Warn("error retrieving host information", "error", err)
		return err
	}

	resp.AddAttribute("os.version", hostInfo.PlatformVersion)
	resp.AddAttribute("kernel.version", hostInfo.KernelVersion)
	resp.AddAttribute("os.name", hostInfo.Platform)
	resp.AddAttribute("kernel.name", runtime.GOOS)
	resp.AddAttribute("kernel.arch", hostInfo.KernelArch)

	resp.AddAttribute("unique.hostname", hostInfo.Hostname)
	resp.Detected = true

	return nil
}
