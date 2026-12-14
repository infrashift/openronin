// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

import "time"

Region:      "foobar"
Datacenter:  "dc2"
NodeName:    "my-web"
DataDir:     "/tmp/nomad"
LogLevel:    "ERR"
LogJson:     true
LogFile:     "/var/log/nomad.log"
BindAddr:    "192.168.0.1"
EnableDebug: true
Ports: {
	HTTP: 1234
	RPC:  2345
	Serf: 3456
}
Addresses: {
	HTTP: "127.0.0.1"
	RPC:  "127.0.0.2"
	Serf: "127.0.0.3"
}
AdvertiseAddrs: {
	RPC:  "127.0.0.3"
	Serf: "127.0.0.4"
}
Client: {
	Enabled:   true
	StateDir:  "/tmp/client-state"
	AllocDir:  "/tmp/alloc"
	Servers:   ["a.b.c:80", "127.0.0.1:1234"]
	NodeClass: "linux-medium-64bit"
	Options: {
		baz: "zip"
		foo: "bar"
	}
	Meta: {
		baz: "zip"
		foo: "bar"
	}
	ChrootEnv: {
		"/opt/myapp/bin": "/bin"
		"/opt/myapp/etc": "/etc"
	}
	NetworkInterface: "eth0"
	NetworkSpeed:     100
	CpuCompute:       4444
	MaxKillTimeout:   "10s"
	ClientMaxPort:    2000
	ClientMinPort:    1000
	Reserved: {
		CPU:           10
		MemoryMB:      10
		DiskMB:        10
		ReservedPorts: "1,100,10-12"
	}
	GCInterval:            6 * time.Second
	GCParallelDestroys:    6
	GCDiskUsageThreshold:  82
	GCInodeUsageThreshold: 91
	GCMaxAllocs:           50
	NoHostUUID:            false
	DisableRemoteExec:     true
	ServerJoin: {
		RetryJoin:        ["1.1.1.1", "2.2.2.2"]
		RetryMaxAttempts: 3
		RetryInterval:    15 * time.Second
	}
	HostVolumes: [
		{
			Name: "tmp"
			Path: "/tmp"
		},
	]
	CNIPath:             "/tmp/cni_path"
	BridgeNetworkName:   "custom_bridge_name"
	BridgeNetworkSubnet: "custom_bridge_subnet"
}
Server: {
	Enabled:                true
	AuthoritativeRegion:    "foobar"
	BootstrapExpect:        5
	DataDir:                "/tmp/data"
	RaftProtocol:           3
	RaftMultiplier:         4
	NumSchedulers:          2
	EnabledSchedulers:      ["test"]
	NodeGCThreshold:        "12h"
	JobGCInterval:          "3m"
	JobGCThreshold:         "12h"
	EvalGCThreshold:        "12h"
	DeploymentGCThreshold:  "12h"
	ACLTokenGCThreshold:    "12h"
	HeartbeatGrace:         30 * time.Second
	MinHeartbeatTTL:        33 * time.Second
	MaxHeartbeatsPerSecond: 11
	FailoverHeartbeatTTL:   330 * time.Second
	RejoinAfterLeave:       true
	NonVotingServer:        true
	RedundancyZone:         "foo"
	UpgradeVersion:         "0.8.0"
	EncryptKey:             "abc"
	ServerJoin: {
		RetryJoin:        ["1.1.1.1", "2.2.2.2"]
		RetryMaxAttempts: 3
		RetryInterval:    15 * time.Second
	}
	DefaultSchedulerConfig: {
		SchedulerAlgorithm: "spread"
		PreemptionConfig: {
			SystemSchedulerEnabled:  true
			BatchSchedulerEnabled:   true
			ServiceSchedulerEnabled: true
		}
	}
	PlanRejectionTracker: {
		Enabled:       true
		NodeThreshold: 100
		NodeWindow:    41 * time.Minute
	}
	EnableEventBroker:  false
	EventBufferSize:    200
	JobDefaultPriority: 100
	JobMaxPriority:     200
}
ACL: {
	Enabled:               true
	TokenTTL:              1 * time.Minute
	PolicyTTL:             1 * time.Minute
	RoleTTL:               1 * time.Minute
	ReplicationToken:      "foobar"
	TokenMinExpirationTTL: 1 * time.Hour
	TokenMaxExpirationTTL: 100 * time.Hour
}
Telemetry: {
	StatsiteAddr:             "127.0.0.1:1234"
	StatsdAddr:               "127.0.0.1:2345"
	PrometheusMetrics:        true
	DisableHostname:          true
	CollectionInterval:       "3s"
	PublishAllocationMetrics: true
	PublishNodeMetrics:       true
}
LeaveOnInt:     true
LeaveOnTerm:    true
EnableSyslog:   true
SyslogFacility: "LOCAL1"
Consul: {
	ServerServiceName:    "nomad"
	ServerHTTPCheckName:  "nomad-server-http-health-check"
	ServerSerfCheckName:  "nomad-server-serf-health-check"
	ServerRPCCheckName:   "nomad-server-rpc-health-check"
	ClientServiceName:    "nomad-client"
	ClientHTTPCheckName:  "nomad-client-http-health-check"
	AutoAdvertise:        true
	ChecksUseAdvertise:   true
	Addr:                 "127.0.0.1:9500"
	Timeout:              5 * time.Second
	Token:                "token1"
	AllowUnauthenticated: true
	Auth:                 "username:pass"
	EnableSSL:            true
	VerifySSL:            true
	CAFile:               "/path/to/ca/file"
	CertFile:             "/path/to/cert/file"
	KeyFile:              "/path/to/key/file"
	ServerAutoJoin:       true
	ClientAutoJoin:       true
}
Vault: {
	Enabled:              false
	Token:                "12345"
	Role:                 "test_role"
	AllowUnauthenticated: true
	TaskTokenTTL:         "1s"
	Addr:                 "127.0.0.1:9500"
	TLSCaFile:            "/path/to/ca/file"
	TLSCaPath:            "/path/to/ca"
	TLSCertFile:          "/path/to/cert/file"
	TLSKeyFile:           "/path/to/key/file"
	TLSSkipVerify:        true
	TLSServerName:        "foobar"
}
TLSConfig: {
	EnableHTTP:                  true
	EnableRPC:                   true
	VerifyServerHostname:        true
	CAFile:                      "foo"
	CertFile:                    "bar"
	KeyFile:                     "pipe"
	RPCUpgradeMode:              true
	VerifyHTTPSClient:           true
	TLSCipherSuites:             "TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256"
	TLSMinVersion:               "tls12"
	TLSPreferServerCipherSuites: true
}
HTTPAPIResponseHeaders: "Access-Control-Allow-Origin": "*"
Autopilot: {
	CleanupDeadServers:      true
	ServerStabilizationTime: 23057 * time.Second
	LastContactThreshold:    12705 * time.Second
	MaxTrailingLogs:         17849
	MinQuorum:               3
	EnableRedundancyZones:   true
	DisableUpgradeMigration: true
	EnableCustomUpgrades:    true
}
Plugins: [
	{
		Name: "docker"
		Args: ["foo", "bar"]
		Config: {
			foo: "bar"
			nested: bam: 2
		}
	},
	{
		Name: "exec"
		Config: foo: true
	},
]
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
