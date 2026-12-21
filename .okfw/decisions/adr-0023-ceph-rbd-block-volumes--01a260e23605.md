---
x-okfw-id: "01a260e2-3605-74ca-af92-cc9cf99411e4"
title: "ADR-0023: Ceph RBD block volumes"
type: "ADR"
tags:
  - "adr"
  - "storage"
  - "ceph"
x-okfw-created: "2026-12-10T10:56:07-06:00"
x-okfw-timestamp: "2026-12-10T10:56:37-06:00"
description: "Phase 5c adds Ceph RBD volumes. Each volume has an exclusive map, a fence and a claim in Raft."
---

# ADR-0023: Ceph RBD block volumes

**Status:** Accepted
**Date:** 2026-12-10

## Context

- [ADR-0022](/decisions/adr-0022-remove-csi--01a260e235f0.md) removes CSI. Jobs need network block storage that follows an allocation to another node.
- The Linux kernel has an RBD driver. The `rbd` tool maps an RBD image to a block device on the node.
- Nomad 1.10 added dynamic host volumes under the BUSL license. We do not read that code. See [ADR-0001](/decisions/adr-0001-hard-fork-and-clean-room-policy--01a25e197e25.md).

## Decision

Phase 5c adds RBD volumes. The design obeys these rules:

- **Claims in Raft.** The server keeps one small claim for each volume: the allocation that owns it, the node, and the state. The scheduler does not place a second allocation on a volume that has a single writer. This rule also applies when an update replaces allocations, and when the scheduler replaces an allocation on a disconnected client.
- **Exclusive map.** The client maps an image with `rbd device map --exclusive`. With this option, the kernel does not give the Ceph exclusive lock to a different client. The default lock is cooperative: a second client can get the lock, and two nodes can then write to one file system.
- **Fence before a new map.** The client breaks the lock of the old owner and blocklists the old Ceph client only after the server marks the old allocation as lost. The scheduler sets the owner of the volume. Ceph enforces the owner.
- **Steps in the client.** The alloc runner maps the image before the tasks start. It makes a file system on an empty image, if the job asks for one, and mounts it in the allocation. A QEMU task can also get the raw block device. A Podman task gets the volume only in file system mode, through an ID-mapped mount. See [ADR-0024](/decisions/adr-0024-rootful-podman-with-a-user-namespace-for-each-container--01a260e40d7b.md). After the allocation stops, the client unmounts and unmaps the image.
- **In-tree code.** The code is Go in the client. It runs the `rbd` tool. It does not use librbd through cgo, and it does not run external scripts or plugins.
- **Keys from files.** The Ceph keyring comes from a file that the agent configuration names. See [ADR-0021](/decisions/adr-0021-agent-configuration-comes-only-from-cue-files--01a26080d68b.md).
- **Job schema.** The job file declares the volume in CUE: pool, image, file system type, and mode (`filesystem` or `block`).
- **Host volume reload.** In the same phase, the agent reads its static host volumes again at a reload (SIGHUP) and sends a node update to the servers. This helps CephFS and NFS mounts that the operator adds while the agent runs.

## Consequences

- Each client that runs RBD volumes needs the `rbd` tool, the `rbd` kernel module and a Ceph keyring.
- Phase 5c needs the CUE job schema of Phase 5 and the file secrets of Phase 5b.
- Each new storage protocol, for example NVMe-oF, needs its own in-tree code. OpenRonin does not support cloud disks such as AWS EBS.

## Results

Phase 5c, step 1 (host volume reload):

- `Client.Reload` calls `reloadHostVolumes` (`client/host_volumes.go`). The client replaces the host volumes of its node and calls `updateNode`. The server computes the node class again when the node registers.
- Each path must exist. If one path does not exist, the client keeps all its current host volumes and the reload returns an error.
- An allocation that runs keeps its mounts: its task runner keeps the client configuration of its start, and the reload does not stop it. A new allocation goes only to a node that has the volume (`HostVolumeChecker`).

Phase 5c, step 2 (job schema):

- A volume request with `Type: "rbd"` has an `RBD` block: `Pool`, `Image`, `Mode`, `FSType` and `MakeFS`. `Source` stays empty. The server sets the defaults `Mode: "filesystem"` and `FSType: "ext4"`.
- A pool name or an image name matches `^[A-Za-z0-9][A-Za-z0-9._-]*$`, with 128 characters or fewer. Ceph accepts more names. But a name goes on the command line of the `rbd` tool, and `/` and `@` separate the parts of an image spec. A name that starts with `-` can look like an option.
- One writer for each image: a volume that is not read-only cannot be in a `system` or `sysbatch` job, and cannot have canaries. A group with a count of more than 1 must set `PerAlloc`. Each of these cases needs two allocations on one image at the same time.
- Only a `qemu` task can mount a volume in block mode.
- The job diff shows the `RBD` block as an object.
- Until the client can prepare an RBD volume, the volume hook fails each task of a group with a volume type other than `host`. Without this check, the task runs without the volume. The scheduler does not yet check RBD volumes.

Phase 5c, step 3 (agent configuration):

- `Client.Ceph` has `User`, `KeyringFile`, `ConfigFile` (default `/etc/ceph/ceph.conf`) and `RBDPath` (default `/usr/bin/rbd`). The agent and the client use the type `CephConfig` of `nomad/structs/config`.
- The agent does not read the keyring. The `rbd` tool reads it with `--keyring`. The other choice, `--key`, puts the key in the process list.
- The agent checks the block at start and at each reload. `RBDPath` must be absolute and the user name valid. The files must be regular, and other users must not be able to read the keyring.
- The `ceph` fingerprinter sets `ceph.rbd.version` when the configuration has the block, `/sys/bus/rbd` exists and `rbd --version` runs. Else it removes the attribute. It runs `rbd` with an empty environment, so `CEPH_ARGS` of the agent has no effect. It is reloadable, and `Client.Reload` applies the new block before the fingerprinters run again.
- The fingerprinter does not load the kernel module. The operator loads it at boot.

### Claim design (Phase 5c, step 4)

- The table `rbd_claims` has one row for each pair of volume and allocation. The volume ID is `pool/image`. With `PerAlloc`, the image name has the index of the allocation, for example `rbd/pg-data[0]`.
- The volume ID is global, not in a namespace, because a Ceph image is global. Jobs in two namespaces can name one image, and they get the same claims.
- A volume has one writer row or any number of reader rows, not both.
- The plan applier writes the rows of a new allocation in the same Raft entry as the allocation.
- The client deletes its row with an RPC after `rbd unmap` succeeds. The terminal client status does not delete the row. The client can send that status before the postrun hooks end.
- When the server marks an allocation lost, it deletes the rows of the allocation. A deleted row of a lost allocation lets the new owner break the lock and blocklist the old Ceph client (step 6). Step 6 replaces this rule: the server marks the rows lost and keeps them.
- The new client waits until no row of another allocation conflicts with its row. The scheduler places a writer only when the allocation of each other row stops, or the server marks it lost.
- An allocation that the server deletes in a garbage collection keeps its rows. Only a client release deletes a row, because a row can show a map that still exists.
- Message type 66 deletes rows. Snapshot type 30 holds the rows. Numbers 61 to 63 stay free: Nomad Enterprise possibly used them.

Phase 5c, step 4b (claim lifecycle):

- `upsertAllocsImpl` calls `updateRBDClaimsWithAlloc`. A new allocation that is not terminal gets its rows in the same Raft entry. An allocation that arrives with the client status `lost` loses its rows (step 6: its rows become lost rows).
- `Node.ReleaseRBDClaims` deletes rows of the node of the request. `Node.GetRBDClaims` returns the rows of at most 64 volumes. With a `MinQueryIndex`, it waits for a change of the rows.
- Both RPCs compare the token with the secret ID of the node, also without ACLs. A release of a row of another node is an error.

Phase 5c, step 4c (scheduler and plan check):

- `structs.RBDPlacementConflict` holds the rules. The scheduler and the plan applier use it. A row of another allocation stops a new allocation when the two claims conflict and the other allocation runs. An allocation runs when it exists, is not terminal, and the plan does not stop or preempt it. A new allocation of the same plan with a claim that conflicts also stops it.
- The generic and the system stack have the scheduler checker `RBDVolumeChecker` in their node checks. So the wrapper does not cache it by node class. It needs the node attribute `ceph.rbd.version`.
- The plan applier checks the claims again in `evaluateNodePlan`, because two schedulers can plan with old snapshots.
- An in-place update does not conflict with its own claim: `inplaceUpdate` puts the allocation in the stops of the plan during the check.
- Open item: a row of an allocation that the server deleted in a garbage collection does not stop a new allocation. But the new client waits for the release of the row. An operator command to delete such a row does not exist yet. Closed by [ADR-0045](adr-0045-fence-of-orphaned-rbd-claims--01a2782d0479.md): the operator fences the row.

Phase 5c, step 5 (client hook, file system mode):

- The package `client/rbd` runs `rbd device map`, `device list`, `device unmap`, `blkid` and `mkfs.<type>`. Each command has an empty environment, a timeout of 2 minutes, and at most 64 KiB of output. The agent finds `blkid` and `mkfs` in fixed system directories, not in `PATH`.
- A writer maps with `--exclusive`. A reader maps with `--read-only`.
- Each step is safe to do again after an agent restart. The manager finds a mapped image in `rbd device list` and a mount in the mount table.
- Two readers on one host share one mapping. A file lock for each image keeps a prepare and a release apart. A release does not unmap a device that a path of the host still mounts.
- The alloc runner hook `rbd` runs after the hook of the previous allocation. It waits with `Node.GetRBDClaims` until no other claim conflicts. An update that stops the allocation, a shutdown or a destroy stops the wait.
- After the tasks stop, the hook unmounts and unmaps each volume. It releases only the claims of the volumes that it unmapped.
- The mount path is `<state_dir>/rbd/<alloc ID>/<volume>`, outside the allocation directory. So the garbage collection of the allocation directory cannot delete the data of a volume that is still mounted.
- The task volume hook gives this path to the task driver.
- Block mode fails at the start of the allocation until a later step adds the device to `qemu`.

Phase 5c, step 5b (block mode for QEMU):

- In block mode, the manager maps the image and puts a symbolic link to the device at the mount path. After a host restart, the device can have a new number, so the manager replaces a link to another device.
- The task volume hook gives the link as a device of the task. The task runner now adds the devices of each hook. Before, the devices of the last hook replaced the others.
- The QEMU driver adds each block device of the task as a raw drive (`format=raw`), with the interface of the main image. It does not use character devices.
- Two readers in block mode share one mapping. A release does not unmap a device while the link of another allocation points to it.

Phase 5c, step 6 (fence):

- A row has the field `Lost`. When the server marks an allocation lost, its rows become lost rows. The server does not delete them. Without the lost rows, the new client cannot know that a fence is safe.
- A lost row does not stop a new allocation, in the scheduler, in the plan applier and in the client.
- The client finds the lost rows of other allocations on the image. Then it breaks each lock on the image before it maps the image (`rbd lock ls`, then `rbd lock rm`). With the default Ceph setting `rbd_blocklist_on_break_lock`, `rbd lock rm` blocklists the old Ceph client. So the old node cannot write to the image again.
- The client does a fence only when no row that is not lost conflicts with its row. So each lock on the image belongs to a lost client, or to a program outside OpenRonin.
- After the map, the client deletes the lost rows with `Node.ReleaseRBDClaims`. A node can delete a lost row of another node only while it has a row on the same image that is not lost.
- The client reads both formats of `rbd lock ls --format json`: a list in new Ceph releases, and an object in old releases.
- Open item for step 7: check the exit code of `rbd device map --exclusive` when a live client holds the lock. Also measure the time until the new client gets the lock after the fence.

Phase 5c close-out:

- The phase closed without step 7. This host has no Ceph tools, no Ceph cluster and no root. The tests use fake `rbd` commands.
- Step 7 stays open. It needs a Ceph cluster and a root shell. It must check the exit code of `rbd device map --exclusive` with a live lock. It must also measure the time until the new client gets the lock after the fence. Then it must check the JSON format of `rbd lock ls` for each Ceph release.
- Open item: an operator command that deletes the row of an allocation that the garbage collection removed. Without this command, a new allocation on that image waits until an operator removes the row. Closed by [ADR-0045](adr-0045-fence-of-orphaned-rbd-claims--01a2782d0479.md): `ronin operator rbd fence` marks the row lost.

Phase 5c leftovers (2026-12-14):

- [ADR-0045](adr-0045-fence-of-orphaned-rbd-claims--01a2782d0479.md) closes the open item of the orphaned claims. `ronin operator rbd fence` marks an orphaned claim lost, so the next client fences the old Ceph client.
- Step 7 has a test now, but the test did not run. `TestCephE2E` in `client/rbd/ceph_e2e_test.go` has the build tag `ceph_e2e`, so the normal test run does not build it. It needs root, the `rbd` kernel module, the `rbd` tool and a Ceph cluster. This host has none of them.
- The test makes its own image. An old client maps it with `--exclusive -o noshare`, so it has its own Ceph client instance. Then the test logs the three results of step 7. It also checks that the old client cannot write after the fence.
- To run it: `go test -c -tags ceph_e2e -o rbd-e2e.test ./client/rbd`, then `sudo RONIN_CEPH_E2E_POOL=rbd ./rbd-e2e.test -test.run TestCephE2E -test.v`.

Phase 5c, step 7 (2026-12-15, real Ceph cluster):

- The test ran on this host against a one-node Ceph 19.2.7 cluster. The cluster runs in a rootless podman container: one mon, one mgr and one OSD with a memory store. The Linux kernel is 6.17. The test ran as root in a privileged container with the host `/dev` and `/sys`. The operator ran the `sudo` command.
- `scripts/ceph-e2e-cluster.sh start` makes the cluster, builds the test binary and saves the Ceph image. `sudo scripts/ceph-e2e-run.sh` runs `TestCephE2E`. The scripts pin the Ceph image by its digest.
- Item 1: `rbd device map --exclusive` fails at once when a live client holds the lock. The exit code is 30 (`EROFS`, "Read-only file system"), after 68 ms. It does not wait. The client treats it as an error of the map, so the hook stays in its wait loop.
- Item 2: `rbd lock ls --format json` of Ceph 19.2.7 gives a list: `[{"id":"auto 18446462598732840961","locker":"client.4466","address":"127.0.0.1:0/1027522970"}]`. The lock of the kernel client has the ID `auto <cookie>`. `parseLocks` reads it. Older Ceph releases did not run.
- Item 3: after `rbd lock rm`, the new client got the lock on the first map, 313 ms after the fence. A second run with the scripts of the repository gave 657 ms. Ceph added the old client to the blocklist. A write of the old client then failed with an I/O error. The kernel log named the object map lock of client4466.
- The user `client.ronin` with `mon 'profile rbd'` and `osd 'profile rbd pool=rbd'` can break the lock and blocklist the old client. So the capabilities of the agent document are enough.
- Finding 1: Ceph 19.2.7 makes keys of the type `aes256k`. The kernel client of Linux 6.17 cannot use them: `rbd: failed to add secret`, error 524 (`ENOTSUPP`). The key of the agent user must have the type `aes`. The mon map settings `auth_allowed_ciphers`, `auth_preferred_cipher` and `auth_service_cipher` control the type of a new key. Ceph refuses an `aes` key ("insecure key type") until the mon map has the new settings. The agent document tells the operator.
- Finding 2: `rbd device map` can write a warning before the device, for example "image already mapped as /dev/rbd0". The client required one line of output, so it refused a map that succeeded. The image then stayed mapped with the lock, and no claim release unmapped it. `mapImage` now reads the device from the last line. `TestManager_MapWarning` checks this.
- In the test, both clients are on one host. The old client maps with `-o noshare`, so it has its own Ceph client instance. A test with two hosts did not run.
- This closes step 7.

Phase 12 (2026-12-21): with ACLs on, a job needs an `rbd_volume` rule for each image. See [ADR-0048](adr-0048-acl-rule-for-ceph-rbd-volumes--01a29984e08a.md).

Phase 13 (2026-12-21): the mount code is now in `client/blockfs`. A reload keeps the dynamic host volumes. See [ADR-0049](/decisions/adr-0049-dynamic-host-volumes--01a299c10bba.md).
