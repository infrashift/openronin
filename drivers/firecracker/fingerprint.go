// SPDX-License-Identifier: MPL-2.0

package firecracker

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/infrashift/openronin/client/lib/cgutil"
	"github.com/infrashift/openronin/helper/assert"
	"github.com/infrashift/openronin/plugins/drivers"
	pstructs "github.com/infrashift/openronin/plugins/shared/structs"
)

const (
	fingerprintPeriod = 30 * time.Second

	// versionLimit is the longest time for "--version" of a binary.
	versionLimit = 5 * time.Second

	attrDriver  = "driver.firecracker"
	attrVersion = "driver.firecracker.version"
)

// versionText finds the version in the first line of "--version".
// semscope: allow(NASA-P10-06) The expression is constant and compiles one time.
var versionText = regexp.MustCompile(`^(?:Firecracker|Jailer) v(\d+\.\d+\.\d+)`)

// binaries are the real paths of the two programs.
type binaries struct {
	firecracker string
	jailer      string
}

// resolveBinaries returns the real paths. Only root can change the files. The
// jailer uses the name of the real file in the path of the jail.
func resolveBinaries(cfg *Config) (*binaries, error) {
	out := &binaries{}
	for _, b := range []struct {
		path string
		to   *string
	}{{cfg.Firecracker, &out.firecracker}, {cfg.Jailer, &out.jailer}} {
		if err := checkTrusted(b.path); err != nil {
			return nil, err
		}
		target, err := filepath.EvalSymlinks(b.path)
		if err != nil {
			return nil, err
		}
		*b.to = target
	}
	if !strings.Contains(filepath.Base(out.firecracker), "firecracker") {
		return nil, fmt.Errorf("the jailer needs \"firecracker\" in the file name of %s", out.firecracker)
	}
	return out, nil
}

// Fingerprint gives the state of the driver on this node.
func (d *Driver) Fingerprint(ctx context.Context) (<-chan *drivers.Fingerprint, error) {
	ch := make(chan *drivers.Fingerprint)
	go func() {
		timer := time.NewTimer(0)
		defer timer.Stop()
		// semscope: allow(NASA-P10-02) The loop ends when ctx ends or the driver stops.
		for {
			select {
			case <-ctx.Done():
				return
			case <-d.ctx.Done():
				return
			case <-timer.C:
			}
			timer.Reset(fingerprintPeriod)
			select {
			case <-ctx.Done():
				return
			case <-d.ctx.Done():
				return
			case ch <- d.buildFingerprint(ctx):
			}
		}
	}()
	return ch, nil
}

// buildFingerprint examines the host. A disabled driver is not detected, so
// the scheduler puts no task of the driver on the node.
func (d *Driver) buildFingerprint(ctx context.Context) *drivers.Fingerprint {
	cfg, vms := d.settings()
	if !cfg.Enabled {
		return &drivers.Fingerprint{
			Attributes:        map[string]*pstructs.Attribute{},
			Health:            drivers.HealthStateUndetected,
			HealthDescription: "disabled",
		}
	}
	assert.That(vms != nil, "an enabled driver has a store")
	version, err := examineHost(ctx, cfg, vms)
	if err != nil {
		return &drivers.Fingerprint{
			Attributes:        map[string]*pstructs.Attribute{},
			Health:            drivers.HealthStateUnhealthy,
			HealthDescription: err.Error(),
		}
	}
	return &drivers.Fingerprint{
		Attributes: map[string]*pstructs.Attribute{
			attrDriver:  pstructs.NewBoolAttribute(true),
			attrVersion: pstructs.NewStringAttribute(version),
		},
		Health:            drivers.HealthStateHealthy,
		HealthDescription: drivers.DriverHealthy,
	}
}

// examineHost returns the version of Firecracker, or the reason why this host
// cannot run a VM.
func examineHost(ctx context.Context, cfg *Config, vms *store) (string, error) {
	if os.Geteuid() != 0 {
		return "", errors.New("the agent must run as root, because the jailer starts as root")
	}
	if !cgutil.UseV2 {
		return "", errors.New("the driver needs cgroups v2")
	}
	kvm, err := os.OpenFile(kvmDevice, os.O_RDWR, 0)
	if err != nil {
		return "", fmt.Errorf("the host has no usable KVM: %w", err)
	}
	err = kvm.Close()
	if err != nil {
		return "", err
	}
	bins, err := resolveBinaries(cfg)
	if err != nil {
		return "", err
	}
	err = errors.Join(checkTrusted(cfg.ImageDir), vms.prepare(), checkTrusted(cfg.ChrootBase))
	if err != nil {
		return "", err
	}
	version, err := binaryVersion(ctx, bins.firecracker)
	if err != nil {
		return "", err
	}
	jailer, err := binaryVersion(ctx, bins.jailer)
	if err != nil {
		return "", err
	}
	if version != jailer {
		return "", fmt.Errorf("firecracker %s and jailer %s must have the same version", version, jailer)
	}
	return version, nil
}

// binaryVersion returns the version of Firecracker or of the jailer.
func binaryVersion(ctx context.Context, path string) (string, error) {
	assert.That(filepath.IsAbs(path), "resolveBinaries gives absolute paths")
	ctx, cancel := context.WithTimeout(ctx, versionLimit)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil {
		return "", fmt.Errorf("read the version of %s: %w", path, err)
	}
	m := versionText.FindSubmatch(out)
	if len(m) != 2 {
		return "", fmt.Errorf("the output of %s --version has no version", path)
	}
	return string(m[1]), nil
}
