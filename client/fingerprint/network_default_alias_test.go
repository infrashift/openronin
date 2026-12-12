// SPDX-License-Identifier: MPL-2.0

package fingerprint

import (
	"net"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client/config"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/shoenig/test/must"
)

// TestDeriveAddressAliases_DefaultWithHostNetwork makes sure that the
// interface in network_interface gets the "default" alias also when a host
// network matches its address. An old bug gave only the host network alias,
// so ports without a host network had no address on that interface.
func TestDeriveAddressAliases_DefaultWithHostNetwork(t *testing.T) {
	ci.Parallel(t)

	iface := net.Interface{Name: "eth0"}
	addr := net.ParseIP("192.168.1.10")

	cases := []struct {
		name     string
		hostNets map[string]*structs.ClientHostNetworkConfig
		ifName   string
		expected []string
	}{
		{
			name: "host network on the same interface",
			hostNets: map[string]*structs.ClientHostNetworkConfig{
				"public": {Name: "public", Interface: "eth0"},
			},
			ifName:   "eth0",
			expected: []string{"default", "public"},
		},
		{
			name: "host network by CIDR",
			hostNets: map[string]*structs.ClientHostNetworkConfig{
				"lan": {Name: "lan", CIDR: "192.168.1.0/24"},
			},
			ifName:   "eth0",
			expected: []string{"default", "lan"},
		},
		{
			name: "other network interface",
			hostNets: map[string]*structs.ClientHostNetworkConfig{
				"public": {Name: "public", Interface: "eth0"},
			},
			ifName:   "eth1",
			expected: []string{"public"},
		},
		{
			name: "host network named default",
			hostNets: map[string]*structs.ClientHostNetworkConfig{
				"default": {Name: "default", Interface: "eth0"},
			},
			ifName:   "eth0",
			expected: []string{"default"},
		},
		{
			name:     "no host networks",
			ifName:   "eth0",
			expected: []string{"default"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.Config{NetworkInterface: tc.ifName, HostNetworks: tc.hostNets}
			must.SliceContainsAll(t, tc.expected, deriveAddressAliases(iface, addr, cfg))
		})
	}
}
