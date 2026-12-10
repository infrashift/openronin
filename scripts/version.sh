#!/usr/bin/env bash
# Copyright (c) HashiCorp, Inc.
# SPDX-License-Identifier: MPL-2.0


version_file=$1
version_metadata_file=$2
version=$(awk '$1 == "Version" && $2 == "=" { gsub(/"/, "", $3); print $3 }' <"${version_file}")
prerelease=$(awk '$1 == "VersionPrerelease" && $2 == "=" { gsub(/"/, "", $3); print $3 }' <"${version_file}")
# OpenRonin: an optional third argument is the CalVer number of the release.
# It replaces the metadata in the version file.
metadata=${3:-$(awk '$1 == "VersionMetadata" && $2 == "=" { gsub(/"/, "", $3); print $3 }' <"${version_metadata_file}")}

if [ -n "$metadata" ] && [ -n "$prerelease" ]; then
    echo "${version}-${prerelease}+${metadata}"
elif [ -n "$metadata" ]; then
    echo "${version}+${metadata}"
elif [ -n "$prerelease" ]; then
    echo "${version}-${prerelease}"
else
    echo "${version}"
fi
