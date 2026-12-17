// SPDX-License-Identifier: MPL-2.0

// Package template renders the templates of a task with Miso Template.
package template

import (
	"slices"

	"github.com/infrashift/openronin/helper/assert"
)

// removedFunctions returns the template functions that a template can never
// call, whatever the function_denylist of the client says.
// These are the sprig functions that read the environment of the client process
// or ask the DNS of the client. Miso Template does not have them, so the list is
// a second guard. The env function reads only the task environment, so it stays.
// Miso Template adds the prefix "sprig_" to the names of the sprig functions.
func removedFunctions() []string {
	removed := []string{
		"sprig_env", "sprig_expandenv", "sprig_getHostByName",
	}
	assert.That(len(removed) == 3, "three sprig functions")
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
