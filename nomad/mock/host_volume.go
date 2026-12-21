// SPDX-License-Identifier: MPL-2.0

package mock

import (
	"github.com/infrashift/openronin/helper/uuid"
	"github.com/infrashift/openronin/nomad/structs"
)

// HostVolume adds a dynamic host volume with the name to the node, as its
// client does (ADR-0049). It returns the record of the volume. The caller
// writes the node and the record to the state store.
func HostVolume(node *structs.Node, name string) *structs.HostVolume {
	vol := &structs.HostVolume{
		ID:         uuid.Generate(),
		Name:       name,
		Namespace:  structs.DefaultNamespace,
		NodeID:     node.ID,
		Backend:    structs.HostVolumeBackendDirectory,
		AccessMode: structs.HostVolumeSingleWriter,
		Mode:       "0700",
	}
	if node.HostVolumes == nil {
		node.HostVolumes = make(map[string]*structs.ClientHostVolumeConfig)
	}
	node.HostVolumes[name] = &structs.ClientHostVolumeConfig{Name: name, ID: vol.ID, Path: "/volumes/" + vol.ID}
	return vol
}

// HostVolumeJob returns a service job with one allocation that writes the
// host volume source. With sticky, the allocation name keeps the volume.
func HostVolumeJob(source string, sticky bool) *structs.Job {
	job := Job()
	tg := job.TaskGroups[0]
	tg.Count = 1
	tg.Volumes = map[string]*structs.VolumeRequest{
		"data": {Name: "data", Type: structs.VolumeTypeHost, Source: source, Sticky: sticky},
	}
	return job
}
