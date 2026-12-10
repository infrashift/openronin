---
x-okfw-id: "01a25e19-7e42-791b-a72b-b26ac7bb6690"
title: "ADR-0004: Linux only"
type: "ADR"
tags:
  - "adr"
x-okfw-created: "2026-12-09T21:57:38-06:00"
x-okfw-timestamp: "2026-12-09T21:57:38-06:00"
description: "OpenRonin builds and runs on Linux only."
---

# ADR-0004: Linux only

**Status:** Accepted
**Date:** 2026-12-09

## Context

Nomad 1.6.1 has code for Windows, macOS and FreeBSD. This code adds build tags and `runtime.GOOS` branches. NASA Power of 10 rule 8 limits the use of the preprocessor. In Go, build tags do the work of a preprocessor.

## Decision

- OpenRonin builds and runs on Linux only.
- Remove the `_windows`, `_darwin`, `_freebsd` and `_solaris` files, the `!linux` stubs and the `runtime.GOOS` branches.
- Keep the `_unix.go` files. They apply to Linux.

## Consequences

- Developers on macOS must use a Linux virtual machine or a container to build and test.
