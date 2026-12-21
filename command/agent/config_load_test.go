// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/pointer"
	"github.com/infrashift/openronin/internal/cueconfig"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/nomad/structs/config"
	"github.com/shoenig/test/must"
)

var basicConfig = &Config{
	Region:      "foobar",
	Datacenter:  "dc2",
	NodeName:    "my-web",
	DataDir:     "/tmp/nomad",
	LogFile:     "/var/log/nomad.log",
	LogLevel:    "ERR",
	LogJson:     true,
	BindAddr:    "192.168.0.1",
	EnableDebug: true,
	Ports: &Ports{
		HTTP: 1234,
		RPC:  2345,
		Serf: 3456,
	},
	Addresses: &Addresses{
		HTTP: "127.0.0.1",
		RPC:  "127.0.0.2",
		Serf: "127.0.0.3",
	},
	AdvertiseAddrs: &AdvertiseAddrs{
		RPC:  "127.0.0.3",
		Serf: "127.0.0.4",
	},
	Client: &ClientConfig{
		Enabled:   true,
		StateDir:  "/tmp/client-state",
		AllocDir:  "/tmp/alloc",
		Servers:   []string{"a.b.c:80", "127.0.0.1:1234"},
		NodeClass: "linux-medium-64bit",
		ServerJoin: &ServerJoin{
			RetryJoin:        []string{"1.1.1.1", "2.2.2.2"},
			RetryInterval:    time.Duration(15) * time.Second,
			RetryMaxAttempts: 3,
		},
		Meta: map[string]string{
			"foo": "bar",
			"baz": "zip",
		},
		Options: map[string]string{
			"foo": "bar",
			"baz": "zip",
		},
		ChrootEnv: map[string]string{
			"/opt/myapp/etc": "/etc",
			"/opt/myapp/bin": "/bin",
		},
		NetworkInterface: "eth0",
		NetworkSpeed:     100,
		CpuCompute:       4444,
		MemoryMB:         0,
		MaxKillTimeout:   "10s",
		ClientMinPort:    1000,
		ClientMaxPort:    2000,
		Reserved: &Resources{
			CPU:           10,
			MemoryMB:      10,
			DiskMB:        10,
			ReservedPorts: "1,100,10-12",
		},
		GCInterval:            6 * time.Second,
		GCParallelDestroys:    6,
		GCDiskUsageThreshold:  82,
		GCInodeUsageThreshold: 91,
		GCMaxAllocs:           50,
		NoHostUUID:            pointer.Of(false),
		DisableRemoteExec:     true,
		HostVolumes: []*structs.ClientHostVolumeConfig{
			{Name: "tmp", Path: "/tmp"},
		},
		CNIPath:             "/tmp/cni_path",
		BridgeNetworkName:   "custom_bridge_name",
		BridgeNetworkSubnet: "custom_bridge_subnet",
	},
	Server: &ServerConfig{
		Enabled:                true,
		AuthoritativeRegion:    "foobar",
		BootstrapExpect:        5,
		DataDir:                "/tmp/data",
		RaftProtocol:           3,
		RaftMultiplier:         pointer.Of(4),
		NumSchedulers:          pointer.Of(2),
		EnabledSchedulers:      []string{"test"},
		NodeGCThreshold:        "12h",
		EvalGCThreshold:        "12h",
		JobGCInterval:          "3m",
		JobGCThreshold:         "12h",
		DeploymentGCThreshold:  "12h",
		ACLTokenGCThreshold:    "12h",
		HeartbeatGrace:         30 * time.Second,
		MinHeartbeatTTL:        33 * time.Second,
		MaxHeartbeatsPerSecond: 11.0,
		FailoverHeartbeatTTL:   330 * time.Second,
		RejoinAfterLeave:       true,
		NonVotingServer:        true,
		EncryptKey:             "abc",
		EnableEventBroker:      pointer.Of(false),
		EventBufferSize:        pointer.Of(200),
		PlanRejectionTracker: &PlanRejectionTracker{
			Enabled:       pointer.Of(true),
			NodeThreshold: 100,
			NodeWindow:    41 * time.Minute,
		},
		ServerJoin: &ServerJoin{
			RetryJoin:        []string{"1.1.1.1", "2.2.2.2"},
			RetryInterval:    time.Duration(15) * time.Second,
			RetryMaxAttempts: 3,
		},
		DefaultSchedulerConfig: &structs.SchedulerConfiguration{
			SchedulerAlgorithm: "spread",
			PreemptionConfig: structs.PreemptionConfig{
				SystemSchedulerEnabled:  true,
				BatchSchedulerEnabled:   true,
				ServiceSchedulerEnabled: true,
			},
		},
		JobDefaultPriority: pointer.Of(100),
		JobMaxPriority:     pointer.Of(200),
	},
	ACL: &ACLConfig{
		Enabled:               true,
		TokenTTL:              60 * time.Second,
		PolicyTTL:             60 * time.Second,
		RoleTTL:               60 * time.Second,
		TokenMinExpirationTTL: 1 * time.Hour,
		TokenMaxExpirationTTL: 100 * time.Hour,
		ReplicationToken:      "foobar",
	},
	Audit: &config.AuditConfig{
		Enabled: pointer.Of(true),
		Sinks: []*config.AuditSink{
			{
				DeliveryGuarantee: "enforced",
				Name:              "file",
				Type:              "file",
				Format:            "json",
				Path:              "/opt/nomad/audit.log",
				RotateDuration:    24 * time.Hour,
				RotateBytes:       100,
				RotateMaxFiles:    10,
			},
		},
		Filters: []*config.AuditFilter{
			{
				Name:       "default",
				Type:       "HTTPEvent",
				Endpoints:  []string{"/v1/metrics"},
				Stages:     []string{"*"},
				Operations: []string{"*"},
			},
		},
	},
	Telemetry: &Telemetry{
		StatsiteAddr:             "127.0.0.1:1234",
		StatsdAddr:               "127.0.0.1:2345",
		PrometheusMetrics:        true,
		DisableHostname:          true,
		UseNodeName:              false,
		CollectionInterval:       "3s",
		collectionInterval:       3 * time.Second,
		PublishAllocationMetrics: true,
		PublishNodeMetrics:       true,
	},
	LeaveOnInt:     true,
	LeaveOnTerm:    true,
	EnableSyslog:   true,
	SyslogFacility: "LOCAL1",
	Miso: &config.ConsulConfig{
		ServerServiceName:    "nomad",
		ServerHTTPCheckName:  "nomad-server-http-health-check",
		ServerSerfCheckName:  "nomad-server-serf-health-check",
		ServerRPCCheckName:   "nomad-server-rpc-health-check",
		ClientServiceName:    "nomad-client",
		ClientHTTPCheckName:  "nomad-client-http-health-check",
		Addr:                 "127.0.0.1:9500",
		AllowUnauthenticated: &trueValue,
		Token:                "token1",
		Auth:                 "username:pass",
		EnableSSL:            &trueValue,
		VerifySSL:            &trueValue,
		CAFile:               "/path/to/ca/file",
		CertFile:             "/path/to/cert/file",
		KeyFile:              "/path/to/key/file",
		ServerAutoJoin:       &trueValue,
		ClientAutoJoin:       &trueValue,
		AutoAdvertise:        &trueValue,
		ChecksUseAdvertise:   &trueValue,
		Timeout:              5 * time.Second,
	},
	Vault: &config.VaultConfig{
		Addr:                "127.0.0.1:9500",
		ConnectionRetryIntv: config.DefaultVaultConnectRetryIntv,
		Enabled:             &falseValue,
		TLSCaFile:           "/path/to/ca/file",
		TLSCaPath:           "/path/to/ca",
		TLSCertFile:         "/path/to/cert/file",
		TLSKeyFile:          "/path/to/key/file",
		TLSServerName:       "foobar",
		TLSSkipVerify:       &trueValue,
	},
	TLSConfig: &config.TLSConfig{
		EnableHTTP:                  true,
		EnableRPC:                   true,
		VerifyServerHostname:        true,
		CAFile:                      "foo",
		CertFile:                    "bar",
		KeyFile:                     "pipe",
		RPCUpgradeMode:              true,
		VerifyHTTPSClient:           true,
		TLSPreferServerCipherSuites: true,
		TLSCipherSuites:             "TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256",
		TLSMinVersion:               "tls12",
	},
	HTTPAPIResponseHeaders: map[string]string{
		"Access-Control-Allow-Origin": "*",
	},
	Autopilot: &config.AutopilotConfig{
		CleanupDeadServers:      &trueValue,
		ServerStabilizationTime: 23057 * time.Second,
		LastContactThreshold:    12705 * time.Second,
		MaxTrailingLogs:         17849,
		MinQuorum:               3,
	},
	Plugins: []*config.PluginConfig{
		{
			Name: "docker",
			Args: []string{"foo", "bar"},
			Config: map[string]interface{}{
				"foo": "bar",
				"nested": map[string]interface{}{
					"bam": float64(2),
				},
			},
		},
		{
			Name: "exec",
			Config: map[string]interface{}{
				"foo": true,
			},
		},
	},
}

var pluginConfig = &Config{
	Region:         "",
	Datacenter:     "",
	NodeName:       "",
	DataDir:        "",
	LogLevel:       "",
	BindAddr:       "",
	EnableDebug:    false,
	Ports:          nil,
	Addresses:      nil,
	AdvertiseAddrs: nil,
	Client: &ClientConfig{
		Enabled:               false,
		StateDir:              "",
		AllocDir:              "",
		Servers:               nil,
		NodeClass:             "",
		Meta:                  nil,
		Options:               nil,
		ChrootEnv:             nil,
		NetworkInterface:      "",
		NetworkSpeed:          0,
		CpuCompute:            0,
		MemoryMB:              5555,
		MaxKillTimeout:        "",
		ClientMinPort:         0,
		ClientMaxPort:         0,
		Reserved:              nil,
		GCInterval:            0,
		GCParallelDestroys:    0,
		GCDiskUsageThreshold:  0,
		GCInodeUsageThreshold: 0,
		GCMaxAllocs:           0,
		NoHostUUID:            nil,
	},
	Server:         nil,
	ACL:            nil,
	Telemetry:      nil,
	LeaveOnInt:     false,
	LeaveOnTerm:    false,
	EnableSyslog:   false,
	SyslogFacility: "",
	Miso:           nil,
	Vault:          nil,
	TLSConfig:      nil,
	Plugins: []*config.PluginConfig{
		{
			Name: "docker",
			Config: map[string]interface{}{
				"allow_privileged": true,
			},
		},
		{
			Name: "raw_exec",
			Config: map[string]interface{}{
				"enabled": true,
			},
		},
	},
}

var sample0 = &Config{
	Region:     "global",
	Datacenter: "dc1",
	DataDir:    "/opt/data/nomad/data",
	LogLevel:   "INFO",
	BindAddr:   "0.0.0.0",
	AdvertiseAddrs: &AdvertiseAddrs{
		HTTP: "host.example.com",
		RPC:  "host.example.com",
		Serf: "host.example.com",
	},

	Server: &ServerConfig{
		Enabled:         true,
		BootstrapExpect: 3,
		EncryptKey:      "sHck3WL6cxuhuY7Mso9BHA==",
		ServerJoin:      &ServerJoin{RetryJoin: []string{"10.0.0.101", "10.0.0.102", "10.0.0.103"}},
		PlanRejectionTracker: &PlanRejectionTracker{
			NodeThreshold: 100,
			NodeWindow:    31 * time.Minute,
		},
	},
	ACL: &ACLConfig{
		Enabled: true,
	},
	Audit: &config.AuditConfig{
		Enabled: pointer.Of(true),
		Sinks: []*config.AuditSink{
			{
				DeliveryGuarantee: "enforced",
				Name:              "file",
				Type:              "file",
				Format:            "json",
				Path:              "/opt/nomad/audit.log",
				RotateDuration:    24 * time.Hour,
				RotateBytes:       100,
				RotateMaxFiles:    10,
			},
		},
		Filters: []*config.AuditFilter{
			{
				Name:       "default",
				Type:       "HTTPEvent",
				Endpoints:  []string{"/v1/metrics"},
				Stages:     []string{"*"},
				Operations: []string{"*"},
			},
		},
	},
	Telemetry: &Telemetry{
		PrometheusMetrics:        true,
		DisableHostname:          true,
		CollectionInterval:       "60s",
		collectionInterval:       60 * time.Second,
		PublishAllocationMetrics: true,
		PublishNodeMetrics:       true,
	},
	LeaveOnInt:     true,
	LeaveOnTerm:    true,
	EnableSyslog:   true,
	SyslogFacility: "LOCAL0",
	Miso: &config.ConsulConfig{
		Token:          "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
		ServerAutoJoin: pointer.Of(false),
		ClientAutoJoin: pointer.Of(false),
	},
	Vault: &config.VaultConfig{
		Enabled:     pointer.Of(true),
		JWTAuthPath: "jwt-cluster",
		Addr:        "http://host.example.com:8200",
	},
	TLSConfig: &config.TLSConfig{
		EnableHTTP:           true,
		EnableRPC:            true,
		VerifyServerHostname: true,
		CAFile:               "/opt/data/nomad/certs/nomad-ca.pem",
		CertFile:             "/opt/data/nomad/certs/server.pem",
		KeyFile:              "/opt/data/nomad/certs/server-key.pem",
	},
	Autopilot: &config.AutopilotConfig{
		CleanupDeadServers: pointer.Of(true),
	},
}

var sample1 = &Config{
	Region:     "global",
	Datacenter: "dc1",
	DataDir:    "/opt/data/nomad/data",
	LogLevel:   "INFO",
	BindAddr:   "0.0.0.0",
	AdvertiseAddrs: &AdvertiseAddrs{
		HTTP: "host.example.com",
		RPC:  "host.example.com",
		Serf: "host.example.com",
	},

	Server: &ServerConfig{
		Enabled:         true,
		BootstrapExpect: 3,
		EncryptKey:      "sHck3WL6cxuhuY7Mso9BHA==",
		ServerJoin:      &ServerJoin{RetryJoin: []string{"10.0.0.101", "10.0.0.102", "10.0.0.103"}},
		PlanRejectionTracker: &PlanRejectionTracker{
			NodeThreshold: 100,
			NodeWindow:    31 * time.Minute,
		},
	},
	ACL: &ACLConfig{
		Enabled: true,
	},
	Audit: &config.AuditConfig{
		Enabled: pointer.Of(true),
		Sinks: []*config.AuditSink{
			{
				Name:              "file",
				Type:              "file",
				DeliveryGuarantee: "enforced",
				Format:            "json",
				Path:              "/opt/nomad/audit.log",
				RotateDuration:    24 * time.Hour,
				RotateBytes:       100,
				RotateMaxFiles:    10,
			},
		},
		Filters: []*config.AuditFilter{
			{
				Name:       "default",
				Type:       "HTTPEvent",
				Endpoints:  []string{"/v1/metrics"},
				Stages:     []string{"*"},
				Operations: []string{"*"},
			},
		},
	},
	Telemetry: &Telemetry{
		PrometheusMetrics:        true,
		DisableHostname:          true,
		CollectionInterval:       "60s",
		collectionInterval:       60 * time.Second,
		PublishAllocationMetrics: true,
		PublishNodeMetrics:       true,
	},
	LeaveOnInt:     true,
	LeaveOnTerm:    true,
	EnableSyslog:   true,
	SyslogFacility: "LOCAL0",
	Miso: &config.ConsulConfig{
		EnableSSL:      pointer.Of(true),
		Token:          "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
		ServerAutoJoin: pointer.Of(false),
		ClientAutoJoin: pointer.Of(false),
	},
	Vault: &config.VaultConfig{
		Enabled:     pointer.Of(true),
		JWTAuthPath: "jwt-cluster",
		Addr:        "http://host.example.com:8200",
	},
	TLSConfig: &config.TLSConfig{
		EnableHTTP:           true,
		EnableRPC:            true,
		VerifyServerHostname: true,
		CAFile:               "/opt/data/nomad/certs/nomad-ca.pem",
		CertFile:             "/opt/data/nomad/certs/server.pem",
		KeyFile:              "/opt/data/nomad/certs/server-key.pem",
	},
	Autopilot: &config.AutopilotConfig{
		CleanupDeadServers: pointer.Of(true),
	},
}

// loadFiles loads the files into an empty configuration. With defaults, the
// configuration has the defaults of Consul, Vault and Autopilot. The
// expected configuration of basic.cue has them.
func loadFiles(t *testing.T, defaults bool, files ...string) *Config {
	t.Helper()
	base := &Config{}
	if defaults {
		base = &Config{
			Miso:      config.DefaultConsulConfig(),
			Vault:     config.DefaultVaultConfig(),
			Autopilot: config.DefaultAutopilotConfig(),
		}
	}
	c, err := LoadConfig(files, nil, base)
	must.NoError(t, err)
	if c.TLSConfig != nil {
		c.TLSConfig.KeyLoader = nil
	}
	c.Files = nil
	return c
}

// writeConfig writes a configuration file in a new directory and returns
// its path.
func writeConfig(t *testing.T, name, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	must.NoError(t, os.WriteFile(path, []byte(text), 0o600))
	return path
}

func TestLoadConfig_Files(t *testing.T) {
	ci.Parallel(t)

	cases := []struct {
		file     string
		defaults bool
		want     *Config
	}{
		{"basic.cue", true, basicConfig},
		{"plugin.cue", false, pluginConfig},
		{"sample0.json", false, sample0},
	}
	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			got := loadFiles(t, tc.defaults, filepath.Join("testdata", tc.file))
			must.Eq(t, tc.want, got)
		})
	}
}

// TestLoadConfig_JSON checks that the JSON text of a CUE file gives the same
// configuration as the CUE file.
func TestLoadConfig_JSON(t *testing.T) {
	ci.Parallel(t)

	src, err := os.ReadFile("testdata/basic.cue")
	must.NoError(t, err)
	data, err := cueconfig.JSON("basic.cue", []cueconfig.Text{{Name: "basic.cue", Data: string(src)}}, nil)
	must.NoError(t, err)
	path := writeConfig(t, "basic.json", string(data))
	must.Eq(t, basicConfig, loadFiles(t, true, path))
}

// TestLoadConfig_Defaults checks that a file value replaces a default, and
// that the other defaults stay.
func TestLoadConfig_Defaults(t *testing.T) {
	ci.Parallel(t)

	path := writeConfig(t, "a.cue", `
import "time"

DataDir: "/srv/ronin"
Client: {
	Enabled:    true
	GCInterval: 5 * time.Minute
	Options: "driver.raw_exec.enable": "1"
}
`)
	c, err := LoadConfig([]string{path}, nil, DefaultConfig())
	must.NoError(t, err)
	def := DefaultConfig()
	must.Eq(t, "/srv/ronin", c.DataDir)
	must.True(t, c.Client.Enabled)
	must.Eq(t, 5*time.Minute, c.Client.GCInterval)
	must.Eq(t, map[string]string{"driver.raw_exec.enable": "1"}, c.Client.Options)
	must.Eq(t, def.Region, c.Region)
	must.Eq(t, def.Ports, c.Ports)
	must.Eq(t, def.Client.GCMaxAllocs, c.Client.GCMaxAllocs)
	must.Eq(t, def.Client.TemplateConfig.FunctionDenylist, c.Client.TemplateConfig.FunctionDenylist)
	must.Eq(t, []string{path}, c.Files)
}

// TestLoadConfig_Conflict checks that two files cannot give different values
// to one field, in any order.
func TestLoadConfig_Conflict(t *testing.T) {
	ci.Parallel(t)

	a := writeConfig(t, "a.cue", `Region: "east"`)
	b := writeConfig(t, "b.cue", `Region: "west"`)
	same := writeConfig(t, "same.cue", `Region: "east"`)
	for _, paths := range [][]string{{a, b}, {b, a}} {
		_, err := LoadConfig(paths, nil, DefaultConfig())
		must.ErrorContains(t, err, "conflicting values")
		must.ErrorContains(t, err, "a.cue")
		must.ErrorContains(t, err, "b.cue")
	}
	c, err := LoadConfig([]string{a, same}, nil, DefaultConfig())
	must.NoError(t, err)
	must.Eq(t, "east", c.Region)
}

func TestLoadConfig_Tags(t *testing.T) {
	ci.Parallel(t)

	path := writeConfig(t, "tags.cue", `
NodeName: string @tag(node)
Client: {
	Enabled:  true
	NodePool: *"default" | string @tag(pool)
}
`)
	c, err := LoadConfig([]string{path}, []string{"node=n1", "pool=gpu"}, DefaultConfig())
	must.NoError(t, err)
	must.Eq(t, "n1", c.NodeName)
	must.Eq(t, "gpu", c.Client.NodePool)

	c, err = LoadConfig([]string{path}, []string{"node=n2"}, DefaultConfig())
	must.NoError(t, err)
	must.Eq(t, "default", c.Client.NodePool)

	_, err = LoadConfig([]string{path}, []string{"pool=gpu"}, DefaultConfig())
	must.ErrorContains(t, err, "NodeName")

	_, err = LoadConfig([]string{path}, []string{"node=n1", "region=x"}, DefaultConfig())
	must.ErrorContains(t, err, `the tag "region" is not declared`)

	_, err = LoadConfig(nil, []string{"node=n1"}, DefaultConfig())
	must.ErrorContains(t, err, "-t needs a configuration file")
}

func TestLoadConfig_Errors(t *testing.T) {
	ci.Parallel(t)

	cases := []struct {
		name string
		text string
		want string
	}{
		{"agent field", `Version: {Version: "9.9.9"}`, "the agent sets the field Version"},
		{"dev mode", `DevMode: true`, "the agent sets the field DevMode"},
		{"files", `Files: ["x"]`, "the agent sets the field Files"},
		{"null", `Client: null`, "Client is null"},
		{"hcl name", `data_dir: "/x"`, "data_dir"},
		{"lower case", `Client: enabled: true`, "enabled"},
		{"type", `Client: Meta: m: true`, "Meta"},
		{"duration", `Telemetry: CollectionInterval: "fast"`, "Telemetry.CollectionInterval"},
		{"syntax", `Client: {`, "CUE or JSON"},
		{"redundancy zone", `Server: RedundancyZone: "a"`, "RedundancyZone"},
		{"upgrade version", `Server: UpgradeVersion: "1"`, "UpgradeVersion"},
		{"redundancy zones", `Autopilot: EnableRedundancyZones: true`, "EnableRedundancyZones"},
		{"upgrade migration", `Autopilot: DisableUpgradeMigration: true`, "DisableUpgradeMigration"},
		{"custom upgrades", `Autopilot: EnableCustomUpgrades: true`, "EnableCustomUpgrades"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := writeConfig(t, "bad.cue", tc.text)
			_, err := LoadConfig([]string{path}, nil, DefaultConfig())
			must.ErrorContains(t, err, tc.want)
		})
	}
}

// TestLoadConfig_AllProblems checks that one error shows each problem of the
// files with its position.
func TestLoadConfig_AllProblems(t *testing.T) {
	ci.Parallel(t)

	a := writeConfig(t, "a.cue", "data_dir: \"/x\"\nClient: null\nPorts: HTTP: \"4646\"\nPlugins: [{Name: \"x\", Config: {a: null}}]\nRegion: \"eu\"\n")
	b := writeConfig(t, "b.cue", "DevMode: true\nServer: enabled: true\nRegion: \"us\"\n")
	_, err := LoadConfig([]string{a, b}, nil, DefaultConfig())
	for _, want := range []string{
		"7 problems:",
		a + `:1:1: unknown field "data_dir"; use "DataDir"`,
		a + ":2:1: Client is null; remove the field to use the default",
		a + ":3:8: Ports.HTTP must be an integer, not string",
		a + ":4:32: Plugins[0].Config.a is null",
		`Region: conflicting values "us" and "eu":`,
		b + ":1:1: the agent sets the field DevMode; a file cannot set it",
		b + `:2:9: unknown field "enabled"; use "Enabled"`,
	} {
		must.ErrorContains(t, err, want)
	}
}

// TestLoadConfig_Dir checks that a directory gives its .cue and .json files
// in name order. The order of the files has no effect.
func TestLoadConfig_Dir(t *testing.T) {
	ci.Parallel(t)

	files := []string{
		"testdata/sample1/sample0.json",
		"testdata/sample1/sample1.cue",
		"testdata/sample1/sample2.cue",
	}
	c, err := LoadConfig([]string{"testdata/sample1"}, nil, &Config{})
	must.NoError(t, err)
	must.Eq(t, files, c.Files)
	c.Files = nil
	must.Eq(t, sample1, c)

	for _, perm := range [][]string{
		{files[2], files[1], files[0]},
		{files[1], files[0], files[2]},
	} {
		got, perr := LoadConfig(perm, nil, &Config{})
		must.NoError(t, perr)
		must.Eq(t, perm, got.Files)
		got.Files = nil
		must.Eq(t, sample1, got)
	}

	// Other files, temporary files and directories are not read.
	dir := t.TempDir()
	must.NoError(t, os.WriteFile(filepath.Join(dir, "a.cue"), []byte(`Region: "r"`), 0o600))
	for _, name := range []string{"b.hcl", "c.cue~", ".#d.cue", "#e.cue#", "notes.txt"} {
		must.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(`not a config`), 0o600))
	}
	must.NoError(t, os.Mkdir(filepath.Join(dir, "sub.cue"), 0o700))
	c, err = LoadConfig([]string{dir}, nil, DefaultConfig())
	must.NoError(t, err)
	must.Eq(t, []string{filepath.Join(dir, "a.cue")}, c.Files)
	must.Eq(t, "r", c.Region)

	// An empty directory gives the base configuration.
	c, err = LoadConfig([]string{t.TempDir()}, nil, DefaultConfig())
	must.NoError(t, err)
	must.Eq(t, DefaultConfig().Region, c.Region)

	_, err = LoadConfig([]string{filepath.Join(dir, "missing.cue")}, nil, DefaultConfig())
	must.ErrorIs(t, err, os.ErrNotExist)
}

// TestLoadConfig_TokenFiles checks that the agent reads the tokens from their
// files, at each load (ADR-0021).
func TestLoadConfig_TokenFiles(t *testing.T) {
	ci.Parallel(t)

	dir := t.TempDir()
	consul := filepath.Join(dir, "miso-token")
	acl := filepath.Join(dir, "acl-token")
	must.NoError(t, os.WriteFile(consul, []byte("  miso-1\n"), 0o600))
	must.NoError(t, os.WriteFile(acl, []byte("acl-1\n"), 0o600))
	path := writeConfig(t, "agent.cue", `
Miso: TokenFile: "`+consul+`"
ACL: ReplicationTokenFile: "`+acl+`"
`)
	c, err := LoadConfig([]string{path}, nil, DefaultConfig())
	must.NoError(t, err)
	must.Eq(t, "miso-1", c.Miso.Token)
	must.Eq(t, "acl-1", c.ACL.ReplicationToken)

	// A reload reads the files again.
	must.NoError(t, os.WriteFile(consul, []byte("miso-2"), 0o600))
	c, err = LoadConfig([]string{path}, nil, DefaultConfig())
	must.NoError(t, err)
	must.Eq(t, "miso-2", c.Miso.Token)
	must.Eq(t, "<redacted>", c.Redacted().Miso.Token)
	must.Eq(t, consul, c.Redacted().Miso.TokenFile)

	empty := filepath.Join(dir, "empty")
	must.NoError(t, os.WriteFile(empty, []byte(" \n"), 0o600))
	cases := []struct {
		name, text, want string
	}{
		{"both", fmt.Sprintf("Miso: {Token: %q, TokenFile: %q}", "x", consul), "not both"},
		{"missing", fmt.Sprintf("Miso: TokenFile: %q", filepath.Join(dir, "none")), "Miso.TokenFile"},
		{"empty", fmt.Sprintf("ACL: ReplicationTokenFile: %q", empty), "is empty"},
		{"directory", fmt.Sprintf("Miso: TokenFile: %q", dir), "regular file"},
		{"removed", `Vault: Token: "x"`, "Token"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := LoadConfig([]string{writeConfig(t, "bad.cue", tc.text)}, nil, DefaultConfig())
			must.ErrorContains(t, err, tc.want)
		})
	}
}
