# OpenRonin

[![License: MPL 2.0](https://img.shields.io/badge/License-MPL_2.0-brightgreen.svg)](LICENSE)

OpenRonin is a workload orchestrator for Linux. It puts containers,
programs and virtual machines on a cluster of nodes, and it keeps them in
operation.

> [!WARNING]
> **OpenRonin is an experimental project.**
>
> Do not use OpenRonin on an important system. Each release can change the
> API, the configuration and the data formats. A release can be incompatible
> with the release before it. There is no support and no guarantee. Use
> OpenRonin only to test and to learn. You accept all the risk.

> [!IMPORTANT]
> **OpenRonin is a hard fork of HashiCorp Nomad 1.6.1.**
>
> Nomad 1.6.1 (commit `515895c`) is the last Nomad release under the
> open-source Mozilla Public License 2.0 (MPL-2.0). OpenRonin starts from
> that release and does not merge changes from HashiCorp. OpenRonin is also
> licensed under MPL-2.0.
>
> OpenRonin is not compatible with Nomad. The version numbers start again at
> 0.1.0. OpenRonin is not a HashiCorp product, and HashiCorp does not
> support it. "Nomad" and "HashiCorp" are trademarks of HashiCorp, Inc.

## Differences from Nomad 1.6.1

OpenRonin removes parts of Nomad to make the code smaller and easier to
audit. [CHANGELOG.md](CHANGELOG.md) lists each change. The large changes
are:

- **Linux only.** There is no Windows, macOS or FreeBSD support.
- **Task drivers:** `exec`, `raw_exec`, `qemu`, `podman` and `firecracker`.
  Podman is the container driver. There is no Docker driver and no Java
  driver. OpenRonin adds [`firecracker`](docs/firecracker.md) for small VMs.
- **Drivers are part of the binary.** The agent does not load external
  plugins.
- **Removed features:** the web UI, the HCL1 job parser, Variables, the
  service discovery of Nomad (OpenMiso does service discovery), CSI volumes and
  the Enterprise stubs.
- **Small helper programs.** Each task has a small `ronin-logmon` helper for
  its logs. The `exec`, `raw_exec`, `qemu` and `firecracker` tasks also
  have a small `ronin-executor` helper. A task uses about 5.5 MB for its helpers, not
  about 28 MB.
- **New names.** The command is `ronin`. The environment variables start
  with `RONIN_`, the HTTP headers with `X-Ronin-`, and the metrics with
  `ronin.`. The TLS names of the agents end with `.ronin`.
- **TLS 1.2 and TLS 1.3 only.**
- **No update check.** The agent does not connect to HashiCorp.
- **Security fixes.** OpenRonin fixes the published vulnerabilities and the
  confirmed bugs of Nomad 1.6.1 that apply to its code.

## Plans

The roadmap is in the project wiki in [`.okfw/`](.okfw/index.md). The
large items are:

- CUE in place of HCL, for jobs, for the agent configuration and for ACL
  policies.
- Go 1.27 and current dependencies.
- The OpenBao client in place of the Vault client.
- Ceph RBD block volumes.
- Login to OpenBao and Vault with workload identity.

## Build

OpenRonin builds on Linux with the Go version in `tools.lock`. The build
uses `zmake`. The `Makefile` gives the same tasks to `make`.

1. Install the pinned tools in `.tools/`:

   ```sh
   zmake tools-install
   ```

2. Build `bin/ronin`, `bin/ronin-logmon` and `bin/ronin-executor`:

   ```sh
   zmake dev
   ```

3. Start an agent in dev mode, which is for tests only:

   ```sh
   bin/ronin agent -dev
   ```

To see all the tasks, use `zmake help`.

## Contribute

Before you change the code, read [CLAUDE.md](CLAUDE.md) and the wiki
index in [`.okfw/index.md`](.okfw/index.md). The rules are:

- Do not copy code from Nomad 1.6.2 or later, or from Nomad Enterprise.
  That code has the Business Source License (BUSL).
- Keep each HashiCorp copyright line and each SPDX line.
- Write documents and code comments in ASD-STE100 (Simplified Technical
  English).
- Make sure that `zmake verify` passes before you commit.

## License

The Mozilla Public License 2.0 applies to OpenRonin. See
[LICENSE](LICENSE). Parts of the code are copyright HashiCorp, Inc.
