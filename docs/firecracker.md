# Firecracker driver

The driver `firecracker` runs a task as a small VM with
[Firecracker](https://firecracker-microvm.github.io/) (ADR-0056). Use it for
code that you do not trust. The VM has no network. It reads and writes only
its drives.

## Prepare the node

- The agent runs as root on a host with cgroups v2 and `/dev/kvm`.
- Install `firecracker` and `jailer` from one release. The driver becomes
  unhealthy when the two versions are different.
- Put the kernels and the initrd files in one directory. A kernel is an
  uncompressed `vmlinux` file.
- Only root can have write access to these files and to each directory above
  them. If a different user has it, the driver is unhealthy.

```cue
Plugins: [{Name: "firecracker", Config: {
	enabled:     true
	firecracker: "/usr/local/bin/firecracker"
	jailer:      "/usr/local/bin/jailer"
	image_dir:   "/usr/local/share/firecracker"
	chroot_base: "/opt/ronin/firecracker"
	uid_min:     70000
	uid_max:     70999
}}]
```

| Setting | Default | Meaning |
|---|---|---|
| `enabled` | `false` | Turns the driver on |
| `firecracker`, `jailer` | `/usr/local/bin/...` | The two programs |
| `image_dir` | `/usr/local/share/firecracker` | The kernels and the initrd files that a task can select |
| `chroot_base` | none, necessary | The directory of the jails. It must be on the file system of the volumes |
| `uid_min`, `uid_max` | 70000, 70999 | The user IDs and group IDs of the VMs. No account of the host and no range in `/etc/subuid` or `/etc/subgid` can have an ID of this range |

The node then has the attributes `driver.firecracker` and
`driver.firecracker.version`.

## Run a VM

```cue
Job: {
	ID:   "build"
	Type: "batch"
	TaskGroups: [{
		Name: "vm"
		Volumes: disks: {Type: "host", Source: "disks"}
		Tasks: [{
			Name:   "vm"
			Driver: "firecracker"
			Resources: {CPU: 2000, MemoryMB: 2048}
			VolumeMounts: [{Volume: "disks", Destination: "/disks"}]
			Config: {
				kernel:    "vmlinux"
				initrd:    "initrd.cpio"
				boot_args: "quiet"
				vcpus:     2
				drives: [
					{path: "/disks/root.ext4"},
					{path: "/disks/result.img", writable: true},
				]
			}
		}]
	}]
}
```

- `kernel` and `initrd` are file names in `image_dir`.
- The first drive is `/dev/vda` in the VM, the second is `/dev/vdb`, and so on.
  A task can have 16 drives.
- `path` starts with the `Destination` of a volume mount.
- `ronin alloc logs` shows the serial console of the VM.
- The memory of the VM is the memory of the task less 64 MB and less 1/64 of
  the task memory. A task needs 192 MB or more.

### Rules for the drives

- A drive is a regular file that is not empty. The path cannot contain a
  symbolic link.
- `chroot_base` and the drives are on the same file system.
- All users can read a drive that the VM only reads, but not all users can
  write it. Its mode is `0644`, for example. More than one VM can use it at the same time.
- A drive with `writable: true` has one hard link, and its owner can read and
  write it. Only one VM can use it at a time.
- While the VM runs, the user of the VM owns a writable drive. The driver gives
  the drive back to its owner before the task becomes complete.
- A process that opened the drive earlier can still use it. Close the drive
  before you start the VM.

### Read the result

The exit code is 0 when Firecracker stops normally. This is also the exit code
after a panic of the guest kernel. So let the guest write its result to a
drive, and examine that drive.

### Limits

The driver refuses a network, `User`, devices, `alloc exec` and signals. A stop
ends the VM immediately. The guest gets no time to stop its programs.

## Test the driver

`zmake firecracker-e2e` starts a Rocky Linux VM with QEMU and runs the live
tests in it as root. You do not need root on the computer. The variable
`FIRECRACKER_KERNEL` is the path of the guest kernel.
