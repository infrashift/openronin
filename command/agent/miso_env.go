// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"fmt"
	"os"
	"runtime"
	"sort"
	"strings"
)

// misoEnvPrefix is the prefix of the environment variables that the programs of
// OpenMiso read.
const misoEnvPrefix = "MISO_"

// clearMisoEnv removes each MISO_* variable from the environment of the
// agent process, and returns the sorted names that it removed.
//
// The agent takes its settings only from its files (ADR-0021), and its OpenMiso
// clients ignore the variables. The tasks (SetHostEnvvars) and the Envoy
// bootstrap command get the environment of the agent. So the agent removes the
// variables at start.
func clearMisoEnv() ([]string, error) {
	environ := os.Environ()
	removed := make([]string, 0, len(environ))
	for _, kv := range environ {
		name := kv
		if i := strings.IndexByte(kv, '='); i >= 0 {
			name = kv[:i]
		}
		if !isMisoEnvName(name) {
			continue
		}
		if err := os.Unsetenv(name); err != nil {
			return removed, fmt.Errorf("unable to remove %s from the environment: %w", name, err)
		}
		removed = append(removed, name)
	}
	sort.Strings(removed)
	return removed, nil
}

// isMisoEnvName tells if name is a MISO_* variable. On Windows the names
// of environment variables do not have case, so the check ignores case there.
func isMisoEnvName(name string) bool {
	if runtime.GOOS == "windows" {
		name = strings.ToUpper(name)
	}
	return strings.HasPrefix(name, misoEnvPrefix)
}
