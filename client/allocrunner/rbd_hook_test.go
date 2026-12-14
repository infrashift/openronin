// SPDX-License-Identifier: MPL-2.0

package allocrunner

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client/allocrunner/interfaces"
	"github.com/infrashift/openronin/client/config"
	"github.com/infrashift/openronin/client/rbd"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
)

// fakeRBDServer answers the RBD RPCs of the hook.
type fakeRBDServer struct {
	mu       sync.Mutex
	claims   func(call int) ([]*structs.RBDClaim, uint64)
	calls    int
	minIndex []uint64
	released []structs.RBDClaimKey
}

func (f *fakeRBDServer) RPC(method string, args, reply any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch method {
	case "Node.GetRBDClaims":
		req, ok := args.(*structs.RBDClaimsRequest)
		resp, ok2 := reply.(*structs.RBDClaimsResponse)
		if !ok || !ok2 {
			return errors.New("bad types")
		}
		f.minIndex = append(f.minIndex, req.MinQueryIndex)
		resp.Claims, resp.Index = f.claims(f.calls)
		f.calls++
		if resp.Index == req.MinQueryIndex {
			// A query that waits returns only after a change.
			time.Sleep(10 * time.Millisecond)
		}
		return nil
	case "Node.ReleaseRBDClaims":
		req, ok := args.(*structs.RBDClaimDeleteRequest)
		if !ok {
			return errors.New("bad types")
		}
		f.released = append(f.released, req.Claims...)
		return nil
	}
	return errors.New("unknown method " + method)
}

// fakeRBDManager records the volumes that the hook prepares and releases.
type fakeRBDManager struct {
	prepared   []string
	fenced     []bool
	released   []string
	releaseErr error
}

func (f *fakeRBDManager) Prepare(_ context.Context, v *rbd.Volume) (string, error) {
	f.prepared = append(f.prepared, v.ID)
	f.fenced = append(f.fenced, v.Fence)
	return "/dev/rbd0", nil
}

func (f *fakeRBDManager) Release(_ context.Context, v *rbd.Volume) error {
	f.released = append(f.released, v.ID)
	return f.releaseErr
}

// rbdHookAlloc returns an allocation with one RBD writer volume.
func rbdHookAlloc(mode string) *structs.Allocation {
	alloc := mock.Alloc()
	alloc.Job.TaskGroups[0].Volumes = map[string]*structs.VolumeRequest{
		"data": {Name: "data", Type: structs.VolumeTypeRBD, RBD: &structs.RBDVolume{
			Pool: "rbd", Image: "pg-data", Mode: mode, FSType: structs.RBDFSTypeExt4,
		}},
	}
	return alloc
}

func rbdHookConfig() *config.Config {
	return &config.Config{
		Node:     &structs.Node{ID: "node-1", SecretID: "secret-1"},
		Region:   "global",
		StateDir: "/state",
	}
}

func TestRBDHook_PrerunPostrun(t *testing.T) {
	ci.Parallel(t)
	alloc := rbdHookAlloc(structs.RBDModeFilesystem)
	other := &structs.RBDClaim{VolumeID: "rbd/pg-data", AllocID: "old"}
	own := &structs.RBDClaim{VolumeID: "rbd/pg-data", AllocID: alloc.ID}
	srv := &fakeRBDServer{claims: func(call int) ([]*structs.RBDClaim, uint64) {
		if call == 0 {
			return []*structs.RBDClaim{other, own}, 5
		}
		return []*structs.RBDClaim{own}, 7
	}}
	mgr := &fakeRBDManager{}
	h := newRBDHook(testlog.Logger(t), alloc, srv, mgr, rbdHookConfig())
	must.Eq(t, "/state/rbd/"+alloc.ID+"/data", h.volumes[0].Target)

	// The hook waits until the old allocation releases its claim.
	must.NoError(t, h.Prerun())
	must.Eq(t, []uint64{0, 5}, srv.minIndex)
	must.Eq(t, []string{"rbd/pg-data"}, mgr.prepared)

	must.NoError(t, h.Postrun())
	must.Eq(t, []string{"rbd/pg-data"}, mgr.released)
	must.Eq(t, []structs.RBDClaimKey{{VolumeID: "rbd/pg-data", AllocID: alloc.ID}}, srv.released)
}

// TestRBDHook_ReleaseError checks that the client keeps the claim of an image
// that it did not unmap.
func TestRBDHook_ReleaseError(t *testing.T) {
	ci.Parallel(t)
	srv := &fakeRBDServer{}
	mgr := &fakeRBDManager{releaseErr: errors.New("device is busy")}
	h := newRBDHook(testlog.Logger(t), rbdHookAlloc(structs.RBDModeFilesystem), srv, mgr, rbdHookConfig())
	must.ErrorContains(t, h.Postrun(), "device is busy")
	must.SliceEmpty(t, srv.released)
}

// TestRBDHook_StopWait checks that the hook stops its wait when the server
// stops the allocation.
func TestRBDHook_StopWait(t *testing.T) {
	ci.Parallel(t)
	alloc := rbdHookAlloc(structs.RBDModeFilesystem)
	srv := &fakeRBDServer{claims: func(int) ([]*structs.RBDClaim, uint64) {
		return []*structs.RBDClaim{{VolumeID: "rbd/pg-data", AllocID: "old"}}, 5
	}}
	h := newRBDHook(testlog.Logger(t), alloc, srv, &fakeRBDManager{}, rbdHookConfig())

	errCh := make(chan error, 1)
	go func() { errCh <- h.Prerun() }()
	stopped := alloc.Copy()
	stopped.DesiredStatus = structs.AllocDesiredStatusStop
	must.NoError(t, h.Update(&interfaces.RunnerUpdateRequest{Alloc: stopped}))
	select {
	case err := <-errCh:
		must.ErrorIs(t, err, context.Canceled)
	case <-time.After(5 * time.Second):
		t.Fatal("the hook did not stop its wait")
	}
}

func TestRBDHook_Errors(t *testing.T) {
	ci.Parallel(t)
	srv := &fakeRBDServer{}

	// A client without Ceph configuration cannot run an RBD volume.
	h := newRBDHook(testlog.Logger(t), rbdHookAlloc(structs.RBDModeFilesystem), srv, nil, rbdHookConfig())
	must.ErrorContains(t, h.Prerun(), "no Ceph configuration")
	must.NoError(t, h.Postrun())

	// The hook prepares a volume in block mode.
	srv.claims = func(int) ([]*structs.RBDClaim, uint64) { return nil, 1 }
	mgr := &fakeRBDManager{}
	h = newRBDHook(testlog.Logger(t), rbdHookAlloc(structs.RBDModeBlock), srv, mgr, rbdHookConfig())
	must.True(t, h.volumes[0].Block)
	must.NoError(t, h.Prerun())
	must.Eq(t, []string{"rbd/pg-data"}, mgr.prepared)
	srv.calls = 0

	// A group without RBD volumes does nothing.
	h = newRBDHook(testlog.Logger(t), mock.Alloc(), srv, nil, rbdHookConfig())
	must.NoError(t, h.Prerun())
	must.NoError(t, h.Postrun())
	must.Eq(t, 0, srv.calls)
	must.SliceEmpty(t, srv.released)
}

// TestRBDHook_Fence checks that a lost claim of another allocation does not
// stop the hook, gives a fence, and goes after the prepare.
func TestRBDHook_Fence(t *testing.T) {
	ci.Parallel(t)
	alloc := rbdHookAlloc(structs.RBDModeFilesystem)
	lost := &structs.RBDClaim{VolumeID: "rbd/pg-data", AllocID: "old", NodeID: "node-0", Lost: true}
	own := &structs.RBDClaim{VolumeID: "rbd/pg-data", AllocID: alloc.ID, NodeID: "node-1"}
	srv := &fakeRBDServer{claims: func(int) ([]*structs.RBDClaim, uint64) {
		return []*structs.RBDClaim{lost, own}, 9
	}}
	mgr := &fakeRBDManager{}
	h := newRBDHook(testlog.Logger(t), alloc, srv, mgr, rbdHookConfig())

	must.NoError(t, h.Prerun())
	must.Eq(t, 1, srv.calls)
	must.Eq(t, []bool{true}, mgr.fenced)
	must.Eq(t, []structs.RBDClaimKey{lost.Key()}, srv.released)
}
