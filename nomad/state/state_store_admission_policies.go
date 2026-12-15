// SPDX-License-Identifier: MPL-2.0

package state

import (
	"fmt"

	memdb "github.com/hashicorp/go-memdb"

	"github.com/infrashift/openronin/nomad/structs"
)

// TableAdmissionPolicies holds the admission policies (ADR-0044).
const TableAdmissionPolicies = "admission_policies"

// admissionPolicyTableSchema returns the schema of the admission policy
// table. The key is the name.
func admissionPolicyTableSchema() *memdb.TableSchema {
	return &memdb.TableSchema{
		Name: TableAdmissionPolicies,
		Indexes: map[string]*memdb.IndexSchema{
			indexID: {
				Name:    indexID,
				Unique:  true,
				Indexer: &memdb.StringFieldIndex{Field: fieldName},
			},
		},
	}
}

// AdmissionPolicies returns an iterator over all the admission policies,
// in the order of the names.
func (s *StateStore) AdmissionPolicies(ws memdb.WatchSet) (memdb.ResultIterator, error) {
	txn := s.db.ReadTxn()
	iter, err := txn.Get(TableAdmissionPolicies, indexID)
	if err != nil {
		return nil, fmt.Errorf("admission policy lookup failed: %w", err)
	}
	ws.Add(iter.WatchCh())
	return iter, nil
}

// AdmissionPoliciesByNamePrefix returns an iterator over the admission
// policies with a name that starts with the prefix.
func (s *StateStore) AdmissionPoliciesByNamePrefix(ws memdb.WatchSet, prefix string) (memdb.ResultIterator, error) {
	txn := s.db.ReadTxn()
	iter, err := txn.Get(TableAdmissionPolicies, indexID+"_prefix", prefix)
	if err != nil {
		return nil, fmt.Errorf("admission policy lookup failed: %w", err)
	}
	ws.Add(iter.WatchCh())
	return iter, nil
}

// AdmissionPolicyByName returns the admission policy with the name, or nil.
func (s *StateStore) AdmissionPolicyByName(ws memdb.WatchSet, name string) (*structs.AdmissionPolicy, error) {
	txn := s.db.ReadTxn()
	return admissionPolicyByNameTxn(txn, ws, name)
}

// admissionPolicyByNameTxn returns the admission policy with the name, or
// nil.
func admissionPolicyByNameTxn(txn *txn, ws memdb.WatchSet, name string) (*structs.AdmissionPolicy, error) {
	watchCh, raw, err := txn.FirstWatch(TableAdmissionPolicies, indexID, name)
	if err != nil {
		return nil, fmt.Errorf("admission policy lookup failed: %w", err)
	}
	ws.Add(watchCh)
	if raw == nil {
		return nil, nil
	}
	policy, ok := raw.(*structs.AdmissionPolicy)
	if !ok {
		return nil, fmt.Errorf("admission policy table has a %T", raw)
	}
	return policy, nil
}

// AdmissionPoliciesOfNamespace returns the admission policies that check
// the jobs of the namespace, in the order of the names.
func (s *StateStore) AdmissionPoliciesOfNamespace(ws memdb.WatchSet, namespace string) ([]*structs.AdmissionPolicy, error) {
	iter, err := s.AdmissionPolicies(ws)
	if err != nil {
		return nil, err
	}
	var out []*structs.AdmissionPolicy
	for raw := iter.Next(); raw != nil; raw = iter.Next() {
		policy, ok := raw.(*structs.AdmissionPolicy)
		if !ok {
			return nil, fmt.Errorf("admission policy table has a %T", raw)
		}
		if policy.AppliesTo(namespace) {
			out = append(out, policy)
		}
	}
	return out, nil
}

// UpsertAdmissionPolicies writes the admission policies. It refuses a new
// policy when the cluster has the maximum number of policies.
func (s *StateStore) UpsertAdmissionPolicies(msgType structs.MessageType, index uint64, policies []*structs.AdmissionPolicy) error {
	txn := s.db.WriteTxnMsgT(msgType, index)
	defer txn.Abort()
	for _, policy := range policies {
		if policy == nil {
			continue
		}
		existing, err := admissionPolicyByNameTxn(txn, nil, policy.Name)
		if err != nil {
			return err
		}
		policy.CreateIndex = index
		if existing != nil {
			policy.CreateIndex = existing.CreateIndex
		} else if err := admissionPolicyRoom(txn); err != nil {
			return err
		}
		policy.ModifyIndex = index
		if len(policy.Hash) == 0 {
			policy.SetHash()
		}
		if err := txn.Insert(TableAdmissionPolicies, policy); err != nil {
			return fmt.Errorf("admission policy insert failed: %w", err)
		}
	}
	if err := txn.Insert(tableIndex, &IndexEntry{TableAdmissionPolicies, index}); err != nil {
		return fmt.Errorf("index update failed: %w", err)
	}
	return txn.Commit()
}

// admissionPolicyRoom returns an error if the table has the maximum number
// of policies.
func admissionPolicyRoom(txn *txn) error {
	iter, err := txn.Get(TableAdmissionPolicies, indexID)
	if err != nil {
		return fmt.Errorf("admission policy lookup failed: %w", err)
	}
	count := 0
	for raw := iter.Next(); raw != nil; raw = iter.Next() {
		count++
	}
	if count >= structs.MaxAdmissionPolicies {
		return fmt.Errorf("the cluster has the maximum of %d admission policies", structs.MaxAdmissionPolicies)
	}
	return nil
}

// DeleteAdmissionPolicies deletes the admission policies. It refuses to
// delete a policy that does not exist.
func (s *StateStore) DeleteAdmissionPolicies(msgType structs.MessageType, index uint64, names []string) error {
	txn := s.db.WriteTxnMsgT(msgType, index)
	defer txn.Abort()
	for _, name := range names {
		policy, err := admissionPolicyByNameTxn(txn, nil, name)
		if err != nil {
			return err
		}
		if policy == nil {
			return fmt.Errorf("admission policy %q not found", name)
		}
		if err := txn.Delete(TableAdmissionPolicies, policy); err != nil {
			return fmt.Errorf("admission policy delete failed: %w", err)
		}
	}
	if err := txn.Insert(tableIndex, &IndexEntry{TableAdmissionPolicies, index}); err != nil {
		return fmt.Errorf("index update failed: %w", err)
	}
	return txn.Commit()
}

// AdmissionPolicyRestore restores one admission policy from a snapshot.
func (r *StateRestore) AdmissionPolicyRestore(policy *structs.AdmissionPolicy) error {
	if err := r.txn.Insert(TableAdmissionPolicies, policy); err != nil {
		return fmt.Errorf("admission policy insert failed: %w", err)
	}
	return nil
}
