// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package structs

import (
	"slices"
	"time"
)

// WorkloadIdentity is the jobspec block which determines if and how a workload
// identity is exposed to tasks similar to the Vault block.
type WorkloadIdentity struct {
	// Name is the name of a named identity (ADR-0038). The default identity
	// of a task (Task.Identity) has no name.
	Name string

	// Audience is the list of values of the "aud" claim of a named
	// identity. A named identity must have one value or more.
	Audience []string

	// Env injects the Workload Identity into the Task's environment if
	// set.
	Env bool

	// File writes the Workload Identity into the Task's secrets directory
	// if set.
	File bool

	// TTL is the time from the signature of a named identity token to its
	// expiry. The client gets a new token before the old token expires.
	TTL time.Duration
}

func (wi *WorkloadIdentity) Copy() *WorkloadIdentity {
	if wi == nil {
		return nil
	}
	return &WorkloadIdentity{
		Name:     wi.Name,
		Audience: slices.Clone(wi.Audience),
		Env:      wi.Env,
		File:     wi.File,
		TTL:      wi.TTL,
	}
}

func (wi *WorkloadIdentity) Equal(other *WorkloadIdentity) bool {
	if wi == nil || other == nil {
		return wi == other
	}

	switch {
	case wi.Name != other.Name:
		return false
	case !slices.Equal(wi.Audience, other.Audience):
		return false
	case wi.Env != other.Env:
		return false
	case wi.File != other.File:
		return false
	case wi.TTL != other.TTL:
		return false
	}

	return true
}
