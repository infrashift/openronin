// SPDX-License-Identifier: MPL-2.0

package state

import (
	"fmt"
	"slices"

	memdb "github.com/hashicorp/go-memdb"

	"github.com/infrashift/openronin/nomad/structs"
)

// TableQuotaSpecs holds the quota specs (ADR-0043).
const TableQuotaSpecs = "quota_specs"

// fieldName is the name of the Name field, which is the key of the quota
// spec and the admission policy tables.
const fieldName = "Name"

// indexQuota is the index of the namespace table on the Quota field.
const indexQuota = "quota"

// quotaSpecTableSchema returns the schema of the quota spec table. The key
// is the name.
func quotaSpecTableSchema() *memdb.TableSchema {
	return &memdb.TableSchema{
		Name: TableQuotaSpecs,
		Indexes: map[string]*memdb.IndexSchema{
			indexID: {
				Name:    indexID,
				Unique:  true,
				Indexer: &memdb.StringFieldIndex{Field: fieldName},
			},
		},
	}
}

// QuotaSpecs returns an iterator over all the quota specs.
func (s *StateStore) QuotaSpecs(ws memdb.WatchSet) (memdb.ResultIterator, error) {
	txn := s.db.ReadTxn()
	iter, err := txn.Get(TableQuotaSpecs, indexID)
	if err != nil {
		return nil, fmt.Errorf("quota spec lookup failed: %w", err)
	}
	ws.Add(iter.WatchCh())
	return iter, nil
}

// QuotaSpecsByNamePrefix returns an iterator over the quota specs with a
// name that starts with the prefix.
func (s *StateStore) QuotaSpecsByNamePrefix(ws memdb.WatchSet, prefix string) (memdb.ResultIterator, error) {
	txn := s.db.ReadTxn()
	iter, err := txn.Get(TableQuotaSpecs, indexID+"_prefix", prefix)
	if err != nil {
		return nil, fmt.Errorf("quota spec lookup failed: %w", err)
	}
	ws.Add(iter.WatchCh())
	return iter, nil
}

// QuotaSpecByName returns the quota spec with the name, or nil.
func (s *StateStore) QuotaSpecByName(ws memdb.WatchSet, name string) (*structs.QuotaSpec, error) {
	txn := s.db.ReadTxn()
	return quotaSpecByNameTxn(txn, ws, name)
}

// quotaSpecByNameTxn returns the quota spec with the name, or nil.
func quotaSpecByNameTxn(txn *txn, ws memdb.WatchSet, name string) (*structs.QuotaSpec, error) {
	watchCh, raw, err := txn.FirstWatch(TableQuotaSpecs, indexID, name)
	if err != nil {
		return nil, fmt.Errorf("quota spec lookup failed: %w", err)
	}
	ws.Add(watchCh)
	if raw == nil {
		return nil, nil
	}
	spec, ok := raw.(*structs.QuotaSpec)
	if !ok {
		return nil, fmt.Errorf("quota spec table has a %T", raw)
	}
	return spec, nil
}

// UpsertQuotaSpecs writes the quota specs.
func (s *StateStore) UpsertQuotaSpecs(msgType structs.MessageType, index uint64, specs []*structs.QuotaSpec) error {
	txn := s.db.WriteTxnMsgT(msgType, index)
	defer txn.Abort()
	for _, spec := range specs {
		if spec == nil {
			continue
		}
		existing, err := quotaSpecByNameTxn(txn, nil, spec.Name)
		if err != nil {
			return err
		}
		spec.CreateIndex = index
		if existing != nil {
			spec.CreateIndex = existing.CreateIndex
		}
		spec.ModifyIndex = index
		if len(spec.Hash) == 0 {
			spec.SetHash()
		}
		if err := txn.Insert(TableQuotaSpecs, spec); err != nil {
			return fmt.Errorf("quota spec insert failed: %w", err)
		}
	}
	if err := txn.Insert(tableIndex, &IndexEntry{TableQuotaSpecs, index}); err != nil {
		return fmt.Errorf("index update failed: %w", err)
	}
	return txn.Commit()
}

// DeleteQuotaSpecs deletes the quota specs. It refuses to delete a quota
// that a namespace names, or a quota that does not exist.
func (s *StateStore) DeleteQuotaSpecs(msgType structs.MessageType, index uint64, names []string) error {
	txn := s.db.WriteTxnMsgT(msgType, index)
	defer txn.Abort()
	for _, name := range names {
		spec, err := quotaSpecByNameTxn(txn, nil, name)
		if err != nil {
			return err
		}
		if spec == nil {
			return fmt.Errorf("quota %q not found", name)
		}
		namespaces, err := quotaNamespacesTxn(txn, nil, name)
		if err != nil {
			return err
		}
		if len(namespaces) > 0 {
			return fmt.Errorf("quota %q is in use by namespaces %v", name, namespaces)
		}
		if err := txn.Delete(TableQuotaSpecs, spec); err != nil {
			return fmt.Errorf("quota spec delete failed: %w", err)
		}
	}
	if err := txn.Insert(tableIndex, &IndexEntry{TableQuotaSpecs, index}); err != nil {
		return fmt.Errorf("index update failed: %w", err)
	}
	return txn.Commit()
}

// quotaNamespacesTxn returns the names of the namespaces that name the
// quota, in order.
func quotaNamespacesTxn(txn *txn, ws memdb.WatchSet, quota string) ([]string, error) {
	iter, err := txn.Get(TableNamespaces, indexQuota, quota)
	if err != nil {
		return nil, fmt.Errorf("namespace lookup failed: %w", err)
	}
	ws.Add(iter.WatchCh())
	var names []string
	for raw := iter.Next(); raw != nil; raw = iter.Next() {
		ns, ok := raw.(*structs.Namespace)
		if !ok {
			return nil, fmt.Errorf("namespace table has a %T", raw)
		}
		names = append(names, ns.Name)
	}
	slices.Sort(names)
	return names, nil
}

// QuotaStateByName returns the state of the quota with the name, or nil if
// the quota does not exist.
func (s *StateStore) QuotaStateByName(ws memdb.WatchSet, name string) (*structs.QuotaState, error) {
	txn := s.db.ReadTxn()
	spec, err := quotaSpecByNameTxn(txn, ws, name)
	if err != nil || spec == nil {
		return nil, err
	}
	return s.quotaStateTxn(txn, ws, spec)
}

// QuotaStateOfNamespace returns the state of the quota of the namespace, or
// nil if the namespace has no quota.
func (s *StateStore) QuotaStateOfNamespace(ws memdb.WatchSet, namespace string) (*structs.QuotaState, error) {
	txn := s.db.ReadTxn()
	ns, err := s.namespaceByNameImpl(ws, txn, namespace)
	if err != nil || ns == nil || ns.Quota == "" {
		return nil, err
	}
	spec, err := quotaSpecByNameTxn(txn, ws, ns.Quota)
	if err != nil || spec == nil {
		return nil, err
	}
	return s.quotaStateTxn(txn, ws, spec)
}

// quotaStateTxn adds the usage of each allocation of the namespaces of the
// quota that is not terminal.
func (s *StateStore) quotaStateTxn(txn *txn, ws memdb.WatchSet, spec *structs.QuotaSpec) (*structs.QuotaState, error) {
	namespaces, err := quotaNamespacesTxn(txn, ws, spec.Name)
	if err != nil {
		return nil, err
	}
	qs := &structs.QuotaState{
		Spec:       spec,
		Namespaces: namespaces,
		Allocs:     make(map[string]structs.QuotaLimit),
	}
	for _, namespace := range namespaces {
		iter, err := s.allocsByNamespaceImpl(ws, txn, namespace)
		if err != nil {
			return nil, err
		}
		for raw := iter.Next(); raw != nil; raw = iter.Next() {
			alloc, ok := raw.(*structs.Allocation)
			if !ok {
				return nil, fmt.Errorf("alloc table has a %T", raw)
			}
			if alloc.TerminalStatus() {
				continue
			}
			used := structs.QuotaUsageOfAlloc(alloc)
			qs.Allocs[alloc.ID] = used
			qs.Used.Add(used)
		}
	}
	return qs, nil
}

// QuotaSpecRestore restores one quota spec from a snapshot.
func (r *StateRestore) QuotaSpecRestore(spec *structs.QuotaSpec) error {
	if err := r.txn.Insert(TableQuotaSpecs, spec); err != nil {
		return fmt.Errorf("quota spec insert failed: %w", err)
	}
	return nil
}
