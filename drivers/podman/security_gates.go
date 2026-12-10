// SPDX-License-Identifier: MPL-2.0

package podman

import (
	"errors"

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
