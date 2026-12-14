// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/infrashift/openronin/api"
	"github.com/infrashift/openronin/nomad/structs"
)

// jwksCacheControl tells an identity provider how long it can keep the key
// set. A provider that finds an unknown key ID gets the key set again.
const jwksCacheControl = "max-age=300"

// JWKSRequest serves the public keys of the keyring as a JSON Web Key Set
// (RFC 7517, ADR-0038). The keys are public, so the request needs no ACL
// token. Each server has the keyring, so any server can answer.
func (s *HTTPServer) JWKSRequest(resp http.ResponseWriter, req *http.Request) ([]byte, error) {
	if req.Method != http.MethodGet {
		return nil, CodedError(http.StatusMethodNotAllowed, ErrInvalidMethod)
	}
	args := structs.KeyringListPublicRequest{}
	s.parseRegion(req, &args.Region)
	args.AllowStale = true

	var out structs.KeyringListPublicResponse
	if err := s.agent.RPC("Keyring.PublicKeys", &args, &out); err != nil {
		return nil, err
	}
	body, err := json.Marshal(jwksFromPublicKeys(out.PublicKeys))
	if err != nil {
		return nil, fmt.Errorf("failed to encode the key set: %w", err)
	}
	setMeta(resp, &out.QueryMeta)
	resp.Header().Set("Content-Type", "application/json")
	resp.Header().Set("Cache-Control", jwksCacheControl)
	return body, nil
}

// jwksFromPublicKeys makes a key set from the public keys of the keyring.
func jwksFromPublicKeys(keys []*structs.KeyringPublicKey) *api.JSONWebKeySet {
	set := &api.JSONWebKeySet{Keys: make([]api.JSONWebKey, 0, len(keys))}
	for _, key := range keys {
		set.Keys = append(set.Keys, api.JSONWebKey{
			KeyType:   "OKP",
			Curve:     "Ed25519",
			X:         base64.RawURLEncoding.EncodeToString(key.PublicKey),
			KeyID:     key.KeyID,
			Algorithm: key.Algorithm,
			Use:       "sig",
		})
	}
	return set
}
