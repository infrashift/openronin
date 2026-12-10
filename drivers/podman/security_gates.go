// SPDX-License-Identifier: MPL-2.0

package podman

import (
	"errors"
	"fmt"
	"strings"

	"github.com/hashicorp/nomad/drivers/podman/api"
	caps "github.com/hashicorp/nomad/drivers/shared/capabilities"
	"github.com/hashicorp/nomad/helper/assert"
)

// msgPrivilegedDisabled is the error text for a privileged task when the
// plugin configuration does not allow privileged containers.
const msgPrivilegedDisabled = "podman privileged mode is disabled on this agent: set allow_privileged in the plugin configuration"

// applySecurityGates applies the plugin limits on privileged mode and on
// capabilities to the security settings of a new container (ADR-0020).
//
// The driver starts a privileged container only when the plugin
// configuration sets allow_privileged. A task can add only the capabilities
// in allow_caps. The container drops each default capability that
// allow_caps does not have.
func applySecurityGates(cfg *PluginConfig, task *TaskConfig, sec *api.ContainerSecurityConfig) error {
	assert.That(cfg != nil && task != nil && sec != nil, "the configurations must be set")
	if task.Privileged && !cfg.AllowPrivileged {
		return errors.New(msgPrivilegedDisabled)
	}
	if risks := isolationRisks(task); len(risks) > 0 && !cfg.AllowPrivileged {
		return fmt.Errorf("%s: %s", msgPrivilegedDisabled, strings.Join(risks, ", "))
	}
	add, drop, err := caps.Delta(caps.DockerDefaults(), cfg.AllowCaps, task.CapAdd, task.CapDrop)
	if err != nil {
		return err
	}
	sec.Privileged = task.Privileged
	sec.CapAdd = add
	sec.CapDrop = drop
	assert.That(!sec.Privileged || cfg.AllowPrivileged, "a privileged container needs allow_privileged")
	return nil
}

// isolationRisks returns the task options that weaken the isolation of the
// container or join a namespace outside the allocation. Each one needs
// allow_privileged (ADR-0020). The "task:" form joins a task of the same
// allocation, so it does not need allow_privileged.
func isolationRisks(task *TaskConfig) []string {
	assert.That(task != nil, "the task configuration must be set")
	var risks []string
	if len(task.Devices) > 0 {
		risks = append(risks, "devices")
	}
	if strings.EqualFold(task.ApparmorProfile, "unconfined") {
		risks = append(risks, `apparmor_profile = "unconfined"`)
	}
	// The "container:" and "ns:" forms join the namespace of another
	// container or of a path on the host.
	namespaces := [...]struct{ option, mode string }{
		{option: "network_mode", mode: task.NetworkMode},
		{option: "userns", mode: task.UserNS},
	}
	for _, ns := range namespaces {
		if strings.HasPrefix(ns.mode, "container:") || strings.HasPrefix(ns.mode, "ns:") {
			risks = append(risks, fmt.Sprintf("%s = %q", ns.option, ns.mode))
		}
	}
	assert.That(len(risks) <= 2+len(namespaces), "each check adds one risk at most")
	return risks
}
