// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"os"
	"testing"

	"github.com/shoenig/test/must"
)

// TestClearConsulEnv checks that the agent removes each CONSUL_* variable
// from its environment and keeps the other variables (ADR-0021). The test
// sets the environment, so it cannot run in parallel.
func TestClearConsulEnv(t *testing.T) {
	t.Setenv("CONSUL_HTTP_TOKEN", "env-consul-token")
	t.Setenv("CONSUL_NAMESPACE", "env-namespace")
	t.Setenv("CONSULX", "keep")
	t.Setenv("MY_CONSUL_ADDR", "keep")

	removed, err := clearConsulEnv()
	must.NoError(t, err)
	must.SliceContains(t, removed, "CONSUL_HTTP_TOKEN")
	must.SliceContains(t, removed, "CONSUL_NAMESPACE")
	must.SliceNotContains(t, removed, "CONSULX")
	must.SliceNotContains(t, removed, "MY_CONSUL_ADDR")

	for _, name := range []string{"CONSUL_HTTP_TOKEN", "CONSUL_NAMESPACE"} {
		_, ok := os.LookupEnv(name)
		must.False(t, ok, must.Sprintf("%s is still set", name))
	}
	for _, name := range []string{"CONSULX", "MY_CONSUL_ADDR"} {
		must.Eq(t, "keep", os.Getenv(name))
	}

	again, err := clearConsulEnv()
	must.NoError(t, err)
	must.SliceEmpty(t, again)
}
