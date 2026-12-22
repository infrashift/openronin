// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package structs

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/stretchr/testify/require"
)

func TestJob_GatewayConfigEntries(t *testing.T) {
	ci.Parallel(t)

	ingress := &ConsulConnect{
		Gateway: &ConsulGateway{
			Ingress: new(ConsulIngressConfigEntry),
		},
	}

	terminating := &ConsulConnect{
		Gateway: &ConsulGateway{
			Terminating: new(ConsulTerminatingConfigEntry),
		},
	}

	j := &Job{
		TaskGroups: []*TaskGroup{{
			Name: "group1",
			Miso: nil,
			Services: []*Service{{
				Name:    "group1-service1",
				Connect: ingress,
			}, {
				Name:    "group1-service2",
				Connect: nil,
			}, {
				Name:    "group1-service3",
				Connect: terminating,
			}},
		}, {
			Name: "group2",
			Miso: nil,
			Services: []*Service{{
				Name:    "group2-service1",
				Connect: ingress,
			}},
		}, {
			Name: "group3",
			Miso: &Miso{Namespace: "apple"},
			Services: []*Service{{
				Name:    "group3-service1",
				Connect: ingress,
			}},
		}, {
			Name: "group4",
			Miso: &Miso{Namespace: "apple"},
			Services: []*Service{{
				Name:    "group4-service1",
				Connect: ingress,
			}, {
				Name:    "group4-service2",
				Connect: terminating,
			}},
		}, {
			Name: "group5",
			Miso: &Miso{Namespace: "banana"},
			Services: []*Service{{
				Name:    "group5-service1",
				Connect: ingress,
			}},
		}},
	}

	ig, tg := ingress.Gateway.Ingress, terminating.Gateway.Terminating
	exp := []*GatewayConfigEntry{
		// The groups without a namespace.
		{Group: "group1", Service: "group1-service1", Ingress: ig},
		{Group: "group1", Service: "group1-service3", Terminating: tg},
		{Group: "group2", Service: "group2-service1", Ingress: ig},
		{Group: "group3", Namespace: "apple", Service: "group3-service1", Ingress: ig},
		{Group: "group4", Namespace: "apple", Service: "group4-service1", Ingress: ig},
		{Group: "group4", Namespace: "apple", Service: "group4-service2", Terminating: tg},
		{Group: "group5", Namespace: "banana", Service: "group5-service1", Ingress: ig},
	}

	entries := j.GatewayConfigEntries()
	require.Equal(t, exp, entries)
	require.Equal(t, GatewayKindIngress, entries[0].Kind())
	require.Equal(t, GatewayKindTerminating, entries[1].Kind())
	require.Empty(t, (&Job{}).GatewayConfigEntries())
}
