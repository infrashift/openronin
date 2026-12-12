// SPDX-License-Identifier: MPL-2.0

package api

import (
	"testing"

	"github.com/infrashift/openronin/api/internal/testutil"
	"github.com/shoenig/test/must"
)

// TestAllocation_Stub_NoJob makes sure that Stub works for an allocation with
// no job, or a job with no type or version. An old bug read the type and the
// version of the job without a nil check and panicked.
func TestAllocation_Stub_NoJob(t *testing.T) {
	testutil.Parallel(t)

	a := &Allocation{ID: "a", JobID: "job"}
	stub := a.Stub()
	must.Eq(t, "a", stub.ID)
	must.Eq(t, "", stub.JobType)
	must.Eq(t, uint64(0), stub.JobVersion)

	a.Job = &Job{}
	stub = a.Stub()
	must.Eq(t, "", stub.JobType)

	jobType, version := "batch", uint64(3)
	a.Job = &Job{Type: &jobType, Version: &version}
	stub = a.Stub()
	must.Eq(t, "batch", stub.JobType)
	must.Eq(t, uint64(3), stub.JobVersion)
}
