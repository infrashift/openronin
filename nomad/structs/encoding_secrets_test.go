// SPDX-License-Identifier: MPL-2.0

package structs

import (
	"bytes"
	"testing"

	"github.com/hashicorp/go-msgpack/codec"
	"github.com/hashicorp/nomad/ci"
	"github.com/shoenig/test/must"
)

// secretIdentity is a fake signed workload identity. The tests look for it in
// the encoded output.
const secretIdentity = "eyJhbGciOiJFZERTQSJ9.secret-workload-identity.sig" //nolint:gosec // G101: a fake token for the test.

// allocWithIdentity returns an allocation that holds a signed identity.
func allocWithIdentity() *Allocation {
	return &Allocation{
		ID:               "6e5b4c4f-5b5a-4c3e-9f55-3d2b1a0c9e8d",
		Namespace:        DefaultNamespace,
		SignedIdentities: map[string]string{"web": secretIdentity},
		SigningKeyID:     "key-1",
	}
}

// TestAllocation_JSONHidesSignedIdentities is the regression test for
// CVE-2024-12678 (HCSEC-2024-29). The HTTP API encodes allocations with the
// JSON handles. A signed workload identity must not be in that output.
func TestAllocation_JSONHidesSignedIdentities(t *testing.T) {
	ci.Parallel(t)

	handles := map[string]*codec.JsonHandle{
		"JsonHandle":               JsonHandle,
		"JsonHandleWithExtensions": JsonHandleWithExtensions,
		"JsonHandlePretty":         JsonHandlePretty,
	}
	for name, h := range handles {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			must.NoError(t, codec.NewEncoder(&buf, h).Encode(allocWithIdentity()))
			out := buf.String()
			must.StrNotContains(t, out, secretIdentity)
			must.StrNotContains(t, out, "SignedIdentities")
			// The key ID is not secret. It must stay in the output.
			must.StrContains(t, out, "key-1")
		})
	}
}

// TestAllocation_MsgpackKeepsSignedIdentities makes sure that the RPC and
// Raft encoding keeps the signed identities. The client gets them only
// through this encoding.
func TestAllocation_MsgpackKeepsSignedIdentities(t *testing.T) {
	ci.Parallel(t)

	var buf bytes.Buffer
	must.NoError(t, codec.NewEncoder(&buf, MsgpackHandle).Encode(allocWithIdentity()))

	var got Allocation
	must.NoError(t, Decode(buf.Bytes(), &got))
	must.Eq(t, map[string]string{"web": secretIdentity}, got.SignedIdentities)
	must.Eq(t, "key-1", got.SigningKeyID)
}

// TestCSIVolume_JSONHidesClaims makes sure that the JSON handles obey the
// `json:"-"` tag on the claim maps. The api package does not have these
// fields.
func TestCSIVolume_JSONHidesClaims(t *testing.T) {
	ci.Parallel(t)

	vol := NewCSIVolume("vol-1", 0)
	vol.ReadClaims["alloc-1"] = &CSIVolumeClaim{AllocationID: "alloc-1"}

	var buf bytes.Buffer
	must.NoError(t, codec.NewEncoder(&buf, JsonHandleWithExtensions).Encode(vol))
	must.StrNotContains(t, buf.String(), "ReadClaims")

	var mp bytes.Buffer
	must.NoError(t, codec.NewEncoder(&mp, MsgpackHandle).Encode(vol))
	var got CSIVolume
	must.NoError(t, Decode(mp.Bytes(), &got))
	must.MapContainsKey(t, got.ReadClaims, "alloc-1")
}
