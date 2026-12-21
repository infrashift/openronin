// SPDX-License-Identifier: MPL-2.0

package fingerprint

import (
	"log/slog"
	"os"
	"runtime"

	"github.com/infrashift/openronin/client/blockfs"
	"github.com/infrashift/openronin/helper/logging"
	"github.com/infrashift/openronin/nomad/structs"
)

const (
	// loopControl exists when the kernel can make loop devices.
	loopControl = "/dev/loop-control"

	hostVolumeAttrValue = "1"
)

// HostVolumeFingerprint finds which backends of the dynamic host volumes the
// client can use (ADR-0049). The image backend needs root, a loop device and
// the mkfs program of the file system.
type HostVolumeFingerprint struct {
	StaticFingerprinter
	logger *slog.Logger
	cmds   blockfs.Commands
	uid    int
	loop   string
}

// NewHostVolumeFingerprint returns the host volume fingerprinter.
func NewHostVolumeFingerprint(logger *slog.Logger) Fingerprint {
	return &HostVolumeFingerprint{
		logger: logging.Named(logger, "host_volume"),
		cmds:   blockfs.HostCommands{},
		uid:    os.Geteuid(),
		loop:   loopControl,
	}
}

// Fingerprint sets a node attribute for each backend that the client can use.
func (f *HostVolumeFingerprint) Fingerprint(_ *FingerprintRequest, resp *FingerprintResponse) error {
	resp.Detected = true
	resp.AddAttribute(structs.HostVolumeAttrDirectory, hostVolumeAttrValue)
	image := f.canMount()
	for _, fsType := range [...]string{structs.RBDFSTypeExt4, structs.RBDFSTypeXFS} {
		attr := structs.HostVolumeAttrImage + fsType
		if _, err := f.cmds.Find("mkfs." + fsType); err != nil || !image {
			resp.RemoveAttribute(attr)
			continue
		}
		resp.AddAttribute(attr, hostVolumeAttrValue)
	}
	return nil
}

// canMount tells if the client can mount an image.
func (f *HostVolumeFingerprint) canMount() bool {
	if runtime.GOOS != "linux" || f.uid != 0 {
		return false
	}
	_, err := os.Stat(f.loop)
	return err == nil
}
