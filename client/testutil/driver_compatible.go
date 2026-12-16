// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package testutil

import (
	"os/exec"
	"runtime"
	"syscall"
	"testing"
)

// RequireRoot skips tests unless:
// - running as root
func RequireRoot(t *testing.T) {
	if syscall.Geteuid() != 0 {
		t.Skip("Test requires root")
	}
}

// RequireNonRoot skips tests unless:
// - running as non-root
func RequireNonRoot(t *testing.T) {
	if syscall.Geteuid() == 0 {
		t.Skip("Test requires non-root")
	}
}

// RequireConsul skips a test when PATH does not have the "miso" command.
func RequireConsul(t *testing.T) {
	_, err := exec.CommandContext(t.Context(), "miso", "version").CombinedOutput()
	if err != nil {
		t.Skipf("Test requires OpenMiso: %v", err)
	}
}

// RequireVault skips tests unless:
// - the "bao" executable of OpenBao is on $PATH (ADR-0026)
func RequireVault(t *testing.T) {
	_, err := exec.CommandContext(t.Context(), "bao", "version").CombinedOutput()
	if err != nil {
		t.Skipf("Test requires OpenBao: %v", err)
	}
}

// ExecCompatible skips tests unless:
// - running as root
func ExecCompatible(t *testing.T) {
	if syscall.Geteuid() != 0 {
		t.Skip("Test requires root")
	}
}

// QemuCompatible skips tests unless:
// - the "qemu-system-x86_64" executable is on $PATH
func QemuCompatible(t *testing.T) {
	// Check if qemu exists
	bin := "qemu-system-x86_64"
	_, err := exec.Command(bin, "--version").CombinedOutput()
	if err != nil {
		t.Skipf("Test requires QEMU (%s)", bin)
	}
}

// MountCompatible skips tests unless:
// - running as root
func MountCompatible(t *testing.T) {
	if syscall.Geteuid() != 0 {
		t.Skip("Test requires root")
	}
}

// MinimumCores skips tests unless:
// - system has at least cores available CPU cores
func MinimumCores(t *testing.T, cores int) {
	available := runtime.NumCPU()
	if available < cores {
		t.Skipf("Test requires at least %d cores, only %d available", cores, available)
	}
}
