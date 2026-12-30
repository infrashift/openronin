#!/usr/bin/env bash
# Runs the live tests of the Firecracker driver (ADR-0056) in a VM that the
# script makes and removes. The tests need root, and here only the VM gives it.
# So the script runs as a normal user that can open /dev/kvm. The host must
# permit nested virtualization.
#
#   FIRECRACKER_KERNEL=<vmlinux> zmake firecracker-e2e
#
# FIRECRACKER_KERNEL is an uncompressed Linux kernel for the VMs, with virtio
# (mmio, block), devtmpfs and the serial console built in.
# FIRECRACKER_E2E_DIR is the work directory (default bin/firecracker-e2e). It
# keeps the downloads.
# FIRECRACKER_E2E_RUN selects tests, as in "go test -run".
set -euo pipefail
umask 022

root="$(git rev-parse --show-toplevel)"
cd "$root"
dir="${FIRECRACKER_E2E_DIR:-$root/bin/firecracker-e2e}"
go_cmd="${GO:-go}"
kernel="${FIRECRACKER_KERNEL:?is the path of the guest kernel}"

fc_version="$(scripts/lock-value.sh FIRECRACKER_VERSION tools.lock)"
fc_sha256="$(scripts/lock-value.sh FIRECRACKER_SHA256 tools.lock)"
image_url="https://dl.rockylinux.org/pub/rocky/10/images/x86_64/Rocky-10-GenericCloud-Base-10.3-20261112.0.x86_64.qcow2"
image_sha256="68eae06d402c8b19e7dca06e85bdc43a3476089afa3ee20d93d0d43cf9871e9e"

for c in qemu-system-x86_64 qemu-img cloud-localds cpio mkisofs ssh ssh-keygen; do
  command -v "$c" >/dev/null || { echo "$c is necessary" >&2; exit 2; }
done
[[ -x bin/ronin ]] || { echo "bin/ronin is missing: run 'zmake dev' first" >&2; exit 2; }
[[ -r /dev/kvm && -w /dev/kvm ]] || { echo "this user cannot open /dev/kvm" >&2; exit 2; }

# fetch downloads a file one time and checks it each time.
fetch() {
  local url="$1" sum="$2" to="$3"
  [[ -f "$to" ]] || curl -fsSL --retry 3 -o "$to" "$url"
  echo "$sum  $to" | sha256sum -c --quiet - || { rm -f "$to"; return 1; }
}

mkdir -p "$dir"
run="$(mktemp -d "$dir/run.XXXXXX")"
vm=""
# shellcheck disable=SC2329 # The trap calls it.
cleanup() {
  [[ -z "$vm" ]] || kill "$vm" 2>/dev/null || true
  rm -rf "$run"
}
trap cleanup EXIT

fetch "https://github.com/firecracker-microvm/firecracker/releases/download/$fc_version/firecracker-$fc_version-x86_64.tgz" \
  "$fc_sha256" "$dir/firecracker-$fc_version.tgz"
fetch "$image_url" "$image_sha256" "$dir/rocky10.qcow2"

# The files for the tests, on a read-only disk.
mkdir -p "$run/files" "$run/initrd"
for b in firecracker jailer; do
  tar -xzOf "$dir/firecracker-$fc_version.tgz" "release-$fc_version-x86_64/$b-$fc_version-x86_64" > "$run/files/$b"
done
cp "$kernel" "$run/files/vmlinux"
CGO_ENABLED=0 "$go_cmd" build -o "$run/initrd/init" ./drivers/firecracker/testdata/guest
(cd "$run/initrd" && echo init | cpio -o -H newc --quiet) > "$run/files/initrd.cpio"
CGO_ENABLED=1 "$go_cmd" test -c -tags firecracker_e2e -o "$run/files/driver.test" ./drivers/firecracker
CGO_ENABLED=1 "$go_cmd" test -c -tags firecracker_e2e -o "$run/files/smoke.test" ./smoke
cp bin/ronin bin/ronin-logmon bin/ronin-executor "$run/files/"
chmod 0755 "$run"/files/{firecracker,jailer,driver.test,smoke.test}
mkisofs -quiet -R -V E2E -o "$run/files.iso" "$run/files"

ssh-keygen -q -t ed25519 -N "" -f "$run/key"
cat > "$run/user-data" <<EOF
#cloud-config
# The first logins come before the key. Without this line, sshd then refuses
# the address of the script for a long time.
bootcmd: ["echo 'PerSourcePenalties no' > /etc/ssh/sshd_config.d/01-e2e.conf"]
ssh_authorized_keys: ["$(cat "$run/key.pub")"]
EOF
echo "instance-id: e2e" > "$run/meta-data"
cloud-localds "$run/seed.iso" "$run/user-data" "$run/meta-data"
qemu-img create -q -f qcow2 -F qcow2 -b "$dir/rocky10.qcow2" "$run/disk.qcow2" 20G

# The kernel selects the port, and QEMU gets it a moment later.
port="$(python3 -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1])')"
qemu-system-x86_64 -enable-kvm -cpu host -smp 4 -m 6144 -nographic -no-reboot \
  -drive "file=$run/disk.qcow2,if=virtio" \
  -drive "file=$run/seed.iso,if=virtio,format=raw,readonly=on" \
  -drive "file=$run/files.iso,if=virtio,format=raw,readonly=on" \
  -nic "user,model=virtio-net-pci,restrict=on,hostfwd=tcp:127.0.0.1:$port-:22" \
  < /dev/null > "$run/console.log" 2>&1 &
vm=$!

ssh_options=(-q -F /dev/null -i "$run/key" -p "$port" -o IdentitiesOnly=yes -o IdentityAgent=none
  -o BatchMode=yes -o ConnectTimeout=5 -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null
  rocky@127.0.0.1)
ready=""
for _ in $(seq 60); do
  if ssh "${ssh_options[@]}" true 2>/dev/null; then ready=yes; break; fi
  kill -0 "$vm" 2>/dev/null || break
  sleep 2
done
[[ -n "$ready" ]] || { echo "the VM did not start" >&2; tail -20 "$run/console.log" >&2; exit 1; }

# The tests run as a service, with the SELinux type of an agent. The driver
# trusts only files of root in directories of root, so they go to /opt/e2e.
echo "==> the tests in the VM"
status=0
timeout 300 ssh "${ssh_options[@]}" "sudo bash -s" <<EOF || status=$?
set -euo pipefail
getenforce
modprobe kvm_intel 2>/dev/null || modprobe kvm_amd
test -c /dev/kvm
mkdir /mnt/e2e /opt/e2e
mount -o ro /dev/disk/by-label/E2E /mnt/e2e
cp /mnt/e2e/* /opt/e2e/
chcon -t bin_t /opt/e2e/{firecracker,jailer,driver.test,smoke.test,ronin,ronin-logmon,ronin-executor}
mkdir /var/lib/e2e-tmp
# A file takes the output. A helper that a failed test leaves would keep a pipe
# open, and then this script would not stop.
service() {
  local name="\$1" result=0
  shift
  systemd-run --quiet --wait --collect -p StandardOutput=file:/tmp/e2e.log -p StandardError=file:/tmp/e2e.log \
    -p SELinuxContext=system_u:system_r:unconfined_service_t:s0 -p Delegate=yes \
    -E RONIN_FIRECRACKER_E2E_DIR=/opt/e2e -E RONIN_FIRECRACKER_E2E_VERSION=${fc_version#v} \
    -E RONIN_SMOKE=1 -E RONIN_BIN=/opt/e2e/ronin -E TMPDIR=/var/lib/e2e-tmp -E PATH="\$PATH" \
    "/opt/e2e/\$name" -test.v -test.timeout 4m "\$@" || result=\$?
  cat /tmp/e2e.log
  return \$result
}
status=0
service driver.test -test.run '${FIRECRACKER_E2E_RUN:-TestE2E}' || status=1
service smoke.test -test.run '${FIRECRACKER_E2E_RUN:-TestFirecracker}' || status=1
exit \$status
EOF
# The tests must cause no SELinux denial. First, a denial that the script makes
# must be in the log. Without it, an empty log proves nothing.
timeout 20 ssh "${ssh_options[@]}" "sudo bash -s" <<'EOF' || status=1
denials() { ausearch --input-logs -m avc 2>/dev/null | grep denied || true; }
before="$(denials)"
runcon system_u:system_r:chronyd_t:s0 /usr/bin/cat /etc/shadow >/dev/null 2>&1 || true
sleep 1
[[ "$(denials | wc -l)" -gt "$(grep -c . <<<"$before")" ]] ||
  { echo "SELinux denials: unknown, because the log does not show a denial"; exit 1; }
if [[ -n "$before" ]]; then echo "SELinux denials:"; echo "$before"; exit 1; fi
echo "SELinux denials: 0"
EOF
exit "$status"
