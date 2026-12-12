// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package command

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/mitchellh/cli"
)

func TestOperator_Autopilot_Implements(t *testing.T) {
	ci.Parallel(t)
	var _ cli.Command = &OperatorAutopilotCommand{}
}
