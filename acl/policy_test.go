// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package acl

import (
	"fmt"
	"strings"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/stretchr/testify/assert"
)

func TestParse(t *testing.T) {
	ci.Parallel(t)

	type tcase struct {
		Raw    string
		ErrStr string
		Expect *Policy
	}
	tcases := []tcase{
		{
			`{
	"namespace": {
		"default": {"policy": "read"}
	}
}`,
			"",
			&Policy{
				Namespaces: []*NamespacePolicy{
					{
						Name:   "default",
						Policy: PolicyRead,
						Capabilities: []string{
							NamespaceCapabilityListJobs,
							NamespaceCapabilityReadJob,
							NamespaceCapabilityReadJobScaling,
							NamespaceCapabilityListScalingPolicies,
							NamespaceCapabilityReadScalingPolicy,
							NamespaceCapabilityHostVolumeRead,
						},
					},
				},
			},
		},
		{
			`{
	"namespace": {
		"default": {"policy": "read"},
		"other": {"policy": "write"},
		"secret": {"capabilities": ["deny","read-logs"]},
		"autoscaler": {"policy": "scale"}
	},
	"host_volume": {
		"production-tls-*": {"capabilities": ["mount-readonly"]},
		"staging-tls-*": {"policy": "write"}
	},
	"node_pool": {
		"prod": {"capabilities": ["read"]},
		"dev": {"policy": "write"}
	},
	"agent": {"policy": "read"},
	"node": {"policy": "write"},
	"operator": {"policy": "deny"},
	"quota": {"policy": "read"}
}`,
			"",
			&Policy{
				Namespaces: []*NamespacePolicy{
					{
						Name:   "autoscaler",
						Policy: PolicyScale,
						Capabilities: []string{
							NamespaceCapabilityListScalingPolicies,
							NamespaceCapabilityReadScalingPolicy,
							NamespaceCapabilityReadJobScaling,
							NamespaceCapabilityScaleJob,
						},
					},
					{
						Name:   "default",
						Policy: PolicyRead,
						Capabilities: []string{
							NamespaceCapabilityListJobs,
							NamespaceCapabilityReadJob,
							NamespaceCapabilityReadJobScaling,
							NamespaceCapabilityListScalingPolicies,
							NamespaceCapabilityReadScalingPolicy,
							NamespaceCapabilityHostVolumeRead,
						},
					},
					{
						Name:   "other",
						Policy: PolicyWrite,
						Capabilities: []string{
							NamespaceCapabilityListJobs,
							NamespaceCapabilityReadJob,
							NamespaceCapabilityReadJobScaling,
							NamespaceCapabilityListScalingPolicies,
							NamespaceCapabilityReadScalingPolicy,
							NamespaceCapabilityHostVolumeRead,
							NamespaceCapabilityScaleJob,
							NamespaceCapabilitySubmitJob,
							NamespaceCapabilityDispatchJob,
							NamespaceCapabilityReadLogs,
							NamespaceCapabilityReadFS,
							NamespaceCapabilityAllocExec,
							NamespaceCapabilityAllocLifecycle,
							NamespaceCapabilitySubmitRecommendation,
							NamespaceCapabilityHostVolumeCreate,
							NamespaceCapabilityHostVolumeDelete,
						},
					},
					{
						Name: "secret",
						Capabilities: []string{
							NamespaceCapabilityDeny,
							NamespaceCapabilityReadLogs,
						},
					},
				},
				HostVolumes: []*HostVolumePolicy{
					{
						Name:         "production-tls-*",
						Capabilities: []string{"mount-readonly"},
					},
					{
						Name:   "staging-tls-*",
						Policy: "write",
						Capabilities: []string{
							"mount-readonly",
							"mount-readwrite",
						},
					},
				},
				NodePools: []*NodePoolPolicy{
					{
						Name:         "dev",
						Policy:       "write",
						Capabilities: []string{"delete", "read", "write"},
					},
					{
						Name:         "prod",
						Capabilities: []string{"read"},
					},
				},
				Agent: &AgentPolicy{
					Policy: PolicyRead,
				},
				Node: &NodePolicy{
					Policy: PolicyWrite,
				},
				Operator: &OperatorPolicy{
					Policy: PolicyDeny,
				},
				Quota: &QuotaPolicy{
					Policy: PolicyRead,
				},
			},
		},
		{
			`{"namespace": [{"default": {"policy": "read"}}]}`,
			"namespace: a JSON object is required",
			nil,
		},
		{
			`{
	"namespace": {
		"default": {"policy": "foo"}
	}
}`,
			"Invalid namespace policy",
			nil,
		},
		{
			`{"namespace": {"policy": "read"}}`,
			`namespace["policy"]: a JSON object is required`,
			nil,
		},
		{
			`{"namespace": {"": {"policy": "read"}}}`,
			"Invalid namespace name",
			nil,
		},
		{
			`{
	"namespace": {
		"dev": {
			"policy": "read",
			"variables": {
				"path": {
					"nomad/jobs/example": {"capabilities": ["read"]}
				}
			}
		}
	}
}`,
			`namespace["dev"].variables: unknown key`,
			nil,
		},
		{
			`{"namespace": {"default": {"policy": "read"}, "default": {"policy": "write"}}}`,
			`namespace: the key "default" occurs more than one time`,
			nil,
		},
		{
			`{
	"namespace": {
		"default": {"capabilities": ["deny","foo"]}
	}
}`,
			"Invalid namespace capability",
			nil,
		},
		{
			`namespace {}`,
			"policy: invalid character",
			nil,
		},
		{
			`{"namespace": null}`,
			"namespace: a JSON object is required",
			nil,
		},
		{
			`{"Namespace": {"default": {"policy": "read"}}}`,
			`policy: unknown key "Namespace"`,
			nil,
		},
		{
			`{"agent": {"policy": "read"}} {}`,
			"policy: the text has more than one JSON value",
			nil,
		},
		{
			`{"agent": {"policy": "read", "capabilities": ["read"]}}`,
			"agent.capabilities: unknown key",
			nil,
		},
		{
			`{
	"agent": {"policy": "foo"}
}`,
			"Invalid agent policy",
			nil,
		},
		{
			`{
	"node": {"policy": "foo"}
}`,
			"Invalid node policy",
			nil,
		},
		{
			`{
	"operator": {"policy": "foo"}
}`,
			"Invalid operator policy",
			nil,
		},
		{
			`{
	"quota": {"policy": "foo"}
}`,
			"Invalid quota policy",
			nil,
		},
		{
			`
			{
				"Name": "my-policy",
				"Description": "This is a great policy",
				"Rules": "anything"
			}
			`,
			`policy: unknown key "Description"`,
			nil,
		},
		{
			`{
	"namespace": {
		"has a space": {"policy": "read"}
	}
}`,
			"Invalid namespace name",
			nil,
		},
		{
			`{
	"namespace": {
		"default": {"capabilities": ["sentinel-override"]}
	}
}`,
			"",
			&Policy{
				Namespaces: []*NamespacePolicy{
					{
						Name:   "default",
						Policy: "",
						Capabilities: []string{
							NamespaceCapabilitySentinelOverride,
						},
					},
				},
			},
		},
		{
			`{
	"node_pool": {
		"pool-read-only": {"policy": "read"},
		"pool-read-write": {"policy": "write"},
		"pool-read-upsert": {"policy": "read", "capabilities": ["write"]},
		"pool-multiple-capabilities": {"policy": "read", "capabilities": ["write","delete"]},
		"pool-deny-policy": {"policy": "deny", "capabilities": ["write"]},
		"pool-deny-capability": {"capabilities": ["deny","read"]},
		"pool-*": {"policy": "read"}
	}
}`,
			"",
			&Policy{
				NodePools: []*NodePoolPolicy{
					{
						Name:   "pool-*",
						Policy: PolicyRead,
						Capabilities: []string{
							NodePoolCapabilityRead,
						},
					},
					{
						Name:   "pool-deny-capability",
						Policy: "",
						Capabilities: []string{
							NodePoolCapabilityDeny,
							NodePoolCapabilityRead,
						},
					},
					{
						Name:   "pool-deny-policy",
						Policy: PolicyDeny,
						Capabilities: []string{
							NodePoolCapabilityWrite,
							NodePoolCapabilityDeny,
						},
					},
					{
						Name:   "pool-multiple-capabilities",
						Policy: PolicyRead,
						Capabilities: []string{
							NodePoolCapabilityWrite,
							NodePoolCapabilityDelete,
							NodePoolCapabilityRead,
						},
					},
					{
						Name:   "pool-read-only",
						Policy: PolicyRead,
						Capabilities: []string{
							NodePoolCapabilityRead,
						},
					},
					{
						Name:   "pool-read-upsert",
						Policy: PolicyRead,
						Capabilities: []string{
							NodePoolCapabilityWrite,
							NodePoolCapabilityRead,
						},
					},
					{
						Name:   "pool-read-write",
						Policy: PolicyWrite,
						Capabilities: []string{
							NodePoolCapabilityDelete,
							NodePoolCapabilityRead,
							NodePoolCapabilityWrite,
						},
					},
				},
			},
		},
		{
			`{"node_pool": {"": {}}}`,
			"Invalid node pool name",
			nil,
		},
		{
			`{"node_pool": {"pool%": {}}}`,
			"Invalid node pool name",
			nil,
		},
		{
			`{
	"node_pool": {
		"my-pool": {"capabilities": ["read","invalid"]}
	}
}`,
			"Invalid node pool capability",
			nil,
		},
		{
			`{"node_pool": {"policy": "read"}}`,
			`node_pool["policy"]: a JSON object is required`,
			nil,
		},
		{
			`{"node_pool": {"": {"policy": "read"}}}`,
			"Invalid node pool name",
			nil,
		},
		{
			`{
	"host_volume": {
		"production-tls-*": {"capabilities": ["mount-readonly"]}
	}
}`,
			"",
			&Policy{
				HostVolumes: []*HostVolumePolicy{
					{
						Name:   "production-tls-*",
						Policy: "",
						Capabilities: []string{
							HostVolumeCapabilityMountReadOnly,
						},
					},
				},
			},
		},
		{
			`{
	"host_volume": {
		"production-tls-*": {"capabilities": ["mount-readwrite"]}
	}
}`,
			"",
			&Policy{
				HostVolumes: []*HostVolumePolicy{
					{
						Name:   "production-tls-*",
						Policy: "",
						Capabilities: []string{
							HostVolumeCapabilityMountReadWrite,
						},
					},
				},
			},
		},
		{
			`{
	"host_volume": {
		"volume has a space": {"capabilities": ["mount-readwrite"]}
	}
}`,
			"Invalid host volume name",
			nil,
		},
		{
			`{"host_volume": {"policy": "read"}}`,
			`host_volume["policy"]: a JSON object is required`,
			nil,
		},
		{
			`{"host_volume": {"": {"policy": "read"}}}`,
			"Invalid host volume name",
			nil,
		},
		{
			`{
	"plugin": {"policy": "read"}
}`,
			`policy: unknown key "plugin"`,
			nil,
		},
		{
			`{"plugin": {"policy": "read"}}`,
			`policy: unknown key "plugin"`,
			nil,
		},
		{
			`{
	"namespace": {
		"default": {"capabilities": ["csi-mount-volume"]}
	}
}`,
			"Invalid namespace capability",
			nil,
		},
	}

	for idx, tc := range tcases {
		t.Run(fmt.Sprintf("%d", idx), func(t *testing.T) {
			p, err := Parse(tc.Raw)
			if err != nil {
				if tc.ErrStr == "" {
					t.Fatalf("Unexpected err: %v", err)
				}
				if !strings.Contains(err.Error(), tc.ErrStr) {
					t.Fatalf("Unexpected err: %v", err)
				}
				return
			}
			if err == nil && tc.ErrStr != "" {
				t.Fatalf("Missing expected err")
			}
			tc.Expect.Raw = tc.Raw
			assert.EqualValues(t, tc.Expect, p)
		})
	}
}

func TestParse_BadInput(t *testing.T) {
	ci.Parallel(t)

	inputs := []string{
		`namespace "\500" {}`,
	}

	for i, c := range inputs {
		t.Run(fmt.Sprintf("%d: %v", i, c), func(t *testing.T) {
			_, err := Parse(c)
			assert.Error(t, err)
		})
	}
}
