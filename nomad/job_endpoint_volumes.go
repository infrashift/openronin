// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"github.com/infrashift/openronin/acl"
	"github.com/infrashift/openronin/nomad/structs"
)

// authorizeVolumes returns ErrPermissionDenied if the token cannot use a
// volume of the job (ADR-0048). A host volume needs a host_volume rule, and a
// Ceph RBD volume needs an rbd_volume rule. No rule gives access to a volume
// of another type.
func authorizeVolumes(aclObj *acl.ACL, job *structs.Job) error {
	for _, tg := range job.TaskGroups {
		for _, vol := range tg.Volumes {
			if !allowVolume(aclObj, vol, !vol.ReadOnly) {
				return structs.ErrPermissionDenied
			}
		}
		for _, t := range tg.Tasks {
			if !allowPropagation(aclObj, tg, t) {
				return structs.ErrPermissionDenied
			}
		}
	}
	return nil
}

// allowPropagation tells if the token can use the bidirectional mounts of the
// task. The mounts that a task makes in such a volume show on the host. So the
// token must have write access to the volume, also for a ReadOnly volume.
func allowPropagation(aclObj *acl.ACL, tg *structs.TaskGroup, t *structs.Task) bool {
	for _, vm := range t.VolumeMounts {
		if vm.PropagationMode != structs.VolumeMountPropagationBidirectional {
			continue
		}
		if !allowVolume(aclObj, tg.Volumes[vm.Volume], true) {
			return false
		}
	}
	return true
}

// allowVolume tells if the token can read the volume, or write it if write is
// true. Write access includes read access.
func allowVolume(aclObj *acl.ACL, vol *structs.VolumeRequest, write bool) bool {
	if allowVolumeOperation(aclObj, vol, acl.HostVolumeCapabilityMountReadWrite) {
		return true
	}
	return !write && allowVolumeOperation(aclObj, vol, acl.HostVolumeCapabilityMountReadOnly)
}

// allowVolumeOperation tells if a rule of the type of the volume gives the
// capability op. For a PerAlloc volume, the rule names the volume without the
// index of the allocation.
func allowVolumeOperation(aclObj *acl.ACL, vol *structs.VolumeRequest, op string) bool {
	switch {
	case vol == nil:
		return false
	case vol.Type == structs.VolumeTypeHost:
		return aclObj.AllowHostVolumeOperation(vol.Source, op)
	case vol.Type == structs.VolumeTypeRBD && vol.RBD != nil:
		return aclObj.AllowRBDVolumeOperation(structs.RBDVolumeID(vol.RBD.Pool, vol.RBD.Image), op)
	}
	return false
}
