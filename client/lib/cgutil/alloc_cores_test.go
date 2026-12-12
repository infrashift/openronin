// SPDX-License-Identifier: MPL-2.0

// Package cgutil holds cgroup helpers for the client and the executor.
package cgutil

import "github.com/infrashift/openronin/nomad/structs"

// allocCores returns the reserved cores of alloc, as the cgroup hook of the
// alloc runner gives them to a cpuset manager.
func allocCores(alloc *structs.Allocation) *AllocCores {
	return &AllocCores{ID: alloc.ID, Name: alloc.Name, Tasks: alloc.ReservedCores()}
}
