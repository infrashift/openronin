// SPDX-License-Identifier: MPL-2.0

package acl

import (
	"testing"

	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
)

// TestRBDVolumePolicy_Parse checks the names, levels and capabilities of the
// rbd_volume rules.
func TestRBDVolumePolicy_Parse(t *testing.T) {
	ci.Parallel(t)

	cases := []struct {
		name  string
		rules string
		caps  []string
		err   string
	}{
		{
			name:  "read level",
			rules: `{"rbd_volume": {"rbd/pg-data": {"policy": "read"}}}`,
			caps:  []string{HostVolumeCapabilityMountReadOnly},
		},
		{
			name:  "write level",
			rules: `{"rbd_volume": {"rbd/pg_1.x-*": {"policy": "write"}}}`,
			caps:  []string{HostVolumeCapabilityMountReadOnly, HostVolumeCapabilityMountReadWrite},
		},
		{
			name:  "capabilities",
			rules: `{"rbd_volume": {"*": {"capabilities": ["mount-readonly"]}}}`,
			caps:  []string{HostVolumeCapabilityMountReadOnly},
		},
		{
			name:  "unknown capability",
			rules: `{"rbd_volume": {"rbd/a": {"capabilities": ["submit-job"]}}}`,
			err:   "invalid rbd volume capability",
		},
		{
			name:  "level with no effect",
			rules: `{"rbd_volume": {"rbd/a": {"policy": "scale"}}}`,
			err:   "invalid rbd volume policy",
		},
		{
			name:  "bad name",
			rules: `{"rbd_volume": {"rbd/a@snap": {"policy": "read"}}}`,
			err:   "invalid rbd volume name",
		},
		{
			name:  "no name",
			rules: `{"rbd_volume": {"": {"policy": "read"}}}`,
			err:   "invalid rbd volume name",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, err := Parse(tc.rules)
			if tc.err != "" {
				must.ErrorContains(t, err, tc.err)
				return
			}
			must.NoError(t, err)
			must.Len(t, 1, p.RBDVolumes)
			must.Eq(t, tc.caps, p.RBDVolumes[0].Capabilities)
		})
	}
}

// TestACL_AllowRBDVolumeOperation checks which rule applies to an image.
func TestACL_AllowRBDVolumeOperation(t *testing.T) {
	ci.Parallel(t)

	const ro, rw = HostVolumeCapabilityMountReadOnly, HostVolumeCapabilityMountReadWrite
	cases := []struct {
		name     string
		policies []string
		id       string
		ro, rw   bool
	}{
		{name: "no rule", policies: []string{`{"node": {"policy": "write"}}`}, id: "rbd/a"},
		{
			name:     "a host volume rule gives nothing",
			policies: []string{`{"host_volume": {"*": {"policy": "write"}}}`},
			id:       "rbd/a",
		},
		{
			name:     "exact rule",
			policies: []string{`{"rbd_volume": {"rbd/a": {"policy": "write"}}}`},
			id:       "rbd/a", ro: true, rw: true,
		},
		{
			name:     "another pool",
			policies: []string{`{"rbd_volume": {"rbd/*": {"policy": "write"}}}`},
			id:       "ssd/a",
		},
		{
			name:     "the closest wildcard applies",
			policies: []string{`{"rbd_volume": {"rbd/*": {"policy": "write"}, "rbd/pg-*": {"policy": "read"}}}`},
			id:       "rbd/pg-data", ro: true,
		},
		{
			name: "deny in one policy",
			policies: []string{
				`{"rbd_volume": {"rbd/a": {"policy": "write"}}}`,
				`{"rbd_volume": {"rbd/a": {"policy": "deny"}}}`,
				`{"rbd_volume": {"rbd/a": {"policy": "write"}}}`,
			},
			id: "rbd/a",
		},
		{
			name: "two policies add their capabilities",
			policies: []string{
				`{"rbd_volume": {"rbd/a": {"capabilities": ["mount-readonly"]}}}`,
				`{"rbd_volume": {"rbd/a": {"capabilities": ["mount-readwrite"]}}}`,
			},
			id: "rbd/a", ro: true, rw: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed := make([]*Policy, 0, len(tc.policies))
			for _, rules := range tc.policies {
				p, err := Parse(rules)
				must.NoError(t, err)
				parsed = append(parsed, p)
			}
			a, err := NewACL(false, parsed)
			must.NoError(t, err)
			must.Eq(t, tc.ro, a.AllowRBDVolumeOperation(tc.id, ro))
			must.Eq(t, tc.rw, a.AllowRBDVolumeOperation(tc.id, rw))
		})
	}

	management, err := NewACL(true, nil)
	must.NoError(t, err)
	must.True(t, management.AllowRBDVolumeOperation("rbd/a", rw))
}
