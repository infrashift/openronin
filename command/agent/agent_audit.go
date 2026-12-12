// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"github.com/infrashift/openronin/nomad/structs/config"
)

// reloadAuditor applies a new audit configuration. The agent has no audit log
// yet, so it does nothing. The audit logging of the roadmap uses this hook.
func (a *Agent) reloadAuditor(_ *config.AuditConfig) error {
	return nil
}
