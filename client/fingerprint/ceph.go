// SPDX-License-Identifier: MPL-2.0

package fingerprint

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/infrashift/openronin/helper/logging"
)

const (
	// cephRBDVersionAttr is the node attribute with the version of the rbd
	// tool. The client sets it only when it can prepare RBD volumes.
	cephRBDVersionAttr = "ceph.rbd.version"

	// sysBusRBD exists when the kernel has the rbd module.
	sysBusRBD = "/sys/bus/rbd"

	// cephVersionTimeout limits the run of "rbd --version".
	cephVersionTimeout = 5 * time.Second

	// cephVersionMaxBytes limits the output of "rbd --version" that the
	// fingerprinter reads.
	cephVersionMaxBytes = 4096
)

// CephFingerprint finds if the client can prepare Ceph RBD volumes
// (ADR-0023). The client needs a Ceph block in its configuration, the rbd
// tool and the rbd kernel module.
type CephFingerprint struct {
	StaticFingerprinter
	logger *slog.Logger

	// sysBusRBD is the directory that exists when the kernel has the rbd
	// module. Tests change it.
	sysBusRBD string
}

// NewCephFingerprint returns the Ceph RBD fingerprinter.
func NewCephFingerprint(logger *slog.Logger) Fingerprint {
	return &CephFingerprint{
		logger:    logging.Named(logger, "ceph"),
		sysBusRBD: sysBusRBD,
	}
}

// Reload does nothing: Fingerprint reads the current client configuration.
// The method makes the fingerprinter run again at a reload.
func (f *CephFingerprint) Reload() {}

// Fingerprint sets the version of the rbd tool as a node attribute, or
// removes the attribute when the client cannot prepare RBD volumes.
func (f *CephFingerprint) Fingerprint(req *FingerprintRequest, resp *FingerprintResponse) error {
	if req.Config == nil || req.Config.Ceph == nil {
		resp.RemoveAttribute(cephRBDVersionAttr)
		return nil
	}
	version, err := f.check(req.Config.Ceph.RBDPath)
	if err != nil {
		f.logger.Warn("this client cannot prepare RBD volumes", "error", err)
		resp.RemoveAttribute(cephRBDVersionAttr)
		return nil
	}
	resp.AddAttribute(cephRBDVersionAttr, version)
	resp.Detected = true
	return nil
}

// check returns the version of the rbd tool at rbdPath. It returns an error
// if the tool does not run, or if the kernel does not have the rbd module.
func (f *CephFingerprint) check(rbdPath string) (string, error) {
	if _, err := os.Stat(f.sysBusRBD); err != nil {
		return "", fmt.Errorf("the kernel does not have the rbd module (%s): %w", f.sysBusRBD, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), cephVersionTimeout)
	defer cancel()
	// The empty environment keeps CEPH_ARGS and other variables of the agent
	// out of the run.
	cmd := exec.CommandContext(ctx, rbdPath, "--version")
	cmd.Env = []string{}
	var out bytes.Buffer
	cmd.Stdout = &limitedWriter{w: &out, n: cephVersionMaxBytes}
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%s --version: %w", rbdPath, err)
	}
	return parseCephVersion(out.String())
}

// parseCephVersion returns the version in the output of "rbd --version", for
// example "18.2.4" in "ceph version 18.2.4 (e7ad53...) reef (stable)".
func parseCephVersion(out string) (string, error) {
	fields := strings.Fields(out)
	if len(fields) < 3 || fields[0] != "ceph" || fields[1] != "version" {
		return "", fmt.Errorf("unknown output of rbd --version: %q", strings.TrimSpace(out))
	}
	return fields[2], nil
}

// limitedWriter writes at most n bytes to w and drops the rest.
type limitedWriter struct {
	w *bytes.Buffer
	n int
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if room := l.n - l.w.Len(); room > 0 {
		if len(p) > room {
			l.w.Write(p[:room])
		} else {
			l.w.Write(p)
		}
	}
	return len(p), nil
}
