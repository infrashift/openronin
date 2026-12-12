// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"github.com/infrashift/openronin/nomad/structs"
)

// replicationCanDelete returns true when replication can delete the local
// objects that the authoritative region did not list. The list RPCs filter
// their results by the ACL of the replication token. With a token that is not
// a management token, the list can omit an object that exists. So
// replication then deletes nothing. The kind names the objects in the log.
func (s *Server) replicationCanDelete(kind string) bool {
	req := structs.GenericRequest{
		QueryOptions: structs.QueryOptions{
			Region:     s.config.AuthoritativeRegion,
			AuthToken:  s.ReplicationToken(),
			AllowStale: true,
		},
	}
	var resp structs.ACLWhoAmIResponse
	err := s.forwardRegion(s.config.AuthoritativeRegion, "ACL.WhoAmI", &req, &resp)
	if err != nil {
		s.logger.Error("cannot check the replication token, so replication deletes nothing",
			"objects", kind, "error", err)
		return false
	}
	if replicationIdentityCanDelete(resp.Identity) {
		return true
	}
	s.logger.Warn("the replication token is not a management token, so replication deletes nothing",
		"objects", kind)
	return false
}

// replicationIdentityCanDelete returns true for the identity of a management
// token. It also returns true for an identity with no token, no claims and
// no node. The authoritative region gives that identity when its ACLs are
// off. Then the list RPCs do not filter.
func replicationIdentityCanDelete(identity *structs.AuthenticatedIdentity) bool {
	if identity == nil {
		return false
	}
	tok := identity.GetACLToken()
	if tok != nil {
		return tok.Type == structs.ACLManagementToken
	}
	return identity.GetClaims() == nil && identity.ClientID == ""
}
