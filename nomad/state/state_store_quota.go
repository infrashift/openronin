// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package state

import (
	"github.com/infrashift/openronin/nomad/structs"
)

// quotaSpecExists returns whether the quota exists (ADR-0043).
func (s *StateStore) quotaSpecExists(txn *txn, name string) (bool, error) {
	existing, err := txn.First(TableQuotaSpecs, indexID, name)
	return existing != nil, err
}

// quotaReconcile does nothing. The servers compute the usage of a quota from
// the allocations when they need it. So the state store keeps no usage to
// change when a namespace changes its quota (ADR-0043).
func (s *StateStore) quotaReconcile(_ uint64, _ *txn, _, _ string) error {
	return nil
}

// updateEntWithAlloc does nothing. The state store keeps no quota usage
// (ADR-0043).
func (s *StateStore) updateEntWithAlloc(_ uint64, _, _ *structs.Allocation, _ *txn) error {
	return nil
}
