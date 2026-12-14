// SPDX-License-Identifier: MPL-2.0

package config

import (
	"testing"
	"time"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/pointer"
	"github.com/shoenig/test/must"
)

// TestAuditConfig_WithDefaults checks the default sink and the default
// values (ADR-0041).
func TestAuditConfig_WithDefaults(t *testing.T) {
	ci.Parallel(t)

	var off *AuditConfig
	must.False(t, off.IsEnabled())
	must.NoError(t, off.WithDefaults("/srv/ronin").Check())

	a := &AuditConfig{Enabled: pointer.Of(true), Filters: []*AuditFilter{{Name: "f"}}}
	c := a.WithDefaults("/srv/ronin")
	must.Nil(t, a.Sinks)
	must.Len(t, 1, c.Sinks)
	s := c.Sinks[0]
	must.Eq(t, DefaultAuditSinkName, s.Name)
	must.Eq(t, "/srv/ronin/audit/audit.log", s.Path)
	must.Eq(t, AuditSinkTypeFile, s.Type)
	must.Eq(t, AuditFormatJSON, s.Format)
	must.Eq(t, AuditDeliveryEnforced, s.DeliveryGuarantee)
	must.Eq(t, DefaultAuditRotateDuration, s.RotateDuration)
	must.Eq(t, DefaultAuditMode, s.Mode)
	must.Eq(t, AuditFilterTypeHTTP, c.Filters[0].Type)
	must.Eq(t, "", a.Filters[0].Type)
	must.NoError(t, c.Check())

	mode, err := s.FileMode()
	must.NoError(t, err)
	must.Eq(t, 0o600, mode)

	// Without a data directory, the agent has no place for the default sink.
	must.ErrorContains(t, a.WithDefaults("").Check(), "needs a sink")
}

// TestAuditConfig_Validate checks the errors of the Audit block.
func TestAuditConfig_Validate(t *testing.T) {
	ci.Parallel(t)

	sink := func(change func(*AuditSink)) *AuditConfig {
		s := &AuditSink{Name: "s", Path: "/var/log/ronin/audit.log"}
		change(s)
		return &AuditConfig{Enabled: pointer.Of(true), Sinks: []*AuditSink{s}}
	}
	filter := func(f *AuditFilter) *AuditConfig {
		return &AuditConfig{Enabled: pointer.Of(true), Filters: []*AuditFilter{f}}
	}
	cases := []struct {
		name string
		conf *AuditConfig
		want string
	}{
		{"good sink", sink(func(*AuditSink) {}), ""},
		{"no name", sink(func(s *AuditSink) { s.Name = "" }), "no name"},
		{"type", sink(func(s *AuditSink) { s.Type = "syslog" }), "only \"file\""},
		{"format", sink(func(s *AuditSink) { s.Format = "text" }), "only \"json\""},
		{"delivery", sink(func(s *AuditSink) { s.DeliveryGuarantee = "maybe" }), "delivery guarantee"},
		{"relative", sink(func(s *AuditSink) { s.Path = "audit.log" }), "not absolute"},
		{"directory", sink(func(s *AuditSink) { s.Path = "/var/log/" }), "names a directory"},
		{"rotate", sink(func(s *AuditSink) { s.RotateDuration = time.Second }), "less than 1m"},
		{"bytes", sink(func(s *AuditSink) { s.RotateBytes = -1 }), "cannot be negative"},
		{"mode text", sink(func(s *AuditSink) { s.Mode = "rw" }), "not an octal"},
		{"mode world", sink(func(s *AuditSink) { s.Mode = "0666" }), "all users write"},
		{"mode agent", sink(func(s *AuditSink) { s.Mode = "0400" }), "read and write"},
		{"mode bits", sink(func(s *AuditSink) { s.Mode = "4600" }), "other than the permission"},
		{"good filter", filter(&AuditFilter{
			Name: "f", Endpoints: []string{"/v1/metrics", "/v1/agent/*", "*"},
			Stages: []string{"*", AuditStageReceived}, Operations: []string{"GET", "*"},
		}), ""},
		{"filter name", filter(&AuditFilter{}), "no name"},
		{"filter type", filter(&AuditFilter{Name: "f", Type: "RPCEvent"}), "only \"HTTPEvent\""},
		{"endpoint slash", filter(&AuditFilter{Name: "f", Endpoints: []string{"v1/jobs"}}), "does not start with /"},
		{"endpoint star", filter(&AuditFilter{Name: "f", Endpoints: []string{"/v1/*/jobs"}}), "not at the end"},
		{"stage", filter(&AuditFilter{Name: "f", Stages: []string{"Done"}}), "stage \"Done\""},
		{"operation", filter(&AuditFilter{Name: "f", Operations: []string{"get"}}), "not an HTTP method"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.conf.WithDefaults("/srv/ronin").Check()
			if tc.want == "" {
				must.NoError(t, err)
				return
			}
			must.ErrorContains(t, err, tc.want)
		})
	}

	two := &AuditConfig{Enabled: pointer.Of(true), Sinks: []*AuditSink{
		{Name: "a", Path: "/var/log/a.log"}, {Name: "a", Path: "/var/log/b.log"},
	}}
	must.ErrorContains(t, two.WithDefaults("").Check(), "two sinks have the name")
	two.Sinks[1].Name = "b"
	two.Sinks[1].Path = "/var/log/a.log"
	must.ErrorContains(t, two.WithDefaults("").Check(), "two sinks have the path")
	dup := &AuditConfig{Enabled: pointer.Of(true), Filters: []*AuditFilter{{Name: "f"}, {Name: "f"}}}
	must.ErrorContains(t, dup.WithDefaults("/srv").Check(), "two filters have the name")
}
