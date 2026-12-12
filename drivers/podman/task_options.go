// SPDX-License-Identifier: MPL-2.0

package podman

// The task options in this file are ports of nomad-driver-podman #425
// (oom_score_adj), #382 (security_opt) and #515 (ipc_mode), MPL-2.0.
// OpenRonin split the parsers into small functions and added gates for
// the values that weaken the isolation of the container (ADR-0020).

import (
	"fmt"
	"strings"

	"github.com/infrashift/openronin/drivers/podman/api"
	"github.com/infrashift/openronin/helper/assert"
	"github.com/infrashift/openronin/plugins/drivers"
)

// maxSecurityOpts is the largest number of security_opt entries of a task.
const maxSecurityOpts = 64

// applyOOMScoreAdj changes the OOM score of the container by the value of
// oom_score_adj. The value 0 keeps the default of Podman.
func applyOOMScoreAdj(task *TaskConfig, opts *api.SpecGenerator) {
	assert.That(task != nil && opts != nil, "the configurations must be set")
	if task.OOMScoreAdj == 0 {
		return
	}
	adj := task.OOMScoreAdj
	opts.OOMScoreAdj = &adj
	assert.That(*opts.OOMScoreAdj == task.OOMScoreAdj, "the container must get the task value")
}

// applyIPCMode sets the IPC namespace of the container from the ipc_mode
// task option. An empty option keeps the default of Podman (private).
func applyIPCMode(task *TaskConfig, cfg *drivers.TaskConfig, opts *api.SpecGenerator) error {
	assert.That(task != nil && cfg != nil && opts != nil, "the configurations must be set")
	mode := task.IPCMode
	if mode == "" {
		return nil
	}
	ns, err := parseIPCMode(mode, cfg)
	if err != nil {
		return err
	}
	opts.IpcNS = ns
	assert.That(opts.IpcNS.NSMode != "", "a set ipc_mode gives a namespace mode")
	return nil
}

// parseIPCMode parses an ipc_mode value. The "task:" form joins the IPC
// namespace of another task of the same allocation.
func parseIPCMode(mode string, cfg *drivers.TaskConfig) (api.Namespace, error) {
	assert.That(mode != "", "applyIPCMode must skip an empty mode")
	assert.That(cfg != nil, "the task configuration must be set")
	switch {
	case mode == string(api.Host):
		return api.Namespace{NSMode: api.Host}, nil
	case mode == "private":
		return api.Namespace{NSMode: api.Private}, nil
	case mode == "shareable":
		return api.Namespace{NSMode: api.Shareable}, nil
	case mode == "none":
		return api.Namespace{NSMode: api.NamespaceMode("none")}, nil
	case strings.HasPrefix(mode, "container:"):
		return api.Namespace{NSMode: api.FromContainer, Value: strings.TrimPrefix(mode, "container:")}, nil
	case strings.HasPrefix(mode, "ns:"):
		return api.Namespace{NSMode: api.Path, Value: strings.TrimPrefix(mode, "ns:")}, nil
	case strings.HasPrefix(mode, "task:"):
		other := strings.TrimPrefix(mode, "task:")
		return api.Namespace{NSMode: api.FromContainer, Value: BuildContainerNameForTask(other, cfg)}, nil
	default:
		return api.Namespace{}, fmt.Errorf(
			"invalid ipc_mode %q: use host, private, shareable, none, container:<id>, ns:<path> or task:<name>", mode)
	}
}

// applySecurityOpt applies the security_opt task option. Each entry has the
// form key=value or key:value, or is "no-new-privileges".
func applySecurityOpt(task *TaskConfig, opts *api.SpecGenerator) error {
	assert.That(task != nil && opts != nil, "the configurations must be set")
	if len(task.SecurityOpt) > maxSecurityOpts {
		return fmt.Errorf("security_opt has more than %d entries", maxSecurityOpts)
	}
	for _, opt := range task.SecurityOpt {
		key, value, err := splitSecurityOpt(opt)
		if err != nil {
			return err
		}
		if err := applySecurityOptEntry(key, value, opts); err != nil {
			return fmt.Errorf("invalid security_opt %q: %w", opt, err)
		}
	}
	assert.That(len(task.SecurityOpt) <= maxSecurityOpts, "the loop must stop at the entry limit")
	return nil
}

// splitSecurityOpt splits one security_opt entry into its key and value.
func splitSecurityOpt(opt string) (key, value string, err error) {
	sep := ":"
	if strings.Contains(opt, "=") {
		sep = "="
	}
	assert.That(sep == ":" || sep == "=", "an entry has one of two separators")
	key, value, found := strings.Cut(opt, sep)
	if opt == "no-new-privileges" {
		key, value, found = opt, "", true
	}
	if !found || key == "" {
		return "", "", fmt.Errorf("invalid security_opt %q", opt)
	}
	assert.That(key != "", "a valid entry has a key")
	return key, value, nil
}

// applySecurityOptEntry applies one key and value of security_opt.
func applySecurityOptEntry(key, value string, opts *api.SpecGenerator) error {
	assert.That(opts != nil, "the create options must be set")
	assert.That(key != "", "splitSecurityOpt must give a key")
	sec := &opts.ContainerSecurityConfig
	switch key {
	case "no-new-privileges":
		sec.NoNewPrivileges = true
	case "label":
		applyLabelOpt(value, opts)
	case "apparmor":
		sec.ApparmorProfile = value
		setAnnotation(opts, "io.podman.annotations.apparmor", value)
	case "seccomp":
		sec.SeccompProfilePath = value
		setAnnotation(opts, "io.podman.annotations.seccomp", value)
	case "proc-opts":
		sec.ProcOpts = strings.Split(value, ",")
	case "mask":
		sec.Mask = append(sec.Mask, strings.Split(value, ":")...)
	case "unmask":
		sec.Unmask = append(sec.Unmask, strings.Split(value, ":")...)
	case "systempaths":
		if value != "unconfined" {
			return fmt.Errorf("only systempaths=unconfined is supported, not %q", value)
		}
		sec.Unmask = append(sec.Unmask, "ALL")
	default:
		return fmt.Errorf("unknown key %q", key)
	}
	return nil
}

// applyLabelOpt applies a "label" entry of security_opt.
func applyLabelOpt(value string, opts *api.SpecGenerator) {
	assert.That(opts != nil, "the create options must be set")
	if value == "nested" {
		opts.LabelsNested = true
		return
	}
	sec := &opts.ContainerSecurityConfig
	sec.SelinuxOpts = append(sec.SelinuxOpts, value)
	setAnnotation(opts, "io.podman.annotations.label", strings.Join(sec.SelinuxOpts, ",label="))
	assert.That(len(sec.SelinuxOpts) > 0, "a label entry adds an SELinux option")
}

// setAnnotation sets one annotation of the container.
func setAnnotation(opts *api.SpecGenerator, key, value string) {
	assert.That(key != "", "the annotation key must be set")
	if opts.Annotations == nil {
		opts.Annotations = map[string]string{}
	}
	opts.Annotations[key] = value
	assert.That(opts.Annotations[key] == value, "the annotation must be set")
}

// securityOptRisks returns the security_opt entries that weaken the
// isolation of the container. A custom seccomp profile is a risk, because a
// task can write a profile in its allocation directory.
func securityOptRisks(entries []string) []string {
	assert.That(maxSecurityOpts > 0, "the entry limit must be positive")
	var risks []string
	for i := 0; i < len(entries) && i < maxSecurityOpts; i++ {
		key, value, err := splitSecurityOpt(entries[i])
		if err != nil {
			continue
		}
		weak := key == "seccomp" || key == "unmask" || key == "systempaths" ||
			(key == "apparmor" && strings.EqualFold(value, "unconfined")) ||
			(key == "label" && (value == "disable" || value == "nested"))
		if weak {
			risks = append(risks, "security_opt "+entries[i])
		}
	}
	assert.That(len(risks) <= len(entries), "each entry adds one risk at most")
	return risks
}
