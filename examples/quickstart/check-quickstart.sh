#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 airchain contributors
# SPDX-License-Identifier: Apache-2.0
#
# Runs the quickstart and checks it end to end:
#
#   1. starts test-pattern and file-record;
#   2. runs the platform, which takes the flows live, and checks that it
#      reports "the nodes are live";
#   3. on a Linux host, checks that the host sees the two flows in the
#      MXL Domain, /dev/shm/airchain-quickstart;
#   4. checks that recordings/output.mp4 grows;
#   5. stops the stack, which finishes the file, and plays the file's
#      video and audio streams with gst-launch-1.0;
#   6. removes the recording, the containers and the MXL Domain.
#
#   examples/quickstart/check-quickstart.sh
#
# QUICKSTART_IMAGES chooses the images of the two nodes:
#
#   built      (the default) the images built from ../../docker/Dockerfile,
#              airchain-test-pattern:dev and airchain-file-record:dev, as
#              docker-compose.build.yaml names them. The script stops when
#              one is missing.
#   published  the images docker-compose.yaml names, from airchain.live. The
#              script pulls the ones this machine lacks.
#
# RUN_SECONDS (default 10) is how long it watches the recording grow. The
# recording is written by uid 1000 in the containers, so recordings/ must be
# writable for that uid. The script builds nothing and leaves the images.

set -euo pipefail

cd "$(dirname "$0")"
run_seconds=${RUN_SECONDS:-10}
recording=recordings/output.mp4
domain=/dev/shm/airchain-quickstart
compose=(docker compose)
started=false

say() { echo "[check] $*"; }

case "${QUICKSTART_IMAGES:-built}" in
    built) export COMPOSE_FILE=${COMPOSE_FILE:-docker-compose.yaml:docker-compose.build.yaml} ;;
    published) export COMPOSE_FILE=${COMPOSE_FILE:-docker-compose.yaml} ;;
    *)
        say "QUICKSTART_IMAGES is \"built\" or \"published\""
        exit 2
        ;;
esac
pattern_image=$("${compose[@]}" config --images test-pattern)
record_image=$("${compose[@]}" config --images file-record)

finish() {
    status=$?
    if $started; then
        if [ "$status" -ne 0 ]; then
            say "logs of the nodes:"
            "${compose[@]}" logs --no-color --tail 40 test-pattern file-record || true
        fi
        "${compose[@]}" down --volumes --remove-orphans --timeout 20 >/dev/null 2>&1 || true
        # The recording belongs to uid 1000; remove it from inside a container.
        docker run --rm --entrypoint rm -v "$PWD/recordings:/recordings" \
            "$record_image" -f /recordings/output.mp4 || true
        docker run --rm --user 0 --entrypoint rm -v /dev/shm:/shm \
            "$record_image" -rf "/shm/${domain##*/}" || true
    fi
    if [ "$status" -eq 0 ]; then say "passed"; else say "FAILED"; fi
    exit "$status"
}
trap finish EXIT

if [ -e "$recording" ]; then
    say "$recording exists; move it away first"
    exit 2
fi
say "images: $pattern_image, $record_image"
for image in "$pattern_image" "$record_image"; do
    if docker image inspect "$image" >/dev/null 2>&1; then
        continue
    fi
    if [ "${QUICKSTART_IMAGES:-built}" = built ]; then
        say "no image $image; build it first (../../docker/README.md)"
        exit 2
    fi
    say "pulling $image"
    docker pull --quiet "$image" >/dev/null
done

started=true
say "starting test-pattern and file-record"
"${compose[@]}" up --detach --no-build --pull never test-pattern file-record

if ! "${compose[@]}" exec -T file-record test -w /recordings; then
    say "/recordings is not writable for uid 1000 in file-record; make recordings/ writable"
    exit 1
fi

say "running the platform"
log=$("${compose[@]}" run --rm --no-deps platform 2>&1) || {
    printf '%s\n' "$log"
    say "the platform failed"
    exit 1
}
printf '%s\n' "$log"
if ! printf '%s\n' "$log" | grep -q '\[platform\] the nodes are live'; then
    say "the platform did not report that the nodes are live"
    exit 1
fi

# On a Linux host the Domain is the host's own shared memory. With Docker
# Desktop it is inside Docker's Linux VM, and the host has no such path.
if [ "$(uname -s)" = Linux ]; then
    flows=$(find "$domain" -maxdepth 1 -type d -name '*.mxl-flow' | wc -l)
    say "the host sees $flows flows in $domain"
    if [ "$flows" -ne 2 ]; then
        say "the host does not see the two flows of the graph"
        exit 1
    fi
fi

size() {
    "${compose[@]}" exec -T file-record stat -c %s /recordings/output.mp4 2>/dev/null || echo 0
}
sleep 5
first=$(size)
sleep "$run_seconds"
second=$(size)
say "recording: $first bytes, then $second bytes ${run_seconds}s later"
if [ "$first" -le 0 ] || [ "$second" -le "$first" ]; then
    say "the recording does not grow"
    exit 1
fi

say "stopping the stack; file-record finishes the file"
"${compose[@]}" stop --timeout 20 >/dev/null

# gst-launch-1.0 links the file's video stream and its audio stream to
# sinks and reads the file to its end. It fails when the file cannot be
# read, and timeout ends it when one of the two streams is missing.
played=$(docker run --rm --entrypoint timeout -v "$PWD/recordings:/recordings:ro" \
    "$record_image" 60 gst-launch-1.0 -q \
    filesrc location=/recordings/output.mp4 ! qtdemux name=demux \
    demux.video_0 ! queue ! fakesink demux.audio_0 ! queue ! fakesink 2>&1) || {
    printf '%s\n' "$played"
    say "the recording does not play as video and audio"
    exit 1
}
say "the recording plays as video and audio"
