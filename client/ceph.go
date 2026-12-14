// SPDX-License-Identifier: MPL-2.0

package client

import (
	structsconfig "github.com/infrashift/openronin/nomad/structs/config"
)

// reloadCeph replaces the Ceph block of the client configuration. The Ceph
// fingerprinter runs after it at the reload, and sets or removes the RBD node
// attribute (ADR-0023).
func (c *Client) reloadCeph(ceph *structsconfig.CephConfig) {
	c.configLock.Lock()
	defer c.configLock.Unlock()

	if c.config.Ceph.Equal(ceph) {
		return
	}
	newConfig := c.config.Copy()
	newConfig.Ceph = ceph.Copy()
	c.config = newConfig
	c.logger.Info("Ceph configuration changed")
}
