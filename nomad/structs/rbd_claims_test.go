// SPDX-License-Identifier: MPL-2.0

package structs

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/shoenig/test/must"
)

// fakeRBDReader is an RBDClaimReader for tests.
type fakeRBDReader struct {
	claims map[string][]*RBDClaim
	allocs map[string]*Allocation
}

func (f fakeRBDReader) RBDClaims(id string) ([]*RBDClaim, error) { return f.claims[id], nil }
func (f fakeRBDReader) Alloc(id string) (*Allocation, error)     { return f.allocs[id], nil }

// rbdJobAlloc returns a job with one RBD volume and a new allocation of it.
func rbdJobAlloc(readOnly bool) (*Job, *Allocation) {
	job := testJob()
	tg := job.TaskGroups[0]
	tg.Volumes = map[string]*VolumeRequest{
		"data": rbdRequest(func(v *VolumeRequest) { v.ReadOnly = readOnly }),
	}
	alloc := &Allocation{ID: "new", Name: AllocName(job.ID, tg.Name, 0), TaskGroup: tg.Name, Job: job}
	return job, alloc
}

func runningAlloc(id string) *Allocation {
	return &Allocation{ID: id, DesiredStatus: AllocDesiredStatusRun, ClientStatus: AllocClientStatusRunning}
}

func TestRBDPlacementConflict(t *testing.T) {
	ci.Parallel(t)

	const vol = "rbd/pg-data"
	writer := func(id string) *RBDClaim { return &RBDClaim{VolumeID: vol, AllocID: id} }
	reader := func(id string) *RBDClaim { return &RBDClaim{VolumeID: vol, AllocID: id, ReadOnly: true} }
	stopped := runningAlloc("old")
	stopped.DesiredStatus = AllocDesiredStatusStop

	cases := []struct {
		name     string
		readOnly bool
		claims   []*RBDClaim
		allocs   map[string]*Allocation
		plan     *Plan
		conflict bool
	}{
		{name: "no claims"},
		{
			name: "running writer", claims: []*RBDClaim{writer("old")},
			allocs: map[string]*Allocation{"old": runningAlloc("old")}, conflict: true,
		},
		{
			name: "stopped writer", claims: []*RBDClaim{writer("old")},
			allocs: map[string]*Allocation{"old": stopped},
		},
		{
			name: "writer that the plan stops", claims: []*RBDClaim{writer("old")},
			allocs: map[string]*Allocation{"old": runningAlloc("old")},
			plan:   &Plan{NodeUpdate: map[string][]*Allocation{"n1": {runningAlloc("old")}}},
		},
		{
			name: "writer that the plan preempts", claims: []*RBDClaim{writer("old")},
			allocs: map[string]*Allocation{"old": runningAlloc("old")},
			plan:   &Plan{NodePreemptions: map[string][]*Allocation{"n1": {runningAlloc("old")}}},
		},
		{name: "claim without allocation", claims: []*RBDClaim{writer("gone")}},
		{
			name: "lost claim", claims: []*RBDClaim{{VolumeID: vol, AllocID: "old", Lost: true}},
			allocs: map[string]*Allocation{"old": runningAlloc("old")},
		},
		{
			name: "own claim", claims: []*RBDClaim{writer("new")},
			allocs: map[string]*Allocation{"new": runningAlloc("new")},
		},
		{
			name: "two readers", readOnly: true, claims: []*RBDClaim{reader("old")},
			allocs: map[string]*Allocation{"old": runningAlloc("old")},
		},
		{
			name: "reader and running writer", readOnly: true, claims: []*RBDClaim{writer("old")},
			allocs: map[string]*Allocation{"old": runningAlloc("old")}, conflict: true,
		},
		{
			name: "writer and running reader", claims: []*RBDClaim{reader("old")},
			allocs: map[string]*Allocation{"old": runningAlloc("old")}, conflict: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, alloc := rbdJobAlloc(tc.readOnly)
			r := fakeRBDReader{claims: map[string][]*RBDClaim{vol: tc.claims}, allocs: tc.allocs}
			reason, err := RBDPlacementConflict(r, tc.plan, alloc)
			must.NoError(t, err)
			if tc.conflict {
				must.StrContains(t, reason, "rbd volume rbd/pg-data has a claim of allocation old")
			} else {
				must.Eq(t, "", reason)
			}
		})
	}
}

// TestRBDPlacementConflict_Plan checks two new allocations of one plan, and
// an allocation without its job: the plan has the job.
func TestRBDPlacementConflict_Plan(t *testing.T) {
	ci.Parallel(t)

	job, alloc := rbdJobAlloc(false)
	_, other := rbdJobAlloc(false)
	other.ID = "other"
	other.Job = nil
	alloc.Job = nil
	plan := &Plan{Job: job, NodeAllocation: map[string][]*Allocation{"n1": {alloc}, "n2": {other}}}

	reason, err := RBDPlacementConflict(fakeRBDReader{}, plan, alloc)
	must.NoError(t, err)
	must.StrContains(t, reason, "claim of allocation other of the same plan")

	// Two readers of one plan do not conflict.
	jobRO, readerA := rbdJobAlloc(true)
	_, readerB := rbdJobAlloc(true)
	readerB.ID = "b"
	planRO := &Plan{Job: jobRO, NodeAllocation: map[string][]*Allocation{"n1": {readerA, readerB}}}
	reason, err = RBDPlacementConflict(fakeRBDReader{}, planRO, readerA)
	must.NoError(t, err)
	must.Eq(t, "", reason)

	// An allocation without RBD volumes has no conflict.
	plain := &Allocation{ID: "p", Job: testJob(), TaskGroup: "web"}
	reason, err = RBDPlacementConflict(fakeRBDReader{}, plan, plain)
	must.NoError(t, err)
	must.Eq(t, "", reason)
}

func TestRBDClaimOrphaned(t *testing.T) {
	ci.Parallel(t)

	running := &Allocation{ClientStatus: AllocClientStatusRunning}
	stopped := &Allocation{ClientStatus: AllocClientStatusComplete}
	ready := &Node{Status: NodeStatusReady}
	down := &Node{Status: NodeStatusDown}

	cases := []struct {
		name  string
		alloc *Allocation
		node  *Node
		want  bool
	}{
		{"allocation gone", nil, ready, true},
		{"allocation runs", running, down, false},
		{"stopped on a live node", stopped, ready, false},
		{"stopped on a down node", stopped, down, true},
		{"stopped and node gone", stopped, nil, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			must.Eq(t, tc.want, RBDClaimOrphaned(tc.alloc, tc.node))
		})
	}

	claim := &RBDClaim{VolumeID: "rbd/a", AllocID: "a", NodeID: "n", ReadOnly: true, Lost: true}
	stub := NewRBDClaimStub(claim, stopped, nil)
	must.Eq(t, AllocClientStatusComplete, stub.AllocStatus)
	must.Eq(t, "", stub.NodeStatus)
	must.True(t, stub.Orphaned)
	must.True(t, stub.ReadOnly)
	must.True(t, stub.Lost)
}
