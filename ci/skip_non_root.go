// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package ci

import (
	"syscall"
	"testing"
)

// SkipTestWithoutRootAccess skips test t when the test does not run as the
// root user. The OpenRonin gates set CI=true but do not run as root, so the
// function does not look at CI (ADR-0011).
func SkipTestWithoutRootAccess(t *testing.T) {
	if syscall.Getuid() != 0 {
		t.Skipf("Skipping test %s. To run this test, you should run it as root user", t.Name())
	}
}
