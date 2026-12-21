// SPDX-License-Identifier: MPL-2.0

package scheduler

import (
	"testing"
	"time"

	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
)

// hostVolumeHarness returns a harness with n nodes. Each node has a dynamic
// host volume with the name "data".
func hostVolumeHarness(t *testing.T, n int) (*Harness, []*structs.HostVolume) {
	h := NewHarness(t)
	vols := make([]*structs.HostVolume, 0, n)
	for range n {
		node := mock.Node()
		vol := mock.HostVolume(node, "data")
		must.NoError(t, node.ComputeClass())
		must.NoError(t, h.State.UpsertNode(structs.MsgTypeTestSetup, h.NextIndex(), node))
		must.NoError(t, h.State.UpsertHostVolume(structs.MsgTypeTestSetup, h.NextIndex(), vol))
		vols = append(vols, vol)
	}
	return h, vols
}

// updateHostVolume changes the record of a volume.
func updateHostVolume(t *testing.T, h *Harness, vol *structs.HostVolume, change func(*structs.HostVolume)) {
	nv := vol.Copy()
	change(nv)
	must.NoError(t, h.State.UpsertHostVolume(structs.MsgTypeTestSetup, h.NextIndex(), nv))
}

// runningAllocs returns the allocations of the job that are not terminal.
func runningAllocs(t *testing.T, h *Harness, job *structs.Job) []*structs.Allocation {
	var out []*structs.Allocation
	for _, a := range placedAllocs(t, h, job) {
		if !a.TerminalStatus() {
			out = append(out, a)
		}
	}
	return out
}

// lastReasons returns the filter reasons of the last evaluation of the job.
func lastReasons(h *Harness, job *structs.Job) map[string]int {
	for i := len(h.Evals) - 1; i >= 0; i-- {
		if e := h.Evals[i]; e.JobID == job.ID {
			if m := e.FailedTGAllocs[job.TaskGroups[0].Name]; m != nil {
				return m.ConstraintFiltered
			}
			return nil
		}
	}
	return nil
}

// endAlloc reports the end of the allocation, as its client does.
func endAlloc(t *testing.T, h *Harness, alloc *structs.Allocation, status string) {
	ended := alloc.Copy()
	ended.ClientStatus = status
	ended.TaskStates = map[string]*structs.TaskState{"web": {
		State: structs.TaskStateDead, Failed: status == structs.AllocClientStatusFailed, FinishedAt: time.Now().Add(-time.Hour),
	}}
	must.NoError(t, h.State.UpdateAllocsFromClient(structs.MsgTypeTestSetup, h.NextIndex(), []*structs.Allocation{ended}))
	out, err := h.State.AllocByID(nil, alloc.ID)
	must.NoError(t, err)
	must.Eq(t, status, out.ClientStatus)
}

// TestServiceSched_HostVolume_Filters checks each reason why a job cannot use
// a dynamic host volume.
func TestServiceSched_HostVolume_Filters(t *testing.T) {
	ci.Parallel(t)
	cases := []struct {
		name   string
		vol    func(*structs.HostVolume)
		job    func(*structs.VolumeRequest)
		reason string
	}{
		{name: "writer"},
		{name: "deleting", vol: func(v *structs.HostVolume) { v.Deleting = true }, reason: structs.HostVolumeReasonDeleting},
		{name: "reader-only and a writer", vol: func(v *structs.HostVolume) { v.AccessMode = structs.HostVolumeReaderOnly }, reason: structs.HostVolumeReasonReadOnly},
		{
			name: "reader-only and a reader",
			vol:  func(v *structs.HostVolume) { v.AccessMode = structs.HostVolumeReaderOnly },
			job:  func(r *structs.VolumeRequest) { r.ReadOnly = true },
		},
		{name: "different name", job: func(r *structs.VolumeRequest) { r.Source = "other" }, reason: structs.HostVolumeReasonMissing},
		{name: "per alloc", job: func(r *structs.VolumeRequest) { r.PerAlloc = true }, reason: structs.HostVolumeReasonMissing},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, vols := hostVolumeHarness(t, 1)
			if tc.vol != nil {
				updateHostVolume(t, h, vols[0], tc.vol)
			}
			job := mock.HostVolumeJob("data", false)
			if tc.job != nil {
				tc.job(job.TaskGroups[0].Volumes["data"])
			}
			processRBDJob(t, h, job)
			if tc.reason != "" {
				must.SliceEmpty(t, runningAllocs(t, h, job))
				must.Eq(t, map[string]int{tc.reason: 1}, lastReasons(h, job))
				return
			}
			allocs := runningAllocs(t, h, job)
			must.Len(t, 1, allocs)
			must.Eq(t, map[string]string{"data": vols[0].ID}, allocs[0].HostVolumeIDs)
		})
	}
}

// TestServiceSched_HostVolume_Records checks that a job cannot use a volume of
// a different namespace, or a volume that the servers do not know.
func TestServiceSched_HostVolume_Records(t *testing.T) {
	ci.Parallel(t)
	h, _ := hostVolumeHarness(t, 0)
	ns := mock.Namespace()
	must.NoError(t, h.State.UpsertNamespaces(h.NextIndex(), []*structs.Namespace{ns}))
	node := mock.Node()
	vol := mock.HostVolume(node, "data")
	vol.Namespace = ns.Name
	mock.HostVolume(node, "lost")
	must.NoError(t, h.State.UpsertNode(structs.MsgTypeTestSetup, h.NextIndex(), node))
	must.NoError(t, h.State.UpsertHostVolume(structs.MsgTypeTestSetup, h.NextIndex(), vol))

	job := mock.HostVolumeJob("data", false)
	processRBDJob(t, h, job)
	must.Eq(t, map[string]int{structs.HostVolumeReasonNamespace: 1}, lastReasons(h, job))

	job = mock.HostVolumeJob("lost", false)
	processRBDJob(t, h, job)
	must.Eq(t, map[string]int{structs.HostVolumeReasonUnknown: 1}, lastReasons(h, job))
}

// TestServiceSched_HostVolume_Writers checks that a single-writer volume has
// one writer and any number of readers.
func TestServiceSched_HostVolume_Writers(t *testing.T) {
	ci.Parallel(t)
	h, vols := hostVolumeHarness(t, 1)
	writer := mock.HostVolumeJob("data", false)
	processRBDJob(t, h, writer)
	must.Len(t, 1, runningAllocs(t, h, writer))

	second := mock.HostVolumeJob("data", false)
	processRBDJob(t, h, second)
	must.Eq(t, map[string]int{structs.HostVolumeReasonWriter: 1}, lastReasons(h, second))

	reader := mock.HostVolumeJob("data", false)
	reader.TaskGroups[0].Count = 2
	reader.TaskGroups[0].Volumes["data"].ReadOnly = true
	processRBDJob(t, h, reader)
	must.Len(t, 2, runningAllocs(t, h, reader))

	updateHostVolume(t, h, vols[0], func(v *structs.HostVolume) { v.AccessMode = structs.HostVolumeMultiWriter })
	processRBDJob(t, h, second)
	must.Len(t, 1, runningAllocs(t, h, second))
}

// TestServiceSched_HostVolume_Sticky checks that a new allocation gets the
// same volume, and that it waits while the node of the volume is down.
func TestServiceSched_HostVolume_Sticky(t *testing.T) {
	ci.Parallel(t)
	h, vols := hostVolumeHarness(t, 5)
	job := mock.HostVolumeJob("data", true)
	job.TaskGroups[0].ReschedulePolicy = &structs.ReschedulePolicy{Unlimited: true}
	processRBDJob(t, h, job)
	first := runningAllocs(t, h, job)
	must.Len(t, 1, first)
	home := first[0].NodeID

	// A failed allocation goes back, although the scheduler prefers the
	// other nodes for a new try.
	endAlloc(t, h, first[0], structs.AllocClientStatusFailed)
	processRBDJob(t, h, job)
	second := runningAllocs(t, h, job)
	must.Len(t, 1, second)
	must.NotEq(t, first[0].ID, second[0].ID)
	must.Eq(t, home, second[0].NodeID)

	// A destructive update also goes back.
	update := job.Copy()
	update.TaskGroups[0].Tasks[0].Config["command"] = "/bin/other"
	update.TaskGroups[0].Update = nil
	processRBDJob(t, h, update)
	third := runningAllocs(t, h, job)
	must.Len(t, 1, third)
	must.NotEq(t, second[0].ID, third[0].ID)
	must.Eq(t, home, third[0].NodeID)

	// The claim keeps a second writer off the volume, also after the stop of
	// the job. The other job gets one of the four other volumes.
	stopped := third[0].Copy()
	stopped.DesiredStatus = structs.AllocDesiredStatusStop
	must.NoError(t, h.State.UpsertAllocs(structs.MsgTypeTestSetup, h.NextIndex(), []*structs.Allocation{stopped}))
	endAlloc(t, h, stopped, structs.AllocClientStatusComplete)
	other := mock.HostVolumeJob("data", false)
	other.TaskGroups[0].Count = 5
	processRBDJob(t, h, other)
	must.Len(t, 4, runningAllocs(t, h, other))
	for _, a := range runningAllocs(t, h, other) {
		must.NotEq(t, home, a.NodeID)
	}
	must.Eq(t, 1, lastReasons(h, other)[structs.HostVolumeReasonClaimed])

	// While the node is down, the job waits. Then it goes back.
	must.NoError(t, h.State.UpdateNodeStatus(structs.MsgTypeTestSetup, h.NextIndex(), home, structs.NodeStatusDown, 0, nil))
	processRBDJob(t, h, update)
	must.SliceEmpty(t, runningAllocs(t, h, job))
	must.Eq(t, map[string]int{structs.HostVolumeReasonSticky: 4}, lastReasons(h, job))
	must.NoError(t, h.State.UpdateNodeStatus(structs.MsgTypeTestSetup, h.NextIndex(), home, structs.NodeStatusReady, 0, nil))
	processRBDJob(t, h, update)
	last := runningAllocs(t, h, job)
	must.Len(t, 1, last)
	must.Eq(t, home, last[0].NodeID)
	must.Len(t, 5, vols)
}

// TestServiceSched_HostVolume_StickyClaimEnd checks the end of a claim. The
// job takes another volume after the delete of its claim. A new Source also
// ends the use of an old claim.
func TestServiceSched_HostVolume_StickyClaimEnd(t *testing.T) {
	ci.Parallel(t)
	h, _ := hostVolumeHarness(t, 2)
	job := mock.HostVolumeJob("data", true)
	processRBDJob(t, h, job)
	first := runningAllocs(t, h, job)
	must.Len(t, 1, first)
	must.NoError(t, h.State.UpdateNodeStatus(structs.MsgTypeTestSetup, h.NextIndex(), first[0].NodeID, structs.NodeStatusDown, 0, nil))
	processRBDJob(t, h, job)
	must.SliceEmpty(t, runningAllocs(t, h, job))

	claims, err := h.State.HostVolumeClaims(nil)
	must.NoError(t, err)
	must.Len(t, 1, claims)
	must.NoError(t, h.State.DeleteHostVolumeClaim(structs.MsgTypeTestSetup, h.NextIndex(), claims[0].ID, nil))
	processRBDJob(t, h, job)
	second := runningAllocs(t, h, job)
	must.Len(t, 1, second)
	must.NotEq(t, first[0].NodeID, second[0].NodeID)

	node := mock.Node()
	vol := mock.HostVolume(node, "new")
	must.NoError(t, h.State.UpsertNode(structs.MsgTypeTestSetup, h.NextIndex(), node))
	must.NoError(t, h.State.UpsertHostVolume(structs.MsgTypeTestSetup, h.NextIndex(), vol))
	moved := job.Copy()
	moved.TaskGroups[0].Volumes["data"].Source = "new"
	moved.TaskGroups[0].Update = nil
	processRBDJob(t, h, moved)
	third := runningAllocs(t, h, job)
	must.Len(t, 1, third)
	must.Eq(t, node.ID, third[0].NodeID)
	claims, err = h.State.HostVolumeClaims(nil)
	must.NoError(t, err)
	must.Len(t, 1, claims)
	must.Eq(t, vol.ID, claims[0].VolumeID)
}

// TestServiceSched_HostVolume_StickyStatic checks that a static volume cannot
// be sticky.
func TestServiceSched_HostVolume_StickyStatic(t *testing.T) {
	ci.Parallel(t)
	h := NewHarness(t)
	node := mock.Node()
	node.HostVolumes = map[string]*structs.ClientHostVolumeConfig{"data": {Name: "data", Path: "/srv"}}
	must.NoError(t, h.State.UpsertNode(structs.MsgTypeTestSetup, h.NextIndex(), node))

	job := mock.HostVolumeJob("data", true)
	processRBDJob(t, h, job)
	must.Eq(t, map[string]int{structs.HostVolumeReasonStatic: 1}, lastReasons(h, job))

	plain := mock.HostVolumeJob("data", false)
	processRBDJob(t, h, plain)
	allocs := runningAllocs(t, h, plain)
	must.Len(t, 1, allocs)
	must.Nil(t, allocs[0].HostVolumeIDs)
}
