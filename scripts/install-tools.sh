#!/usr/bin/env bash
# Install the pinned toolchain from tools.lock into .tools/.
#
# Usage: scripts/install-tools.sh [TOOL...]
#
# With no TOOL, the script installs every tool: zmake, go, golangci-lint,
# the shell linter, okfw, semscope, lexiscope, whac, govulncheck, gotestsum,
# and the OpenMiso, OpenBao and Vault test servers. The
# bootstrap step of a CI runner installs only zmake. The script downloads the
# Linux amd64 release of each tool, checks it against the *_SHA256 value in
# tools.lock, and skips a tool that is already in place at that SHA-256.
#
# Inputs (environment):
#   TOOLS_DIR         install root (default: .tools in the repository)
#   TOOLS_GITHUB_URL  base URL for GitHub release files (default: https://github.com)
#   TOOLS_GO_URL      base URL for Go release files (default: https://go.dev/dl)
#   MISO_DIR          OpenMiso repository (default: ../openmiso). The script builds
#                     the miso command from the MISO_COMMIT of tools.lock.
# A mirror that serves the same paths can stand in for either base URL; the
# SHA-256 checks stay the same.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/.." && pwd)"
tools_dir="${TOOLS_DIR:-$repo/.tools}"
gh_url="${TOOLS_GITHUB_URL:-https://github.com}"
go_url="${TOOLS_GO_URL:-https://go.dev/dl}"
hc_url="${TOOLS_HASHICORP_URL:-https://releases.hashicorp.com}"
bin_dir="$tools_dir/bin"
stamps="$tools_dir/.stamps"
lock() { "$here/lock-value.sh" "$1" "$repo/tools.lock"; }

if [[ "$(uname -s)-$(uname -m)" != "Linux-x86_64" ]]; then
  echo "FAIL  install-tools.sh supports Linux x86_64 only; install the tools in tools.lock by hand" >&2
  exit 1
fi

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$bin_dir" "$stamps"

# current reports whether the tool NAME is in place at the SHA-256 WANT.
current() {
  [[ -r "$stamps/$1" && "$(cat "$stamps/$1")" == "$2" ]]
}

# fetch downloads URL to the file NAME in the work directory and checks its SHA-256.
fetch() {
  local url="$1" name="$2" want="$3"
  curl -fsSL --retry 3 -o "$work/$name" "$url"
  echo "$want  $work/$name" | sha256sum -c --quiet - || {
    echo "FAIL  checksum of $name does not match tools.lock" >&2
    exit 1
  }
}

# put copies the file SRC to the bin directory as NAME and records the stamp.
put() {
  install -m 0755 "$1" "$bin_dir/$2"
  echo "$3" > "$stamps/$2"
  echo "Installed $2"
}

# release installs one tool: NAME, SHA-256 key, URL, file name, and the path
# of the binary in the archive ("-" when the download is the binary itself).
release() {
  local name="$1" want url="$3" file="$4" inner="$5"
  want="$(lock "$2")"
  if current "$name" "$want" && [[ -x "$bin_dir/$name" ]]; then
    echo "Found $name"
    return 0
  fi
  fetch "$url" "$file" "$want"
  case "$file" in
    *.tar.gz | *.tgz) tar -xzf "$work/$file" -C "$work" ;;
    *.zip) unzip -q -o "$work/$file" -d "$work" ;;
  esac
  if [[ "$inner" == "-" ]]; then put "$work/$file" "$name" "$want"; else put "$work/$inner" "$name" "$want"; fi
}

install_go() {
  local v want
  v="$(lock GO_VERSION)"
  want="$(lock GO_SHA256)"
  if current go "$want" && [[ -x "$tools_dir/go/bin/go" ]]; then
    echo "Found go"
    return 0
  fi
  fetch "$go_url/$v.linux-amd64.tar.gz" go.tgz "$want"
  rm -rf "$tools_dir/go"
  tar -xzf "$work/go.tgz" -C "$tools_dir"
  echo "$want" > "$stamps/go"
  echo "Installed go $v"
}

# go_tool installs NAME from the Go module PKG at the version in the lock
# key KEY. The Go checksum database checks the module.
go_tool() {
  local name="$1" v pkg="$3"
  v="$(lock "$2")"
  if [[ -r "$stamps/$name" && "$(cat "$stamps/$name")" == "$v" && -x "$bin_dir/$name" ]]; then
    echo "Found $name"
    return 0
  fi
  GOBIN="$bin_dir" GOTOOLCHAIN=local "$tools_dir/go/bin/go" install "$pkg@$v"
  echo "$v" > "$stamps/$name"
  echo "Installed $name"
}

# install_miso builds the miso command from the pinned commit of OpenMiso.
# MISO_DIR is the OpenMiso repository.
install_miso() {
  local want source_dir="${MISO_DIR:-$repo/../openmiso}" pkg=github.com/infrashift/openmiso
  want="$(lock MISO_COMMIT)"
  if current miso "$want" && [[ -x "$bin_dir/miso" ]]; then
    echo "Found miso"
    return 0
  fi
  if ! git -C "$source_dir" cat-file -e "$want^{commit}" 2>/dev/null; then
    echo "FAIL  $source_dir does not have the OpenMiso commit $want" >&2
    exit 1
  fi
  mkdir -p "$work/openmiso"
  git -C "$source_dir" archive "$want" | tar -xf - -C "$work/openmiso"
  (cd "$work/openmiso" && CGO_ENABLED=0 GOTOOLCHAIN=local "$tools_dir/go/bin/go" build -trimpath \
    -ldflags "-s -w -X $pkg/version.GitCommit=$want" -o "$work/miso" .)
  put "$work/miso" miso "$want"
}

install_one() {
  local v
  case "$1" in
    go) install_go ;;
    zmake)
      v="$(lock ZMAKE_VERSION)"
      release zmake ZMAKE_SHA256 "$gh_url/infrashift/zmake/releases/download/$v/zmake-$v-linux-amd64.tar.gz" \
        zmake.tgz "zmake-$v-linux-amd64/bin/zmake" ;;
    golangci-lint)
      v="$(lock GOLANGCI_LINT_VERSION)"
      release golangci-lint GOLANGCI_LINT_SHA256 \
        "$gh_url/golangci/golangci-lint/releases/download/v$v/golangci-lint-$v-linux-amd64.tar.gz" \
        golangci.tgz "golangci-lint-$v-linux-amd64/golangci-lint" ;;
    shellcheck)
      v="$(lock SHELLCHECK_VERSION)"
      release shellcheck SHELLCHECK_SHA256 "$gh_url/koalaman/shellcheck/releases/download/$v/shellcheck-$v.linux.x86_64.tar.gz" \
        shellcheck.tgz "shellcheck-$v/shellcheck" ;;
    okfw)
      v="$(lock OKFW_VERSION)"
      release okfw OKFW_SHA256 "$gh_url/infrashift/okf-wiki/releases/download/$v/okfw-$v-linux-amd64.tar.gz" \
        okfw.tgz "okfw-$v-linux-amd64/bin/okfw" ;;
    semscope)
      v="$(lock SEMSCOPE_VERSION)"
      release semscope SEMSCOPE_SHA256 "$gh_url/infrashift/semscope/releases/download/$v/semscope-linux-amd64" semscope -  ;;
    lexiscope)
      v="$(lock LEXISCOPE_VERSION)"
      release lexiscope LEXISCOPE_SHA256 "$gh_url/infrashift/lexiscope/releases/download/$v/lexiscope-linux-amd64" lexiscope - ;;
    whac)
      v="$(lock WHAC_VERSION)"
      release whac WHAC_SHA256 "$gh_url/infrashift/whac-a-leak/releases/download/$v/whac_${v#v}_linux_amd64.tar.gz" \
        whac.tgz "whac_${v#v}_linux_amd64/whac" ;;
    miso) install_miso ;;
    vault)
      v="$(lock VAULT_VERSION)"
      release vault VAULT_SHA256 "$hc_url/vault/$v/vault_${v}_linux_amd64.zip" vault.zip vault ;;
    bao)
      v="$(lock BAO_VERSION)"
      release bao BAO_SHA256 "$gh_url/openbao/openbao/releases/download/v$v/openbao_${v}_linux_amd64.tar.gz" \
        bao.tgz bao ;;
    govulncheck) go_tool govulncheck GOVULNCHECK_VERSION golang.org/x/vuln/cmd/govulncheck ;;
    gotestsum) go_tool gotestsum GOTESTSUM_VERSION gotest.tools/gotestsum ;;
    *)
      echo "FAIL  unknown tool $1" >&2
      exit 2 ;;
  esac
}

all=(zmake go golangci-lint shellcheck okfw semscope lexiscope whac govulncheck gotestsum miso vault bao)
if [[ $# -eq 0 ]]; then
  set -- "${all[@]}"
fi
for t in "$@"; do
  install_one "$t"
done
echo "PASS  tools from tools.lock are in $tools_dir"
