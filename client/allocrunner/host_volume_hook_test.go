// SPDX-License-Identifier: MPL-2.0

package allocrunner

import (
	"context"
	"testing"
	"time"

	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client/allocrunner/interfaces"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
)

// fakeHostVolumes records the calls of the hook. With wait, Reserve waits for
// the end of the context.
type fakeHostVolumes struct {
	wait     bool
	acquired map[string]bool
	released []string
}

func (f *fakeHostVolumes) Reserve(ctx context.Context, volumeID, _ string, write bool) error {
	if f.wait {
		<-ctx.Done()
		return ctx.Err()
	}
	f.acquired[volumeID] = write
	return nil
}

func (f *fakeHostVolumes) Release(allocID string) error {
	f.released = append(f.released, allocID)
	return nil
}

// hostVolumeAlloc returns an allocation with a writer and a reader.
func hostVolumeAlloc() *structs.Allocation {
	alloc := mock.Alloc()
	alloc.Job.TaskGroups[0].Volumes = map[string]*structs.VolumeRequest{
		"data": {Name: "data", Type: structs.VolumeTypeHost, Source: "data"},
		"conf": {Name: "conf", Type: structs.VolumeTypeHost, Source: "conf", ReadOnly: true},
	}
	alloc.HostVolumeIDs = map[string]string{"data": "id-data", "conf": "id-conf"}
	return alloc
}

// TestHostVolumeHook checks that the hook reserves and releases the volumes.
func TestHostVolumeHook(t *testing.T) {
	ci.Parallel(t)
	alloc := hostVolumeAlloc()
	mgr := &fakeHostVolumes{acquired: map[string]bool{}}
	h := newHostVolumeHook(alloc, mgr)
	must.NoError(t, h.Prerun())
	must.Eq(t, map[string]bool{"id-data": true, "id-conf": false}, mgr.acquired)

	// A stop of the agent keeps the volumes, because the tasks still run.
	h.Shutdown()
	must.SliceEmpty(t, mgr.released)
	must.NoError(t, h.Postrun())
	must.Eq(t, []string{alloc.ID}, mgr.released)

	// An allocation without dynamic volumes does not need a manager. An
	// allocation with dynamic volumes does.
	must.NoError(t, newHostVolumeHook(mock.Alloc(), nil).Prerun())
	must.NoError(t, newHostVolumeHook(mock.Alloc(), nil).Postrun())
	must.Error(t, newHostVolumeHook(alloc, hostVolumeManagerOf(nil)).Prerun())
}

// TestHostVolumeHook_Cancel checks that a server stop ends the wait for a
// volume.
func TestHostVolumeHook_Cancel(t *testing.T) {
	ci.Parallel(t)
	alloc := hostVolumeAlloc()
	h := newHostVolumeHook(alloc, &fakeHostVolumes{wait: true})
	done := make(chan error, 1)
	go func() { done <- h.Prerun() }()

	must.NoError(t, h.Update(&interfaces.RunnerUpdateRequest{Alloc: alloc}))
	select {
	case err := <-done:
		t.Fatalf("the wait ended too early: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	stopped := alloc.Copy()
	stopped.DesiredStatus = structs.AllocDesiredStatusStop
	must.NoError(t, h.Update(&interfaces.RunnerUpdateRequest{Alloc: stopped}))
	select {
	case err := <-done:
		must.ErrorIs(t, err, context.Canceled)
	case <-time.After(10 * time.Second):
		t.Fatal("the wait did not end")
	}
}
