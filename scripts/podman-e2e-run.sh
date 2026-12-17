#!/usr/bin/env bash
# Runs the root checks of ADR-0024: Podman tasks in automatic user namespaces
# with ID-mapped binds, and Podman tasks and Connect sidecars in the network
# namespace of their group. The Connect check uses OpenMiso (ADR-0040). Run
# scripts/podman-e2e-prepare.sh first, then run this script with sudo.
#
# The script uses its own mount namespace and network namespace, its own
# Podman service and its own Podman storage. It does not change /etc/subuid,
# /etc/subgid, the network, the firewall or the containers of the host. It does
# not download anything. The log is run.log in the work directory.
#
# PODMAN_E2E_DIR is the work directory (default bin/podman-e2e).
set -euo pipefail
umask 022

self="$(readlink -f "$0")"
dir="${PODMAN_E2E_DIR:-$(dirname "$(dirname "$self")")/bin/podman-e2e}"
socket="/run/podman/podman.sock"

# The ID ranges when the host has none for the user "containers".
sub_id_start=1000000000
sub_id_count=4194304

# The directories that get a private tmpfs. The run makes a missing one and
# removes it at the end.
private_dirs=(/run/podman /run/netns /var/lib/cni)

# private_podman replaces the shell with Podman and the storage of this run.
# Call it in a subshell. Then the process ID of a background call is the
# process ID of Podman.
private_podman() {
  exec podman --root "$E2E_WORK/storage" --runroot /run/podman/runroot --tmpdir /run/podman/libpod "$@"
}

# private_sub_ids puts a copy of a subordinate ID file with a range for the
# user "containers" on top of the file. Only this mount namespace sees it.
private_sub_ids() {
  local file="$1" copy
  copy="$E2E_WORK/$(basename "$file")"
  if grep -q '^containers:' "$file"; then
    echo "$file has a range for containers: $(grep '^containers:' "$file" | head -1)"
    return
  fi
  cp "$file" "$copy"
  echo "containers:$sub_id_start:$sub_id_count" >> "$copy"
  mount --bind "$copy" "$file"
}

# inside runs the checks in the private namespaces.
inside() {
  private_sub_ids /etc/subuid
  private_sub_ids /etc/subgid
  local d
  for d in "${private_dirs[@]}" /dev/shm; do
    mount -t tmpfs -o mode=755 tmpfs "$d"
  done
  chmod 1777 /dev/shm
  # The path of a Unix socket has a limit of 107 bytes, and the paths of an
  # allocation are long. So the tests use a short TMPDIR.
  mkdir /run/podman/t
  mount --bind "$E2E_WORK/tmp" /run/podman/t

  # The agent needs an interface with a default route. No packet leaves this
  # network namespace.
  ip link set lo up
  ip link add e2e0 type dummy
  ip addr add 10.123.0.1/24 dev e2e0
  ip link set e2e0 up
  ip route add default via 10.123.0.254

  # The CNI plugins add iptables rules with comments. On RHEL 10 and Rocky 10
  # the module xt_comment is in the package kernel-modules-extra.
  iptables -t nat -N E2E-CHECK
  iptables -t nat -A E2E-CHECK -m comment --comment check -j MASQUERADE ||
    { echo "iptables cannot add a rule with a comment: install kernel-modules-extra for this kernel" >&2; return 1; }
  iptables -t nat -F E2E-CHECK
  iptables -t nat -X E2E-CHECK

  # A node needs this setting for tasks in a bridge network (docs/podman.md).
  printf '[containers]\ndefault_sysctls = []\n' > "$E2E_WORK/containers.conf"
  export CONTAINERS_CONF_OVERRIDE="$E2E_WORK/containers.conf"

  echo "== load the images"
  (private_podman load -q -i "$dir/images.tar")
  private_podman system service --time=0 "unix://$socket" &
  local service=$!
  for _ in $(seq 50); do
    [[ -S "$socket" ]] && break
    sleep 0.2
  done
  [[ -S "$socket" ]] || { echo "the Podman service did not start" >&2; return 1; }

  export PATH="$dir/bin:$PATH" TMPDIR=/run/podman/t CI=true
  export RONIN_BIN="$dir/bin/ronin" RONIN_E2E_CNI="$dir/cni" RONIN_E2E_BUSYBOX
  RONIN_E2E_BUSYBOX="$(cat "$dir/busybox-image")"
  cd "$TMPDIR"
  local driver=0 bridge=0 connect=0
  echo "== driver: ID-mapped binds and separate ID ranges"
  "$dir/bin/driver.test" -test.run '^TestRootfulE2E' -test.v -test.timeout 10m || driver=$?
  echo "== agent: Podman tasks on a bridge network"
  "$dir/bin/smoke.test" -test.run '^TestBridgeE2E$' -test.v -test.timeout 10m || bridge=$?
  echo "== agent: Connect sidecars with OpenMiso, without and with ACLs"
  "$dir/bin/smoke.test" -test.run '^TestConnect(ACL)?E2E$' -test.v -test.timeout 15m || connect=$?

  (private_podman rm -f -a -t 0) >/dev/null || true
  kill "$service"
  wait "$service" || true
  echo "== result: driver exit code $driver, bridge exit code $bridge, Connect exit code $connect"
  [[ "$driver" -eq 0 && "$bridge" -eq 0 && "$connect" -eq 0 ]]
}

if [[ "$(id -u)" -ne 0 ]]; then
  echo "run this script with sudo" >&2
  exit 1
fi
if [[ "${1:-}" == "--inside" ]]; then
  inside
  exit 0
fi

for f in bin/ronin bin/miso bin/driver.test bin/smoke.test cni/bridge images.tar busybox-image; do
  [[ -e "$dir/$f" ]] || { echo "missing $dir/$f: run 'zmake podman-e2e-prepare' first" >&2; exit 1; }
done
for c in podman crun ip iptables unshare; do
  command -v "$c" >/dev/null || { echo "$c is necessary" >&2; exit 1; }
done

# With SELinux, the checks run in the domain of an agent that systemd starts.
# Only that domain is in the policy module for Connect.
domain=()
if [[ "$(getenforce 2>/dev/null || true)" == Enforcing ]]; then
  if ! semodule -l | grep -q '^openronin-connect\b'; then
    echo "SELinux needs the policy module: run 'semodule -i $dir/openronin-connect.cil' as root first" >&2
    echo "To remove it later, run 'semodule -r openronin-connect'" >&2
    exit 1
  fi
  domain=(runcon -u system_u -r system_r -t unconfined_service_t -l s0)
fi

log="$dir/run.log"
: > "$log"
chown "${SUDO_UID:-0}:${SUDO_GID:-0}" "$log"
exec > >(tee -a "$log") 2>&1

E2E_WORK="$(mktemp -d /var/tmp/openronin-podman-e2e.XXXXXX)"
export E2E_WORK PODMAN_E2E_DIR="$dir"
chmod 755 "$E2E_WORK"
mkdir -m 755 "$E2E_WORK/tmp"
test_cgroup=/sys/fs/cgroup/testing.slice
if [[ -d "$test_cgroup" ]]; then test_cgroup=""; fi
slice_before="$(systemctl is-active ronin.slice || true)"
made=()
for d in "${private_dirs[@]}"; do
  if [[ ! -d "$d" ]]; then mkdir -p "$d"; made+=("$d"); fi
done
# The mounts of the run end with its mount namespace. After that, only normal
# files stay in the work directory.
# shellcheck disable=SC2329
cleanup() {
  if [[ "$slice_before" != active ]]; then systemctl stop ronin.slice || true; fi
  if [[ -n "$test_cgroup" && -d "$test_cgroup" ]]; then
    find "$test_cgroup" -depth -type d -exec rmdir {} \; || true
  fi
  if pgrep -a -f "$E2E_WORK"; then
    echo "these processes of the run did not stop; $E2E_WORK stays" >&2
    return
  fi
  rm -rf --one-file-system "$E2E_WORK"
  for d in "${made[@]}"; do rmdir "$d" || true; done
}
trap cleanup EXIT

echo "== $(sed -n 's/^PRETTY_NAME=//p' /etc/os-release), Linux $(uname -r), $(podman --version), $(crun --version | head -1)"
echo "== SELinux: $(getenforce 2>/dev/null || echo none)"
modprobe bridge
rc=0
"${domain[@]}" unshare --mount --net --propagation private /bin/bash "$self" --inside || rc=$?
if [[ "$rc" -eq 0 ]]; then echo "PASS"; else echo "FAILED (exit code $rc)"; fi
exit "$rc"
