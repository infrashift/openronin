// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

import "time"

AdvertiseAddrs: {
	HTTP: "host.example.com"
	RPC:  "host.example.com"
	Serf: "host.example.com"
}
Consul: {
	Token:          "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	ServerAutoJoin: false
	ClientAutoJoin: false
}
Vault: Enabled:                true
Autopilot: CleanupDeadServers: true
Audit: {
	Enabled: true
	Sinks: [
		{
			Name:              "file"
			DeliveryGuarantee: "enforced"
			Type:              "file"
			Format:            "json"
			Path:              "/opt/nomad/audit.log"
			RotateDuration:    24 * time.Hour
			RotateBytes:       100
			RotateMaxFiles:    10
		},
	]
	Filters: [
		{
			Name:       "default"
			Type:       "HTTPEvent"
			Endpoints:  ["/v1/metrics"]
			Stages:     ["*"]
			Operations: ["*"]
		},
	]
}
