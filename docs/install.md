# Install OpenRonin on Linux

OpenRonin releases only `.tar.gz` archives, one for each architecture
(ADR-0025). There are no `.deb` or `.rpm` packages. This page tells you how
to install an archive and how to start the agent with systemd.

## Contents of an archive

The archive `ronin_<version>_linux_<arch>.tar.gz` holds these files:

| File | Purpose |
|---|---|
| `ronin` | The agent and the command line program |
| `ronin-logmon` | The helper that writes the logs of a task |
| `ronin-executor` | The helper that starts and supervises an `exec`, `raw_exec`, `qemu` or `firecracker` task |
| `LICENSE` | The Mozilla Public License 2.0 |
| `README.md` | A description of OpenRonin |
| `CHANGELOG.md` | The changes in each release |
| `openronin-connect.cil` | The SELinux policy module for Connect sidecars. See [Podman nodes](podman.md) |

The `SHA256SUMS` file gives the SHA-256 checksum of each archive.

## Procedure: install the binaries

1. Download the archive for the architecture of the node and the `SHA256SUMS`
   file.

2. Make sure that the checksum of the archive is correct:

   ```sh
   sha256sum --check --ignore-missing SHA256SUMS
   ```

3. Extract the archive:

   ```sh
   tar -xzf ronin_<version>_linux_amd64.tar.gz
   ```

4. Copy the three binaries into the same directory:

   ```sh
   sudo install -m 0755 ronin ronin-logmon ronin-executor /usr/local/bin/
   ```

   The agent finds the helpers in the directory of the `ronin` binary. If a
   helper is not there, the agent writes a warning and runs the `ronin`
   binary as the helper. That uses more memory for each task.

5. Make sure that the binary operates:

   ```sh
   ronin version
   ```

## Procedure: start the agent with systemd

1. Make the directories for the configuration and for the data:

   ```sh
   sudo mkdir -p /etc/ronin.d /opt/ronin/data
   sudo chmod 0700 /opt/ronin/data
   ```

2. Write the agent configuration in `/etc/ronin.d/agent.cue`. This example
   is for one node that is a server and a client:

   ```cue
   DataDir: "/opt/ronin/data"

   Server: {
   	Enabled:         true
   	BootstrapExpect: 1
   }

   Client: Enabled: true
   ```

   The agent reads only CUE and JSON files. See
   [Agent configuration](agent-configuration.md).

   Make sure that the configuration is correct before you start the agent:

   ```sh
   ronin agent -config /etc/ronin.d -validate
   ```

3. Write the unit file `/etc/systemd/system/ronin.service`:

   ```ini
   [Unit]
   Description=OpenRonin agent
   Wants=network-online.target
   After=network-online.target

   [Service]
   ExecStart=/usr/local/bin/ronin agent -config /etc/ronin.d
   ExecReload=/bin/kill -HUP $MAINPID
   # Stop only the agent. The tasks and their helpers continue, and the agent
   # finds them again when it starts.
   KillMode=process
   KillSignal=SIGINT
   LimitNOFILE=65536
   LimitNPROC=infinity
   TasksMax=infinity
   Restart=on-failure
   RestartSec=2
   # Make it less probable that the kernel stops the agent when the memory
   # is low.
   OOMScoreAdjust=-1000

   [Install]
   WantedBy=multi-user.target
   ```

   The client agent runs as root. It must make cgroups, mount the task
   directories and start the tasks as other users.

4. Start the agent:

   ```sh
   sudo systemctl daemon-reload
   sudo systemctl enable --now ronin
   ```

5. Make sure that the agent operates:

   ```sh
   ronin node status
   ronin server members
   ```

## Build an archive from the source

To make the archives yourself, use the `release` task:

```sh
zmake release
```

The task writes the archives and `SHA256SUMS` in `pkg/release/`. It builds
for `amd64` and `arm64`. The `ronin` and `ronin-executor` binaries need cgo.
So the `arm64` build needs a C compiler for `arm64`, for example
`aarch64-linux-gnu-gcc`. Set `CC_arm64` to use a different compiler. To
build for one architecture only, set `RELEASE_ARCHS`:

```sh
zmake release RELEASE_ARCHS=amd64
```

Two builds of the same commit give the same archives.
