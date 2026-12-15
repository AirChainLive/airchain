#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 airchain contributors
# SPDX-License-Identifier: Apache-2.0
#
# Publishes the four reference node images from OCI archives, one archive
# for each node and architecture, as <node>-amd64.tar and <node>-arm64.tar.
#
#   docker/publish-images.sh <archives directory> [registry]
#
# Each image gets the name its node's manifest gives in
# spec.provisioning.image, with the registry, airchain.live by default, in
# place of the name's first part. Log in with `regctl registry login` first.
#
# A tag that holds another image stays as it is and the script stops before
# it pushes anything, unless REPLACE=true.
#
# It needs regctl and yq.

set -euo pipefail

if [ $# -lt 1 ] || [ $# -gt 2 ]; then
    echo "usage: $0 <archives directory> [registry]" >&2
    exit 2
fi
archives=$(cd "$1" && pwd)
registry=${2:-airchain.live}
cd "$(dirname "$0")/.."

nodes="test-pattern file-loop file-playlist file-record"
layout=$(mktemp -d)
trap 'rm -rf "$layout"' EXIT

# The registry takes a layer in pieces, each at most this many bytes.
piece=$((32 * 1024 * 1024))
regctl registry set "$registry" --blob-max "$piece" --blob-chunk "$piece"

# One index of both architectures for each node, in a local layout.
refused=0
for node in $nodes; do
    name=$(yq -e '.spec.provisioning.image' "catalog/example/$node.manifest.airchain.yaml")
    target=$registry/${name#*/}
    for arch in amd64 arm64; do
        regctl image import "ocidir://$layout/$node:$arch" "$archives/$node-$arch.tar"
    done
    regctl index create "ocidir://$layout/$node:index" \
        --ref "ocidir://$layout/$node:amd64" --ref "ocidir://$layout/$node:arm64" > /dev/null
    echo "$target" > "$layout/$node.target"

    new=$(regctl image digest "ocidir://$layout/$node:index")
    held=$(regctl image digest "$target" 2> /dev/null || true)
    if [ -n "$held" ] && [ "$held" != "$new" ] && [ "${REPLACE:-false}" != true ]; then
        echo "$target holds another image, $held" >&2
        refused=1
    fi
done
if [ "$refused" = 1 ]; then
    echo "Nothing was pushed. Set REPLACE=true to replace the images." >&2
    exit 1
fi

for node in $nodes; do
    target=$(cat "$layout/$node.target")
    regctl image copy "ocidir://$layout/$node:index" "$target"
    new=$(regctl image digest "ocidir://$layout/$node:index")
    held=$(regctl image digest "$target")
    if [ "$held" != "$new" ]; then
        echo "$target holds $held after the push, not $new" >&2
        exit 1
    fi
    echo "published $target $held"
done
