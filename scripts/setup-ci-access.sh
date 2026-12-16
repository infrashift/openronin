#!/usr/bin/env bash
# Give the CI workflow read access to the private repositories that OpenRonin
# needs: OpenMiso and Miso Template. For each repository, the script makes a new
# SSH key. The public key becomes a read-only deploy key of that repository. The
# private key becomes a secret of this repository, for Actions and for
# Dependabot. Run the script again to replace the keys.
# Usage: scripts/setup-ci-access.sh
# It needs gh with administrator access to the three repositories.
# SPDX-License-Identifier: MPL-2.0
set -euo pipefail

target_repo="${TARGET_REPO:-infrashift/openronin}"
title="CI of $target_repo (read-only)"
sources=(
  "${OPENMISO_REPO:-infrashift/openmiso} OPENMISO_DEPLOY_KEY"
  "${MISO_TEMPLATE_REPO:-infrashift/miso-template} MISO_TEMPLATE_DEPLOY_KEY"
)

# check_admin stops the script if gh is not an administrator of the repository.
check_admin() {
  if [[ "$(gh api "repos/$1" --jq .permissions.admin)" != true ]]; then
    echo "FAIL  gh has no administrator access to $1" >&2
    exit 1
  fi
}

# give_access replaces the deploy key of the repository $1 and the secret $2.
give_access() {
  local source_repo="$1" name="$2" key="$work/$2" old_ids id
  old_ids="$(gh repo deploy-key list -R "$source_repo" --json id,title \
    --jq ".[] | select(.title == \"$title\") | .id")"

  # gh adds a read-only key, because the option --allow-write is absent.
  ssh-keygen -q -t ed25519 -N "" -C "$title" -f "$key"
  gh repo deploy-key add "$key.pub" -R "$source_repo" --title "$title"

  # Make sure that the key can read the repository before the secret changes.
  GIT_SSH_COMMAND="ssh -i $key -o IdentitiesOnly=yes -o IdentityAgent=none -o BatchMode=yes -o StrictHostKeyChecking=accept-new -o UserKnownHostsFile=$work/known_hosts" \
    git ls-remote "git@github.com:$source_repo.git" HEAD >/dev/null
  echo "PASS  the key can read $source_repo"

  gh secret set "$name" -R "$target_repo" --app actions < "$key"
  gh secret set "$name" -R "$target_repo" --app dependabot < "$key"
  for id in $old_ids; do
    gh repo deploy-key delete "$id" -R "$source_repo"
  done
  echo "PASS  $target_repo has the secret $name for Actions and Dependabot"
}

for cmd in gh git ssh ssh-keygen; do
  command -v "$cmd" >/dev/null || { echo "FAIL  $cmd is missing" >&2; exit 2; }
done
check_admin "$target_repo"
for source in "${sources[@]}"; do
  check_admin "${source% *}"
done

umask 077
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

for source in "${sources[@]}"; do
  give_access "${source% *}" "${source#* }"
done
