// SPDX-License-Identifier: MPL-2.0

// Command ronin-logmon is the log helper of a task (ADR-0015). The agent starts
// one for each task that has log collection. See package helper for the
// protocol between the agent and the helper.
package main

import (
	"os"

	"github.com/infrashift/openronin/client/logmon/helper"
)

func main() {
	os.Exit(helper.Main())
}
