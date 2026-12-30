#!/usr/bin/env bash
# Check documents and Go comments against ASD-STE100 with lexiscope.
# The script always checks the OKF wiki and docs/. For other files, it checks
# the files that changed after the fork commit, and the paths in .lint-clean.
# The script writes a SARIF 2.1.0 report to bin/reports/lexiscope.sarif.
set -euo pipefail

root="$(git rev-parse --show-toplevel)"
cd "$root"

tools="${TOOLS:-$root/.tools}"
lex_cmd="${LEXISCOPE:-$tools/bin/lexiscope}"
fork_base="${FORK_BASE:-515895c}"
report_dir="${LEXISCOPE_REPORT_DIR:-bin/reports}"
mkdir -p "$report_dir"

# Technical terms of the OpenRonin domain. lexiscope accepts these words.
terms=(
  keyring Keyring allocation Allocation isolation authentication registration
  subscription Subscription management migration Migration
  specification regression integration encryption rotation replication
  admission submission Sizing voting scheduler namespace driver
  deployment configuration reflection evaluation Evaluation
  usage Usage propagation audience Audience intention Intention
)

args=(--fail-on warning)
for t in "${terms[@]}"; do args+=(--allow-term "$t"); done

# okfw install writes CLAUDE.md and .claude/. The scans skip them.
# CHANGELOG-HashiCorp-Nomad-1.6.1.md is the Nomad changelog as HashiCorp wrote
# it. It is an archive: do not change it. The scans skip it.
go_cmd="${GO:-$tools/go/bin/go}"
status=0

# Full scan: the wiki, docs/ and the paths in .lint-clean. All findings count.
full=(.okfw)
[[ -d docs ]] && full+=(docs)
if [[ -r .lint-clean ]]; then
  while IFS= read -r p; do
    [[ -n "$p" && "${p:0:1}" != "#" && -e "$p" ]] && full+=("$p")
  done < .lint-clean
fi
echo "==> lexiscope: full scan of the wiki, docs and clean paths"
"$lex_cmd" scan --format sarif --sarif-version 2.1.0 -o "$report_dir/lexiscope.sarif" "${args[@]}" "${full[@]}" || true
"$lex_cmd" scan "${args[@]}" --exclude 'index.md' "${full[@]}" || status=1

# okfw writes each index.md. In a long list it adds one line with its own words,
# which this repository cannot change. The scan of the lists skips that line.
# It is necessary, because lexiscope reads the descriptions only in the lists.
lists="$(mktemp -d)"
trap 'rm -rf "$lists"' EXIT
while IFS= read -r p; do
  to="$lists/${p#.}" # lexiscope skips a directory with a dot.
  mkdir -p "$(dirname "$to")"
  sed -E '/^[0-9]+ concepts, grouped by type\. Listings are capped;/d' "$p" > "$to"
done < <(find .okfw -name index.md)
echo "==> lexiscope: full scan of the wiki lists"
"$lex_cmd" scan "${args[@]}" "$lists" || status=1

# Ratchet scan: the other Markdown and Go files that changed after the fork
# commit. The ratchet tool keeps only the findings on changed lines.
changed=()
while IFS= read -r p; do
  [[ -n "$p" && -e "$p" ]] && changed+=("$p")
done < <( { git diff --name-only --diff-filter=AMR "$fork_base" -- '*.md' '*.go'; git ls-files --others --exclude-standard -- '*.md' '*.go'; } \
  | grep -vE '^(\.okfw|docs|\.claude)/|^CLAUDE\.md$|^CHANGELOG-HashiCorp-Nomad-1\.6\.1\.md$' | sort -u)

if [[ ${#changed[@]} -gt 0 ]]; then
  echo "==> lexiscope: ratchet scan of ${#changed[@]} changed file(s)"
  sarif="$report_dir/lexiscope-changed.sarif"
  "$lex_cmd" scan --format sarif --sarif-version 2.1.0 -o "$sarif" "${args[@]}" "${changed[@]}" || true
  (cd tools && "$go_cmd" run ./ratchet -base "$fork_base" -sarif "$root/$sarif" -fail-on warning -imports "$root/.lint-import") || status=1
fi

exit "$status"
