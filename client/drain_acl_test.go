// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"testing"
	"time"

	"github.com/shoenig/test/must"
	"github.com/shoenig/test/wait"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client/config"
	"github.com/infrashift/openronin/testutil"
)

// TestClient_SelfDrain_ACL makes sure that a client can drain itself with its
// secret ID when the server has ACLs. The server gives the secret ID of a node
// no ACL rights, but it lets a node drain itself.
func TestClient_SelfDrain_ACL(t *testing.T) {
	ci.Parallel(t)

	srv, _, _, cleanupSRV := testACLServer(t, nil)
	t.Cleanup(cleanupSRV)
	testutil.WaitForLeader(t, srv.RPC)

	c1, cleanupC1 := TestClient(t, func(c *config.Config) {
		c.RPCHandler = srv
		c.DevMode = false
		c.Drain = &config.DrainConfig{Deadline: 10 * time.Second}
	})
	t.Cleanup(func() {
		if err := cleanupC1(); err != nil {
			t.Logf("client cleanup: %v", err)
		}
	})

	nodeID := c1.Node().ID
	must.Wait(t, wait.InitialSuccess(
		wait.ErrorFunc(func() error {
			node, err := srv.State().NodeByID(nil, nodeID)
			if err != nil {
				return err
			}
			if node == nil {
				return context.DeadlineExceeded
			}
			return nil
		}),
		wait.Timeout(10*time.Second),
		wait.Gap(50*time.Millisecond),
	))

	must.NoError(t, c1.Leave())

	node, err := srv.State().NodeByID(nil, nodeID)
	must.NoError(t, err)
	must.NotNil(t, node.LastDrain, must.Sprint("the server did not record the drain"))
}
