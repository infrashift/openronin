// SPDX-License-Identifier: MPL-2.0

package structs

import (
	"strings"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/shoenig/test/must"
)

func rbdRequest(mut func(*VolumeRequest)) *VolumeRequest {
	v := &VolumeRequest{
		Name: "data",
		Type: VolumeTypeRBD,
		RBD:  &RBDVolume{Pool: "rbd", Image: "pg-data"},
	}
	if mut != nil {
		mut(v)
	}
	v.Canonicalize()
	return v
}

// TestRBDVolume_Canonicalize checks the default mode and file system type.
func TestRBDVolume_Canonicalize(t *testing.T) {
	ci.Parallel(t)

	v := rbdRequest(nil)
	must.Eq(t, RBDModeFilesystem, v.RBD.Mode)
	must.Eq(t, RBDFSTypeExt4, v.RBD.FSType)

	b := rbdRequest(func(v *VolumeRequest) { v.RBD.Mode = RBDModeBlock })
	must.Eq(t, "", b.RBD.FSType)
}

// TestVolumeRequest_ValidateRBD_Valid checks requests that the server accepts.
func TestVolumeRequest_ValidateRBD_Valid(t *testing.T) {
	ci.Parallel(t)

	cases := []struct {
		name     string
		jobType  string
		canaries int
		count    int
		req      *VolumeRequest
	}{
		{"default", JobTypeService, 0, 1, rbdRequest(nil)},
		{"xfs with mkfs", JobTypeBatch, 0, 1, rbdRequest(func(v *VolumeRequest) {
			v.RBD.FSType = RBDFSTypeXFS
			v.RBD.MakeFS = true
		})},
		{"block", JobTypeService, 0, 1, rbdRequest(func(v *VolumeRequest) { v.RBD.Mode = RBDModeBlock })},
		{"per alloc", JobTypeService, 0, 3, rbdRequest(func(v *VolumeRequest) { v.PerAlloc = true })},
		{"read-only in a system job", JobTypeSystem, 0, 1, rbdRequest(func(v *VolumeRequest) { v.ReadOnly = true })},
		{"read-only with canaries", JobTypeService, 2, 5, rbdRequest(func(v *VolumeRequest) { v.ReadOnly = true })},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			must.NoError(t, tc.req.Validate(tc.jobType, tc.canaries, tc.count))
		})
	}
}

// TestVolumeRequest_ValidateRBD_Invalid checks requests that the server
// refuses.
func TestVolumeRequest_ValidateRBD_Invalid(t *testing.T) {
	ci.Parallel(t)

	cases := []struct {
		name     string
		jobType  string
		canaries int
		count    int
		req      *VolumeRequest
		expected string
	}{
		{
			"no RBD block", JobTypeService, 0, 1,
			&VolumeRequest{Type: VolumeTypeRBD}, "must have an RBD block",
		},
		{
			"source", JobTypeService, 0, 1,
			rbdRequest(func(v *VolumeRequest) { v.Source = "x" }), "not in Source",
		},
		{
			"empty pool", JobTypeService, 0, 1,
			rbdRequest(func(v *VolumeRequest) { v.RBD.Pool = "" }), "RBD.Pool is empty",
		},
		{
			"image with a slash", JobTypeService, 0, 1,
			rbdRequest(func(v *VolumeRequest) { v.RBD.Image = "a/b" }), `RBD.Image "a/b"`,
		},
		{
			"image with a snapshot", JobTypeService, 0, 1,
			rbdRequest(func(v *VolumeRequest) { v.RBD.Image = "a@snap" }), `RBD.Image "a@snap"`,
		},
		{
			"option in the name", JobTypeService, 0, 1,
			rbdRequest(func(v *VolumeRequest) { v.RBD.Pool = "-x" }), `RBD.Pool "-x"`,
		},
		{
			"long image", JobTypeService, 0, 1,
			rbdRequest(func(v *VolumeRequest) { v.RBD.Image = strings.Repeat("a", 129) }), "longer than 128",
		},
		{
			"unknown mode", JobTypeService, 0, 1,
			rbdRequest(func(v *VolumeRequest) { v.RBD.Mode = "raw" }), `RBD.Mode must be`,
		},
		{
			"unknown fs", JobTypeService, 0, 1,
			rbdRequest(func(v *VolumeRequest) { v.RBD.FSType = "btrfs" }), `RBD.FSType must be`,
		},
		{
			"fs in block mode", JobTypeService, 0, 1,
			rbdRequest(func(v *VolumeRequest) { v.RBD.Mode = RBDModeBlock; v.RBD.FSType = "ext4" }), "must be empty in block mode",
		},
		{
			"mkfs in block mode", JobTypeService, 0, 1,
			rbdRequest(func(v *VolumeRequest) { v.RBD.Mode = RBDModeBlock; v.RBD.MakeFS = true }), "not possible in block mode",
		},
		{
			"mkfs read-only", JobTypeService, 0, 1,
			rbdRequest(func(v *VolumeRequest) { v.ReadOnly = true; v.RBD.MakeFS = true }), "needs a volume that is not read-only",
		},
		{
			"writer in a system job", JobTypeSystem, 0, 1,
			rbdRequest(nil), "system or sysbatch",
		},
		{
			"writer in a sysbatch job", JobTypeSysBatch, 0, 1,
			rbdRequest(nil), "system or sysbatch",
		},
		{
			"writer with canaries", JobTypeService, 1, 1,
			rbdRequest(nil), "cannot have canaries",
		},
		{
			"writer with count 2", JobTypeService, 0, 2,
			rbdRequest(nil), "needs PerAlloc",
		},
		{
			"host volume with RBD", JobTypeService, 0, 1,
			&VolumeRequest{Type: VolumeTypeHost, Source: "x", RBD: &RBDVolume{}}, "host volume cannot have an RBD block",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.req.Validate(tc.jobType, tc.canaries, tc.count)
			must.ErrorContains(t, err, tc.expected)
		})
	}
}

// TestVolumeRequest_CopyRBD checks that Copy does not share the RBD block.
func TestVolumeRequest_CopyRBD(t *testing.T) {
	ci.Parallel(t)

	v := rbdRequest(nil)
	c := v.Copy()
	must.Eq(t, v, c)
	c.RBD.Image = "other"
	must.Eq(t, "pg-data", v.RBD.Image)
}

// TestTask_Validate_RBDBlock checks that only a QEMU task can mount an RBD
// volume in block mode.
func TestTask_Validate_RBDBlock(t *testing.T) {
	ci.Parallel(t)

	tg := &TaskGroup{Volumes: map[string]*VolumeRequest{
		"disk": rbdRequest(func(v *VolumeRequest) { v.RBD.Mode = RBDModeBlock }),
		"data": rbdRequest(nil),
	}}
	mounts := func(vol string) []*VolumeMount {
		return []*VolumeMount{{Volume: vol, Destination: "/data"}}
	}
	cases := []struct {
		driver, volume string
		ok             bool
	}{
		{"qemu", "disk", true},
		{"podman", "disk", false},
		{"exec", "disk", false},
		{"podman", "data", true},
	}
	for _, tc := range cases {
		task := &Task{Name: "t", Driver: tc.driver, VolumeMounts: mounts(tc.volume)}
		err := task.Validate(JobTypeService, tg)
		if tc.ok {
			if err != nil {
				must.StrNotContains(t, err.Error(), "block mode")
			}
			continue
		}
		must.ErrorContains(t, err, "block mode")
	}
}

// TestVolumeDiff_RBD checks that a job diff shows a change of the RBD block.
func TestVolumeDiff_RBD(t *testing.T) {
	ci.Parallel(t)

	oldVR := rbdRequest(nil)
	newVR := rbdRequest(func(v *VolumeRequest) { v.RBD.Image = "pg-data-2" })
	diff := volumeDiff(oldVR, newVR, false)
	must.NotNil(t, diff)
	must.Eq(t, DiffTypeEdited, diff.Type)
	must.SliceLen(t, 1, diff.Objects)
	rbd := diff.Objects[0]
	must.Eq(t, "RBD", rbd.Name)
	must.SliceLen(t, 1, rbd.Fields)
	must.Eq(t, "Image", rbd.Fields[0].Name)
	must.Eq(t, "pg-data", rbd.Fields[0].Old)
	must.Eq(t, "pg-data-2", rbd.Fields[0].New)

	added := volumeDiff(nil, newVR, false)
	must.SliceLen(t, 1, added.Objects)
	must.Eq(t, DiffTypeAdded, added.Objects[0].Type)
}

// TestJob_Validate_RBDVolume checks a job with an rbd volume after the
// server canonicalizes it.
func TestJob_Validate_RBDVolume(t *testing.T) {
	ci.Parallel(t)

	job := testJob()
	tg := job.TaskGroups[0]
	tg.Volumes = map[string]*VolumeRequest{
		"data": {Name: "data", Type: VolumeTypeRBD, PerAlloc: true, RBD: &RBDVolume{Pool: "rbd", Image: "pg-data"}},
	}
	tg.Tasks[0].VolumeMounts = []*VolumeMount{{Volume: "data", Destination: "/data"}}
	job.Canonicalize()
	must.Eq(t, RBDModeFilesystem, tg.Volumes["data"].RBD.Mode)
	must.NoError(t, job.Validate())

	tg.Volumes["data"].PerAlloc = false
	must.ErrorContains(t, job.Validate(), "needs PerAlloc")
}

// TestValidateRBDImages checks that two volumes of a group cannot name one
// image.
func TestValidateRBDImages(t *testing.T) {
	ci.Parallel(t)

	vols := map[string]*VolumeRequest{
		"a":    rbdRequest(nil),
		"b":    rbdRequest(func(v *VolumeRequest) { v.ReadOnly = true }),
		"c":    rbdRequest(func(v *VolumeRequest) { v.RBD.Image = "other" }),
		"host": {Type: VolumeTypeHost, Source: "pg-data"},
	}
	errs := validateRBDImages(vols)
	must.SliceLen(t, 1, errs)
	must.ErrorContains(t, errs[0], "volumes a and b name the same rbd image rbd/pg-data")
}

// TestNewRBDClaims checks the claims of an allocation.
func TestNewRBDClaims(t *testing.T) {
	ci.Parallel(t)

	job := testJob()
	tg := job.TaskGroups[0]
	tg.Volumes = map[string]*VolumeRequest{
		"data": rbdRequest(func(v *VolumeRequest) { v.PerAlloc = true }),
		"ref":  rbdRequest(func(v *VolumeRequest) { v.RBD.Image = "ref"; v.ReadOnly = true }),
		"host": {Type: VolumeTypeHost, Source: "h"},
	}
	alloc := &Allocation{
		ID: "alloc-1", NodeID: "node-1", Namespace: job.Namespace, JobID: job.ID,
		Job: job, TaskGroup: tg.Name, Name: AllocName(job.ID, tg.Name, 3),
	}
	claims := NewRBDClaims(alloc)
	must.SliceLen(t, 2, claims)
	byVolume := map[string]*RBDClaim{}
	for _, c := range claims {
		must.Eq(t, "alloc-1", c.AllocID)
		must.Eq(t, "node-1", c.NodeID)
		byVolume[c.VolumeID] = c
	}
	must.MapContainsKey(t, byVolume, "rbd/pg-data[3]")
	must.False(t, byVolume["rbd/pg-data[3]"].ReadOnly)
	must.True(t, byVolume["rbd/ref"].ReadOnly)

	must.Nil(t, NewRBDClaims(nil))
	must.Nil(t, NewRBDClaims(&Allocation{}))
}
