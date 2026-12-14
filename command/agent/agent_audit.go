// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"github.com/infrashift/openronin/nomad/structs/config"
)

// reloadAuditor applies a new audit configuration (ADR-0041). On an error,
// the audit log keeps its configuration. Reload holds the configuration
// lock, so the caller gives the data directory.
func (a *Agent) reloadAuditor(conf *config.AuditConfig, dataDir string) error {
	if a.auditLog == nil {
		return nil
	}
	return a.auditLog.apply(conf, dataDir)
}
