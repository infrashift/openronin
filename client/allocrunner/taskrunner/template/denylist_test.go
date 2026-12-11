// SPDX-License-Identifier: MPL-2.0

package template

import (
	"testing"

	"github.com/hashicorp/nomad/ci"
	"github.com/shoenig/test/must"
)

// TestFunctionDenylist checks that the client denies the Variables
// functions with the default list, with an empty list and with a list that
// names them.
func TestFunctionDenylist(t *testing.T) {
	ci.Parallel(t)
	removed := removedFunctions()

	got := functionDenylist([]string{"plugin", "writeToFile"})
	must.SliceContainsAll(t, append([]string{"plugin", "writeToFile"}, removed...), got)

	must.SliceContainsAll(t, removed, functionDenylist(nil))
	must.SliceContainsAll(t, removed, functionDenylist([]string{}))
	must.SliceContainsAll(t, removed, functionDenylist([]string{"nomadVar"}))
}
