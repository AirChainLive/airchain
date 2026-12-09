# airchain quickstart

Run the airchain stack locally in ~90 seconds. No registry account,
no broadcast hardware, no Kubernetes. Two containers + a shared MXL
domain produce a playable MP4 on disk; the airchain CLI lets you
preview the flow live in a native GStreamer window.

What you're running:

```
   test-pattern        mxl-domain          file-record
   ┌────────────┐     ┌─────────┐     ┌──────────────┐
   │ SMPTE bars │ ──> │   MXL   │ ──> │  H.264 + AAC │ ──> recordings/output.mp4
   │ + 1 kHz    │     │ shmem   │     │   mp4mux     │
   └────────────┘     └─────────┘     └──────────────┘
       (writer)         (fabric)          (reader)
```

The same MXL flow can also be read live by any GStreamer pipeline,
which is what `airchain preview` does for you.

## Prerequisites

* **Docker + Compose v2.** That's it for the headline demo.
* **Linux kernel ≥ 5.x** with cgroup v2 (any modern distro). The
  `tmpfs` MXL domain is the only non-portable bit; on macOS see the
  Darwin section below.
* (Optional) **The airchain CLI** for the live preview step — install
  with `go install github.com/AirChainLive/airchain/cli/cmd/airchain@latest`
  or grab a release from
  <https://github.com/AirChainLive/airchain/releases>.

First build is slow (~30–60 minutes) because Docker compiles the
dmf-mxl/mxl SDK + the Rust GStreamer plugin from source. Subsequent
runs are seconds.

## Run it

```bash
git clone https://github.com/AirChainLive/airchain.git
cd airchain/examples/quickstart
docker compose up --build
```

After about 10 seconds, `./recordings/output.mp4` starts growing on
disk. Stop the stack with **Ctrl-C** — `file-record` flushes a proper
mux trailer on SIGTERM so the file is immediately playable in any
media player (VLC, mpv, QuickTime, &c.):

```bash
mpv ./recordings/output.mp4
```

You should see vivid SMPTE colour bars and hear a 1 kHz tone.

## Preview a live flow

While the stack is still up, open a second terminal and:

```bash
# Bind-mount the in-container MXL domain so the CLI can see the flows.
# (Linux only — on Darwin the volume is already host-visible.)
sudo mkdir -p ./mxl-domain
sudo mount --bind /var/lib/docker/volumes/airchain-quickstart_mxl-domain/_data ./mxl-domain

# List flows.
airchain preview --domain ./mxl-domain --list

# Preview the video flow.
airchain preview --domain ./mxl-domain 5fbec3b1-1b0f-417d-9059-8b94a47197ed
```

A native window pops up showing the live SMPTE pattern. Ctrl-C the
preview window to exit.

> **The preview verb shells out to `gst-launch-1.0`** with the
> [`gst-mxl-rs`][gst-mxl-rs] plugin from the dmf-mxl/mxl project.
> Both must be on `PATH` (or `GST_PLUGIN_PATH` for the plugin). See
> [Building the GStreamer MXL plugin][mxl-build] in the dmf-mxl docs
> if you don't have it installed yet — or use the [`mxl-gst-sink`
> binary][mxl-tools] from the same project as a fallback.

[gst-mxl-rs]: https://github.com/dmf-mxl/mxl/tree/main/rust/gst-mxl-rs
[mxl-build]: https://github.com/dmf-mxl/mxl/blob/main/docs/Building.md
[mxl-tools]: https://github.com/dmf-mxl/mxl/blob/main/docs/Tools.md

## What's in this directory

| File | What it is |
|---|---|
| `docker-compose.yaml` | Two-service stack: `test-pattern` writer + `file-record` reader. Shared MXL volume. |
| `flow-configs/video.json` | NMOS Flow JSON declaring the synthetic video flow (1080p59.94, v210). |
| `flow-configs/audio.json` | NMOS Flow JSON declaring the synthetic audio flow (48 kHz, 2-channel Float32). |
| `recordings/` | Bind-mount target for `file-record`'s output. Gitignored. |

The container images are built from `../../docker/test-pattern/` and
`../../docker/file-record/` in this repo (see those directories'
`Dockerfile`s for the full multi-stage build).

## Swap pieces

This is intentionally a small Lego set. Replace any of the three
boxes:

* **Source other than test-pattern.** Try `file-loop` (loops a video
  file forever) or `file-playlist` (sequential N-file playback). Both
  ship in `../../docker/file-{loop,playlist}/`. Drop a video file
  into a bind-mount, point the env at it, restart the stack.
* **A different sink.** `file-record` is one option; you can also
  build any GStreamer pipeline that consumes `mxlsrc`. Set `mxlsrc
  domain=/mxl-domain video-flow-id=...` and you're reading the same
  flow.
* **Run on real broadcast IO.** Bind a LAN source with a `spec.sources[]`
  entry (`kind: external-source`, `protocol: omt` or `ndi`), send to the LAN
  with an OMT or NDI sender node, or send SRT / RIST / UDP / RTMP out with
  an egress node, from whichever vendor's registry entries you use. The
  flow IDs above are the wire; everything else composes. Under an airchain
  runtime, contribution feeds arrive as external sources and ST 2110
  destinations are bound rather than instantiated — see the source and sink bindings in
  [`docs/spec/airchain-spec.md`](../../docs/spec/airchain-spec.md).

## Darwin / macOS

The `tmpfs` domain volume doesn't apply on Darwin — Docker Desktop
runs everything inside its own Linux VM, so the tmpfs is allocated
there. The compose file works as-is, but the bind-mount step in the
preview section needs the path inside the Linux VM rather than the
host. Easier path: install the dmf-mxl/mxl tools directly on Darwin
and use the on-host MXL domain (`/tmp/mxl` is the dmf-mxl/mxl docs
default on Darwin). Compose with `target: /tmp/mxl` and the host bind
becomes `~/.airchain/mxl-domain`.

## Troubleshooting

* **`./recordings/output.mp4` is 0 bytes after Ctrl-C** — `file-record`
  may not have started before you stopped the stack. Wait for
  `[file-record] domain=/mxl-domain output=...` in the logs before
  Ctrl-C, then ≥3 seconds for the mux trailer to flush.
* **`airchain preview` says "mxlsrc not found"** — install
  `gst-mxl-rs` per the [Building MXL][mxl-build] doc and set
  `GST_PLUGIN_PATH` to its build output directory. The error message
  includes the exact path.
* **`airchain preview --list` says the domain doesn't exist** — the
  bind-mount step above must run after `docker compose up` has started
  the test-pattern container (which is what creates the volume).
* **The first build takes forever** — yes, it compiles libmxl
  (CMake + vcpkg) and the Rust plugin from source. The four
  Dockerfiles share a base/builder stage so subsequent images reuse
  the cache. Once images are pushed to ghcr.io (work in progress)
  `docker compose pull` will skip the build entirely.

## What's next

You've just run an airchain composition end to end. From here:

* Browse the catalog at <https://airchain.live> — pick a different
  source or sink node, drop its image ref into a service.
* Read the spec at <https://airchain.live/spec> to see the manifest
  format these images declare against.
* Try `airchain validate` against your own manifest.
* To run airchains in Kubernetes with proper scheduling, pipeline
  composition, and observability, use a runtime that materializes
  airchain chain files.
