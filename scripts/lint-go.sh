#!/usr/bin/env bash
# Run golangci-lint in strict mode on each Go module of the repository.
# The configuration in .golangci.yml reports only the issues on changed lines.
set -euo pipefail

root="$(git rev-parse --show-toplevel)"
cd "$root"

tools="${TOOLS:-$root/.tools}"
go_cmd="${GO:-$tools/go/bin/go}"
gl_cmd="${GOLANGCI_LINT:-$tools/bin/golangci-lint}"
go_bin_dir="$(dirname "$go_cmd")"

status=0
for mod in . api tools; do
  echo "==> golangci-lint: module $mod"
  (cd "$mod" && PATH="$go_bin_dir:$PATH" "$gl_cmd" run --config "$root/.golangci.yml" ./...) || status=1
done
exit "$status"
