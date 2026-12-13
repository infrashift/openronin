// SPDX-License-Identifier: MPL-2.0

package state

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/boltdd"
	"github.com/infrashift/openronin/helper/logging"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/shoenig/test/must"
)

// TestBoltStateDB_GetAllAllocations_NilAlloc makes sure that a corrupt entry
// with no allocation does not crash the client on restore. An old bug called
// Canonicalize on the nil allocation and panicked.
func TestBoltStateDB_GetAllAllocations_NilAlloc(t *testing.T) {
	ci.Parallel(t)

	sdb, err := NewBoltStateDB(logging.Discard(), t.TempDir())
	must.NoError(t, err)
	db, ok := sdb.(*BoltStateDB)
	must.True(t, ok)
	t.Cleanup(func() {
		if closeErr := db.Close(); closeErr != nil {
			t.Logf("close: %v", closeErr)
		}
	})

	good := mock.Alloc()
	must.NoError(t, db.PutAllocation(good))

	// Write an entry with no allocation, as a corrupt file can have.
	badID := "corrupt-alloc"
	must.NoError(t, db.DB().Update(func(tx *boltdd.Tx) error {
		allocsBkt, bktErr := tx.CreateBucketIfNotExists(allocationsBucketName)
		if bktErr != nil {
			return bktErr
		}
		allocBkt, bktErr := allocsBkt.CreateBucketIfNotExists([]byte(badID))
		if bktErr != nil {
			return bktErr
		}
		return allocBkt.Put(allocKey, &allocEntry{})
	}))

	allocs, errs, err := db.GetAllAllocations()
	must.NoError(t, err)
	must.Len(t, 1, allocs)
	must.Eq(t, good.ID, allocs[0].ID)
	must.MapContainsKey(t, errs, badID)
}
