// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"errors"
	"fmt"
	golog "log"
	"slices"
	"strconv"
	"strings"

	"github.com/hashicorp/go-discover/provider/aws"
	"github.com/hashicorp/go-discover/provider/azure"
	"github.com/hashicorp/go-discover/provider/gce"
	"github.com/hashicorp/go-discover/provider/mdns"
	"github.com/hashicorp/go-discover/provider/srv"
	"github.com/infrashift/openronin/helper/assert"
)

// The retry_join block of the agent finds servers with the providers of
// go-discover. The root package of go-discover links all of its providers
// into the binary. OpenRonin links only the providers below, so it does not
// import the root package. It has its own parser for the configuration
// string (ADR-0030).

// joinProvider finds the addresses of servers. Each provider of go-discover
// has these methods.
type joinProvider interface {
	// Addrs returns the addresses that match the configuration in args.
	Addrs(args map[string]string, l *golog.Logger) ([]string, error)

	// Help describes the configuration of the provider.
	Help() string
}

// joinProviders returns the providers that retry_join can use.
func joinProviders() map[string]joinProvider {
	return map[string]joinProvider{
		"aws":   &aws.Provider{},
		"azure": &azure.Provider{},
		"gce":   &gce.Provider{},
		"mdns":  &mdns.Provider{},
		"srv":   &srv.Provider{},
	}
}

// joinHelp describes the configuration string of retry_join.
const joinHelp = `The options to find servers are one string in "key=value key=value ..."
  format. Put a key or a value with a space, "=" or a double quote in double
  quotes, and put a backslash before a double quote or a backslash in it.

    provider=aws tag_key=role tag_value=server

  The options of each provider follow.
`

// joinDiscover finds servers for retry_join. It implements
// DiscoverInterface.
type joinDiscover struct {
	providers map[string]joinProvider
}

// newJoinDiscover returns a joinDiscover with the providers of OpenRonin.
func newJoinDiscover() *joinDiscover {
	return &joinDiscover{providers: joinProviders()}
}

// Addrs returns the addresses that the configuration string cfg finds.
func (d *joinDiscover) Addrs(cfg string, l *golog.Logger) ([]string, error) {
	assert.That(d.providers != nil, "joinDiscover needs providers")
	args, p, err := d.lookup(cfg)
	if err != nil {
		return nil, err
	}
	l.Printf("[DEBUG] discover: Using provider %q", args["provider"])
	return p.Addrs(args, l)
}

// lookup parses cfg and returns its arguments and its provider.
func (d *joinDiscover) lookup(cfg string) (map[string]string, joinProvider, error) {
	args, err := parseJoinConfig(cfg)
	if err != nil {
		return nil, nil, fmt.Errorf("discover: %w", err)
	}
	name := args["provider"]
	if name == "" {
		return nil, nil, errors.New("discover: no provider")
	}
	p, ok := d.providers[name]
	if !ok {
		return nil, nil, fmt.Errorf("discover: unknown provider %q: use one of %s",
			name, strings.Join(d.Names(), ", "))
	}
	return args, p, nil
}

// Help describes the configuration string and the options of each provider.
func (d *joinDiscover) Help() string {
	parts := make([]string, 0, len(d.providers)+1)
	parts = append(parts, joinHelp)
	for _, name := range d.Names() {
		parts = append(parts, d.providers[name].Help())
	}
	return strings.Join(parts, "\n")
}

// Names returns the names of the providers in order.
func (d *joinDiscover) Names() []string {
	names := make([]string, 0, len(d.providers))
	for name := range d.providers {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// validateJoinEntry checks one retry_join entry. An entry that starts with
// "provider=" must parse and must name a provider of OpenRonin.
func validateJoinEntry(entry string) error {
	if !strings.HasPrefix(entry, "provider=") {
		return nil
	}
	if _, _, err := newJoinDiscover().lookup(entry); err != nil {
		return fmt.Errorf("retry_join %q: %w", entry, err)
	}
	return nil
}

// joinScanner reads the configuration string of retry_join.
type joinScanner struct {
	s []rune
	i int
}

// done reports whether the scanner is at the end of the string.
func (sc *joinScanner) done() bool { return sc.i >= len(sc.s) }

// skipSpaces moves the scanner past spaces. It returns the number of spaces.
func (sc *joinScanner) skipSpaces() int {
	start := sc.i
	for sc.i < len(sc.s) && sc.s[sc.i] == ' ' {
		sc.i++
	}
	return sc.i - start
}

// token reads a key or a value: a double-quoted string, or text up to a
// space, "=" or a double quote. ok is false when no token is there.
func (sc *joinScanner) token() (text string, ok bool, err error) {
	if sc.done() {
		return "", false, nil
	}
	if sc.s[sc.i] == '"' {
		return sc.quoted()
	}
	start := sc.i
	for sc.i < len(sc.s) && !strings.ContainsRune(` ="`, sc.s[sc.i]) {
		sc.i++
	}
	return string(sc.s[start:sc.i]), sc.i > start, nil
}

// quoted reads a double-quoted string with backslash escapes.
func (sc *joinScanner) quoted() (text string, ok bool, err error) {
	assert.That(sc.s[sc.i] == '"', "quoted starts at a double quote")
	start := sc.i
	sc.i++
	for sc.i < len(sc.s) {
		switch sc.s[sc.i] {
		case '\\':
			sc.i += 2
		case '"':
			sc.i++
			text, err = strconv.Unquote(string(sc.s[start:sc.i]))
			if err != nil {
				return "", false, fmt.Errorf("bad quoted string %s: %w", string(sc.s[start:sc.i]), err)
			}
			return text, true, nil
		default:
			sc.i++
		}
	}
	return "", false, errors.New("no closing double quote")
}

// parseJoinConfig parses a "key=value key=value ..." string. A duplicate
// key, a key with no "=" or no value, and an unquoted "=" in a value are
// errors.
func parseJoinConfig(in string) (map[string]string, error) {
	sc := &joinScanner{s: []rune(strings.TrimSpace(in))}
	cfg := make(map[string]string)
	// Each pass reads one key and one value, so the loop ends after at most
	// len(sc.s) passes.
	for pass := 0; !sc.done() && pass <= len(sc.s); pass++ {
		if err := sc.pair(cfg); err != nil {
			return nil, err
		}
	}
	return cfg, nil
}

// pair reads one "key=value" pair into cfg, and the spaces after it.
func (sc *joinScanner) pair(cfg map[string]string) error {
	key, ok, err := sc.token()
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("a key is missing at %q", string(sc.s[sc.i:]))
	}
	if _, dup := cfg[key]; dup {
		return fmt.Errorf("%s: duplicate key", key)
	}
	if sc.done() || sc.s[sc.i] != '=' {
		return fmt.Errorf("%s: missing '='", key)
	}
	sc.i++
	val, ok, err := sc.token()
	if err != nil {
		return fmt.Errorf("%s: %w", key, err)
	}
	if !ok {
		return fmt.Errorf("%s: missing value", key)
	}
	cfg[key] = val
	if sc.skipSpaces() == 0 && !sc.done() {
		return fmt.Errorf(`%s: put a value with "=" or a double quote in double quotes`, key)
	}
	return nil
}
