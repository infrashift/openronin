// SPDX-License-Identifier: MPL-2.0

package command

import (
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/mitchellh/cli"
	"github.com/shoenig/test/must"
)

// TestDebug_WriteFlags_RedactsTokens checks that the debug bundle does not
// hold the tokens of the command (GH-28063). The file cluster/cli-flags.json
// had the command line, the flag values and the flag defaults. The defaults
// of -consul-token and -vault-token come from the environment.
func TestDebug_WriteFlags_RedactsTokens(t *testing.T) {
	// The test changes os.Args, so it does not run in parallel.
	oldArgs := os.Args
	t.Cleanup(func() { os.Args = oldArgs })
	os.Args = []string{
		"nomad", "operator", "debug",
		"-token=nomad-secret-1", "-vault-token", "vault-secret-2",
		"--consul-token=consul-secret-3", "-address=http://127.0.0.1:4646",
	}

	flags := flag.NewFlagSet("debug", flag.ContinueOnError)
	var token, consulToken, vaultToken, address string
	flags.StringVar(&token, "token", "", "")
	flags.StringVar(&consulToken, "consul-token", "env-consul-secret-4", "")
	flags.StringVar(&vaultToken, "vault-token", "env-vault-secret-5", "")
	flags.StringVar(&address, "address", "", "")
	must.NoError(t, flags.Parse(os.Args[3:]))

	c := &OperatorDebugCommand{Meta: Meta{Ui: cli.NewMockUi()}}
	c.collectDir = t.TempDir()
	c.writeFlags(flags)

	b, err := os.ReadFile(filepath.Join(c.collectDir, clusterDir, "cli-flags.json"))
	must.NoError(t, err)
	out := string(b)
	for _, secret := range []string{"nomad-secret-1", "vault-secret-2", "consul-secret-3", "env-consul-secret-4", "env-vault-secret-5"} {
		must.StrNotContains(t, out, secret)
	}
	// The other flags stay, so the bundle still shows how the command ran.
	must.StrContains(t, out, "http://127.0.0.1:4646")
	must.StrContains(t, out, "redacted") // the JSON encoder escapes < and >
}

// TestDebug_RedactArgs checks each form of a secret flag on the command line.
func TestDebug_RedactArgs(t *testing.T) {
	got := redactArgs([]string{
		"nomad", "-token=a", "--token=b", "-vault-token", "c", "--consul-token", "d",
		"-address=x", "-consul-token-file=/path", "-token",
	})
	must.Eq(t, []string{
		"nomad", "-token=<redacted>", "--token=<redacted>", "-vault-token", "<redacted>",
		"--consul-token", "<redacted>", "-address=x", "-consul-token-file=/path", "-token",
	}, got)
}
