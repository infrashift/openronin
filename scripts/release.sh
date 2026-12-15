#!/usr/bin/env bash
# Build the release archives of OpenRonin (ADR-0025).
#
# For each architecture, the script builds ronin, ronin-logmon and
# ronin-executor. Then it puts them in ronin_<version>_linux_<arch>.tar.gz
# with LICENSE, README.md, CHANGELOG.md and the SELinux module
# openronin-connect.cil. Last, it writes SHA256SUMS. The
# output goes to pkg/release/.
#
# The archives are reproducible: the files are in a fixed order, each file
# has the time of the HEAD commit and the owner 0, and gzip writes no name and
# no time. A release comes from a commit with no local changes.
#
# Usage:
#   release.sh <version> <arch>...
#
# The build files set these environment variables:
#   GO            the go command
#   GO_LDFLAGS    the linker flags (commit, build date, CalVer)
#   GO_TAGS       the build tags
#   CC_<arch>     the C compiler for <arch>. ronin and ronin-executor need
#                 cgo (libcontainer). Leave CC_<arch> empty for the
#                 architecture of this machine to use the default compiler.
# SPDX-License-Identifier: MPL-2.0
set -euo pipefail

if [[ $# -lt 2 ]]; then
    echo "usage: release.sh <version> <arch>..." >&2
    exit 2
fi
version=$1
shift
if [[ ! $version =~ ^[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.+-]+)?$ ]]; then
    echo "release.sh: the version \"${version}\" is not a SemVer version" >&2
    exit 2
fi

: "${GO:?set GO to the go command}"
: "${GO_LDFLAGS:?set GO_LDFLAGS}"
GO_TAGS=${GO_TAGS:-}
out=pkg/release
host_arch=$("$GO" env GOHOSTARCH)
epoch=$(git show -s --format=%ct HEAD)

# compiler_for prints the C compiler for an architecture. It prints nothing
# for the architecture of this machine when CC_<arch> is empty.
compiler_for() {
    local arch=$1 var="CC_$1" cc
    cc=${!var:-}
    if [[ -z $cc ]]; then
        if [[ $arch != "$host_arch" ]]; then
            echo "release.sh: set ${var} to a C compiler for linux/${arch}" >&2
            return 1
        fi
        return 0
    fi
    if ! command -v "$cc" >/dev/null; then
        echo "release.sh: the C compiler \"${cc}\" for linux/${arch} is not installed; install it or set ${var}" >&2
        return 1
    fi
    printf '%s\n' "$cc"
}

# build_arch builds the three binaries for one architecture in a directory.
build_arch() {
    local arch=$1 dir=$2 cc
    cc=$(compiler_for "$arch")
    local -a cgo_env=(CGO_ENABLED=1 GOOS=linux GOARCH="$arch")
    if [[ -n $cc ]]; then
        cgo_env+=(CC="$cc")
    fi
    env "${cgo_env[@]}" "$GO" build -trimpath -ldflags "$GO_LDFLAGS" -tags "$GO_TAGS" -o "$dir/ronin" .
    env "${cgo_env[@]}" "$GO" build -trimpath -ldflags "$GO_LDFLAGS" -o "$dir/ronin-executor" ./cmd/ronin-executor
    CGO_ENABLED=0 GOOS=linux GOARCH="$arch" "$GO" build -trimpath -ldflags "$GO_LDFLAGS" -o "$dir/ronin-logmon" ./cmd/ronin-logmon
}

# pack writes one reproducible tar.gz archive of the files in a directory.
pack() {
    local dir=$1 archive=$2
    tar --create --directory "$dir" --sort=name --mtime="@${epoch}" \
        --owner=0 --group=0 --numeric-owner --format=gnu \
        --mode='u+rwX,go+rX,go-w' \
        ronin ronin-logmon ronin-executor LICENSE README.md CHANGELOG.md openronin-connect.cil |
        gzip -n -9 >"$archive"
}

if [[ -n $(git status --porcelain) ]]; then
    echo "release.sh: WARNING: the work tree has changes that are not in a commit; do not publish these archives" >&2
fi

rm -rf "$out"
mkdir -p "$out"
for arch in "$@"; do
    if [[ ! $arch =~ ^(amd64|arm64)$ ]]; then
        echo "release.sh: OpenRonin releases only amd64 and arm64, not \"${arch}\"" >&2
        exit 2
    fi
    dir="$out/stage/linux_${arch}"
    mkdir -p "$dir"
    echo "==> linux/${arch}"
    build_arch "$arch" "$dir"
    cp LICENSE README.md CHANGELOG.md dist/selinux/openronin-connect.cil "$dir/"
    touch --no-dereference --date="@${epoch}" "$dir"/*
    pack "$dir" "$out/ronin_${version}_linux_${arch}.tar.gz"
done
rm -rf "$out/stage"

(cd "$out" && sha256sum -- *.tar.gz >SHA256SUMS)
echo "==> ${out}"
cat "$out/SHA256SUMS"
