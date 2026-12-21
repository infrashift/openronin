// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"testing"

	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
)

// applyHostVolumeMsg applies one Raft message and returns the answer of the
// FSM.
func applyHostVolumeMsg(t *testing.T, fsm *nomadFSM, typ structs.MessageType, req any) any {
	buf, err := structs.Encode(typ, req)
	must.NoError(t, err)
	return fsm.Apply(makeLog(buf))
}

// stickyFSM returns an FSM with a node, a volume and an allocation that has a
// sticky claim on the volume.
func stickyFSM(t *testing.T) (*nomadFSM, *structs.HostVolume, *structs.Allocation) {
	fsm := testFSM(t)
	node := mock.Node()
	vol := mock.HostVolume(node, "data")
	must.NoError(t, fsm.State().UpsertNode(structs.MsgTypeTestSetup, 10, node))
	must.Nil(t, applyHostVolumeMsg(t, fsm, structs.HostVolumeUpsertRequestType, &structs.HostVolumeUpsertRequest{Volume: vol}))

	job := mock.HostVolumeJob("data", true)
	alloc := mock.Alloc()
	alloc.Job, alloc.JobID = job, job.ID
	alloc.Name = structs.AllocName(job.ID, alloc.TaskGroup, 0)
	alloc.NodeID = node.ID
	alloc.HostVolumeIDs = map[string]string{"data": vol.ID}
	must.NoError(t, fsm.State().UpsertJob(structs.MsgTypeTestSetup, 11, nil, job))
	must.NoError(t, fsm.State().UpsertAllocs(structs.MsgTypeTestSetup, 12, []*structs.Allocation{alloc}))
	return fsm, vol, alloc
}

// hostVolumeClaimCount returns the number of claims.
func hostVolumeClaimCount(t *testing.T, fsm *nomadFSM) int {
	claims, err := fsm.State().HostVolumeClaims(nil)
	must.NoError(t, err)
	return len(claims)
}

// TestFSM_SnapshotRestore_HostVolumes checks that a snapshot keeps the volumes
// and the claims.
func TestFSM_SnapshotRestore_HostVolumes(t *testing.T) {
	ci.Parallel(t)
	fsm, vol, _ := stickyFSM(t)

	fsm2 := testSnapshotRestore(t, fsm)
	want, err := fsm.State().HostVolumeByID(nil, vol.ID)
	must.NoError(t, err)
	got, err := fsm2.State().HostVolumeByID(nil, vol.ID)
	must.NoError(t, err)
	must.NotNil(t, got)
	must.Eq(t, want, got)

	wantClaims, err := fsm.State().HostVolumeClaims(nil)
	must.NoError(t, err)
	must.Len(t, 1, wantClaims)
	gotClaims, err := fsm2.State().HostVolumeClaims(nil)
	must.NoError(t, err)
	must.Eq(t, wantClaims, gotClaims)
}

// TestFSM_HostVolumeClaims_JobEnd checks that a purge by a user deletes the
// claims, and that the garbage collection of a job keeps them.
func TestFSM_HostVolumeClaims_JobEnd(t *testing.T) {
	ci.Parallel(t)

	purge, _, alloc := stickyFSM(t)
	stop := &structs.JobDeregisterRequest{JobID: alloc.JobID}
	stop.Namespace = alloc.Namespace
	must.Nil(t, applyHostVolumeMsg(t, purge, structs.JobDeregisterRequestType, stop))
	must.Eq(t, 1, hostVolumeClaimCount(t, purge))
	stop.Purge = true
	must.Nil(t, applyHostVolumeMsg(t, purge, structs.JobDeregisterRequestType, stop))
	must.Eq(t, 0, hostVolumeClaimCount(t, purge))

	gc, _, alloc := stickyFSM(t)
	must.Nil(t, applyHostVolumeMsg(t, gc, structs.JobBatchDeregisterRequestType, &structs.JobBatchDeregisterRequest{
		Jobs: map[structs.NamespacedID]*structs.JobDeregisterOptions{
			alloc.JobNamespacedID(): {Purge: true},
		},
	}))
	job, err := gc.State().JobByID(nil, alloc.Namespace, alloc.JobID)
	must.NoError(t, err)
	must.Nil(t, job)
	must.Eq(t, 1, hostVolumeClaimCount(t, gc))
}

// TestFSM_HostVolumeMessages checks the delete messages.
func TestFSM_HostVolumeMessages(t *testing.T) {
	ci.Parallel(t)
	fsm, vol, _ := stickyFSM(t)

	mark := &structs.HostVolumeMarkRequest{VolumeID: vol.ID}
	err, ok := applyHostVolumeMsg(t, fsm, structs.HostVolumeMarkRequestType, mark).(error)
	must.True(t, ok)
	must.ErrorContains(t, err, "uses the host volume")

	claims, err := fsm.State().HostVolumeClaims(nil)
	must.NoError(t, err)
	eval := mock.Eval()
	must.Nil(t, applyHostVolumeMsg(t, fsm, structs.HostVolumeClaimRemoveRequestType,
		&structs.HostVolumeClaimRemoveRequest{ClaimID: claims[0].ID, Evals: []*structs.Evaluation{eval}}))
	must.Eq(t, 0, hostVolumeClaimCount(t, fsm))
	out, err := fsm.State().EvalByID(nil, eval.ID)
	must.NoError(t, err)
	must.NotNil(t, out)

	must.Nil(t, applyHostVolumeMsg(t, fsm, structs.HostVolumeRemoveRequestType, &structs.HostVolumeRemoveRequest{VolumeID: vol.ID}))
	got, err := fsm.State().HostVolumeByID(nil, vol.ID)
	must.NoError(t, err)
	must.Nil(t, got)
}
