// SPDX-License-Identifier: MPL-2.0

package resolvconf

import (
	"os"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/plugins/drivers"
	"github.com/shoenig/test/must"
)

// TestParse checks the parser on comments, address checks and the rule
// that the last search line wins.
func TestParse(t *testing.T) {
	ci.Parallel(t)
	content := []byte(`# a comment
nameserver 10.0.0.1
nameserver fd00::1 ; a comment after the value
nameserver not-an-address
domain old.example
search a.example b.example
options ndots:2
options edns0 trust-ad
bogus
`)
	cfg := Parse(content)
	must.Eq(t, []string{"10.0.0.1", "fd00::1"}, cfg.Servers)
	must.Eq(t, []string{"a.example", "b.example"}, cfg.Searches)
	must.Eq(t, []string{"ndots:2", "edns0", "trust-ad"}, cfg.Options)
}

// TestRender checks that Parse reads back what Render writes.
func TestRender(t *testing.T) {
	ci.Parallel(t)
	cfg := Config{
		Servers:  []string{"10.0.0.1", "10.0.0.2"},
		Searches: []string{"a.example"},
		Options:  []string{"ndots:2"},
	}
	must.Eq(t, cfg, Parse(Render(cfg)))
	must.Eq(t, "", string(Render(Config{})))
}

// TestGenerateDNSMount checks that the task file gets the servers of the
// job and keeps the search list and the options of the host.
func TestGenerateDNSMount(t *testing.T) {
	ci.Parallel(t)
	dir := t.TempDir()
	mount, err := GenerateDNSMount(dir, &drivers.DNSConfig{Servers: []string{"10.9.9.9"}})
	must.NoError(t, err)
	must.Eq(t, "/etc/resolv.conf", mount.TaskPath)

	content, readErr := os.ReadFile(mount.HostPath)
	must.NoError(t, readErr)
	host, hostErr := os.ReadFile(SystemPath())
	must.NoError(t, hostErr)
	got, want := Parse(content), Parse(host)
	must.Eq(t, []string{"10.9.9.9"}, got.Servers)
	must.Eq(t, want.Searches, got.Searches)
	must.Eq(t, want.Options, got.Options)
}
