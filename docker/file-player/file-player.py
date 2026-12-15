#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 airchain contributors
# SPDX-License-Identifier: Apache-2.0
"""
file-player: plays the video of one media file, or of a playlist of files,
into one GStreamer sink that runs until the process stops.

The file-loop and file-playlist images run it. The settings wrapper starts it
with the format of the output (--caps) and the output's sink as a pipeline
description that ends in the nmossink of the node's video output (--sink).

The player runs two pipelines. The playback pipeline decodes the files with
playbin, converts the video to the output format and hands each frame to an
intervideosink. The output pipeline is live: an intervideosrc produces a
frame at every tick of the output rate, from the latest frame it was handed,
into the sink. So the sink, the MXL writer and the node's NMOS Sender see
one steady stream for as long as the process runs, whatever happens between
two files.

  file-player --caps CAPS --sink DESCRIPTION --file PATH [--once]
  file-player --caps CAPS --sink DESCRIPTION --playlist PATH [--once]

--file plays one file, again and again. --playlist plays a JSON playlist:

  [
    {"file": "/media/intro.mp4", "loops": 1},
    {"file": "/media/main.mp4", "loops": 3}
  ]

Each entry plays `loops` times (default 1; -1 repeats it for ever), then the
next entry plays. The playlist starts again after its last entry. With
--once the player plays the file, or the playlist, one time, then ends its
stream and exits with status 0.

A file follows the one before it without a gap: playbin asks for the next
file before the current one ends. The player reads no audio.

On SIGINT or SIGTERM the player ends the output stream, which closes the
MXL writer, and exits with status 0. It exits with status 1 on a pipeline error
and with status 64 when its arguments or the playlist are not usable.
"""

from __future__ import annotations

import argparse
import json
import signal
import sys
from pathlib import Path

import gi

gi.require_version("Gst", "1.0")
from gi.repository import GLib, Gst  # noqa: E402

# GstPlayFlags: video only, so playbin decodes no audio and no subtitles.
PLAY_FLAG_VIDEO = 0x1


def fail(message: str) -> None:
    print(f"[file-player] {message}", file=sys.stderr, flush=True)
    sys.exit(64)


def load_playlist(path: Path) -> list[tuple[str, int]]:
    try:
        data = json.loads(path.read_text())
    except (OSError, json.JSONDecodeError) as exc:
        fail(f"cannot read the playlist {path}: {exc}")
    if not isinstance(data, list) or not data:
        fail("the playlist must be a non-empty JSON array")
    entries = []
    for index, entry in enumerate(data):
        if not isinstance(entry, dict) or not isinstance(entry.get("file"), str):
            fail(f"playlist entry {index} has no file")
        loops = entry.get("loops", 1)
        if not isinstance(loops, int) or loops == 0 or loops < -1:
            fail(f"playlist entry {index}: loops must be a positive integer or -1")
        if not Path(entry["file"]).is_file():
            fail(f"playlist entry {index}: no such file: {entry['file']}")
        entries.append((entry["file"], loops))
    return entries


class Cursor:
    """The order in which the files play."""

    def __init__(self, entries: list[tuple[str, int]], repeat: bool):
        self.entries = entries
        self.repeat = repeat
        self.index = 0
        self.played = 0

    def next(self) -> str | None:
        """Returns the next file to play, or None when the plays are done."""
        if self.index >= len(self.entries):
            if not self.repeat:
                return None
            self.index = 0
        path, loops = self.entries[self.index]
        self.played += 1
        if loops != -1 and self.played >= loops:
            self.index += 1
            self.played = 0
        return path


def main() -> int:
    parser = argparse.ArgumentParser(prog="file-player")
    parser.add_argument("--caps", required=True, help="the raw video format of the output")
    parser.add_argument("--sink", required=True, help="the output's sink, as a GStreamer pipeline description")
    source = parser.add_mutually_exclusive_group(required=True)
    source.add_argument("--file", help="a media file to play again and again")
    source.add_argument("--playlist", help="a JSON playlist")
    parser.add_argument("--once", action="store_true", help="play one time, then exit")
    args = parser.parse_args()

    if args.file is not None:
        if not Path(args.file).is_file():
            fail(f"no such file: {args.file}")
        entries = [(args.file, 1)]
    else:
        entries = load_playlist(Path(args.playlist))
    cursor = Cursor(entries, repeat=not args.once)

    Gst.init(None)
    channel = "file-player"
    try:
        output = Gst.parse_launch(f"intervideosrc channel={channel} ! {args.caps} ! {args.sink}")
        frames = Gst.parse_bin_from_description(
            f"videoconvert ! videoscale ! videorate ! {args.caps} ! intervideosink channel={channel}", True)
    except GLib.Error as exc:
        fail(f"the output is not a pipeline description: {exc.message}")
    playbin = Gst.ElementFactory.make("playbin", "player")
    if playbin is None:
        fail("GStreamer has no playbin")
    playbin.set_property("flags", PLAY_FLAG_VIDEO)
    playbin.set_property("video-sink", frames)

    def uri(path: str) -> str:
        return Gst.filename_to_uri(str(Path(path).resolve()))

    first = cursor.next()
    print(f"[file-player] playing {first}", flush=True)
    playbin.set_property("uri", uri(first))

    def about_to_finish(element: Gst.Element) -> None:
        following = cursor.next()
        if following is not None:
            print(f"[file-player] playing {following}", flush=True)
            element.set_property("uri", uri(following))

    playbin.connect("about-to-finish", about_to_finish)

    loop = GLib.MainLoop()
    status = 0
    ending = False

    def end_output() -> None:
        """Ends the output stream, which closes the MXL writer. A stream that
        does not end in time is stopped all the same."""
        nonlocal ending
        if not ending:
            ending = True
            output.send_event(Gst.Event.new_eos())
            GLib.timeout_add_seconds(5, lambda: loop.quit() or False)

    def on_message(_bus: Gst.Bus, message: Gst.Message, pipeline: str) -> None:
        nonlocal status
        if message.type == Gst.MessageType.EOS:
            if pipeline == "playback":
                print("[file-player] the files have played", flush=True)
                end_output()
            else:
                print("[file-player] end of stream", flush=True)
                loop.quit()
        elif message.type == Gst.MessageType.ERROR:
            error, debug = message.parse_error()
            print(f"[file-player] error from {message.src.get_name()}: {error.message} ({debug})",
                  file=sys.stderr, flush=True)
            status = 1
            loop.quit()
        elif message.type == Gst.MessageType.WARNING:
            warning, _ = message.parse_warning()
            print(f"[file-player] warning from {message.src.get_name()}: {warning.message}", flush=True)

    for pipeline, name in ((playbin, "playback"), (output, "output")):
        bus = pipeline.get_bus()
        bus.add_signal_watch()
        bus.connect("message", on_message, name)

    def on_signal() -> bool:
        print("[file-player] stopping: ending the stream", flush=True)
        end_output()
        return True

    GLib.unix_signal_add(GLib.PRIORITY_HIGH, signal.SIGINT, on_signal)
    GLib.unix_signal_add(GLib.PRIORITY_HIGH, signal.SIGTERM, on_signal)

    for pipeline in (output, playbin):
        if pipeline.set_state(Gst.State.PLAYING) == Gst.StateChangeReturn.FAILURE:
            print("[file-player] a pipeline cannot start", file=sys.stderr, flush=True)
            playbin.set_state(Gst.State.NULL)
            output.set_state(Gst.State.NULL)
            return 1
    loop.run()
    playbin.set_state(Gst.State.NULL)
    output.set_state(Gst.State.NULL)
    return status


if __name__ == "__main__":
    sys.exit(main())
