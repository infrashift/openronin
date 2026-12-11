// SPDX-License-Identifier: MPL-2.0

// Package template renders the templates of a task with consul-template.
package template

import (
	"github.com/hashicorp/nomad/helper/assert"
	"golang.org/x/exp/slices"
)

// removedFunctions returns the template functions that read Nomad Variables
// or Nomad services. OpenRonin removed both features (ADR-0006 and ADR-0007),
// so a template can never call them, whatever the function_denylist of the
// client says. consul-template v0.31.0 has exactly these six Nomad functions.
func removedFunctions() []string {
	removed := []string{
		"nomadVar", "nomadVarList", "nomadVarListSafe", "nomadVarExists",
		"nomadService", "nomadServices",
	}
	assert.That(len(removed) == 6, "consul-template v0.31.0 has six Nomad functions")
	assert.That(!slices.Contains(removed, ""), "each name must be set")
	return removed
}

// functionDenylist returns the denylist of a template: the list of the
// client configuration plus the removed functions.
func functionDenylist(configured []string) []string {
	removed := removedFunctions()
	assert.That(len(removed) > 0, "the list of removed functions must not be empty")
	denied := make([]string, 0, len(configured)+len(removed))
	denied = append(denied, configured...)
	for _, name := range removed {
		if !slices.Contains(denied, name) {
			denied = append(denied, name)
		}
	}
	assert.That(len(denied) >= len(removed), "the removed functions are always denied")
	return denied
}
