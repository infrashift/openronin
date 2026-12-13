// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package podman

import (
	"log/slog"

	caps "github.com/infrashift/openronin/drivers/shared/capabilities"
	"github.com/infrashift/openronin/helper/pluginutils/confdecode"
)

// newDefaultPluginConfig returns the plugin configuration with its defaults
// (ADR-0033).
func newDefaultPluginConfig() *PluginConfig {
	return &PluginConfig{
		AllowCaps:     caps.NomadDefaultNames(),
		DefaultUserNS: defaultUserNS,
		GC:            GCConfig{Container: true},
	}
}

// newDefaultTaskConfig returns the task configuration with its defaults
// (ADR-0033). The driver verifies TLS also when the task has no auth block.
func newDefaultTaskConfig() *TaskConfig {
	return &TaskConfig{
		Auth:             TaskAuthConfig{TLSVerify: true},
		ImagePullTimeout: "5m",
	}
}

// TaskAuthConfig is the tasks authentication configuration
// (there is also auth_soft_fail on the top level)
type TaskAuthConfig struct {
	Username  string `codec:"username"`
	Password  string `codec:"password"`
	TLSVerify bool   `codec:"tls_verify"`
}

// GCConfig is the driver GarbageCollection configuration
type GCConfig struct {
	Container bool `codec:"container"`
}

// LoggingConfig is the tasks logging configuration
type LoggingConfig struct {
	Driver  string               `codec:"driver"`
	Options confdecode.MapStrStr `codec:"options"`
}

// VolumeConfig is the drivers volume specific configuration
type VolumeConfig struct {
	Enabled      bool   `codec:"enabled"`
	SelinuxLabel string `codec:"selinuxlabel"`
}

type PluginAuthConfig struct {
	FileConfig string `codec:"config"`
	Helper     string `codec:"helper"`
}

// PluginConfig is the driver configuration set by the SetConfig RPC call
type PluginConfig struct {
	Auth                 PluginAuthConfig `codec:"auth"`
	Volumes              VolumeConfig     `codec:"volumes"`
	GC                   GCConfig         `codec:"gc"`
	RecoverStopped       bool             `codec:"recover_stopped"`
	DisableLogCollection bool             `codec:"disable_log_collection"`
	SocketPath           string           `codec:"socket_path"`
	ClientHttpTimeout    string           `codec:"client_http_timeout"`
	ExtraLabels          []string         `codec:"extra_labels"`
	AllowPrivileged      bool             `codec:"allow_privileged"`
	AllowCaps            []string         `codec:"allow_caps"`
	DefaultUserNS        string           `codec:"default_userns"`
}

// LogWarnings will emit logs about known problematic configurations
func (c *PluginConfig) LogWarnings(logger *slog.Logger) {
	if c.RecoverStopped {
		logger.Error("WARNING - use of recover_stopped may cause Nomad agent to not start on system restarts")
	}
}

// TaskConfig is the driver configuration of a task within a job
type TaskConfig struct {
	ApparmorProfile   string               `codec:"apparmor_profile"`
	Args              []string             `codec:"args"`
	Auth              TaskAuthConfig       `codec:"auth"`
	AuthSoftFail      bool                 `codec:"auth_soft_fail"`
	Ports             []string             `codec:"ports"`
	Tmpfs             []string             `codec:"tmpfs"`
	Volumes           []string             `codec:"volumes"`
	CapAdd            []string             `codec:"cap_add"`
	CapDrop           []string             `codec:"cap_drop"`
	SelinuxOpts       []string             `codec:"selinux_opts"`
	Command           string               `codec:"command"`
	Devices           []string             `codec:"devices"`
	Entrypoint        any                  `codec:"entrypoint"` // any for compat
	WorkingDir        string               `codec:"working_dir"`
	Hostname          string               `codec:"hostname"`
	Image             string               `codec:"image" ronin:"required"`
	ImagePullTimeout  string               `codec:"image_pull_timeout"`
	InitPath          string               `codec:"init_path"`
	Logging           LoggingConfig        `codec:"logging"`
	Labels            confdecode.MapStrStr `codec:"labels"`
	MemoryReservation string               `codec:"memory_reservation"`
	MemorySwap        string               `codec:"memory_swap"`
	NetworkMode       string               `codec:"network_mode"`
	ExtraHosts        []string             `codec:"extra_hosts"`
	CPUCFSPeriod      uint64               `codec:"cpu_cfs_period"`
	MemorySwappiness  int64                `codec:"memory_swappiness"`
	PidsLimit         int64                `codec:"pids_limit"`
	PortMap           confdecode.MapStrInt `codec:"port_map"`
	Sysctl            confdecode.MapStrStr `codec:"sysctl"`
	Ulimit            confdecode.MapStrStr `codec:"ulimit"`
	CPUHardLimit      bool                 `codec:"cpu_hard_limit"`
	Init              bool                 `codec:"init"`
	Tty               bool                 `codec:"tty"`
	ForcePull         bool                 `codec:"force_pull"`
	Privileged        bool                 `codec:"privileged"`
	ReadOnlyRootfs    bool                 `codec:"readonly_rootfs"`
	UserNS            string               `codec:"userns"`
	IPCMode           string               `codec:"ipc_mode"`
	OOMScoreAdj       int                  `codec:"oom_score_adj"`
	SecurityOpt       []string             `codec:"security_opt"`
}
