// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package testutil

import (
	"net"
	"testing"

	"github.com/shoenig/test/must"
)

// TestNewTestServer_PortTaken verifies that NewTestServer starts the agent
// again with new ports when another process has its HTTP port. Before, the
// test waited until the time ended and then failed.
func TestNewTestServer_PortTaken(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	must.NoError(t, err)
	defer func() { _ = ln.Close() }()
	taken := ln.Addr().(*net.TCPAddr).Port

	calls := 0
	s := NewTestServer(t, func(c *TestServerConfig) {
		calls++
		if calls == 1 {
			c.Ports.HTTP = taken
		}
	})
	defer s.Stop()

	must.Eq(t, 2, calls)
	must.NoError(t, s.apiReady())
}
