#!/usr/bin/env bash
# Run the local smoke suite (smoke/): a dev agent with the CLI, and the OIDC
# and JWT auth methods against a standalone Ory Hydra container.
# Needs bin/ronin (zmake dev) and podman.
# HYDRA_IMAGE replaces the Hydra image, for example with an image of
# trusted-service-containers.
set -euo pipefail

root="$(git rev-parse --show-toplevel)"
cd "$root"

go_cmd="${GO:-go}"
command -v podman >/dev/null || { echo "smoke: podman is necessary" >&2; exit 2; }
[[ -x bin/ronin ]] || { echo "smoke: build bin/ronin with zmake dev" >&2; exit 2; }

RONIN_SMOKE=1 RONIN_BIN="$root/bin/ronin" "$go_cmd" test -count=1 -v ./smoke/ "$@"
