#!/usr/bin/env bash
# Run the unit tests of the api module. The api module has its own go.mod,
# so the package groups of ci/test-core.json cannot hold it.
# SPDX-License-Identifier: MPL-2.0
set -euo pipefail

root="$(git rev-parse --show-toplevel)"
cd "$root"

gotestsum_cmd="${GOTESTSUM:-${TOOLS:-$root/.tools}/bin/gotestsum}"

# The api tests start "nomad" from PATH. Put the binary of this tree and the
# pinned test servers first, so that the tests never run a different build.
[[ -x bin/nomad ]] || { echo "bin/nomad is missing: run 'zmake dev' first" >&2; exit 2; }
export PATH="$root/bin:${TOOLS:-$root/.tools}/bin:$PATH"
export CI="${CI:-true}"

reports="$root/bin/reports"
mkdir -p "$reports"
rerun_report="$reports/test-reruns-api.txt"
: > "$rerun_report"

echo "==> go test: api module"
status=0
(
  cd api
  "$gotestsum_cmd" --format=pkgname-and-test-fails \
    --rerun-fails=2 --rerun-fails-abort-on-data-race \
    --rerun-fails-report="$rerun_report" \
    --junitfile="$reports/junit-api.xml" \
    --packages=./... -- \
    -count=1 -timeout=30m
) || status=$?

if [[ -s "$rerun_report" ]]; then
  echo "NOTE  flaky tests passed on a rerun. See $rerun_report:" >&2
  cat "$rerun_report" >&2
fi
exit "$status"
