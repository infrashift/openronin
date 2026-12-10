#!/usr/bin/env bash
# Check two package boundaries:
#   - The api module imports no internal package of the main module.
#   - The command package does not import nomad/structs.
set -euo pipefail

root="$(git rev-parse --show-toplevel)"
cd "$root"

go_cmd="${GO:-go}"
module="$("$go_cmd" list -m)"
fail=0

internal="$(cd api && "$go_cmd" list --test -f '{{ join .Deps "\n" }}' . | grep "^$module/" | grep -v -e "^$module/api" || true)"
if [[ -n "$internal" ]]; then
  echo "FAIL  the api module imports internal packages:"
  echo "$internal"
  fail=1
fi

structs="$(cd command && "$go_cmd" list -f '{{ join .Imports "\n" }}' . | grep "^$module/nomad/structs$" || true)"
if [[ -n "$structs" ]]; then
  echo "FAIL  the command package imports nomad/structs"
  fail=1
fi

[[ "$fail" -eq 0 ]] && echo "PASS  package layering"
exit "$fail"
