// SPDX-License-Identifier: MPL-2.0

// Package taskexec is the ronin-executor helper (ADR-0015). It starts the
// process of one task and watches it, for the exec, raw_exec and qemu
// drivers. The agent calls it through an abstract Unix socket. The package
// imports few other packages, so that each helper uses little memory.
package taskexec
