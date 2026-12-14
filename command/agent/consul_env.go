// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"fmt"
	"os"
	"runtime"
	"sort"
	"strings"
)

// consulEnvPrefix is the prefix of the environment variables that the Consul
// API library reads.
const consulEnvPrefix = "CONSUL_"

// clearConsulEnv removes each CONSUL_* variable from the environment of the
// agent process, and returns the sorted names that it removed.
//
// The Consul API library fills each empty field of its configuration from
// these variables, and the agent cannot turn this off. The agent takes its
// settings only from its files (ADR-0021), so it removes the variables at
// start. As a result, the tasks (SetHostEnvvars) and the Envoy bootstrap
// command do not get these variables from the agent.
func clearConsulEnv() ([]string, error) {
	environ := os.Environ()
	removed := make([]string, 0, len(environ))
	for _, kv := range environ {
		name := kv
		if i := strings.IndexByte(kv, '='); i >= 0 {
			name = kv[:i]
		}
		if !isConsulEnvName(name) {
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

// isConsulEnvName tells if name is a CONSUL_* variable. On Windows the names
// of environment variables do not have case, so the check ignores case there.
func isConsulEnvName(name string) bool {
	if runtime.GOOS == "windows" {
		name = strings.ToUpper(name)
	}
	return strings.HasPrefix(name, consulEnvPrefix)
}
