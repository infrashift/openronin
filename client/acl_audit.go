// SPDX-License-Identifier: MPL-2.0

package client

import (
	"github.com/infrashift/openronin/nomad/structs"
)

// ResolveIdentity returns the identity of a bearer token: an ACL token or the
// claims of a workload identity. It returns nil when ACLs are off. The audit
// log of the agent names the caller with it (ADR-0041).
func (c *Client) ResolveIdentity(bearerToken string) (*structs.AuthenticatedIdentity, error) {
	if !c.GetConfig().ACLEnabled {
		return nil, nil
	}
	return c.resolveTokenValue(bearerToken)
}
