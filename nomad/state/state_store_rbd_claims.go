// SPDX-License-Identifier: MPL-2.0

package state

import (
	"fmt"

	memdb "github.com/hashicorp/go-memdb"
	"github.com/infrashift/openronin/nomad/structs"
)

// TableRBDClaims holds the claims of allocations on Ceph RBD images
// (ADR-0023).
const TableRBDClaims = "rbd_claims"

// indexVolumeID is the index of the claims of one volume.
const indexVolumeID = "volume_id"

// The fields of a claim that the indexes use.
const (
	rbdClaimFieldVolumeID = "VolumeID"
	rbdClaimFieldAllocID  = "AllocID"
)

// rbdClaimTableSchema returns the schema of the RBD claim table. The key is
// the volume ID and the allocation ID.
func rbdClaimTableSchema() *memdb.TableSchema {
	return &memdb.TableSchema{
		Name: TableRBDClaims,
		Indexes: map[string]*memdb.IndexSchema{
			indexID: {
				Name:   indexID,
				Unique: true,
				Indexer: &memdb.CompoundIndex{
					Indexes: []memdb.Indexer{
						&memdb.StringFieldIndex{Field: rbdClaimFieldVolumeID},
						&memdb.StringFieldIndex{Field: rbdClaimFieldAllocID},
					},
				},
			},
			indexVolumeID: {
				Name:    indexVolumeID,
				Indexer: &memdb.StringFieldIndex{Field: rbdClaimFieldVolumeID},
			},
			indexAllocID: {
				Name:    indexAllocID,
				Indexer: &memdb.StringFieldIndex{Field: rbdClaimFieldAllocID},
			},
		},
	}
}

// RBDClaims returns an iterator over all the RBD claims.
func (s *StateStore) RBDClaims(ws memdb.WatchSet) (memdb.ResultIterator, error) {
	txn := s.db.ReadTxn()
	iter, err := txn.Get(TableRBDClaims, indexID)
	if err != nil {
		return nil, fmt.Errorf("rbd claims lookup failed: %w", err)
	}
	ws.Add(iter.WatchCh())
	return iter, nil
}

// RBDClaim returns one claim, or nil if the claim does not exist.
func (s *StateStore) RBDClaim(ws memdb.WatchSet, key structs.RBDClaimKey) (*structs.RBDClaim, error) {
	txn := s.db.ReadTxn()
	watchCh, raw, err := txn.FirstWatch(TableRBDClaims, indexID, key.VolumeID, key.AllocID)
	if err != nil {
		return nil, fmt.Errorf("rbd claim lookup failed: %w", err)
	}
	ws.Add(watchCh)
	if raw == nil {
		return nil, nil
	}
	claim, ok := raw.(*structs.RBDClaim)
	if !ok {
		return nil, fmt.Errorf("rbd claims table has a %T", raw)
	}
	return claim, nil
}

// RBDClaimsByVolume returns the claims on one RBD volume.
func (s *StateStore) RBDClaimsByVolume(ws memdb.WatchSet, volumeID string) ([]*structs.RBDClaim, error) {
	txn := s.db.ReadTxn()
	return rbdClaimsTxn(txn, ws, indexVolumeID, volumeID)
}

// RBDClaimsByAlloc returns the claims of one allocation.
func (s *StateStore) RBDClaimsByAlloc(ws memdb.WatchSet, allocID string) ([]*structs.RBDClaim, error) {
	txn := s.db.ReadTxn()
	return rbdClaimsTxn(txn, ws, indexAllocID, allocID)
}

// rbdClaimsTxn returns the claims that the index gives for the value.
func rbdClaimsTxn(txn ReadTxn, ws memdb.WatchSet, index, value string) ([]*structs.RBDClaim, error) {
	iter, err := txn.Get(TableRBDClaims, index, value)
	if err != nil {
		return nil, fmt.Errorf("rbd claims lookup failed: %w", err)
	}
	ws.Add(iter.WatchCh())
	var claims []*structs.RBDClaim
	for raw := iter.Next(); raw != nil; raw = iter.Next() {
		claim, ok := raw.(*structs.RBDClaim)
		if !ok {
			return nil, fmt.Errorf("rbd claims table has a %T", raw)
		}
		claims = append(claims, claim)
	}
	return claims, nil
}

// UpsertRBDClaims inserts claims. The plan applier uses upsertRBDClaimsTxn:
// it inserts the claims of new allocations in the same Raft entry as the
// allocations.
func (s *StateStore) UpsertRBDClaims(msgType structs.MessageType, index uint64, claims []*structs.RBDClaim) error {
	txn := s.db.WriteTxnMsgT(msgType, index)
	defer txn.Abort()
	if err := upsertRBDClaimsTxn(txn, index, claims); err != nil {
		return err
	}
	return txn.Commit()
}

// upsertRBDClaimsTxn inserts the claims. A claim that exists keeps its create
// index.
func upsertRBDClaimsTxn(txn *txn, index uint64, claims []*structs.RBDClaim) error {
	if len(claims) == 0 {
		return nil
	}
	for _, c := range claims {
		existing, err := txn.First(TableRBDClaims, indexID, c.VolumeID, c.AllocID)
		if err != nil {
			return fmt.Errorf("rbd claim lookup failed: %w", err)
		}
		nc := c.Copy()
		nc.CreateIndex = index
		if old, ok := existing.(*structs.RBDClaim); ok {
			nc.CreateIndex = old.CreateIndex
		}
		nc.ModifyIndex = index
		if err := txn.Insert(TableRBDClaims, nc); err != nil {
			return fmt.Errorf("rbd claim insert failed: %w", err)
		}
	}
	return txn.Insert(tableIndex, &IndexEntry{TableRBDClaims, index})
}

// DeleteRBDClaims deletes claims. A claim that does not exist is not an
// error: a client can send its release again after a lost answer.
func (s *StateStore) DeleteRBDClaims(msgType structs.MessageType, index uint64, keys []structs.RBDClaimKey) error {
	txn := s.db.WriteTxnMsgT(msgType, index)
	defer txn.Abort()

	for _, k := range keys {
		existing, err := txn.First(TableRBDClaims, indexID, k.VolumeID, k.AllocID)
		if err != nil {
			return fmt.Errorf("rbd claim lookup failed: %w", err)
		}
		if existing == nil {
			continue
		}
		if err := txn.Delete(TableRBDClaims, existing); err != nil {
			return fmt.Errorf("rbd claim delete failed: %w", err)
		}
	}
	if err := txn.Insert(tableIndex, &IndexEntry{TableRBDClaims, index}); err != nil {
		return fmt.Errorf("index update failed: %w", err)
	}
	return txn.Commit()
}

// MarkRBDClaimsLost marks claims as lost (ADR-0045). A claim that does not
// exist is not an error.
func (s *StateStore) MarkRBDClaimsLost(msgType structs.MessageType, index uint64, keys []structs.RBDClaimKey) error {
	txn := s.db.WriteTxnMsgT(msgType, index)
	defer txn.Abort()

	lost := make([]*structs.RBDClaim, 0, len(keys))
	for _, k := range keys {
		existing, err := txn.First(TableRBDClaims, indexID, k.VolumeID, k.AllocID)
		if err != nil {
			return fmt.Errorf("rbd claim lookup failed: %w", err)
		}
		claim, ok := existing.(*structs.RBDClaim)
		if !ok || claim.Lost {
			continue
		}
		nc := claim.Copy()
		nc.Lost = true
		lost = append(lost, nc)
	}
	if err := upsertRBDClaimsTxn(txn, index, lost); err != nil {
		return err
	}
	return txn.Commit()
}

// markRBDClaimsLostTxn marks the claims of one allocation as lost.
func markRBDClaimsLostTxn(txn *txn, index uint64, allocID string) error {
	claims, err := rbdClaimsTxn(txn, nil, indexAllocID, allocID)
	if err != nil {
		return err
	}
	lost := make([]*structs.RBDClaim, 0, len(claims))
	for _, c := range claims {
		if !c.Lost {
			nc := c.Copy()
			nc.Lost = true
			lost = append(lost, nc)
		}
	}
	return upsertRBDClaimsTxn(txn, index, lost)
}

// RBDClaimRestore restores a claim from a snapshot.
func (r *StateRestore) RBDClaimRestore(claim *structs.RBDClaim) error {
	if err := r.txn.Insert(TableRBDClaims, claim); err != nil {
		return fmt.Errorf("rbd claim insert failed: %w", err)
	}
	return nil
}

// updateRBDClaimsWithAlloc keeps the claims of an allocation that the state
// store inserts (ADR-0023). A new allocation that is not terminal gets its
// claims. The claims of an allocation that the server marks lost become
// lost claims. Then the new owner of a volume can break the lock of the old
// Ceph client, and delete the lost claims.
func updateRBDClaimsWithAlloc(txn *txn, index uint64, alloc, exist *structs.Allocation) error {
	if alloc.ClientStatus == structs.AllocClientStatusLost {
		if exist != nil && exist.ClientStatus == structs.AllocClientStatusLost {
			return nil
		}
		return markRBDClaimsLostTxn(txn, index, alloc.ID)
	}
	if exist != nil || alloc.TerminalStatus() {
		return nil
	}
	return upsertRBDClaimsTxn(txn, index, structs.NewRBDClaims(alloc))
}
