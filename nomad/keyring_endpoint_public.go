// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"time"

	"github.com/hashicorp/go-memdb"
	"github.com/hashicorp/go-metrics"

	"github.com/infrashift/openronin/nomad/state"
	"github.com/infrashift/openronin/nomad/structs"
)

// keyringEndpointName is the name of the keyring RPC endpoint in the metrics.
const keyringEndpointName = "keyring"

// PublicKeys returns the public key of each root key in the keyring
// (ADR-0038). The keys are public, so the RPC needs no ACL token. An agent
// serves the reply at /.well-known/jwks.json.
func (k *Keyring) PublicKeys(args *structs.KeyringListPublicRequest, reply *structs.KeyringListPublicResponse) error {
	if done, err := k.srv.forward("Keyring.PublicKeys", args, args, reply); done {
		return err
	}
	k.srv.MeasureRPCRate(keyringEndpointName, structs.RateMetricList, args)
	defer metrics.MeasureSince(keyringPublicKeysMetric(), time.Now())

	opts := blockingOptions{
		queryOpts: &args.QueryOptions,
		queryMeta: &reply.QueryMeta,
		run: func(ws memdb.WatchSet, store *state.StateStore) error {
			keys, err := k.publicKeys(ws, store)
			if err != nil {
				return err
			}
			reply.PublicKeys = keys
			return k.srv.replySetIndex(state.TableRootKeyMeta, &reply.QueryMeta)
		},
	}
	return k.srv.blockingRPC(&opts)
}

// publicKeys returns the public key of each root key in the state store. It
// skips a key that is not yet in the local keyring, because the replication
// of the key material can come after the metadata.
func (k *Keyring) publicKeys(ws memdb.WatchSet, store *state.StateStore) ([]*structs.KeyringPublicKey, error) {
	iter, err := store.RootKeyMetas(ws)
	if err != nil {
		return nil, err
	}
	keys := make([]*structs.KeyringPublicKey, 0, 2)
	for raw := iter.Next(); raw != nil; raw = iter.Next() {
		meta, ok := raw.(*structs.RootKeyMeta)
		if !ok {
			continue
		}
		pub, pubErr := k.srv.encrypter.PublicKey(meta.KeyID)
		if pubErr != nil {
			continue
		}
		keys = append(keys, &structs.KeyringPublicKey{
			KeyID:      meta.KeyID,
			Algorithm:  structs.PublicKeyAlgorithmEdDSA,
			PublicKey:  pub,
			CreateTime: meta.CreateTime,
		})
	}
	return keys, nil
}

// keyringPublicKeysMetric returns the name of the timer of the RPC.
func keyringPublicKeysMetric() []string {
	return []string{fsmMetricRoot, keyringEndpointName, "public_keys"}
}
