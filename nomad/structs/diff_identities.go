// SPDX-License-Identifier: MPL-2.0

package structs

import (
	"slices"

	"github.com/infrashift/openronin/helper/flatmap"
)

// identitiesDiffs returns the diffs of two lists of named identities. It
// matches the identities by name (ADR-0038).
func identitiesDiffs(oldIDs, newIDs []*WorkloadIdentity, contextual bool) []*ObjectDiff {
	oldByName := identitiesByName(oldIDs)
	newByName := identitiesByName(newIDs)
	names := make([]string, 0, len(oldByName)+len(newByName))
	for name := range oldByName {
		names = append(names, name)
	}
	for name := range newByName {
		if _, ok := oldByName[name]; !ok {
			names = append(names, name)
		}
	}
	slices.Sort(names)

	diffs := make([]*ObjectDiff, 0, len(names))
	for _, name := range names {
		if d := idDiff(oldByName[name], newByName[name], contextual); d != nil {
			d.Name = "Identities"
			diffs = append(diffs, d)
		}
	}
	return diffs
}

// identitiesByName returns the identities of the list by name.
func identitiesByName(ids []*WorkloadIdentity) map[string]*WorkloadIdentity {
	out := make(map[string]*WorkloadIdentity, len(ids))
	for _, wi := range ids {
		if wi != nil {
			out[wi.Name] = wi
		}
	}
	return out
}

// flattenIdentity flattens an identity for a diff. The default identity has
// no TTL, so the diff does not show a TTL of zero.
func flattenIdentity(wi *WorkloadIdentity) map[string]string {
	flat := flatmap.Flatten(wi, nil, true)
	if wi.TTL == 0 {
		delete(flat, "TTL")
	}
	return flat
}
