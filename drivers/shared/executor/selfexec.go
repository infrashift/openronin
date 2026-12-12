// SPDX-License-Identifier: MPL-2.0

package executor

import (
	"os"
	"path/filepath"

	"github.com/infrashift/openronin/drivers/shared/executor/taskexec"
)

// init runs the executor helper when argument 0 is taskexec.Name. Then a
// binary that imports this package can be the helper: the agent binary when
// the helper program is not installed, and the test binaries.
//
//nolint:gochecknoinits // The helper must run before main, as a separate program does.
func init() {
	if filepath.Base(os.Args[0]) == taskexec.Name {
		os.Exit(taskexec.Main())
	}
}
