// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package taskrunner

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client/taskenv"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/plugins/drivers"
	"github.com/shoenig/test/must"
	"github.com/stretchr/testify/require"
)

func TestVolumeHook_PartitionMountsByVolume_Works(t *testing.T) {
	ci.Parallel(t)

	mounts := []*structs.VolumeMount{
		{
			Volume:      "foo",
			Destination: "/tmp",
			ReadOnly:    false,
		},
		{
			Volume:      "foo",
			Destination: "/bar",
			ReadOnly:    false,
		},
		{
			Volume:      "baz",
			Destination: "/baz",
			ReadOnly:    false,
		},
	}

	expected := map[string][]*structs.VolumeMount{
		"foo": {
			{
				Volume:      "foo",
				Destination: "/tmp",
				ReadOnly:    false,
			},
			{
				Volume:      "foo",
				Destination: "/bar",
				ReadOnly:    false,
			},
		},
		"baz": {
			{
				Volume:      "baz",
				Destination: "/baz",
				ReadOnly:    false,
			},
		},
	}

	// Test with a real collection

	partitioned := partitionMountsByVolume(mounts)
	require.Equal(t, expected, partitioned)

	// Test with nil/emptylist

	partitioned = partitionMountsByVolume(nil)
	require.Equal(t, map[string][]*structs.VolumeMount{}, partitioned)
}

func TestVolumeHook_Interpolation(t *testing.T) {
	ci.Parallel(t)

	alloc := mock.Alloc()
	task := alloc.Job.TaskGroups[0].Tasks[0]
	taskEnv := taskenv.NewBuilder(mock.Node(), alloc, task, "global").SetHookEnv("volume",
		map[string]string{
			"PROPAGATION_MODE": "private",
			"VOLUME_ID":        "my-other-volume",
		},
	).Build()

	mounts := []*structs.VolumeMount{
		{
			Volume:          "foo",
			Destination:     "/tmp",
			ReadOnly:        false,
			PropagationMode: "bidirectional",
		},
		{
			Volume:          "foo",
			Destination:     "/bar-${RONIN_JOB_NAME}",
			ReadOnly:        false,
			PropagationMode: "bidirectional",
		},
		{
			Volume:          "${VOLUME_ID}",
			Destination:     "/baz",
			ReadOnly:        false,
			PropagationMode: "bidirectional",
		},
		{
			Volume:          "foo",
			Destination:     "/quux",
			ReadOnly:        false,
			PropagationMode: "${PROPAGATION_MODE}",
		},
	}

	expected := []*structs.VolumeMount{
		{
			Volume:          "foo",
			Destination:     "/tmp",
			ReadOnly:        false,
			PropagationMode: "bidirectional",
		},
		{
			Volume:          "foo",
			Destination:     "/bar-my-job",
			ReadOnly:        false,
			PropagationMode: "bidirectional",
		},
		{
			Volume:          "my-other-volume",
			Destination:     "/baz",
			ReadOnly:        false,
			PropagationMode: "bidirectional",
		},
		{
			Volume:          "foo",
			Destination:     "/quux",
			ReadOnly:        false,
			PropagationMode: "private",
		},
	}

	interpolateVolumeMounts(mounts, taskEnv)
	require.Equal(t, expected, mounts)
}

// TestVolumeHook_CheckVolumeTypes checks that a task does not start without a
// volume of a type that the client cannot prepare (ADR-0023).
func TestVolumeHook_CheckVolumeTypes(t *testing.T) {
	ci.Parallel(t)

	host := map[string]*structs.VolumeRequest{"h": {Type: structs.VolumeTypeHost, Source: "h"}}
	must.NoError(t, checkVolumeTypes(nil))
	must.NoError(t, checkVolumeTypes(partitionVolumesByType(host)))

	withRBD := map[string]*structs.VolumeRequest{
		"h":    {Type: structs.VolumeTypeHost, Source: "h"},
		"data": {Type: structs.VolumeTypeRBD, RBD: &structs.RBDVolume{Pool: "rbd", Image: "x"}},
	}
	must.NoError(t, checkVolumeTypes(partitionVolumesByType(withRBD)))

	withCSI := map[string]*structs.VolumeRequest{"c": {Type: "csi", Source: "c"}}
	err := checkVolumeTypes(partitionVolumesByType(withCSI))
	must.ErrorContains(t, err, `volume "c" has type "csi"`)
}

func TestVolumeHook_RBDVolumeMounts(t *testing.T) {
	ci.Parallel(t)

	volumes := map[string]*structs.VolumeRequest{
		"data": {Type: structs.VolumeTypeRBD, RBD: &structs.RBDVolume{Pool: "rbd", Image: "x", Mode: structs.RBDModeFilesystem}},
		"logs": {Type: structs.VolumeTypeRBD, ReadOnly: true, RBD: &structs.RBDVolume{Pool: "rbd", Image: "y"}},
	}
	taskMounts := []*structs.VolumeMount{
		{Volume: "data", Destination: "/srv/data"},
		{Volume: "logs", Destination: "/srv/logs"},
		{Volume: "host-only", Destination: "/srv/h"},
	}
	mounts, devices, err := rbdVolumeMounts(taskMounts, volumes, "/var/lib/openronin/client", "a1")
	must.NoError(t, err)
	must.SliceEmpty(t, devices)
	must.Eq(t, []*drivers.MountConfig{
		{HostPath: "/var/lib/openronin/client/rbd/a1/data", TaskPath: "/srv/data"},
		{HostPath: "/var/lib/openronin/client/rbd/a1/logs", TaskPath: "/srv/logs", Readonly: true},
	}, mounts)

	// A volume in block mode is a device of the task.
	volumes["data"].RBD.Mode = structs.RBDModeBlock
	mounts, devices, err = rbdVolumeMounts(taskMounts, volumes, "/s", "a1")
	must.NoError(t, err)
	must.SliceLen(t, 1, mounts)
	must.Eq(t, []*drivers.DeviceConfig{{HostPath: "/s/rbd/a1/data", TaskPath: "/srv/data", Permissions: "rw"}}, devices)

	volumes["data"].RBD = nil
	_, _, err = rbdVolumeMounts(taskMounts, volumes, "/s", "a1")
	must.ErrorContains(t, err, `rbd volume "data" has no RBD block`)
}

func TestHookResources_AddDevices(t *testing.T) {
	ci.Parallel(t)
	var h hookResources
	gpu := &drivers.DeviceConfig{HostPath: "/dev/nvidia0", TaskPath: "/dev/nvidia0", Permissions: "rw"}
	disk := &drivers.DeviceConfig{HostPath: "/s/rbd/a1/data", TaskPath: "vda", Permissions: "rw"}
	h.addDevices([]*drivers.DeviceConfig{gpu})
	h.addDevices([]*drivers.DeviceConfig{disk, gpu})
	h.addDevices([]*drivers.DeviceConfig{disk})
	must.Eq(t, []*drivers.DeviceConfig{gpu, disk}, h.getDevices())
}

// TestVolumeHook_CheckHostVolumeIDs checks that a task does not start on a
// different volume with the same name (ADR-0049).
func TestVolumeHook_CheckHostVolumeIDs(t *testing.T) {
	ci.Parallel(t)
	alloc := &structs.Allocation{Name: "j.g[1]", HostVolumeIDs: map[string]string{"data": "id-1"}}
	volumes := map[string]*structs.VolumeRequest{
		"data": {Type: structs.VolumeTypeHost, Source: "db", PerAlloc: true},
		"conf": {Type: structs.VolumeTypeHost, Source: "conf"},
	}
	node := map[string]*structs.ClientHostVolumeConfig{
		"db[1]": {Name: "db[1]", ID: "id-1"},
		"conf":  {Name: "conf"},
	}
	must.NoError(t, checkHostVolumeIDs(alloc, volumes, node))
	node["db[1]"].ID = "id-2"
	must.ErrorContains(t, checkHostVolumeIDs(alloc, volumes, node), `the scheduler selected the ID "id-1"`)
	node["db[1]"].ID = ""
	must.Error(t, checkHostVolumeIDs(alloc, volumes, node))
}
