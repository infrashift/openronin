// SPDX-License-Identifier: MPL-2.0

package logmon

import (
	"os"
	"path/filepath"

	"github.com/infrashift/openronin/client/logmon/helper"
)

// init runs the log helper when argument 0 is helper.Name. Then a binary that
// imports this package can be the helper: the agent binary when the helper
// program is not installed, and the test binaries.
//
//nolint:gochecknoinits // The helper must run before main, as a separate program does.
func init() {
	if filepath.Base(os.Args[0]) == helper.Name {
		os.Exit(helper.Main())
	}
}
