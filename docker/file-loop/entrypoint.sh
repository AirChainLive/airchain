#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 airchain contributors
# SPDX-License-Identifier: Apache-2.0
#
# airchain-file-loop entrypoint
#
# Plays $INPUT_FILE (any GStreamer-decodable container) in an infinite
# loop into the MXL domain $MXL_DOMAIN as flow $FLOW_ID. Video is the
# default; set MEDIA_KIND=audio for an audio-only loop.

set -euo pipefail

: "${INPUT_FILE:?INPUT_FILE must be set (path to media file inside the container)}"
: "${MXL_DOMAIN:?MXL_DOMAIN must be set (path to the MXL domain directory, e.g. /mxl-domain)}"
: "${FLOW_ID:?FLOW_ID must be set (UUID for the flow to be created)}"

MEDIA_KIND="${MEDIA_KIND:-video}"
VIDEO_FORMAT="${VIDEO_FORMAT:-v210}"

if [[ ! -e "${INPUT_FILE}" ]]; then
    echo "[file-loop] ERROR: INPUT_FILE not found: ${INPUT_FILE}" >&2
    exit 64
fi
if [[ ! -d "${MXL_DOMAIN}" ]]; then
    echo "[file-loop] ERROR: MXL_DOMAIN is not a directory: ${MXL_DOMAIN}" >&2
    exit 65
fi

echo "[file-loop] media=${MEDIA_KIND} file=${INPUT_FILE} domain=${MXL_DOMAIN} flow=${FLOW_ID}"

# We achieve "loop forever" with a shell while-true rather than a single
# multifilesrc, because most decodebin chains need a fresh tear-down/up
# between iterations to reset PTS and avoid mid-stream EOS races.
trap 'echo "[file-loop] SIGTERM received, exiting"; exit 0' SIGTERM SIGINT

while true; do
    case "${MEDIA_KIND}" in
        video)
            gst-launch-1.0 -e \
                filesrc location="${INPUT_FILE}" \
                ! decodebin \
                ! videoconvert \
                ! videorate \
                ! "video/x-raw,format=${VIDEO_FORMAT}" \
                ! queue \
                ! mxlsink flow-id="${FLOW_ID}" domain="${MXL_DOMAIN}"
            ;;
        audio)
            gst-launch-1.0 -e \
                filesrc location="${INPUT_FILE}" \
                ! decodebin \
                ! audioresample \
                ! audioconvert \
                ! queue \
                ! mxlsink flow-id="${FLOW_ID}" domain="${MXL_DOMAIN}"
            ;;
        *)
            echo "[file-loop] ERROR: unknown MEDIA_KIND=${MEDIA_KIND} (want video|audio)" >&2
            exit 66
            ;;
    esac
    echo "[file-loop] iteration finished; restarting"
    sleep 0.1
done
