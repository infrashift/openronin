// SPDX-License-Identifier: MPL-2.0

package structs

import "time"

// MaxSignIdentities is the maximum number of identities in one request of
// the Node.SignIdentities RPC.
const MaxSignIdentities = 64

// WorkloadIdentityRequest names a named identity of a task of an allocation
// (ADR-0038), or the identity of an OpenMiso service of an allocation
// (ADR-0050).
type WorkloadIdentityRequest struct {
	AllocID      string
	TaskName     string
	IdentityName string

	// ServiceName is the name of an OpenMiso service after the client
	// interpolates it. Then IdentityName is WorkloadIdentityMisoServiceName,
	// and TaskName is empty for a service of the group.
	ServiceName string
}

// SignedWorkloadIdentity is a signed token of a named identity.
type SignedWorkloadIdentity struct {
	WorkloadIdentityRequest

	// JWT is the signed token.
	JWT string

	// The field holds the time of the "exp" claim of the token.
	Expiration time.Time
}

// WorkloadIdentityRejection tells why the server did not sign a named
// identity. The client does not ask again for this identity.
type WorkloadIdentityRejection struct {
	WorkloadIdentityRequest

	Reason string
}

// IdentitySignRequest is the argument of the Node.SignIdentities RPC. A
// client sends it to get the tokens of the named identities of its tasks.
type IdentitySignRequest struct {
	NodeID     string
	Identities []WorkloadIdentityRequest
	QueryOptions
}

// IdentitySignResponse is the reply of the Node.SignIdentities RPC.
type IdentitySignResponse struct {
	Signed     []*SignedWorkloadIdentity
	Rejections []*WorkloadIdentityRejection
	QueryMeta
}

// The reasons why the Node.SignIdentities RPC does not sign an identity.
const (
	IdentityRejectAllocNotFound    = "allocation not found"
	IdentityRejectAllocTerminal    = "allocation is terminal"
	IdentityRejectTaskNotFound     = "task not found"
	IdentityRejectIdentityNotFound = "identity not found"
	IdentityRejectServiceNotFound  = "service not found"
)
