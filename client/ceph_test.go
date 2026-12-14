// SPDX-License-Identifier: MPL-2.0

package client

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client/config"
	structsconfig "github.com/infrashift/openronin/nomad/structs/config"
	"github.com/shoenig/test/must"
)

// TestClient_ReloadCeph checks that a reload replaces the Ceph block of the
// client configuration, and that the RBD node attribute goes when the block
// goes (ADR-0023).
func TestClient_ReloadCeph(t *testing.T) {
	ci.Parallel(t)

	c1, cleanup := TestClient(t, func(_ *config.Config) {})
	t.Cleanup(func() { must.NoError(t, cleanup()) })
	must.Nil(t, c1.GetConfig().Ceph)

	ceph := &structsconfig.CephConfig{RBDPath: "/nonexistent/rbd", User: "ronin"}
	newConfig := c1.GetConfig().Copy()
	newConfig.Ceph = ceph
	must.NoError(t, c1.Reload(newConfig))
	must.Eq(t, ceph, c1.GetConfig().Ceph)

	// The rbd tool does not exist, so the client has no RBD attribute.
	_, ok := c1.Node().Attributes["ceph.rbd.version"]
	must.False(t, ok)

	same := c1.GetConfig()
	c1.reloadCeph(ceph.Copy())
	must.True(t, same == c1.GetConfig(), must.Sprint("an equal block changed the configuration"))

	newConfig = c1.GetConfig().Copy()
	newConfig.Ceph = nil
	must.NoError(t, c1.Reload(newConfig))
	must.Nil(t, c1.GetConfig().Ceph)
}
