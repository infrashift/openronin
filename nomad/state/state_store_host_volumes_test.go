// SPDX-License-Identifier: MPL-2.0

package state

import (
	"testing"

	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
)

// hostVolumeStore returns a state store with one node and one volume.
func hostVolumeStore(t *testing.T) (*StateStore, *structs.Node, *structs.HostVolume) {
	store := testStateStore(t)
	node := mock.Node()
	vol := mock.HostVolume(node, "data")
	must.NoError(t, store.UpsertNode(structs.MsgTypeTestSetup, 10, node))
	must.NoError(t, store.UpsertHostVolume(structs.MsgTypeTestSetup, 11, vol))
	return store, node, vol
}

// hostVolumeAlloc returns an allocation of a new job that writes the volume.
func hostVolumeAlloc(vol *structs.HostVolume, sticky bool) *structs.Allocation {
	job := mock.HostVolumeJob(vol.Name, sticky)
	alloc := mock.Alloc()
	alloc.Job, alloc.JobID, alloc.Namespace = job, job.ID, job.Namespace
	alloc.Name = structs.AllocName(job.ID, alloc.TaskGroup, 0)
	alloc.NodeID = vol.NodeID
	alloc.HostVolumeIDs = map[string]string{"data": vol.ID}
	return alloc
}

// TestStateStore_UpsertHostVolume checks that a node has one volume for each
// name.
func TestStateStore_UpsertHostVolume(t *testing.T) {
	ci.Parallel(t)
	store, node, vol := hostVolumeStore(t)

	out, err := store.HostVolumeByID(nil, vol.ID)
	must.NoError(t, err)
	must.Eq(t, uint64(11), out.CreateIndex)

	second := mock.HostVolume(node, "data")
	must.ErrorContains(t, store.UpsertHostVolume(structs.MsgTypeTestSetup, 12, second), "has a host volume with the name")

	otherNode := mock.HostVolume(mock.Node(), "data")
	must.NoError(t, store.UpsertHostVolume(structs.MsgTypeTestSetup, 13, otherNode))

	moved := vol.Copy()
	moved.NodeID = otherNode.NodeID
	moved.Name = "other"
	must.ErrorContains(t, store.UpsertHostVolume(structs.MsgTypeTestSetup, 14, moved), "cannot change")

	noNamespace := mock.HostVolume(node, "third")
	noNamespace.Namespace = "none"
	must.ErrorContains(t, store.UpsertHostVolume(structs.MsgTypeTestSetup, 15, noNamespace), "does not exist")

	vols, err := store.HostVolumesByNode(nil, node.ID)
	must.NoError(t, err)
	must.Len(t, 1, vols)
}

// TestStateStore_DeleteHostVolume checks that an allocation that uses a volume
// stops the delete until its client reports that it stopped. The delete also
// deletes the claims.
func TestStateStore_DeleteHostVolume(t *testing.T) {
	ci.Parallel(t)
	store, _, vol := hostVolumeStore(t)
	alloc := hostVolumeAlloc(vol, true)
	must.NoError(t, store.UpsertAllocs(structs.MsgTypeTestSetup, 20, []*structs.Allocation{alloc}))

	stopped := alloc.Copy()
	stopped.DesiredStatus = structs.AllocDesiredStatusStop
	must.NoError(t, store.UpsertAllocs(structs.MsgTypeTestSetup, 21, []*structs.Allocation{stopped}))
	must.ErrorContains(t, store.MarkHostVolumeDeleting(structs.MsgTypeTestSetup, 22, vol.ID), "uses the host volume")

	done := stopped.Copy()
	done.ClientStatus = structs.AllocClientStatusComplete
	must.NoError(t, store.UpdateAllocsFromClient(structs.MsgTypeTestSetup, 23, []*structs.Allocation{done}))
	must.NoError(t, store.MarkHostVolumeDeleting(structs.MsgTypeTestSetup, 24, vol.ID))
	out, err := store.HostVolumeByID(nil, vol.ID)
	must.NoError(t, err)
	must.True(t, out.Deleting)

	must.NoError(t, store.DeleteHostVolume(structs.MsgTypeTestSetup, 25, vol.ID))
	must.NoError(t, store.DeleteHostVolume(structs.MsgTypeTestSetup, 26, vol.ID))
	claims, err := store.HostVolumeClaims(nil)
	must.NoError(t, err)
	must.SliceEmpty(t, claims)
	must.ErrorContains(t, store.MarkHostVolumeDeleting(structs.MsgTypeTestSetup, 27, vol.ID), "does not exist")
}

// TestStateStore_HostVolumeClaims checks the claims of new allocations.
func TestStateStore_HostVolumeClaims(t *testing.T) {
	ci.Parallel(t)
	store, _, vol := hostVolumeStore(t)

	plain := hostVolumeAlloc(vol, false)
	must.NoError(t, store.UpsertAllocs(structs.MsgTypeTestSetup, 20, []*structs.Allocation{plain}))
	claims, err := store.HostVolumeClaims(nil)
	must.NoError(t, err)
	must.SliceEmpty(t, claims)

	first := hostVolumeAlloc(vol, true)
	must.NoError(t, store.UpsertAllocs(structs.MsgTypeTestSetup, 21, []*structs.Allocation{first}))
	next := first.Copy()
	next.ID = mock.Alloc().ID
	must.NoError(t, store.UpsertAllocs(structs.MsgTypeTestSetup, 22, []*structs.Allocation{next}))

	claims, err = store.HostVolumeClaimsByVolume(nil, vol.ID)
	must.NoError(t, err)
	must.Len(t, 1, claims)
	must.Eq(t, uint64(21), claims[0].CreateIndex)
	must.Eq(t, uint64(22), claims[0].ModifyIndex)
	must.Eq(t, next.ID, claims[0].AllocID)

	// The next version of the job is not sticky, so the claim has no use.
	free := next.Copy()
	free.ID = mock.Alloc().ID
	free.Job.TaskGroups[0].Volumes["data"].Sticky = false
	must.NoError(t, store.UpsertAllocs(structs.MsgTypeTestSetup, 23, []*structs.Allocation{free}))
	claims, err = store.HostVolumeClaims(nil)
	must.NoError(t, err)
	must.SliceEmpty(t, claims)
}

// TestStateStore_DeleteNamespace_HostVolume checks that a namespace with a
// volume stays.
func TestStateStore_DeleteNamespace_HostVolume(t *testing.T) {
	ci.Parallel(t)
	store, node, _ := hostVolumeStore(t)
	ns := mock.Namespace()
	must.NoError(t, store.UpsertNamespaces(20, []*structs.Namespace{ns}))
	vol := mock.HostVolume(node, "other")
	vol.Namespace = ns.Name
	must.NoError(t, store.UpsertHostVolume(structs.MsgTypeTestSetup, 21, vol))

	must.ErrorContains(t, store.DeleteNamespaces(22, []string{ns.Name}), "has the host volume")
	must.NoError(t, store.DeleteHostVolume(structs.MsgTypeTestSetup, 23, vol.ID))
	must.NoError(t, store.DeleteNamespaces(24, []string{ns.Name}))
}
