// SPDX-License-Identifier: MPL-2.0

package structs

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/shoenig/test/must"
)

// TestNetworkIndex_AssignPorts_StaticPortNextAddress makes sure that a static
// port uses the next address of a host network when another allocation uses
// the port on the first address. An old bug returned an error at the first
// address.
func TestNetworkIndex_AssignPorts_StaticPortNextAddress(t *testing.T) {
	ci.Parallel(t)

	idx := NewNetworkIndex()
	n := &Node{
		NodeResources: &NodeResources{
			NodeNetworks: []*NodeNetworkResource{{
				Mode:   "host",
				Device: "eth0",
				Speed:  1000,
				Addresses: []NodeNetworkAddress{
					{Alias: "public", Address: "192.168.0.100", Family: NodeNetworkAF_IPv4},
					{Alias: "public", Address: "192.168.0.101", Family: NodeNetworkAF_IPv4},
				},
			}},
		},
	}
	must.NoError(t, idx.SetNode(n))

	ask := &NetworkResource{
		ReservedPorts: []Port{{Label: "http", Value: 8080, HostNetwork: "public"}},
	}

	first, err := idx.AssignPorts(ask)
	must.NoError(t, err)
	collide, reasons := idx.AddReservedPorts(first)
	must.False(t, collide, must.Sprintf("reasons: %v", reasons))

	second, err := idx.AssignPorts(ask)
	must.NoError(t, err)
	must.Len(t, 1, second)
	must.Eq(t, 8080, second[0].Value)
	must.NotEq(t, first[0].HostIP, second[0].HostIP)
	collide, reasons = idx.AddReservedPorts(second)
	must.False(t, collide, must.Sprintf("reasons: %v", reasons))

	// Both addresses use the port now.
	_, err = idx.AssignPorts(ask)
	must.ErrorContains(t, err, "reserved port collision")
}
