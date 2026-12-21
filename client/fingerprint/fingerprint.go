// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package fingerprint

import (
	"fmt"
	"log/slog"
	"sort"
	"time"

	cstructs "github.com/infrashift/openronin/client/structs"
)

// EmptyDuration is to be used by fingerprinters that are not periodic.
const (
	EmptyDuration = time.Duration(0)

	// TightenNetworkTimeoutsConfig is a config key that can be used during
	// tests to tighten the timeouts for fingerprinters that make network calls.
	TightenNetworkTimeoutsConfig = "test.tighten_network_timeouts"
)

// hostFingerprinters returns the host fingerprinters of a Linux node, by
// name.
func hostFingerprinters() map[string]Factory {
	return map[string]Factory{
		"arch":        NewArchFingerprint,
		"bridge":      NewBridgeFingerprint, //nolint:goconst // The key is the name of the fingerprinter, not of the kernel module.
		"ceph":        NewCephFingerprint,
		"host_volume": NewHostVolumeFingerprint,
		"cgroup":      NewCGroupFingerprint,
		"cni":         NewCNIFingerprint, // networks
		"miso":        NewConsulFingerprint,
		"cpu":         NewCPUFingerprint,
		"host":        NewHostFingerprint,
		"landlock":    NewLandlockFingerprint,
		"memory":      NewMemoryFingerprint,
		"network":     NewNetworkFingerprint,
		"plugins_cni": NewPluginsCNIFingerprint,
		"ronin":       NewNomadFingerprint,
		"signal":      NewSignalFingerprint,
		"storage":     NewStorageFingerprint,
		"vault":       NewVaultFingerprint,
	}
}

// envFingerprinters returns the fingerprinters for the cloud environment of
// the node, by name. They run after the host fingerprinters, because they can
// replace node resources with more detailed values.
func envFingerprinters() map[string]Factory {
	return map[string]Factory{
		"env_aws":          NewEnvAWSFingerprint,
		"env_gce":          NewEnvGCEFingerprint,
		"env_azure":        NewEnvAzureFingerprint,
		"env_digitalocean": NewEnvDigitalOceanFingerprint,
	}
}

// BuiltinFingerprints is a slice containing the key names of all registered
// fingerprints available. The order of this slice should be preserved when
// fingerprinting.
func BuiltinFingerprints() []string {
	host := hostFingerprinters()
	env := envFingerprinters()
	fingerprints := make([]string, 0, len(host)+len(env))
	for k := range host {
		fingerprints = append(fingerprints, k)
	}
	sort.Strings(fingerprints)
	for k := range env {
		fingerprints = append(fingerprints, k)
	}
	return fingerprints
}

// NewFingerprint is used to instantiate and return a new fingerprint
// given the name and a logger
func NewFingerprint(name string, logger *slog.Logger) (Fingerprint, error) {
	// Lookup the factory function
	factory, ok := hostFingerprinters()[name]
	if !ok {
		factory, ok = envFingerprinters()[name]
		if !ok {
			return nil, fmt.Errorf("unknown fingerprint '%s'", name)
		}
	}

	// Instantiate the fingerprint
	f := factory(logger)
	return f, nil
}

// Factory is used to instantiate a new Fingerprint
// semscope: allow(NASA-P10-09) A factory type lets the fingerprint manager make each fingerprinter.
type Factory func(*slog.Logger) Fingerprint

// HealthCheck is used for doing periodic health checks. On a given time
// interfal, a health check will be called by the fingerprint manager of the
// node.
type HealthCheck interface {
	// Check is used to update properties of the node on the status of the health
	// check
	HealthCheck(*cstructs.HealthCheckRequest, *cstructs.HealthCheckResponse) error

	// GetHealthCheckInterval is a mechanism for the health checker to indicate that
	// it should be run periodically. The return value is a boolean indicating
	// whether it should be done periodically, and the time interval at which
	// this check should happen.
	GetHealthCheckInterval(*cstructs.HealthCheckIntervalRequest, *cstructs.HealthCheckIntervalResponse) error
}

// Fingerprint is used for doing "fingerprinting" of the
// host to automatically determine attributes, resources,
// and metadata about it. Each of these is a heuristic, and
// many of them can be applied on a particular host.
type Fingerprint interface {
	// Fingerprint is used to update properties of the Node,
	// and returns a diff of updated node attributes and a potential error.
	Fingerprint(*FingerprintRequest, *FingerprintResponse) error

	// Periodic is a mechanism for the fingerprinter to indicate that it should
	// be run periodically. The return value is a boolean indicating if it
	// should be periodic, and if true, a duration.
	Periodic() (bool, time.Duration)
}

// ReloadableFingerprint can be implemented if the fingerprinter needs to be run during client reload.
// If implemented, the client will call Reload during client reload then immediately Fingerprint
type ReloadableFingerprint interface {
	Fingerprint
	Reload()
}

// StaticFingerprinter can be embedded in a struct that has a Fingerprint method
// to make it non-periodic.
type StaticFingerprinter struct{}

func (s *StaticFingerprinter) Periodic() (bool, time.Duration) {
	return false, EmptyDuration
}
