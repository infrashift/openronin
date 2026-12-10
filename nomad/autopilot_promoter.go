// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	autopilot "github.com/hashicorp/raft-autopilot"
)

// autopilotPromoter returns the autopilot promoter. The server operations of
// the roadmap replace the default promoter.
func (s *Server) autopilotPromoter() autopilot.Promoter {
	return autopilot.DefaultPromoter()
}
