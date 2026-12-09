#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 airchain contributors
# SPDX-License-Identifier: Apache-2.0
#
# airchain-file-record entrypoint
#
# Reads an MXL flow (video, audio, or both) and writes a muxed media
# file. The container is determined by OUTPUT_FILE's extension:
#   .mp4 / .m4a -> mp4mux (H.264 video, AAC audio)
#   .mkv        -> matroskamux
#
# Required env (at least one of VIDEO_FLOW_ID / AUDIO_FLOW_ID):
#   MXL_DOMAIN       Path to the MXL domain directory.
#   OUTPUT_FILE      Path to the output file.
#   VIDEO_FLOW_ID    UUID of the video flow to read (optional).
#   AUDIO_FLOW_ID    UUID of the audio flow to read (optional).
#
# Optional env:
#   VIDEO_BITRATE    x264 bitrate kbit/s (default 8000).
#   AUDIO_BITRATE    AAC bitrate bps (default 192000).
#   DURATION_SEC     If set, gracefully stop after N seconds.

set -euo pipefail

: "${MXL_DOMAIN:?MXL_DOMAIN must be set (path to the MXL domain directory)}"
: "${OUTPUT_FILE:?OUTPUT_FILE must be set (path to output file, e.g. /out/record.mp4)}"

if [[ -z "${VIDEO_FLOW_ID:-}" && -z "${AUDIO_FLOW_ID:-}" ]]; then
    echo "[file-record] ERROR: at least one of VIDEO_FLOW_ID / AUDIO_FLOW_ID must be set" >&2
    exit 64
fi
if [[ ! -d "${MXL_DOMAIN}" ]]; then
    echo "[file-record] ERROR: MXL_DOMAIN is not a directory: ${MXL_DOMAIN}" >&2
    exit 65
fi

OUT_DIR="$(dirname "${OUTPUT_FILE}")"
if [[ ! -d "${OUT_DIR}" ]]; then
    echo "[file-record] ERROR: output directory does not exist: ${OUT_DIR}" >&2
    exit 66
fi

VIDEO_BITRATE="${VIDEO_BITRATE:-8000}"
AUDIO_BITRATE="${AUDIO_BITRATE:-192000}"

ext="${OUTPUT_FILE##*.}"
case "${ext,,}" in
    mp4|m4a|mov) MUX="mp4mux" ;;
    mkv)         MUX="matroskamux" ;;
    *)
        echo "[file-record] ERROR: unsupported OUTPUT_FILE extension .${ext} (want mp4|mkv)" >&2
        exit 67
        ;;
esac

echo "[file-record] domain=${MXL_DOMAIN} output=${OUTPUT_FILE} mux=${MUX}"
echo "[file-record] video=${VIDEO_FLOW_ID:-<none>} audio=${AUDIO_FLOW_ID:-<none>}"

# Build the GStreamer pipeline as an array. We pass -e so GStreamer emits a
# proper EOS on SIGINT/SIGTERM, which is what flushes the mux and produces a
# valid moov atom in mp4 output. dumb-init forwards SIGTERM as SIGINT.
PIPELINE=("gst-launch-1.0" "-e" "${MUX}" "name=mux" "!" "filesink" "location=${OUTPUT_FILE}")

if [[ -n "${VIDEO_FLOW_ID:-}" ]]; then
    PIPELINE+=(
        "mxlsrc" "video-flow-id=${VIDEO_FLOW_ID}" "domain=${MXL_DOMAIN}"
        "!" "videoconvert"
        "!" "x264enc" "tune=zerolatency" "bitrate=${VIDEO_BITRATE}" "key-int-max=60"
        "!" "h264parse"
        "!" "queue"
        "!" "mux."
    )
fi

if [[ -n "${AUDIO_FLOW_ID:-}" ]]; then
    PIPELINE+=(
        "mxlsrc" "audio-flow-id=${AUDIO_FLOW_ID}" "domain=${MXL_DOMAIN}"
        "!" "audioconvert"
        "!" "audioresample"
        "!" "avenc_aac" "bitrate=${AUDIO_BITRATE}"
        "!" "aacparse"
        "!" "queue"
        "!" "mux."
    )
fi

# Run the pipeline. If DURATION_SEC is set, schedule a graceful SIGINT.
if [[ -n "${DURATION_SEC:-}" ]]; then
    echo "[file-record] will stop after ${DURATION_SEC}s"
    "${PIPELINE[@]}" &
    PID=$!
    (
        sleep "${DURATION_SEC}"
        kill -INT "${PID}" 2>/dev/null || true
    ) &
    wait "${PID}"
else
    exec "${PIPELINE[@]}"
fi
