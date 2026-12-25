// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/shoenig/test/must"
	"github.com/stretchr/testify/require"

	"github.com/infrashift/openronin/api"
	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/testutil"
)

// waitForPublicKey waits until the keyring has one key, and returns the
// public keys. A server can know its leader before the leader writes the first
// key. All tries use one client: each client keeps a connection open, and the
// agent has a limit of 100 connections for each address.
func waitForPublicKey(t *testing.T, s *TestAgent) *api.JSONWebKeySet {
	t.Helper()

	keyring := s.Client().Keyring()
	var set *api.JSONWebKeySet
	testutil.WaitForResult(func() (bool, error) {
		got, _, err := keyring.PublicKeys(nil)
		if err != nil {
			return false, err
		}
		set = got
		return len(got.Keys) == 1, fmt.Errorf("got %d keys", len(got.Keys))
	}, func(err error) {
		t.Fatalf("no key set: %v", err)
	})
	return set
}

func TestHTTP_Keyring_CRUD(t *testing.T) {
	ci.Parallel(t)

	httpTest(t, nil, func(s *TestAgent) {
		waitForPublicKey(t, s)

		respW := httptest.NewRecorder()

		// List (get bootstrap key)

		req, err := http.NewRequest(http.MethodGet, "/v1/operator/keyring/keys", nil)
		require.NoError(t, err)
		obj, err := s.Server.KeyringRequest(respW, req)
		require.NoError(t, err)
		listResp := obj.([]*structs.RootKeyMeta)
		require.Len(t, listResp, 1)
		oldKeyID := listResp[0].KeyID

		// Rotate

		req, err = http.NewRequest(http.MethodPut, "/v1/operator/keyring/rotate", nil)
		require.NoError(t, err)
		obj, err = s.Server.KeyringRequest(respW, req)
		require.NoError(t, err)
		require.NotZero(t, respW.Header().Get("X-Ronin-Index"))
		rotateResp := obj.(structs.KeyringRotateRootKeyResponse)
		require.NotNil(t, rotateResp.Key)
		require.True(t, rotateResp.Key.Active())
		newID1 := rotateResp.Key.KeyID

		// List

		req, err = http.NewRequest(http.MethodGet, "/v1/operator/keyring/keys", nil)
		require.NoError(t, err)
		obj, err = s.Server.KeyringRequest(respW, req)
		require.NoError(t, err)
		listResp = obj.([]*structs.RootKeyMeta)
		require.Len(t, listResp, 2)
		for _, key := range listResp {
			if key.KeyID == newID1 {
				require.True(t, key.Active(), "new key should be active")
			} else {
				require.False(t, key.Active(), "initial key should be inactive")
			}
		}

		// Delete the old key and verify its gone

		req, err = http.NewRequest(http.MethodDelete, "/v1/operator/keyring/key/"+oldKeyID, nil)
		require.NoError(t, err)
		obj, err = s.Server.KeyringRequest(respW, req)
		require.NoError(t, err)

		req, err = http.NewRequest(http.MethodGet, "/v1/operator/keyring/keys", nil)
		require.NoError(t, err)
		obj, err = s.Server.KeyringRequest(respW, req)
		require.NoError(t, err)
		listResp = obj.([]*structs.RootKeyMeta)
		require.Len(t, listResp, 1)
		require.Equal(t, newID1, listResp[0].KeyID)
		require.True(t, listResp[0].Active())
		require.Len(t, listResp, 1)
	})
}

// TestHTTP_JWKS checks that an agent serves the public keys of the keyring
// as a JSON Web Key Set without a token (ADR-0038).
func TestHTTP_JWKS(t *testing.T) {
	ci.Parallel(t)

	httpTest(t, nil, func(s *TestAgent) {
		set := waitForPublicKey(t, s)

		key := set.Keys[0]
		must.Eq(t, "OKP", key.KeyType)
		must.Eq(t, "Ed25519", key.Curve)
		must.Eq(t, "EdDSA", key.Algorithm)
		must.Eq(t, "sig", key.Use)
		must.UUIDv4(t, key.KeyID)
		x, err := base64.RawURLEncoding.DecodeString(key.X)
		must.NoError(t, err)
		must.Len(t, ed25519.PublicKeySize, x)

		respW := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/.well-known/jwks.json", http.NoBody)
		body, err := s.Server.JWKSRequest(respW, req)
		must.NoError(t, err)
		must.Eq(t, jwksCacheControl, respW.Header().Get("Cache-Control"))
		must.Eq(t, "application/json", respW.Header().Get("Content-Type"))
		must.StrContains(t, string(body), `"kid":"`+key.KeyID+`"`)

		req = httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/.well-known/jwks.json", http.NoBody)
		_, err = s.Server.JWKSRequest(httptest.NewRecorder(), req)
		must.ErrorContains(t, err, ErrInvalidMethod)
	})
}
