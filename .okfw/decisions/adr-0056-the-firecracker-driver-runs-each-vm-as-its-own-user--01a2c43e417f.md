---
x-okfw-id: "01a2c43e-417f-72e4-bbb4-005843b4b910"
title: "ADR-0056: The firecracker driver runs each VM as its own user"
type: "ADR"
tags:
  - "adr"
  - "drivers"
  - "firecracker"
  - "security"
  - "phase-39"
x-okfw-created: "2026-12-29T17:59:04-06:00"
x-okfw-timestamp: "2026-12-29T17:59:04-06:00"
description: "The in-tree driver firecracker starts each VM with the jailer as its own user, with drives from a volume and no network."
---

# ADR-0056: The firecracker driver runs each VM as its own user

**Status:** Accepted
**Date:** 2026-12-29

## Context

- The builders of SSHadowForge build code that no person examined. Each build must run in a VM with no network. The builders run on the openhashistack (SSHadowForge PLAN v18).
- OpenRonin had only the driver `qemu` for VMs. It runs QEMU as the user of the agent, which is root. It has no jail and no private directory.
- Firecracker needs only read and write access to `/dev/kvm`. The jailer of Firecracker must start as root. It makes a mount namespace and a root directory, then becomes the user of the VM. The client agent already runs as root.
- ADR-0003 permits only drivers in the tree.

## Decision

- The driver `firecracker` is in `drivers/firecracker`. It is off by default. The operator sets the two programs, the directory of the kernels, the directory of the jails and the range of user IDs.
- Each VM has its own user ID and group ID from the range, by default 70000 to 70999. It also has a root directory, an empty network namespace and the cgroup of its task. The seccomp filter of Firecracker stays on.
- The jailer always starts the VM. Firecracker without the jailer needs no root, but then it can see the files of the host. So the driver does not have this mode.
- A task selects a kernel and an initrd by name from the image directory. It also gives boot arguments, a number of virtual CPUs and at most 16 drives. The driver refuses a network, a user, devices, signals and `alloc exec`. It does not have vsock or the API socket.
- The jail gets hard links to the drives, not copies. So the drives and `chroot_base` must be on one file system.
- The driver opens each drive with `openat2` below the volume. The kernel then refuses a symbolic link, a `..` and a different mount. A drive must be a regular file. A drive that the VM writes must have one hard link. A drive that the VM only reads cannot be writable for all users, because the jail has a link to the file.
- The user of the VM becomes the owner of a writable drive. The driver gives the drive back before it publishes the result of the task. So a caller that sees the end of the task can read the drive.
- A record on the disk has each change that the driver must undo. The driver writes it before the first change. A new agent uses the records to remove a VM that has no task. A new start of a task first removes the VM of an earlier start.
- The cgroup of the VM comes from the client. The driver does not use the environment of the task to find it, because a job can set each variable. It gives the VM process no variable of the task.
- The executor has a new field, `HostCommand`. With it, the executor does not look for the program in the task directory. The drivers `firecracker` and `qemu` set it.

## Consequences

- Root touches files that a user without rights can name. This is the main risk of the driver. `drives_test.go` has a test for each attack that we know.
- A process that opened a drive before the start of the VM keeps its open file. It can read and write the drive while the VM runs. The volume must belong to one owner that both sides trust with this drive.
- The VM process is in the PID namespace of the host. The executor can then supervise it with no process between. The VM has its own user ID, so it cannot send a signal to a process of a different user.
- The exit code does not show a failure in the guest. Firecracker gives the code 0 also after a panic of the guest kernel. The guest must write its result to a drive.
- The driver keeps a part of the memory of the task for the processes on the host: 64 MB and 1/64 of the reserved memory.
- A stop of the task ends the VM immediately. The guest gets no signal.

## Security review

An independent review of the code found eight faults before the first release. Phase 39 has a fix and a test for seven of them. The fix for a signal to a process ID that a new process has got has no test.

- The driver found the cgroup with the environment of the task. A job could make root write to a file of the host.
- `LD_PRELOAD` of a `qemu` task ran code on the host. A rootful Podman task could select the IDs of the VMs or of the host.
- A process whose first thread stopped looked like a zombie. The driver then released the VM while it was active.
- A drive that a VM only reads could be writable. A failed release had no second try. A crash during a start kept the drive for 5 minutes or more.

## Results

`zmake firecracker-e2e` ran real VMs in a Rocky Linux 10.3 VM with SELinux on (`Enforcing`, 2026-12-29). Firecracker was 1.17.0 and the guest kernel was 6.18.55. All tests passed. SELinux refused nothing, and the script proves that the log shows a denial.

- The VM process has a user ID of the range, no capabilities, no new privileges, seccomp mode 2 and only its own files.
- Nothing stays after a normal end, a stop, a panic of the guest or a wrong kernel. Nothing stays after a SIGKILL of the VM or of the helper, or when the task has no cgroup.
- A VM continues when the agent gets a SIGKILL. The new agent finds it, and a stop then removes it.
- The executor did not permit `/dev/kvm` in the device rules of the cgroup. It now adds the devices of the command.
