// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"os"
	"testing"

	"github.com/shoenig/test/must"
)

// TestClearMisoEnv checks that the agent removes each MISO_* variable
// from its environment and keeps the other variables (ADR-0021). The test
// sets the environment, so it cannot run in parallel.
func TestClearMisoEnv(t *testing.T) {
	t.Setenv("MISO_HTTP_TOKEN", "env-miso-token")
	t.Setenv("MISO_NAMESPACE", "env-namespace")
	t.Setenv("MISOX", "keep")
	t.Setenv("MY_MISO_ADDR", "keep")

	removed, err := clearMisoEnv()
	must.NoError(t, err)
	must.SliceContains(t, removed, "MISO_HTTP_TOKEN")
	must.SliceContains(t, removed, "MISO_NAMESPACE")
	must.SliceNotContains(t, removed, "MISOX")
	must.SliceNotContains(t, removed, "MY_MISO_ADDR")

	for _, name := range []string{"MISO_HTTP_TOKEN", "MISO_NAMESPACE"} {
		_, ok := os.LookupEnv(name)
		must.False(t, ok, must.Sprintf("%s is still set", name))
	}
	for _, name := range []string{"MISOX", "MY_MISO_ADDR"} {
		must.Eq(t, "keep", os.Getenv(name))
	}

	again, err := clearMisoEnv()
	must.NoError(t, err)
	must.SliceEmpty(t, again)
}
