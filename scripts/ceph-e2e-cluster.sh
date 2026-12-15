#!/usr/bin/env bash
# Starts or stops the one-node Ceph test cluster of step 7 of ADR-0023 in a
# rootless podman container on the host network (127.0.0.1). "start" also
# builds the test binary TestCephE2E and saves the Ceph image, so that
# scripts/ceph-e2e-run.sh does not download anything as root.
#
#   scripts/ceph-e2e-cluster.sh start
#   sudo scripts/ceph-e2e-run.sh
#   scripts/ceph-e2e-cluster.sh stop
#
# CEPH_E2E_DIR is the work directory (default bin/ceph-e2e).
set -euo pipefail

root="$(git rev-parse --show-toplevel)"
cd "$root"

# Ceph 19.2.7 (squid), pinned by digest.
image="quay.io/ceph/ceph@sha256:3fc0a79f1c671f0e75be24ba77a4ab32227e5ea080e16dfc0840a1dc6c30bf7e"
name="openronin-ceph"
dir="${CEPH_E2E_DIR:-$root/bin/ceph-e2e}"
go_cmd="${GO:-go}"

start() {
  mkdir -p "$dir/etc"
  chmod 700 "$dir"
  podman rm -f "$name" >/dev/null 2>&1 || true
  podman run -d --name "$name" --network host \
    -v "$dir/etc:/etc/ceph" \
    -v "$root/scripts/ceph-e2e-bootstrap.sh:/bootstrap.sh:ro" \
    --entrypoint /bootstrap.sh "$image" >/dev/null
  for _ in $(seq 90); do
    if podman logs "$name" 2>&1 | grep -q CEPH-READY; then
      break
    fi
    if ! podman container exists "$name" || [ "$(podman inspect -f '{{.State.Running}}' "$name")" != true ]; then
      podman logs "$name" 2>&1 | tail -20
      echo "the Ceph container stopped" >&2
      exit 1
    fi
    sleep 2
  done
  podman logs "$name" 2>&1 | grep -q CEPH-READY || { echo "the Ceph cluster did not start" >&2; exit 1; }

  CGO_ENABLED=0 "$go_cmd" test -c -tags ceph_e2e -o "$dir/rbd-e2e.test" ./client/rbd
  podman image inspect --format '{{.Id}}' "$image" > "$dir/image-id"
  if [ ! -s "$dir/ceph.tar" ]; then
    podman save -o "$dir/ceph.tar" "$image"
  fi
  sha256sum "$dir/ceph.tar" | cut -d' ' -f1 > "$dir/ceph.tar.sha256"
  echo "Ceph test cluster is ready. Next: sudo scripts/ceph-e2e-run.sh"
}

stop() {
  podman rm -f "$name" >/dev/null 2>&1 || true
  echo "Ceph test cluster is stopped. Remove $dir to delete its files."
}

case "${1:-}" in
  start) start ;;
  stop) stop ;;
  *) echo "usage: $0 start|stop" >&2; exit 2 ;;
esac
