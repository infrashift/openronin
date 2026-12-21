// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/infrashift/openronin/client/config"
	"github.com/infrashift/openronin/client/hostvolume"
	"github.com/infrashift/openronin/nomad/structs"
)

// hostVolumesDirName is the name of the directory of the dynamic host volumes
// below the temporary state directory of a client in dev mode. The agent sets
// a different directory for each other client.
const hostVolumesDirName = "host_volumes"

// setupDynamicHostVolumes restores the dynamic host volumes and adds them to
// the node (ADR-0049). It runs before the client restores its allocations. A
// static volume with the name of a dynamic volume is an error, because a job
// could then write its data to the wrong volume.
func (c *Client) setupDynamicHostVolumes(conf *config.Config) error {
	dir := conf.HostVolumesDir
	if dir == "" {
		dir = filepath.Join(conf.StateDir, hostVolumesDirName)
	}
	mgr, err := hostvolume.NewManager(c.logger, hostvolume.Config{
		Dir:           dir,
		RegisterPaths: conf.HostVolumeRegisterPaths,
	}, c.stateDB)
	if err != nil {
		return err
	}
	if err := checkStaticHostVolumeNames(conf.HostVolumes, mgr); err != nil {
		return err
	}
	mgr.Restore()
	c.hostVolumes = mgr
	conf.Node.HostVolumes = mergeHostVolumes(conf.Node.HostVolumes, mgr.Volumes())
	return nil
}

// checkStaticHostVolumeNames returns an error if a static volume has the name
// of a dynamic volume of this client.
func checkStaticHostVolumeNames(static map[string]*structs.ClientHostVolumeConfig, mgr *hostvolume.Manager) error {
	for name := range static {
		if mgr != nil && mgr.HasName(name) {
			return fmt.Errorf("this node has a dynamic host volume with the name %q: "+
				"change the name of the volume in Client.HostVolumes, or delete the dynamic volume", name)
		}
	}
	return nil
}

// mergeHostVolumes returns the static and the dynamic volumes in a new map. It
// returns nil when there are none.
func mergeHostVolumes(static, dynamic map[string]*structs.ClientHostVolumeConfig) map[string]*structs.ClientHostVolumeConfig {
	if len(static)+len(dynamic) == 0 {
		return nil
	}
	out := make(map[string]*structs.ClientHostVolumeConfig, len(static)+len(dynamic))
	for name, v := range dynamic {
		out[name] = v.Copy()
	}
	for name, v := range static {
		out[name] = v.Copy()
	}
	return out
}

// createHostVolume makes a dynamic volume and reports it to the servers.
func (c *Client) createHostVolume(ctx context.Context, vol *structs.HostVolume) error {
	// The lock keeps a reload of the static volumes out until the end.
	c.hostVolumesLock.Lock()
	defer c.hostVolumesLock.Unlock()
	if vol != nil {
		if _, ok := c.GetConfig().HostVolumes[vol.Name]; ok {
			return fmt.Errorf("this node has a static host volume with the name %q", vol.Name)
		}
	}
	if err := c.hostVolumes.Create(ctx, vol); err != nil {
		return err
	}
	c.updateHostVolumes()
	return nil
}

// deleteHostVolume deletes a dynamic volume and reports the change to the
// servers. After an error, the node does not show the volume also.
func (c *Client) deleteHostVolume(vol *structs.HostVolume) error {
	c.hostVolumesLock.Lock()
	defer c.hostVolumesLock.Unlock()
	err := c.hostVolumes.Delete(vol)
	c.updateHostVolumes()
	return err
}

// updateHostVolumes sets the volumes of the node to the static volumes of the
// configuration and the dynamic volumes. The caller holds hostVolumesLock.
func (c *Client) updateHostVolumes() {
	dynamic := c.hostVolumes.Volumes()
	c.configLock.Lock()
	defer c.configLock.Unlock()
	next := mergeHostVolumes(c.config.HostVolumes, dynamic)
	if hostVolumesEqual(c.config.Node.HostVolumes, next) {
		return
	}
	newConfig := c.config.Copy()
	newConfig.Node.HostVolumes = next
	c.config = newConfig
	c.updateNode()
}

// pruneHostVolumes releases the volumes of the allocations that the client
// does not have after the restore.
func (c *Client) pruneHostVolumes() {
	c.allocLock.RLock()
	allocs := make(map[string]struct{}, len(c.allocs))
	for id := range c.allocs {
		allocs[id] = struct{}{}
	}
	c.allocLock.RUnlock()
	if err := c.hostVolumes.Prune(allocs); err != nil {
		c.logger.Error("failed to release host volumes of old allocations", "error", err)
	}
}
