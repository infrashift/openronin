// SPDX-License-Identifier: MPL-2.0

package taskenv_test

import (
	"strings"
	"testing"

	"github.com/infrashift/openronin/client/config"
	"github.com/infrashift/openronin/client/taskenv"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/shoenig/test/must"
)

// TestHostEnv_DefaultDenylist checks that the default env.denylist keeps the
// credentials in the environment of the agent out of the task environment
// (GH-24540). A task that has no file system isolation (raw_exec) gets the
// environment of the agent.
func TestHostEnv_DefaultDenylist(t *testing.T) {
	denied := []string{
		"MISO_HTTP_TOKEN", "MISO_HTTP_AUTH",
		"CONSUL_TOKEN", "CONSUL_HTTP_TOKEN", "CONSUL_HTTP_AUTH",
		"VAULT_TOKEN", "BAO_TOKEN", "RONIN_TOKEN",
		"AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "AWS_SESSION_TOKEN", "AWS_SECURITY_TOKEN",
		"GOOGLE_APPLICATION_CREDENTIALS", "GOOGLE_CREDENTIALS", "GOOGLE_OAUTH_ACCESS_TOKEN",
		"AZURE_CLIENT_SECRET", "ARM_CLIENT_SECRET", "ARM_ACCESS_KEY",
		"GITHUB_TOKEN", "GH_TOKEN", "GITLAB_TOKEN",
	}
	for _, name := range denied {
		t.Setenv(name, "secret-"+name)
	}
	t.Setenv("RONIN_TEST_ALLOWED", "allowed")

	alloc := mock.Alloc()
	task := alloc.Job.TaskGroups[0].Tasks[0]
	builder := taskenv.NewBuilder(mock.Node(), alloc, task, "global")
	builder.SetHostEnvvars(strings.Split(config.DefaultEnvDenylist(), ","))
	env := builder.Build().All()

	for _, name := range denied {
		_, ok := env[name]
		must.False(t, ok, must.Sprintf("%s must not be in the task environment", name))
	}
	must.Eq(t, "allowed", env["RONIN_TEST_ALLOWED"])
}
