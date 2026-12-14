// SPDX-License-Identifier: MPL-2.0

package structs

import (
	"fmt"
	"sort"
)

// VolumeTypeRBD is the type of a Ceph RBD volume request (ADR-0023).
const VolumeTypeRBD = "rbd"

// The modes of an RBD volume.
const (
	// RBDModeFilesystem mounts a file system of the image in the task.
	RBDModeFilesystem = "filesystem"
	// RBDModeBlock gives the block device of the image to the task.
	RBDModeBlock = "block"
)

// The file system types of an RBD volume in file system mode.
const (
	RBDFSTypeExt4 = "ext4"
	RBDFSTypeXFS  = "xfs"
)

// rbdBlockDriver is the only task driver that can use an RBD volume in block
// mode.
const rbdBlockDriver = "qemu"

// rbdNameMaxLen is the maximum length of a pool name or an image name.
const rbdNameMaxLen = 128

// RBDVolume names a Ceph RBD image and tells how a task uses it.
type RBDVolume struct {
	// Pool is the Ceph pool of the image.
	Pool string
	// Image is the name of the image. With PerAlloc, the client adds the
	// index of the allocation, for example "data[0]".
	Image string
	// Mode is "filesystem" (the default) or "block".
	Mode string
	// FSType is the file system type in file system mode: "ext4" (the
	// default) or "xfs".
	FSType string
	// MakeFS tells the client to make a file system on an empty image.
	MakeFS bool
}

// Copy returns a copy of the RBD volume.
func (r *RBDVolume) Copy() *RBDVolume {
	if r == nil {
		return nil
	}
	nr := *r
	return &nr
}

// Equal tells if two RBD volumes are the same.
func (r *RBDVolume) Equal(o *RBDVolume) bool {
	if r == nil || o == nil {
		return r == o
	}
	return *r == *o
}

// Canonicalize sets the default mode and file system type.
func (r *RBDVolume) Canonicalize() {
	if r == nil {
		return
	}
	if r.Mode == "" {
		r.Mode = RBDModeFilesystem
	}
	if r.Mode == RBDModeFilesystem && r.FSType == "" {
		r.FSType = RBDFSTypeExt4
	}
}

// validateRBD returns the errors of an RBD volume request. count is the
// number of allocations of the task group.
func (v *VolumeRequest) validateRBD(jobType string, canaries, count int) []error {
	var errs []error
	if v.Source != "" {
		errs = append(errs, fmt.Errorf("an rbd volume names its image in RBD, not in Source"))
	}
	if v.RBD == nil {
		return append(errs, fmt.Errorf("an rbd volume must have an RBD block"))
	}
	errs = append(errs, v.RBD.validateNames()...)
	errs = append(errs, v.RBD.validateMode(v.ReadOnly)...)
	if !v.ReadOnly {
		errs = append(errs, v.validateRBDWriter(jobType, canaries, count)...)
	}
	return errs
}

// validateNames returns the errors of the pool and image names.
func (r *RBDVolume) validateNames() []error {
	var errs []error
	for _, n := range []struct{ field, value string }{
		{"Pool", r.Pool}, {"Image", r.Image},
	} {
		switch {
		case n.value == "":
			errs = append(errs, fmt.Errorf("RBD.%s is empty", n.field))
		case len(n.value) > rbdNameMaxLen:
			errs = append(errs, fmt.Errorf("RBD.%s is longer than %d characters", n.field, rbdNameMaxLen))
		case !validRBDName(n.value):
			errs = append(errs, fmt.Errorf("RBD.%s %q has a character that is not a letter, a digit, '.', '_' or '-'", n.field, n.value))
		}
	}
	return errs
}

// validateMode returns the errors of the mode, the file system type and
// MakeFS.
func (r *RBDVolume) validateMode(readOnly bool) []error {
	var errs []error
	switch r.Mode {
	case RBDModeFilesystem:
		if r.FSType != RBDFSTypeExt4 && r.FSType != RBDFSTypeXFS {
			errs = append(errs, fmt.Errorf("RBD.FSType must be %q or %q; not %q", RBDFSTypeExt4, RBDFSTypeXFS, r.FSType))
		}
		if readOnly && r.MakeFS {
			errs = append(errs, fmt.Errorf("RBD.MakeFS needs a volume that is not read-only"))
		}
	case RBDModeBlock:
		if r.FSType != "" {
			errs = append(errs, fmt.Errorf("RBD.FSType must be empty in block mode"))
		}
		if r.MakeFS {
			errs = append(errs, fmt.Errorf("RBD.MakeFS is not possible in block mode"))
		}
	default:
		errs = append(errs, fmt.Errorf("RBD.Mode must be %q or %q; not %q", RBDModeFilesystem, RBDModeBlock, r.Mode))
	}
	return errs
}

// validateRBDWriter returns the errors of an RBD volume that a task writes.
// An image has one writer, so the task group cannot need two allocations on
// one image at the same time.
func (v *VolumeRequest) validateRBDWriter(jobType string, canaries, count int) []error {
	var errs []error
	if jobType == JobTypeSystem || jobType == JobTypeSysBatch {
		errs = append(errs, fmt.Errorf("a system or sysbatch job can use an rbd volume only when it is read-only"))
	}
	if canaries > 0 {
		errs = append(errs, fmt.Errorf("an rbd volume that is not read-only cannot have canaries"))
	}
	if count > 1 && !v.PerAlloc {
		errs = append(errs, fmt.Errorf("an rbd volume that is not read-only needs PerAlloc when the group count is more than 1"))
	}
	return errs
}

// isRBDBlock tells if the volume request is an RBD volume in block mode.
func (v *VolumeRequest) isRBDBlock() bool {
	return v != nil && v.Type == VolumeTypeRBD && v.RBD != nil && v.RBD.Mode == RBDModeBlock
}

// validRBDName tells if name is a pool or image name that OpenRonin accepts:
// a letter or a digit, then letters, digits, '.', '_' and '-'. Ceph accepts
// more names. But a name goes on the command line of the rbd tool, and '/'
// and '@' separate the parts of an image spec.
func validRBDName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		alnum := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
		if alnum || i > 0 && (c == '.' || c == '_' || c == '-') {
			continue
		}
		return false
	}
	return true
}

// validateRBDImages returns an error for each RBD image that two volumes of
// the task group name. One allocation has one claim on an image.
func validateRBDImages(volumes map[string]*VolumeRequest) []error {
	seen := make(map[string]string, len(volumes))
	var errs []error
	for _, name := range sortedVolumeNames(volumes) {
		v := volumes[name]
		if v.Type != VolumeTypeRBD || v.RBD == nil {
			continue
		}
		key := RBDVolumeID(v.RBD.Pool, v.RBD.Image)
		if first, ok := seen[key]; ok {
			errs = append(errs, fmt.Errorf("volumes %s and %s name the same rbd image %s", first, name, key))
			continue
		}
		seen[key] = name
	}
	return errs
}

// sortedVolumeNames returns the names of the volumes in order, so that the
// errors have a fixed order.
func sortedVolumeNames(volumes map[string]*VolumeRequest) []string {
	names := make([]string, 0, len(volumes))
	for name := range volumes {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
