// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package subproc

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Self returns the path to the executable of this process. A test binary does
// not run the subcommands, so in a test binary Self returns the path of the
// nomad binary on PATH. Recompile that binary after a change.
//
// Self finds the path at each call, not in an init function. A test binary
// can run as the log helper with an empty environment, and an init function
// that fails there stops the helper.
func Self() (string, error) {
	s, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("failed to detect executable: %w", err)
	}
	if strings.HasSuffix(s, ".test") {
		if s, err = exec.LookPath("nomad"); err != nil {
			return "", fmt.Errorf("failed to find nomad binary: %w", err)
		}
	}
	return s, nil
}
