#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 airchain contributors
# SPDX-License-Identifier: Apache-2.0
"""
airchain-file-playlist entrypoint.

Reads a JSON playlist file (array of {"file": str, "loops": int}) and
plays each entry sequentially into the configured MXL flow via the
gst-mxl-rs mxlsink element. `loops` is the number of times each file
is repeated; use -1 for infinite. The whole playlist itself repeats
forever unless PLAYLIST_ONCE=1 is set.

Required env:
  PLAYLIST_FILE  Path to the JSON playlist inside the container.
  MXL_DOMAIN     Path to the MXL domain directory.
  FLOW_ID        UUID of the flow to write.

Optional env:
  MEDIA_KIND     "video" (default) or "audio".
  VIDEO_FORMAT   Raw video format to send to mxlsink (default v210).
  PLAYLIST_ONCE  If set to "1", run the playlist a single pass and exit.

Playlist example:
  [
    {"file": "/media/intro.mp4", "loops": 1},
    {"file": "/media/main.mp4", "loops": 3},
    {"file": "/media/outro.mp4", "loops": 1}
  ]
"""

from __future__ import annotations

import json
import os
import signal
import subprocess
import sys
from pathlib import Path


def env(name: str, default: str | None = None, required: bool = False) -> str:
    val = os.environ.get(name, default)
    if required and not val:
        print(f"[playlist] ERROR: env var {name} is required", file=sys.stderr)
        sys.exit(64)
    return val or ""


def load_playlist(path: Path) -> list[dict]:
    try:
        data = json.loads(path.read_text())
    except FileNotFoundError:
        print(f"[playlist] ERROR: playlist file not found: {path}", file=sys.stderr)
        sys.exit(65)
    except json.JSONDecodeError as exc:
        print(f"[playlist] ERROR: invalid JSON in {path}: {exc}", file=sys.stderr)
        sys.exit(66)

    if not isinstance(data, list) or not data:
        print(f"[playlist] ERROR: playlist must be a non-empty JSON array", file=sys.stderr)
        sys.exit(67)

    entries: list[dict] = []
    for i, raw in enumerate(data):
        if not isinstance(raw, dict) or "file" not in raw:
            print(f"[playlist] ERROR: entry {i} missing 'file'", file=sys.stderr)
            sys.exit(68)
        entry = {"file": str(raw["file"]), "loops": int(raw.get("loops", 1))}
        if not Path(entry["file"]).exists():
            print(f"[playlist] ERROR: entry {i} file not found: {entry['file']}", file=sys.stderr)
            sys.exit(69)
        entries.append(entry)
    return entries


def build_pipeline(
    media_kind: str,
    input_file: str,
    flow_id: str,
    domain: str,
    video_format: str,
) -> list[str]:
    if media_kind == "video":
        return [
            "gst-launch-1.0", "-e",
            "filesrc", f"location={input_file}",
            "!", "decodebin",
            "!", "videoconvert",
            "!", "videorate",
            "!", f"video/x-raw,format={video_format}",
            "!", "queue",
            "!", "mxlsink", f"flow-id={flow_id}", f"domain={domain}",
        ]
    if media_kind == "audio":
        return [
            "gst-launch-1.0", "-e",
            "filesrc", f"location={input_file}",
            "!", "decodebin",
            "!", "audioresample",
            "!", "audioconvert",
            "!", "queue",
            "!", "mxlsink", f"flow-id={flow_id}", f"domain={domain}",
        ]
    print(f"[playlist] ERROR: unknown MEDIA_KIND={media_kind}", file=sys.stderr)
    sys.exit(70)


_stop = False


def _signal_handler(signum, _frame):
    global _stop
    print(f"[playlist] received signal {signum}, stopping after current item", flush=True)
    _stop = True


def main() -> int:
    signal.signal(signal.SIGINT, _signal_handler)
    signal.signal(signal.SIGTERM, _signal_handler)

    playlist_path = Path(env("PLAYLIST_FILE", required=True))
    mxl_domain = env("MXL_DOMAIN", required=True)
    flow_id = env("FLOW_ID", required=True)
    media_kind = env("MEDIA_KIND", "video")
    video_format = env("VIDEO_FORMAT", "v210")
    once = env("PLAYLIST_ONCE", "0") == "1"

    if not Path(mxl_domain).is_dir():
        print(f"[playlist] ERROR: MXL_DOMAIN is not a directory: {mxl_domain}", file=sys.stderr)
        return 71

    entries = load_playlist(playlist_path)
    print(
        f"[playlist] loaded {len(entries)} entries from {playlist_path}; "
        f"media={media_kind} domain={mxl_domain} flow={flow_id} once={once}",
        flush=True,
    )

    pass_index = 0
    while not _stop:
        pass_index += 1
        print(f"[playlist] pass #{pass_index}", flush=True)
        for entry in entries:
            if _stop:
                break
            iterations = entry["loops"]
            i = 0
            while not _stop and (iterations < 0 or i < iterations):
                i += 1
                print(
                    f"[playlist] play file={entry['file']} iter={i}/"
                    f"{'inf' if iterations < 0 else iterations}",
                    flush=True,
                )
                cmd = build_pipeline(
                    media_kind, entry["file"], flow_id, mxl_domain, video_format,
                )
                rc = subprocess.call(cmd)
                if rc != 0 and not _stop:
                    print(
                        f"[playlist] WARN gst-launch-1.0 exited with rc={rc}; continuing",
                        file=sys.stderr,
                        flush=True,
                    )
        if once:
            print("[playlist] PLAYLIST_ONCE=1, exiting", flush=True)
            break

    return 0


if __name__ == "__main__":
    sys.exit(main())
