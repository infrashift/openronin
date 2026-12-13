// SPDX-License-Identifier: MPL-2.0

package agent

import (
	golog "log"
	"strings"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/shoenig/test/must"
)

// TestParseJoinConfig checks the parser of the retry_join configuration
// string.
func TestParseJoinConfig(t *testing.T) {
	ci.Parallel(t)

	good := map[string]struct {
		in   string
		want map[string]string
	}{
		"simple":       {in: "provider=aws tag_key=role tag_value=server", want: map[string]string{"provider": "aws", "tag_key": "role", "tag_value": "server"}},
		"spaces":       {in: "  provider=aws   region=eu-west-1  ", want: map[string]string{"provider": "aws", "region": "eu-west-1"}},
		"quoted value": {in: `provider=aws tag_value="a b=c"`, want: map[string]string{"provider": "aws", "tag_value": "a b=c"}},
		"escapes":      {in: `provider=gce "my key"="say \"hi\" \\ ok"`, want: map[string]string{"provider": "gce", "my key": `say "hi" \ ok`}},
		"empty quoted": {in: `provider=srv domain=""`, want: map[string]string{"provider": "srv", "domain": ""}},
		"empty":        {in: "   ", want: map[string]string{}},
	}
	for name, tc := range good {
		t.Run(name, func(t *testing.T) {
			got, err := parseJoinConfig(tc.in)
			must.NoError(t, err)
			must.Eq(t, tc.want, got)
		})
	}

	bad := map[string]struct {
		in      string
		wantErr string
	}{
		"duplicate":       {in: "provider=aws provider=gce", wantErr: "provider: duplicate key"},
		"no equals":       {in: "provider", wantErr: "provider: missing '='"},
		"no equals later": {in: "provider=aws region", wantErr: "region: missing '='"},
		"no value":        {in: "provider=", wantErr: "provider: missing value"},
		"space value":     {in: "provider= aws", wantErr: "provider: missing value"},
		"equals in value": {in: "provider=aws tag=a=b", wantErr: `tag: put a value with "="`},
		"open quote":      {in: `provider=aws tag="open`, wantErr: "tag: no closing double quote"},
		"no key":          {in: "=aws", wantErr: "a key is missing"},
		"quote in value":  {in: `provider=aws tag=a"b"`, wantErr: `tag: put a value with "="`},
	}
	for name, tc := range bad {
		t.Run(name, func(t *testing.T) {
			_, err := parseJoinConfig(tc.in)
			must.ErrorContains(t, err, tc.wantErr)
		})
	}
}

// fakeJoinProvider records its arguments and returns fixed addresses.
type fakeJoinProvider struct {
	args map[string]string
}

// Addrs records args and returns two addresses.
func (p *fakeJoinProvider) Addrs(args map[string]string, _ *golog.Logger) ([]string, error) {
	p.args = args
	return []string{"10.0.0.1", "10.0.0.2"}, nil
}

// Help returns the help of the fake provider.
func (p *fakeJoinProvider) Help() string { return "fake: help\n" }

// TestJoinDiscover checks that joinDiscover sends a configuration string to
// its provider, and refuses an unknown provider.
func TestJoinDiscover(t *testing.T) {
	ci.Parallel(t)

	fake := &fakeJoinProvider{}
	d := &joinDiscover{providers: map[string]joinProvider{"fake": fake}}
	l := golog.New(&strings.Builder{}, "", 0)

	addrs, err := d.Addrs(`provider=fake zone="a b"`, l)
	must.NoError(t, err)
	must.Eq(t, []string{"10.0.0.1", "10.0.0.2"}, addrs)
	must.Eq(t, map[string]string{"provider": "fake", "zone": "a b"}, fake.args)

	_, err = d.Addrs("provider=vsphere tag=x", l)
	must.ErrorContains(t, err, `unknown provider "vsphere": use one of fake`)
	_, err = d.Addrs("zone=a", l)
	must.ErrorContains(t, err, "no provider")
	_, err = d.Addrs("provider=fake provider=fake", l)
	must.ErrorContains(t, err, "discover: provider: duplicate key")

	must.StrContains(t, d.Help(), "fake: help")
}

// TestJoinDiscover_Providers checks the providers of OpenRonin (ADR-0030).
func TestJoinDiscover_Providers(t *testing.T) {
	ci.Parallel(t)
	d := newJoinDiscover()
	must.Eq(t, []string{"aws", "azure", "gce", "mdns", "srv"}, d.Names())
	help := d.Help()
	for _, name := range d.Names() {
		must.StrContains(t, help, name)
	}
}
