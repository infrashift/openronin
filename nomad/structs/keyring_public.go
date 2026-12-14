// SPDX-License-Identifier: MPL-2.0

package structs

// PublicKeyAlgorithmEdDSA is the JWS algorithm name of an Ed25519 signature
// (RFC 8037). The keyring signs each workload identity with it.
const PublicKeyAlgorithmEdDSA = "EdDSA"

// KeyringPublicKey is the public key of a root key. An identity provider
// uses it to check the signature of a workload identity (ADR-0038).
type KeyringPublicKey struct {
	// KeyID is the ID of the root key. The JWT header "kid" has it.
	KeyID string

	// Algorithm is the JWS algorithm name of the signature.
	Algorithm string

	// PublicKey is the Ed25519 public key.
	PublicKey []byte

	// CreateTime is the time of the root key in nanoseconds.
	CreateTime int64
}

// KeyringListPublicRequest is the argument of the Keyring.PublicKeys RPC.
type KeyringListPublicRequest struct {
	QueryOptions
}

// KeyringListPublicResponse is the reply of the Keyring.PublicKeys RPC.
type KeyringListPublicResponse struct {
	PublicKeys []*KeyringPublicKey
	QueryMeta
}
