// SPDX-License-Identifier: MPL-2.0

package structs

import (
	"regexp"
	"testing"

	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
)

// TestValidHostVolumeName checks the names. A name must never be a path.
func TestValidHostVolumeName(t *testing.T) {
	ci.Parallel(t)
	for _, name := range []string{"a", "pg-data", "PG-1", "data[0]", "data[12]"} {
		must.True(t, ValidHostVolumeName(name), must.Sprint(name))
	}
	for _, name := range []string{
		"", "[0]", "a/b", "..", "a.b", "a*", "a b", "data[", "data[]", "data[-1]", "data[01]", "data[+1]",
		"data[0]x", "data[0][1]", "data]", "data[99999999999]", string(make([]byte, 129)),
	} {
		must.False(t, ValidHostVolumeName(name), must.Sprint(name))
	}
}

// TestHostVolume_Check checks which requests the server accepts.
func TestHostVolume_Check(t *testing.T) {
	ci.Parallel(t)
	cases := []struct {
		name string
		vol  HostVolume
		err  string
	}{
		{"defaults", HostVolume{}, ""},
		{"ext4 image", HostVolume{Backend: HostVolumeBackendImage, SizeMB: 16}, ""},
		{"xfs image", HostVolume{Backend: HostVolumeBackendImage, SizeMB: 300, FSType: "xfs"}, ""},
		{"registered path", HostVolume{Backend: HostVolumeBackendPath, NodeID: "n", Path: "/srv/a"}, ""},
		{"setgid", HostVolume{Mode: "2770"}, ""},
		{"backend is a path", HostVolume{Backend: "../../bin/sh"}, "invalid backend"},
		{"image without a size", HostVolume{Backend: HostVolumeBackendImage}, "SizeMB must be between 16"},
		{"small xfs image", HostVolume{Backend: HostVolumeBackendImage, SizeMB: 299, FSType: "xfs"}, "SizeMB must be between 300"},
		{"large image", HostVolume{Backend: HostVolumeBackendImage, SizeMB: 1 << 40}, "SizeMB must be between"},
		{"bad file system", HostVolume{Backend: HostVolumeBackendImage, SizeMB: 16, FSType: "zfs"}, "invalid FSType"},
		{"directory with a size", HostVolume{SizeMB: 10}, "SizeMB and FSType need the backend"},
		{"setuid", HostVolume{Mode: "4755"}, "invalid mode"},
		{"mode is not octal", HostVolume{Mode: "0998"}, "invalid mode"},
		{"negative user", HostVolume{UID: -1}, "UID and GID"},
		{"large group", HostVolume{GID: 1<<32 - 1}, "UID and GID"},
		{"access mode", HostVolume{AccessMode: "all"}, "invalid access mode"},
		{"create with a path", HostVolume{Path: "/srv/a"}, "use register"},
		{"empty constraint", HostVolume{Constraints: []*Constraint{nil}}, "constraint 1 is empty"},
		{"register without a node", HostVolume{Backend: HostVolumeBackendPath, Path: "/srv/a"}, "must have a NodeID"},
		{"register a relative path", HostVolume{Backend: HostVolumeBackendPath, NodeID: "n", Path: "srv"}, "invalid path"},
		{"register a path that is not clean", HostVolume{Backend: HostVolumeBackendPath, NodeID: "n", Path: "/srv/../etc"}, "invalid path"},
		{"register the root", HostVolume{Backend: HostVolumeBackendPath, NodeID: "n", Path: "/"}, "invalid path"},
		{"register with a mode", HostVolume{Backend: HostVolumeBackendPath, NodeID: "n", Path: "/srv/a", Mode: "0700"}, "cannot have SizeMB"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.vol.Name = "data"
			tc.vol.Canonicalize()
			err := tc.vol.Check()
			if tc.err == "" {
				must.NoError(t, err)
				return
			}
			must.ErrorContains(t, err, tc.err)
		})
	}
}

// TestHostVolume_State checks the state that a read calculates.
func TestHostVolume_State(t *testing.T) {
	ci.Parallel(t)
	vol := &HostVolume{ID: "v1", Name: "data"}
	node := &Node{Status: NodeStatusReady}
	must.Eq(t, HostVolumeStateUnavailable, vol.State(nil))
	must.Eq(t, HostVolumeStatePending, vol.State(node))

	node.HostVolumes = map[string]*ClientHostVolumeConfig{"data": {Name: "data", ID: "v2"}}
	must.Eq(t, HostVolumeStatePending, vol.State(node))
	node.HostVolumes["data"].ID = "v1"
	must.Eq(t, HostVolumeStateReady, vol.State(node))

	node.Status = NodeStatusDown
	must.Eq(t, HostVolumeStateUnavailable, vol.State(node))
	vol.Deleting = true
	must.Eq(t, HostVolumeStateDeleting, vol.State(node))
}

// TestVolumeRequest_Sticky checks which jobs can have a sticky volume.
func TestVolumeRequest_Sticky(t *testing.T) {
	ci.Parallel(t)
	req := &VolumeRequest{Name: "data", Type: VolumeTypeHost, Source: "data", Sticky: true}
	must.NoError(t, req.Validate(JobTypeService, 0, 3))
	must.ErrorContains(t, req.Validate(JobTypeSystem, 0, 0), "needs a job of type")
	must.ErrorContains(t, req.Validate(JobTypeBatch, 0, 1), "needs a job of type")
	must.ErrorContains(t, req.Validate(JobTypeService, 1, 3), "canaries")

	rbd := &VolumeRequest{Name: "data", Type: VolumeTypeRBD, Sticky: true, RBD: &RBDVolume{Pool: "rbd", Image: "a"}}
	rbd.Canonicalize()
	must.ErrorContains(t, rbd.Validate(JobTypeService, 0, 1), "can be sticky")

	other := req.Copy()
	other.Sticky = false
	must.False(t, req.Equal(other))
}

// TestHostVolumeClaimID checks that two different claims have two IDs.
func TestHostVolumeClaimID(t *testing.T) {
	ci.Parallel(t)
	a := HostVolumeClaimID("default", "ab", "c", "d")
	must.Eq(t, a, HostVolumeClaimID("default", "ab", "c", "d"))
	must.NotEq(t, a, HostVolumeClaimID("default", "a", "bc", "d"))
	must.RegexMatch(t, regexp.MustCompile("^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$"), a)
}
