// SPDX-License-Identifier: MPL-2.0

package api

// The types in this file come from nomad-driver-podman v0.6.5 (#481,
// MPL-2.0). That project copied them from the IDMappingOptions type of
// go.podman.io/storage/types (Apache-2.0). They give the user namespace
// mappings of a container create request.

// IDMappingOptions holds the user and group ID mappings of a container.
type IDMappingOptions struct {
	// HostUIDMapping and HostGIDMapping tell Podman to use no mapping of
	// that type.
	HostUIDMapping bool
	HostGIDMapping bool
	// UIDMap and GIDMap are the mappings for the root file system.
	UIDMap []IDMap
	GIDMap []IDMap
	// AutoUserNs tells Podman to make a user namespace for the container.
	AutoUserNs bool
	// AutoUserNsOpts holds the options of an automatic user namespace.
	AutoUserNsOpts AutoUserNsOptions
}

// AutoUserNsOptions holds the options of an automatic user namespace.
type AutoUserNsOptions struct {
	// Size is the size of the user namespace. When it is 0, Podman
	// calculates the size.
	Size uint32
	// InitialSize is the smallest size of the user namespace.
	InitialSize uint32
	// PasswdFile is the passwd file to use when the container has a volume.
	PasswdFile string
	// GroupFile is the group file to use when the container has a volume.
	GroupFile string
	// AdditionalUIDMappings and AdditionalGIDMappings are mappings that
	// Podman adds to the user namespace.
	AdditionalUIDMappings []IDMap
	AdditionalGIDMappings []IDMap
}

// IDMap maps a range of IDs in the container to a range of IDs on the host.
type IDMap struct {
	ContainerID int `json:"container_id"`
	HostID      int `json:"host_id"`
	Size        int `json:"size"`
}
