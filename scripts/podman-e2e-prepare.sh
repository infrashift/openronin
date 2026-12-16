#!/usr/bin/env bash
# Prepares the root checks of ADR-0024 as a normal user. It builds the test
# binaries, saves the image and copies the other programs, so that
# scripts/podman-e2e-run.sh does not build or download anything as root.
#
#   zmake podman-e2e-prepare
#   sudo scripts/podman-e2e-run.sh
#
# PODMAN_E2E_DIR is the work directory (default bin/podman-e2e). To run the
# checks on a different host, copy the directory and scripts/podman-e2e-run.sh.
set -euo pipefail

root="$(git rev-parse --show-toplevel)"
cd "$root"

# The image, pinned by digest.
busybox="docker.io/library/busybox"
busybox_tag="1.37.0"
busybox_digest="sha256:5b0da975d434fb4475a57a353c505122dffbe8b066b7414a3a4391e20bc41028"

dir="${PODMAN_E2E_DIR:-$root/bin/podman-e2e}"
go_cmd="${GO:-go}"
command -v podman >/dev/null || { echo "podman is necessary" >&2; exit 2; }
[[ -x bin/ronin ]] || { echo "bin/ronin is missing: run 'zmake dev' first" >&2; exit 2; }

cni=""
for d in /opt/cni/bin /usr/lib/cni /usr/libexec/cni; do
  if [[ -x "$d/bridge" ]]; then cni="$d"; break; fi
done
[[ -n "$cni" ]] || { echo "the CNI plugins are necessary" >&2; exit 2; }

mkdir -p "$dir/bin" "$dir/cni"
for p in bridge firewall host-local loopback portmap; do
  cp -L "$cni/$p" "$dir/cni/"
done
cp bin/ronin bin/ronin-logmon bin/ronin-executor "$dir/bin/"
"$go_cmd" test -c -tags podman_e2e -o "$dir/bin/driver.test" ./drivers/podman
"$go_cmd" test -c -tags podman_e2e -o "$dir/bin/bridge.test" ./smoke

podman pull -q "$busybox@$busybox_digest" >/dev/null
podman tag "$busybox@$busybox_digest" "$busybox:$busybox_tag"
rm -f "$dir/images.tar"
podman save -q -o "$dir/images.tar" "$busybox:$busybox_tag"
echo "$busybox:$busybox_tag" > "$dir/busybox-image"
echo "The root checks are ready in $dir. Next: sudo scripts/podman-e2e-run.sh"
