#!/usr/bin/env bash
# Runs TestCephE2E (step 7 of ADR-0023) as root against the test cluster of
# scripts/ceph-e2e-cluster.sh. Run it with sudo. The kernel rbd client needs
# root. The script does not download anything: it loads the Ceph image from
# the work directory. It writes the log to step7.log in the work directory.
#
# CEPH_E2E_DIR is the work directory (default bin/ceph-e2e).
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
dir="${CEPH_E2E_DIR:-$root/bin/ceph-e2e}"
log="$dir/step7.log"

if [ "$(id -u)" -ne 0 ]; then
  echo "run this script with sudo" >&2
  exit 1
fi
for f in rbd-e2e.test image-id ceph.tar ceph.tar.sha256 etc/ceph.client.ronin.keyring; do
  [ -e "$dir/$f" ] || { echo "missing $dir/$f: run scripts/ceph-e2e-cluster.sh start" >&2; exit 1; }
done
image_id="$(cat "$dir/image-id")"

: > "$log"
chown "${SUDO_UID:-0}:${SUDO_GID:-0}" "$log"
exec > >(tee -a "$log") 2>&1
trap 'echo "FAILED at line $LINENO (exit code $?)"' ERR

echo "== modprobe rbd"
modprobe rbd

echo "== remove the mappings of earlier test images"
for dev in /sys/bus/rbd/devices/*; do
  [ -e "$dev/name" ] || continue
  case "$(cat "$dev/name")" in
    openronin-e2e-*)
      echo "unmap /dev/rbd$(basename "$dev") ($(cat "$dev/name"))"
      echo "$(basename "$dev") force" > /sys/bus/rbd/remove_single_major
      ;;
  esac
done

echo "== load the Ceph image"
if ! podman image exists "$image_id"; then
  echo "$(cat "$dir/ceph.tar.sha256")  $dir/ceph.tar" | sha256sum -c -
  podman load -i "$dir/ceph.tar"
fi
podman image exists "$image_id"

echo "== run TestCephE2E"
set +e
podman run --rm --privileged --network host \
  -v /dev:/dev -v /sys:/sys -v /lib/modules:/lib/modules:ro \
  -v "$dir/etc:/etc/ceph" -v "$dir/rbd-e2e.test:/rbd-e2e.test:ro" \
  -e RONIN_CEPH_E2E_POOL=rbd -e RONIN_CEPH_USER=ronin \
  --entrypoint /rbd-e2e.test "$image_id" -test.run TestCephE2E -test.v
rc=$?
echo "step 7 test exit code: $rc"
exit "$rc"
