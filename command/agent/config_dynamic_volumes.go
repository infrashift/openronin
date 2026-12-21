// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
)

// DynamicVolumesConfig configures the dynamic host volumes of a client
// (ADR-0049).
type DynamicVolumesConfig struct {
	// Dir is the directory of the volumes that the client makes. The default
	// is "host_volumes" in DataDir. It is not in the state directory of the
	// client, because an operator can delete that directory to repair it.
	Dir string

	// RegisterPaths has the directories that a registered volume can be in.
	// The default is empty: then the client refuses each register request.
	RegisterPaths []string
}

// Copy returns a copy of the configuration.
func (c *DynamicVolumesConfig) Copy() *DynamicVolumesConfig {
	if c == nil {
		return nil
	}
	nc := *c
	nc.RegisterPaths = slices.Clone(c.RegisterPaths)
	return &nc
}

// check returns an error for each path that is not absolute.
func (c *DynamicVolumesConfig) check() error {
	if c == nil {
		return nil
	}
	var errs []error
	if c.Dir != "" && !filepath.IsAbs(c.Dir) {
		errs = append(errs, fmt.Errorf("Client.DynamicVolumes.Dir %q must be an absolute path", c.Dir))
	}
	for _, path := range c.RegisterPaths {
		if !filepath.IsAbs(path) {
			errs = append(errs, fmt.Errorf("Client.DynamicVolumes.RegisterPaths %q must be an absolute path", path))
		}
	}
	return errors.Join(errs...)
}

// resolve returns the directory and the register paths with the defaults.
// dataDir is empty for an agent in dev mode. Then the client selects a
// temporary directory.
func (c *DynamicVolumesConfig) resolve(dataDir string) (dir string, registerPaths []string) {
	if c != nil {
		dir, registerPaths = c.Dir, slices.Clone(c.RegisterPaths)
	}
	if dir == "" && dataDir != "" {
		dir = filepath.Join(dataDir, "host_volumes")
	}
	return dir, registerPaths
}
