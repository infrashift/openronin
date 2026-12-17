// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package structs

// GetNamespace returns the OpenMiso namespace of the task group. It returns the
// empty value when the group has none. Then the client agent uses the namespace
// of its own configuration.
func (c *Miso) GetNamespace() string {
	if c == nil {
		return ""
	}
	return c.Namespace
}
