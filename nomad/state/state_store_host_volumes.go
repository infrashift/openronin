// SPDX-License-Identifier: MPL-2.0

package state

import (
	"errors"
	"fmt"

	memdb "github.com/hashicorp/go-memdb"
	"github.com/infrashift/openronin/nomad/structs"
)

const (
	// TableHostVolumes holds the dynamic host volumes (ADR-0049).
	TableHostVolumes = "host_volumes"

	// TableHostVolumeClaims holds the sticky claims on dynamic host volumes
	// (ADR-0049).
	TableHostVolumeClaims = "host_volume_claims"
)

// The indexes and the fields of the two tables.
const (
	indexHostVolumeNode = "node_id"
	indexHostVolumeJob  = "job"

	hostVolumeFieldID        = "ID"
	hostVolumeFieldNodeID    = "NodeID"
	hostVolumeFieldVolumeID  = "VolumeID"
	hostVolumeFieldNamespace = "Namespace"
	hostVolumeFieldJobID     = "JobID"
)

// hostVolumeTableSchema returns the schema of the volume table. The state
// store checks that a name occurs one time on a node.
func hostVolumeTableSchema() *memdb.TableSchema {
	return &memdb.TableSchema{
		Name: TableHostVolumes,
		Indexes: map[string]*memdb.IndexSchema{
			indexID: {
				Name:    indexID,
				Unique:  true,
				Indexer: &memdb.StringFieldIndex{Field: hostVolumeFieldID},
			},
			indexHostVolumeNode: {
				Name:    indexHostVolumeNode,
				Indexer: &memdb.StringFieldIndex{Field: hostVolumeFieldNodeID},
			},
		},
	}
}

// hostVolumeClaimTableSchema returns the schema of the claim table.
func hostVolumeClaimTableSchema() *memdb.TableSchema {
	return &memdb.TableSchema{
		Name: TableHostVolumeClaims,
		Indexes: map[string]*memdb.IndexSchema{
			indexID: {
				Name:    indexID,
				Unique:  true,
				Indexer: &memdb.StringFieldIndex{Field: hostVolumeFieldID},
			},
			indexVolumeID: {
				Name:    indexVolumeID,
				Indexer: &memdb.StringFieldIndex{Field: hostVolumeFieldVolumeID},
			},
			indexHostVolumeJob: {
				Name: indexHostVolumeJob,
				Indexer: &memdb.CompoundIndex{
					Indexes: []memdb.Indexer{
						&memdb.StringFieldIndex{Field: hostVolumeFieldNamespace},
						&memdb.StringFieldIndex{Field: hostVolumeFieldJobID},
					},
				},
			},
		},
	}
}

// HostVolumeByID returns one volume, or nil if it does not exist.
func (s *StateStore) HostVolumeByID(ws memdb.WatchSet, id string) (*structs.HostVolume, error) {
	return hostVolumeTxn(s.db.ReadTxn(), ws, id)
}

// hostVolumeTxn returns one volume, or nil if it does not exist.
func hostVolumeTxn(txn ReadTxn, ws memdb.WatchSet, id string) (*structs.HostVolume, error) {
	watchCh, raw, err := txn.FirstWatch(TableHostVolumes, indexID, id)
	if err != nil {
		return nil, fmt.Errorf("host volume lookup failed: %w", err)
	}
	ws.Add(watchCh)
	if raw == nil {
		return nil, nil
	}
	vol, ok := raw.(*structs.HostVolume)
	if !ok {
		return nil, fmt.Errorf("host volumes table has a %T", raw)
	}
	return vol, nil
}

// HostVolumes returns all the dynamic host volumes, in the order of the IDs.
func (s *StateStore) HostVolumes(ws memdb.WatchSet) ([]*structs.HostVolume, error) {
	return hostVolumesTxn(s.db.ReadTxn(), ws, indexID)
}

// HostVolumesByNode returns the dynamic host volumes of one node.
func (s *StateStore) HostVolumesByNode(ws memdb.WatchSet, nodeID string) ([]*structs.HostVolume, error) {
	return hostVolumesTxn(s.db.ReadTxn(), ws, indexHostVolumeNode, nodeID)
}

// hostVolumesTxn returns the volumes that the index gives for the values.
func hostVolumesTxn(txn ReadTxn, ws memdb.WatchSet, index string, values ...any) ([]*structs.HostVolume, error) {
	iter, err := txn.Get(TableHostVolumes, index, values...)
	if err != nil {
		return nil, fmt.Errorf("host volumes lookup failed: %w", err)
	}
	ws.Add(iter.WatchCh())
	var vols []*structs.HostVolume
	for raw := iter.Next(); raw != nil; raw = iter.Next() {
		vol, ok := raw.(*structs.HostVolume)
		if !ok {
			return nil, fmt.Errorf("host volumes table has a %T", raw)
		}
		vols = append(vols, vol)
	}
	return vols, nil
}

// UpsertHostVolume writes a volume. It refuses a second volume with the same
// name on a node, and a change of the node, the name or the namespace.
func (s *StateStore) UpsertHostVolume(msgType structs.MessageType, index uint64, vol *structs.HostVolume) error {
	if vol == nil {
		return errors.New("host volume is empty")
	}
	txn := s.db.WriteTxnMsgT(msgType, index)
	defer txn.Abort()

	others, err := hostVolumesTxn(txn, nil, indexHostVolumeNode, vol.NodeID)
	if err != nil {
		return err
	}
	for _, other := range others {
		if other.Name == vol.Name && other.ID != vol.ID {
			return fmt.Errorf("node %s has a host volume with the name %q", vol.NodeID, vol.Name)
		}
	}
	ns, err := txn.First(TableNamespaces, indexID, vol.Namespace)
	if err != nil {
		return fmt.Errorf("namespace lookup failed: %w", err)
	}
	if ns == nil {
		return fmt.Errorf("namespace %q does not exist", vol.Namespace)
	}

	nv := vol.Copy()
	nv.CreateIndex, nv.ModifyIndex = index, index
	old, err := hostVolumeTxn(txn, nil, vol.ID)
	if err != nil {
		return err
	}
	if old != nil {
		if old.NodeID != vol.NodeID || old.Name != vol.Name || old.Namespace != vol.Namespace {
			return fmt.Errorf("host volume %s cannot change its node, name or namespace", vol.ID)
		}
		nv.CreateIndex = old.CreateIndex
	}
	if err := insertHostVolumeTxn(txn, index, nv); err != nil {
		return err
	}
	return txn.Commit()
}

// insertHostVolumeTxn writes one volume and the index of the table.
func insertHostVolumeTxn(txn *txn, index uint64, vol *structs.HostVolume) error {
	if err := txn.Insert(TableHostVolumes, vol); err != nil {
		return fmt.Errorf("host volume insert failed: %w", err)
	}
	if err := txn.Insert(tableIndex, &IndexEntry{TableHostVolumes, index}); err != nil {
		return fmt.Errorf("index update failed: %w", err)
	}
	return nil
}

// MarkHostVolumeDeleting starts the delete of a volume. It refuses a volume
// that an allocation uses. The allocation uses the volume until the client
// reports that it stopped.
func (s *StateStore) MarkHostVolumeDeleting(msgType structs.MessageType, index uint64, id string) error {
	txn := s.db.WriteTxnMsgT(msgType, index)
	defer txn.Abort()

	vol, err := hostVolumeTxn(txn, nil, id)
	if err != nil {
		return err
	}
	if vol == nil {
		return fmt.Errorf("host volume %s does not exist", id)
	}
	allocs, err := allocsByNodeTxn(txn, nil, vol.NodeID)
	if err != nil {
		return err
	}
	for _, alloc := range allocs {
		if !alloc.ClientTerminalStatus() && alloc.UsesHostVolume(id) {
			return fmt.Errorf("allocation %s uses the host volume %s", alloc.ID, id)
		}
	}
	nv := vol.Copy()
	nv.Deleting = true
	nv.ModifyIndex = index
	if err := insertHostVolumeTxn(txn, index, nv); err != nil {
		return err
	}
	return txn.Commit()
}

// DeleteHostVolume deletes the record of a volume and its claims. A volume
// that does not exist is not an error: a server can send the delete again
// after a lost answer.
func (s *StateStore) DeleteHostVolume(msgType structs.MessageType, index uint64, id string) error {
	txn := s.db.WriteTxnMsgT(msgType, index)
	defer txn.Abort()

	vol, err := hostVolumeTxn(txn, nil, id)
	if err != nil || vol == nil {
		return err
	}
	if err = txn.Delete(TableHostVolumes, vol); err != nil {
		return fmt.Errorf("host volume delete failed: %w", err)
	}
	if err = txn.Insert(tableIndex, &IndexEntry{TableHostVolumes, index}); err != nil {
		return fmt.Errorf("index update failed: %w", err)
	}
	claims, err := hostVolumeClaimsTxn(txn, nil, indexVolumeID, id)
	if err != nil {
		return err
	}
	if err := deleteHostVolumeClaimsTxn(txn, index, claims); err != nil {
		return err
	}
	return txn.Commit()
}

// HostVolumeClaimByID returns one claim, or nil if it does not exist.
func (s *StateStore) HostVolumeClaimByID(ws memdb.WatchSet, id string) (*structs.HostVolumeClaim, error) {
	txn := s.db.ReadTxn()
	watchCh, raw, err := txn.FirstWatch(TableHostVolumeClaims, indexID, id)
	if err != nil {
		return nil, fmt.Errorf("host volume claim lookup failed: %w", err)
	}
	ws.Add(watchCh)
	if raw == nil {
		return nil, nil
	}
	claim, ok := raw.(*structs.HostVolumeClaim)
	if !ok {
		return nil, fmt.Errorf("host volume claims table has a %T", raw)
	}
	return claim, nil
}

// HostVolumeClaims returns all the claims, in the order of the IDs.
func (s *StateStore) HostVolumeClaims(ws memdb.WatchSet) ([]*structs.HostVolumeClaim, error) {
	return hostVolumeClaimsTxn(s.db.ReadTxn(), ws, indexID)
}

// HostVolumeClaimsByVolume returns the claims on one volume.
func (s *StateStore) HostVolumeClaimsByVolume(ws memdb.WatchSet, volumeID string) ([]*structs.HostVolumeClaim, error) {
	return hostVolumeClaimsTxn(s.db.ReadTxn(), ws, indexVolumeID, volumeID)
}

// hostVolumeClaimsTxn returns the claims that the index gives for the values.
func hostVolumeClaimsTxn(txn ReadTxn, ws memdb.WatchSet, index string, values ...any) ([]*structs.HostVolumeClaim, error) {
	iter, err := txn.Get(TableHostVolumeClaims, index, values...)
	if err != nil {
		return nil, fmt.Errorf("host volume claims lookup failed: %w", err)
	}
	ws.Add(iter.WatchCh())
	var claims []*structs.HostVolumeClaim
	for raw := iter.Next(); raw != nil; raw = iter.Next() {
		claim, ok := raw.(*structs.HostVolumeClaim)
		if !ok {
			return nil, fmt.Errorf("host volume claims table has a %T", raw)
		}
		claims = append(claims, claim)
	}
	return claims, nil
}

// DeleteHostVolumeClaim deletes one claim and writes the evaluations of the
// request. A claim that does not exist is not an error.
func (s *StateStore) DeleteHostVolumeClaim(msgType structs.MessageType, index uint64, id string, evals []*structs.Evaluation) error {
	txn := s.db.WriteTxnMsgT(msgType, index)
	defer txn.Abort()

	claims, err := hostVolumeClaimsTxn(txn, nil, indexID, id)
	if err != nil {
		return err
	}
	if err := deleteHostVolumeClaimsTxn(txn, index, claims); err != nil {
		return err
	}
	if err := s.UpsertEvalsTxn(index, evals, txn); err != nil {
		return err
	}
	return txn.Commit()
}

// DeleteHostVolumeClaimsByJobTxn deletes the claims of a job. The purge of a
// job by a user does this. The garbage collection of a job does not: a job
// that does not run for a long time must get its data again.
func (s *StateStore) DeleteHostVolumeClaimsByJobTxn(index uint64, namespace, jobID string, txn Txn) error {
	claims, err := hostVolumeClaimsTxn(txn, nil, indexHostVolumeJob, namespace, jobID)
	if err != nil {
		return err
	}
	return deleteHostVolumeClaimsTxn(txn, index, claims)
}

// deleteHostVolumeClaimsTxn deletes claims.
func deleteHostVolumeClaimsTxn(txn Txn, index uint64, claims []*structs.HostVolumeClaim) error {
	if len(claims) == 0 {
		return nil
	}
	for _, c := range claims {
		if err := txn.Delete(TableHostVolumeClaims, c); err != nil {
			return fmt.Errorf("host volume claim delete failed: %w", err)
		}
	}
	if err := txn.Insert(tableIndex, &IndexEntry{TableHostVolumeClaims, index}); err != nil {
		return fmt.Errorf("index update failed: %w", err)
	}
	return nil
}

// updateHostVolumeClaimsWithAlloc keeps the sticky claims of a new
// allocation (ADR-0049). The claims go into the same Raft entry as the
// allocation, so two plans cannot give one claim two volumes. It deletes a claim
// of the same allocation name that the job does not need now.
func updateHostVolumeClaimsWithAlloc(txn *txn, index uint64, alloc, exist *structs.Allocation) error {
	if exist != nil || alloc.TerminalStatus() || alloc.Job == nil {
		return nil
	}
	wanted := structs.NewHostVolumeClaims(alloc)
	current, err := hostVolumeClaimsTxn(txn, nil, indexHostVolumeJob, alloc.Namespace, alloc.JobID)
	if err != nil {
		return err
	}
	old := make(map[string]*structs.HostVolumeClaim, len(current))
	for _, c := range current {
		if c.AllocName == alloc.Name {
			old[c.ID] = c
		}
	}
	for _, c := range wanted {
		c.CreateIndex, c.ModifyIndex = index, index
		if prev := old[c.ID]; prev != nil {
			c.CreateIndex = prev.CreateIndex
			delete(old, c.ID)
		}
		if err := txn.Insert(TableHostVolumeClaims, c); err != nil {
			return fmt.Errorf("host volume claim insert failed: %w", err)
		}
	}
	unused := make([]*structs.HostVolumeClaim, 0, len(old))
	for _, c := range old {
		unused = append(unused, c)
	}
	if err := deleteHostVolumeClaimsTxn(txn, index, unused); err != nil {
		return err
	}
	if len(wanted) == 0 {
		return nil
	}
	if err := txn.Insert(tableIndex, &IndexEntry{TableHostVolumeClaims, index}); err != nil {
		return fmt.Errorf("index update failed: %w", err)
	}
	return nil
}

// checkNamespaceHostVolumesTxn returns an error if the namespace has a
// dynamic host volume.
func checkNamespaceHostVolumesTxn(txn ReadTxn, namespace string) error {
	vols, err := hostVolumesTxn(txn, nil, indexID)
	if err != nil {
		return err
	}
	for _, vol := range vols {
		if vol.Namespace == namespace {
			return fmt.Errorf("namespace %q has the host volume %q on node %s: delete the volume first",
				namespace, vol.Name, vol.NodeID)
		}
	}
	return nil
}

// HostVolumeRestore restores a volume from a snapshot.
func (r *StateRestore) HostVolumeRestore(vol *structs.HostVolume) error {
	if err := r.txn.Insert(TableHostVolumes, vol); err != nil {
		return fmt.Errorf("host volume insert failed: %w", err)
	}
	return nil
}

// HostVolumeClaimRestore restores a claim from a snapshot.
func (r *StateRestore) HostVolumeClaimRestore(claim *structs.HostVolumeClaim) error {
	if err := r.txn.Insert(TableHostVolumeClaims, claim); err != nil {
		return fmt.Errorf("host volume claim insert failed: %w", err)
	}
	return nil
}
