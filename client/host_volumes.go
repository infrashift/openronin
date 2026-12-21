// SPDX-License-Identifier: MPL-2.0

package client

import (
	"fmt"
	"maps"
	"os"
	"slices"

	"github.com/infrashift/openronin/nomad/structs"
)

// reloadHostVolumes replaces the static host volumes of the node with the
// volumes of a reloaded configuration (ADR-0023). The dynamic volumes stay
// (ADR-0049). When the set changes, the client sends a node update to the
// servers.
//
// Each path must exist. If a path does not exist, the client keeps its
// current host volumes and returns an error. The allocations that run keep
// their mounts: the change has an effect only on new allocations.
func (c *Client) reloadHostVolumes(volumes map[string]*structs.ClientHostVolumeConfig) error {
	static, err := checkHostVolumes(volumes)
	if err != nil {
		return err
	}
	c.hostVolumesLock.Lock()
	defer c.hostVolumesLock.Unlock()
	if nameErr := checkStaticHostVolumeNames(static, c.hostVolumes); nameErr != nil {
		return nameErr
	}
	next := mergeHostVolumes(static, c.hostVolumes.Volumes())

	c.configLock.Lock()
	defer c.configLock.Unlock()

	if hostVolumesEqual(c.config.Node.HostVolumes, next) {
		return nil
	}
	newConfig := c.config.Copy()
	newConfig.HostVolumes = static
	newConfig.Node.HostVolumes = next
	c.config = newConfig

	c.logger.Info("host volumes changed, updating the node",
		"volumes", slices.Sorted(maps.Keys(next)))
	c.updateNode()
	return nil
}

// checkHostVolumes returns a copy of the host volumes, or an error if the path
// of a volume does not exist. It returns nil when there are no volumes, as
// setupNode does.
func checkHostVolumes(volumes map[string]*structs.ClientHostVolumeConfig) (map[string]*structs.ClientHostVolumeConfig, error) {
	if len(volumes) == 0 {
		return nil, nil
	}
	out := make(map[string]*structs.ClientHostVolumeConfig, len(volumes))
	for name, v := range volumes {
		if v == nil {
			return nil, fmt.Errorf("host volume %q has no configuration", name)
		}
		if _, err := os.Stat(v.Path); err != nil {
			return nil, fmt.Errorf("failed to validate volume %s, err: %w", name, err)
		}
		out[name] = v.Copy()
	}
	return out, nil
}

// hostVolumesEqual tells if two sets of host volumes have the same names,
// paths and modes.
func hostVolumesEqual(a, b map[string]*structs.ClientHostVolumeConfig) bool {
	return maps.EqualFunc(a, b, func(x, y *structs.ClientHostVolumeConfig) bool {
		return x != nil && y != nil && *x == *y
	})
}
