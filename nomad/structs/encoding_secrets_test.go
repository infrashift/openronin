// SPDX-License-Identifier: MPL-2.0

package structs

import (
	"bytes"
	"testing"

	"github.com/hashicorp/go-msgpack/codec"
	"github.com/infrashift/openronin/ci"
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

// TestJob_DecodeRemovedMisoToken checks that a job in the state store from
// before ADR-0050 still decodes. Such a job can have the removed field
// MisoToken. The decoder ignores it.
func TestJob_DecodeRemovedMisoToken(t *testing.T) {
	ci.Parallel(t)

	type oldJob struct {
		ID        string
		Name      string
		MisoToken string
	}
	var buf bytes.Buffer
	must.NoError(t, codec.NewEncoder(&buf, MsgpackHandle).Encode(&oldJob{ID: "j", Name: "web", MisoToken: "old"}))

	var job Job
	must.NoError(t, Decode(buf.Bytes(), &job))
	must.Eq(t, "j", job.ID)
	must.Eq(t, "web", job.Name)
}
