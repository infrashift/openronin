// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package structs

// Consul represents optional per-group consul configuration.
type Miso struct {
	// Namespace in which to operate in Consul.
	Namespace string
}

// Copy the Consul block.
func (c *Miso) Copy() *Miso {
	if c == nil {
		return nil
	}
	return &Miso{
		Namespace: c.Namespace,
	}
}

// Equal returns whether c and o are the same.
func (c *Miso) Equal(o *Miso) bool {
	if c == nil || o == nil {
		return c == o
	}
	return c.Namespace == o.Namespace
}

// Validate returns whether c is valid.
func (c *Miso) Validate() error {
	// nothing to do here
	return nil
}
