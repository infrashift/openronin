// SPDX-License-Identifier: MPL-2.0

// Command ronin-executor starts and watches the process of one task for the
// exec, raw_exec and qemu drivers (ADR-0015). The agent starts it, writes its
// configuration to its standard input and calls it through a Unix socket.
package main

import (
	"os"

	"github.com/infrashift/openronin/drivers/shared/executor/taskexec"
)

func main() {
	os.Exit(taskexec.Main())
}
