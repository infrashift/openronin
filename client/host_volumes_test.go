// SPDX-License-Identifier: MPL-2.0

package client

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/shoenig/test/must"
	"github.com/shoenig/test/wait"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client/config"
	"github.com/infrashift/openronin/nomad"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/testutil"
)

// TestClient_ReloadHostVolumes checks the rules of a host volume reload. A
// new volume goes on the node. A path that does not exist keeps the current
// volumes. The same set does not change the configuration.
func TestClient_ReloadHostVolumes(t *testing.T) {
	ci.Parallel(t)

	first := t.TempDir()
	c1, cleanup := TestClient(t, func(c *config.Config) {
		c.HostVolumes = map[string]*structs.ClientHostVolumeConfig{
			"first": {Name: "first", Path: first},
		}
	})
	t.Cleanup(func() { must.NoError(t, cleanup()) })
	must.MapContainsKey(t, c1.Node().HostVolumes, "first")

	second := t.TempDir()
	both := map[string]*structs.ClientHostVolumeConfig{
		"first":  {Name: "first", Path: first},
		"second": {Name: "second", Path: second, ReadOnly: true},
	}
	must.NoError(t, c1.reloadHostVolumes(both))
	must.MapLen(t, 2, c1.Node().HostVolumes)
	must.Eq(t, second, c1.Node().HostVolumes["second"].Path)
	must.True(t, c1.Node().HostVolumes["second"].ReadOnly)
	must.MapLen(t, 2, c1.GetConfig().HostVolumes)

	// The same set does not change the configuration.
	before := c1.GetConfig()
	must.NoError(t, c1.reloadHostVolumes(both))
	must.True(t, before == c1.GetConfig(), must.Sprint("the configuration changed"))

	// A path that does not exist keeps the current volumes.
	missing := map[string]*structs.ClientHostVolumeConfig{
		"first":   {Name: "first", Path: first},
		"missing": {Name: "missing", Path: filepath.Join(t.TempDir(), "no-such-dir")},
	}
	must.Error(t, c1.reloadHostVolumes(missing))
	must.MapLen(t, 2, c1.Node().HostVolumes)
	must.MapNotContainsKey(t, c1.Node().HostVolumes, "missing")

	// A reload can remove all the volumes.
	must.NoError(t, c1.reloadHostVolumes(nil))
	must.MapEmpty(t, c1.Node().HostVolumes)
}

// TestClient_ReloadHostVolumes_Server checks that a client reload sends the
// new host volumes to the servers.
func TestClient_ReloadHostVolumes_Server(t *testing.T) {
	ci.Parallel(t)

	s1, addr, cleanupS1 := testServer(t, func(c *nomad.Config) {
		c.Region = "global"
	})
	t.Cleanup(cleanupS1)
	testutil.WaitForLeader(t, s1.RPC)

	c1, cleanup := TestClient(t, func(c *config.Config) {
		c.Servers = []string{addr}
	})
	t.Cleanup(func() { must.NoError(t, cleanup()) })

	newConfig := c1.GetConfig().Copy()
	newConfig.HostVolumes = map[string]*structs.ClientHostVolumeConfig{
		"added": {Name: "added", Path: t.TempDir()},
	}
	must.NoError(t, c1.Reload(newConfig))

	must.Wait(t, wait.InitialSuccess(
		wait.ErrorFunc(func() error {
			req := structs.NodeSpecificRequest{
				NodeID:       c1.Node().ID,
				QueryOptions: structs.QueryOptions{Region: "global"},
			}
			var out structs.SingleNodeResponse
			if err := s1.RPC("Node.GetNode", &req, &out); err != nil {
				return err
			}
			if out.Node == nil {
				return fmt.Errorf("the server has no node")
			}
			if _, ok := out.Node.HostVolumes["added"]; !ok {
				return fmt.Errorf("the server node has volumes %v", out.Node.HostVolumes)
			}
			return nil
		}),
		wait.Timeout(20*time.Second),
		wait.Gap(100*time.Millisecond),
	))
}
