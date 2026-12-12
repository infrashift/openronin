// SPDX-License-Identifier: MPL-2.0

package tlsutil

// Domain is the last label of the TLS names of the agents, for example
// server.global.ronin. The tls commands put the names in the certificates, and
// the agents check them.
const Domain = "ronin"

// ServerName returns the TLS name of the servers of the region.
func ServerName(region string) string {
	return "server." + region + "." + Domain
}

// ClientName returns the TLS name of the clients of the region.
func ClientName(region string) string {
	return "client." + region + "." + Domain
}
