// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package taskrunner

import (
	"context"
	"fmt"
	"log/slog"

	multierror "github.com/hashicorp/go-multierror"
	"github.com/infrashift/openronin/client/allocrunner/interfaces"
	"github.com/infrashift/openronin/client/rbd"
	"github.com/infrashift/openronin/client/taskenv"
	"github.com/infrashift/openronin/helper/logging"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/plugins/drivers"
)

type volumeHook struct {
	alloc   *structs.Allocation
	runner  *TaskRunner
	logger  *slog.Logger
	taskEnv *taskenv.TaskEnv
}

func newVolumeHook(runner *TaskRunner, logger *slog.Logger) *volumeHook {
	h := &volumeHook{
		alloc:  runner.Alloc(),
		runner: runner,
	}
	h.logger = logging.Named(logger, h.Name())
	return h
}

func (*volumeHook) Name() string {
	return "volumes"
}

func validateHostVolumes(requestedByAlias map[string]*structs.VolumeRequest, clientVolumesByName map[string]*structs.ClientHostVolumeConfig, allocName string) error {
	var result error

	for _, req := range requestedByAlias {
		// This is a defensive check, but this function should only ever receive
		// host-type volumes.
		if req.Type != structs.VolumeTypeHost {
			continue
		}

		source := req.Source
		if req.PerAlloc {
			source = source + structs.AllocSuffix(allocName)
		}

		_, ok := clientVolumesByName[source]
		if !ok {
			result = multierror.Append(result, fmt.Errorf("missing %s", source))
		}
	}

	return result
}

// hostVolumeMountConfigurations takes the users requested volume mounts,
// volumes, and the client host volume configuration and converts them into a
// format that can be used by drivers.
func (h *volumeHook) hostVolumeMountConfigurations(taskMounts []*structs.VolumeMount, taskVolumesByAlias map[string]*structs.VolumeRequest, clientVolumesByName map[string]*structs.ClientHostVolumeConfig, allocName string) ([]*drivers.MountConfig, error) {
	var mounts []*drivers.MountConfig
	for _, m := range taskMounts {
		req, ok := taskVolumesByAlias[m.Volume]
		if !ok {
			// This function receives only the task volumes that are of type Host,
			// if we can't find a group volume then we assume the mount is for another
			// type.
			continue
		}

		// This is a defensive check, but this function should only ever receive
		// host-type volumes.
		if req.Type != structs.VolumeTypeHost {
			continue
		}

		source := req.Source
		if req.PerAlloc {
			source = source + structs.AllocSuffix(allocName)
		}
		hostVolume, ok := clientVolumesByName[source]
		if !ok {
			// Should never happen, but unless the client volumes were mutated during
			// the execution of this hook.
			return nil, fmt.Errorf("no host volume named: %s", source)
		}

		mcfg := &drivers.MountConfig{
			HostPath:        hostVolume.Path,
			TaskPath:        m.Destination,
			Readonly:        hostVolume.ReadOnly || req.ReadOnly || m.ReadOnly,
			PropagationMode: m.PropagationMode,
		}
		mounts = append(mounts, mcfg)
	}

	return mounts, nil
}

// partitionVolumesByType takes a map of volume-alias to volume-request and
// returns them in the form of volume-type:(volume-alias:volume-request)
func partitionVolumesByType(xs map[string]*structs.VolumeRequest) map[string]map[string]*structs.VolumeRequest {
	result := make(map[string]map[string]*structs.VolumeRequest)
	for name, req := range xs {
		txs, ok := result[req.Type]
		if !ok {
			txs = make(map[string]*structs.VolumeRequest)
			result[req.Type] = txs
		}
		txs[name] = req
	}

	return result
}

func (h *volumeHook) prepareHostVolumes(req *interfaces.TaskPrestartRequest, volumes map[string]*structs.VolumeRequest) ([]*drivers.MountConfig, error) {
	hostVolumes := h.runner.clientConfig.Node.HostVolumes

	// Always validate volumes to ensure that we do not allow volumes to be used
	// if a host is restarted and loses the host volume configuration.
	if err := validateHostVolumes(volumes, hostVolumes, req.Alloc.Name); err != nil {
		h.logger.Error("Requested Host Volume does not exist", "existing", hostVolumes, "requested", volumes)
		return nil, fmt.Errorf("host volume validation error: %v", err)
	}
	if err := checkHostVolumeIDs(req.Alloc, volumes, hostVolumes); err != nil {
		return nil, err
	}

	hostVolumeMounts, err := h.hostVolumeMountConfigurations(req.Task.VolumeMounts, volumes, hostVolumes, req.Alloc.Name)
	if err != nil {
		h.logger.Error("Failed to generate host volume mounts", "error", err)
		return nil, err
	}

	if err := h.checkMountSupport(len(hostVolumeMounts), "host"); err != nil {
		return nil, err
	}

	return hostVolumeMounts, nil
}

// checkHostVolumeIDs returns an error if the client has a different volume
// with the name than the scheduler selected (ADR-0049). A different volume has
// different data.
func checkHostVolumeIDs(alloc *structs.Allocation, volumes map[string]*structs.VolumeRequest, clientVolumes map[string]*structs.ClientHostVolumeConfig) error {
	for name, req := range volumes {
		have, want := clientVolumes[req.VolumeID(alloc.Name)].ID, alloc.HostVolumeIDs[name]
		if have != want {
			return fmt.Errorf("host volume %q has the ID %q on this node, but the scheduler selected the ID %q", name, have, want)
		}
	}
	return nil
}

// checkVolumeTypes returns an error if the task group has a volume of a type
// that this client cannot prepare. Without this check, the task runs without
// the volume and writes its data to the allocation directory.
func checkVolumeTypes(volumes map[string]map[string]*structs.VolumeRequest) error {
	for typ, byName := range volumes {
		if typ == structs.VolumeTypeHost || typ == structs.VolumeTypeRBD {
			continue
		}
		for name := range byName {
			return fmt.Errorf("volume %q has type %q, and this client cannot prepare volumes of this type", name, typ)
		}
	}
	return nil
}

// rbdVolumeMounts returns the mounts and the devices of the RBD volumes of
// the task. Before the task started, the RBD hook of the allocation mounted
// each volume at its mount path. For a volume in block mode, the path is a
// link to the device (ADR-0023).
func rbdVolumeMounts(taskMounts []*structs.VolumeMount, volumes map[string]*structs.VolumeRequest, stateDir, allocID string) ([]*drivers.MountConfig, []*drivers.DeviceConfig, error) {
	var mounts []*drivers.MountConfig
	var devices []*drivers.DeviceConfig
	for _, m := range taskMounts {
		req, ok := volumes[m.Volume]
		if !ok {
			continue
		}
		if req.RBD == nil {
			return nil, nil, fmt.Errorf("rbd volume %q has no RBD block", m.Volume)
		}
		if req.RBD.Mode == structs.RBDModeBlock {
			devices = append(devices, rbdDevice(m, req, stateDir, allocID))
			continue
		}
		mounts = append(mounts, &drivers.MountConfig{
			HostPath:        rbd.MountPath(stateDir, allocID, m.Volume),
			TaskPath:        m.Destination,
			Readonly:        req.ReadOnly || m.ReadOnly,
			PropagationMode: m.PropagationMode,
		})
	}
	return mounts, devices, nil
}

// rbdDevice returns the device of an RBD volume in block mode.
func rbdDevice(m *structs.VolumeMount, req *structs.VolumeRequest, stateDir, allocID string) *drivers.DeviceConfig {
	perms := "rw"
	if req.ReadOnly || m.ReadOnly {
		perms = "r"
	}
	return &drivers.DeviceConfig{
		HostPath:    rbd.MountPath(stateDir, allocID, m.Volume),
		TaskPath:    m.Destination,
		Permissions: perms,
	}
}

// partitionMountsByVolume returns the volume mounts by volume alias. A task can
// mount one volume more than one time.
func partitionMountsByVolume(xs []*structs.VolumeMount) map[string][]*structs.VolumeMount {
	result := make(map[string][]*structs.VolumeMount)
	for _, mount := range xs {
		result[mount.Volume] = append(result[mount.Volume], mount)
	}

	return result
}

func (h *volumeHook) Prestart(ctx context.Context, req *interfaces.TaskPrestartRequest, resp *interfaces.TaskPrestartResponse) error {
	h.taskEnv = req.TaskEnv
	interpolateVolumeMounts(req.Task.VolumeMounts, h.taskEnv)

	volumes := partitionVolumesByType(h.alloc.Job.LookupTaskGroup(h.alloc.TaskGroup).Volumes)
	if err := checkVolumeTypes(volumes); err != nil {
		return err
	}

	hostVolumeMounts, err := h.prepareHostVolumes(req, volumes[structs.VolumeTypeHost])
	if err != nil {
		return err
	}
	rbdMounts, rbdDevices, err := rbdVolumeMounts(req.Task.VolumeMounts, volumes[structs.VolumeTypeRBD], h.runner.clientConfig.StateDir, h.alloc.ID)
	if err != nil {
		return err
	}
	h.runner.hookResources.addDevices(rbdDevices)
	if err := h.checkMountSupport(len(rbdMounts), "rbd"); err != nil {
		return err
	}
	hostVolumeMounts = append(hostVolumeMounts, rbdMounts...)

	// Because this hook is also ran on restores, we only add mounts that do not
	// already exist. Although this loop is somewhat expensive, there are only
	// a small number of mounts that exist within most individual tasks. We may
	// want to revisit this using a `hookdata` param to be "mount only once"
	mounts := h.runner.hookResources.getMounts()
	for _, m := range hostVolumeMounts {
		mounts = ensureMountpointInserted(mounts, m)
	}
	h.runner.hookResources.setMounts(mounts)

	return nil
}

func interpolateVolumeMounts(mounts []*structs.VolumeMount, taskEnv *taskenv.TaskEnv) {
	for _, mount := range mounts {
		mount.Volume = taskEnv.ReplaceEnv(mount.Volume)
		mount.Destination = taskEnv.ReplaceEnv(mount.Destination)
		mount.PropagationMode = taskEnv.ReplaceEnv(mount.PropagationMode)
	}
}

// ensureMountpointInserted adds the mount to the list when the list does not
// have an equal mount.
func ensureMountpointInserted(mounts []*drivers.MountConfig, mount *drivers.MountConfig) []*drivers.MountConfig {
	for _, mnt := range mounts {
		if mnt.IsEqual(mount) {
			return mounts
		}
	}

	mounts = append(mounts, mount)
	return mounts
}

// checkMountSupport returns an error if the task has mounts of the volume
// type kind and its driver cannot mount volumes.
func (h *volumeHook) checkMountSupport(mounts int, kind string) error {
	if mounts == 0 {
		return nil
	}
	caps, err := h.runner.DriverCapabilities()
	if err != nil {
		return fmt.Errorf("could not validate task driver capabilities: %w", err)
	}
	if caps.MountConfigs == drivers.MountConfigSupportNone {
		return fmt.Errorf(
			"task driver %q for %q does not support %s volumes",
			h.runner.task.Driver, h.runner.task.Name, kind)
	}
	return nil
}
