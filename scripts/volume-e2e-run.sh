#!/usr/bin/env bash
# Runs TestVolumeE2E (ADR-0049): it makes, fills, mounts again and deletes the
# images of the dynamic host volumes, with ext4 and xfs. Run it as a normal
# user from a terminal. It builds the test, and then starts only the test with
# sudo, because loop devices and mounts need root.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"
if [ "$(id -u)" -eq 0 ]; then
  echo "run this script as a normal user: it uses sudo for the test" >&2
  exit 1
fi
for tool in mkfs.ext4 mkfs.xfs; do
  PATH="$PATH:/usr/sbin:/sbin" command -v "$tool" >/dev/null || { echo "volume-e2e: $tool is necessary" >&2; exit 2; }
done
mkdir -p bin
"${GO:-go}" test -c -o bin/volume-e2e.test ./client/hostvolume
sudo env RONIN_VOLUME_E2E=1 "$root/bin/volume-e2e.test" -test.run '^TestVolumeE2E$' -test.v
