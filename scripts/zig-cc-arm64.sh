#!/usr/bin/env bash
# A C compiler for linux/arm64 that uses "zig cc" (ADR-0025).
#
# ronin and ronin-executor use cgo, so the arm64 release archive needs a C
# compiler for arm64. Use this script when aarch64-linux-gnu-gcc is not
# installed. Go needs an absolute path in CC:
#
#   zmake release CC_arm64="$PWD/scripts/zig-cc-arm64.sh"
#
# The target is glibc 2.17, so the binaries operate on old and new Linux
# systems. The v0.1.0 release used zig 0.17.1. ZIG sets the zig command. The
# default is the zig on PATH.
# SPDX-License-Identifier: MPL-2.0
set -euo pipefail

exec "${ZIG:-zig}" cc -target aarch64-linux-gnu.2.17 "$@"
