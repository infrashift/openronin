// SPDX-License-Identifier: MPL-2.0

package resolvconf

import (
	"bufio"
	"bytes"
	"net/netip"
	"os"
	"strings"

	"github.com/infrashift/openronin/helper/assert"
)

const (
	// defaultPath is the resolver configuration of the host.
	defaultPath = "/etc/resolv.conf"

	// resolvedPath is the configuration that systemd-resolved writes with
	// the real upstream servers. A container cannot reach the local stub
	// server of systemd-resolved, so the tasks get this file.
	resolvedPath = "/run/systemd/resolve/resolv.conf"

	// resolvedStub is the address of the local stub server of
	// systemd-resolved.
	resolvedStub = "127.0.0.53"

	// maxLines is the largest number of lines that Parse reads.
	maxLines = 4096
)

// Config holds the resolver settings of a resolv.conf file.
type Config struct {
	Servers  []string
	Searches []string
	Options  []string
}

// Parse reads the resolver settings from the content of a resolv.conf file.
// It keeps only the nameserver lines that hold an IP address. The last
// "search" or "domain" line sets the search list, as in the C library.
// Parse stops after maxLines lines.
func Parse(content []byte) Config {
	assert.That(maxLines > 0, "the line limit must be positive")
	var cfg Config
	scanner := bufio.NewScanner(bytes.NewReader(content))
	for line := 0; line < maxLines && scanner.Scan(); line++ {
		parseLine(scanner.Text(), &cfg)
	}
	assert.That(len(cfg.Servers) <= maxLines, "each line adds one server at most")
	return cfg
}

// parseLine applies one line of a resolv.conf file to cfg.
func parseLine(text string, cfg *Config) {
	assert.That(cfg != nil, "the configuration must be set")
	if i := strings.IndexAny(text, "#;"); i >= 0 {
		text = text[:i]
	}
	fields := strings.Fields(text)
	if len(fields) < 2 {
		return
	}
	assert.That(fields[1] != "", "strings.Fields gives no empty field")
	switch fields[0] {
	case "nameserver":
		if _, err := netip.ParseAddr(fields[1]); err == nil {
			cfg.Servers = append(cfg.Servers, fields[1])
		}
	case "search", "domain":
		cfg.Searches = append([]string(nil), fields[1:]...)
	case "options":
		cfg.Options = append(cfg.Options, fields[1:]...)
	}
}

// Render returns the content of a resolv.conf file for cfg.
func Render(cfg Config) []byte {
	assert.That(len(cfg.Servers) <= maxLines, "the server list must be bounded")
	var buf bytes.Buffer
	if len(cfg.Searches) > 0 {
		buf.WriteString("search " + strings.Join(cfg.Searches, " ") + "\n")
	}
	for _, server := range cfg.Servers {
		buf.WriteString("nameserver " + server + "\n")
	}
	if len(cfg.Options) > 0 {
		buf.WriteString("options " + strings.Join(cfg.Options, " ") + "\n")
	}
	assert.That(buf.Len() > 0 || len(cfg.Servers)+len(cfg.Searches)+len(cfg.Options) == 0,
		"a configuration with settings gives content")
	return buf.Bytes()
}

// SystemPath returns the resolv.conf file that the tasks of this host get.
// When the host file names only the stub server of systemd-resolved, it
// returns the file of systemd-resolved with the upstream servers.
func SystemPath() string {
	assert.That(defaultPath != resolvedPath, "the two files must differ")
	path := defaultPath
	if content, err := os.ReadFile(defaultPath); err == nil && onlyStub(Parse(content).Servers) {
		if _, statErr := os.Stat(resolvedPath); statErr == nil {
			path = resolvedPath
		}
	}
	assert.That(path == defaultPath || path == resolvedPath, "the path must be one of two files")
	return path
}

// onlyStub tells if servers holds only the stub server of systemd-resolved.
func onlyStub(servers []string) bool {
	assert.That(resolvedStub != "", "the stub address must be set")
	assert.That(len(servers) <= maxLines, "Parse bounds the server list")
	return len(servers) == 1 && servers[0] == resolvedStub
}
