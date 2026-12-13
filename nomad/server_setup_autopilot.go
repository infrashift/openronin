// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	autopilot "github.com/hashicorp/raft-autopilot"

	"github.com/infrashift/openronin/helper/logging"
)

// setupAutopilot creates the autopilot of the server.
func (s *Server) setupAutopilot(config *Config) {
	apDelegate := &AutopilotDelegate{s}
	s.autopilot = autopilot.New(
		s.raft,
		apDelegate,
		autopilot.WithLogger(logging.HCLog(s.logger)),
		autopilot.WithReconcileInterval(config.AutopilotInterval),
		autopilot.WithUpdateInterval(config.ServerHealthInterval),
		autopilot.WithPromoter(s.autopilotPromoter()),
	)
}
