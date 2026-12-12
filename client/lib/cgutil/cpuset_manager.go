// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package cgutil

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/infrashift/openronin/lib/cpuset"
)

const (
	// CgroupRoot is hard-coded in the cgroups specification.
	// It only applies to linux but helpers have references to it in driver(s).
	CgroupRoot = "/sys/fs/cgroup"
)

// CpusetManager is used to setup cpuset cgroups for each task.
type CpusetManager interface {
	// Init should be called before the client starts running allocations. This
	// is where the cpuset manager should start doing background operations.
	Init()

	// AddAlloc adds an allocation to the manager. A nil value has no
	// effect.
	AddAlloc(alloc *AllocCores)

	// RemoveAlloc removes an alloc by ID from the manager
	RemoveAlloc(allocID string)

	// CgroupPathFor returns a callback for getting the cgroup path and any error that may have occurred during
	// cgroup initialization. The callback will block if the cgroup has not been created
	CgroupPathFor(allocID, taskName string) CgroupPathGetter
}

// AllocCores holds the reserved CPU cores of each task of one allocation.
// The cpuset manager uses only these values, so it does not import the
// structs package. This keeps the package small for the ronin-executor
// helper (ADR-0015).
type AllocCores struct {
	// ID is the allocation ID.
	ID string

	// Name is the allocation name. The manager uses it only in logs.
	Name string

	// Tasks holds the reserved cores of each task, by task name. A task
	// with no reserved cores shares the cores of the node.
	Tasks map[string][]uint16
}

type NoopCpusetManager struct{}

func (n NoopCpusetManager) Init() {
}

// AddAlloc does nothing.
func (n NoopCpusetManager) AddAlloc(_ *AllocCores) {
}

func (n NoopCpusetManager) RemoveAlloc(allocID string) {
}

func (n NoopCpusetManager) CgroupPathFor(allocID, task string) CgroupPathGetter {
	return func(context.Context) (string, error) { return "", nil }
}

// CgroupPathGetter is a function which returns the cgroup path and any error which
// occurred during cgroup initialization.
//
// It should block until the cgroup has been created or an error is reported.
type CgroupPathGetter func(context.Context) (path string, err error)

type TaskCgroupInfo struct {
	CgroupPath         string
	RelativeCgroupPath string
	Cpuset             cpuset.CPUSet
	Error              error
}

// SplitPath determines the parent and cgroup from p.
// p must contain at least 2 elements (parent + cgroup).
//
// Handles the cgroup root if present.
func SplitPath(p string) (string, string) {
	p = strings.TrimPrefix(p, CgroupRoot)
	p = strings.Trim(p, "/")
	parts := strings.Split(p, "/")
	return parts[0], "/" + filepath.Join(parts[1:]...)
}
