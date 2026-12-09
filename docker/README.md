<!--
SPDX-FileCopyrightText: 2026 airchain contributors
SPDX-License-Identifier: Apache-2.0
-->

# airchain reference node images

This directory contains the Dockerfiles for the four reference airchain
node images (publisher `mxl-examples`). Each image wraps a GStreamer pipeline around the
[`dmf-mxl/mxl`](https://github.com/dmf-mxl/mxl) C++ library and its
`gst-mxl-rs` plugin, so a visitor can spin up the node with a single
`docker run` against an MXL domain directory.

| Path                       | Image                                      | Role                                               |
| -------------------------- | ------------------------------------------ | -------------------------------------------------- |
| `test-pattern/Dockerfile`  | `ghcr.io/airchainlive/test-pattern:0.1.0`  | SMPTE bars + tone source (wraps `mxl-gst-testsrc`) |
| `file-loop/Dockerfile`     | `ghcr.io/airchainlive/file-loop:0.1.0`     | Loop a single media file into one MXL flow         |
| `file-playlist/Dockerfile` | `ghcr.io/airchainlive/file-playlist:0.1.0` | Sequential N-file playback (JSON playlist)         |
| `file-record/Dockerfile`   | `ghcr.io/airchainlive/file-record:0.1.0`   | Record an MXL video/audio flow to mp4/mkv          |

## Shared build pattern

All four Dockerfiles use the **same three-stage build** so that Docker's
build cache can be reused across images:

1. **`base`** — Debian Trixie slim + the GStreamer runtime set
   (`base`, `good`, `bad`, `ugly`, `libav`). `dumb-init` is added for
   clean signal propagation. A non-root `mxl` user (uid 1000) is created
   to match the `uid=1000` `tmpfs` option used by the upstream
   `dmf-mxl/mxl` example compose file.

2. **`builder`** — bootstraps `microsoft/vcpkg` (pinned via `VCPKG_REF`),
   clones `dmf-mxl/mxl` (pinned via `MXL_REF`), then:
   - builds and installs the C++ side with the `Linux-Clang-Release`
     preset (`libmxl.so`, the `mxl-*` tool binaries) to `/usr`,
   - builds `gst-mxl-rs` with `cargo build --release` to produce
     `libgstmxl.so`.
   `mxl-sys/build.rs` triggers its own internal libmxl build via the
   `cmake` crate to satisfy link-time symbols — that copy is discarded.

3. **`runtime`** — copies only the artifacts that are needed: `libmxl*`
   into `/usr/lib`, `libgstmxl.so` into `/usr/lib/gstreamer-1.0`, the
   relevant tool binary or wrapper script, and the upstream `LICENSE.txt`
   plus `LICENSES/` tree into `/usr/share/licenses/mxl/`. The runtime
   stage sets:

   ```
   LD_LIBRARY_PATH=/usr/lib
   GST_PLUGIN_PATH=/usr/lib/gstreamer-1.0
   ```

   and drops back to the `mxl` user.

### Pinned versions

The pins live as `ARG`s in every Dockerfile and must be updated
**in lockstep** across all four files:

```
ARG MXL_REF=96dfde6b5aaf09c615a31e58bab480f2cff4c706   # dmf-mxl/mxl
ARG VCPKG_REF=2025.06.13
ARG RUST_VERSION=1.85.0
```

Use `--build-arg MXL_REF=<sha>` etc. to test newer upstream commits
without editing the files.

## Building locally

From the airchain repo root:

```bash
docker build -f docker/test-pattern/Dockerfile  -t airchain-test-pattern:dev  docker/test-pattern
docker build -f docker/file-loop/Dockerfile     -t airchain-file-loop:dev     docker/file-loop
docker build -f docker/file-playlist/Dockerfile -t airchain-file-playlist:dev docker/file-playlist
docker build -f docker/file-record/Dockerfile   -t airchain-file-record:dev   docker/file-record
```

Each build context is the per-image subdirectory because the Dockerfiles
clone the MXL source themselves (they do **not** depend on any files in
the airchain repo apart from their own `entrypoint.sh` / `playlist.py`).

To validate just the builder stage (faster, useful for syntax checks):

```bash
docker build --target builder -f docker/test-pattern/Dockerfile docker/test-pattern
```

## Multi-arch (linux/amd64 + linux/arm64)

The Debian Trixie base, the upstream `vcpkg` baseline, and the Rust
toolchain all support both architectures. Build a multi-arch manifest
with `buildx`:

```bash
docker buildx create --name airchain-builder --use   # one-time
docker buildx inspect --bootstrap

for node in test-pattern file-loop file-playlist file-record; do
  docker buildx build \
    --platform linux/amd64,linux/arm64 \
    -f docker/${node}/Dockerfile \
    -t ghcr.io/airchainlive/${node}:0.1.0 \
    --push \
    docker/${node}
done
```

`buildx --push` writes the multi-arch manifest directly to the registry;
omit `--push` to keep the build local (single-arch only — `docker load`
does not support multi-arch manifests).

## Publishing to ghcr.io

```bash
echo "${GHCR_PAT}" | docker login ghcr.io -u <github-user> --password-stdin
```

The PAT needs the `write:packages` scope. After the first push, set the
package visibility to **public** in the GitHub UI (Packages > Settings)
so that `docker pull ghcr.io/airchainlive/<node>:0.1.0` works
without auth.

## Running

Every image expects an MXL domain mounted at a known path. The upstream
`docker-compose.yaml` uses a tmpfs volume; the simplest equivalent is:

```bash
docker volume create --driver local \
  --opt type=tmpfs --opt device=none \
  --opt o=nosuid,strictatime,uid=1000,gid=1000,mode=0755 \
  mxl-domain
```

Then a representative end-to-end run:

```bash
# Producer
docker run --rm -d --name tp \
  -v mxl-domain:/mxl-domain \
  -v "$PWD/flow-configs":/flow-configs:ro \
  ghcr.io/airchainlive/test-pattern:0.1.0 \
  -d /mxl-domain -v /flow-configs/flow-video-v210.json

# Recorder (stops after 10 s)
docker run --rm \
  -v mxl-domain:/mxl-domain \
  -v "$PWD/out":/out \
  -e MXL_DOMAIN=/mxl-domain \
  -e VIDEO_FLOW_ID=5fbec3b1-1b0f-417d-9059-8b94a47197ed \
  -e OUTPUT_FILE=/out/record.mp4 \
  -e DURATION_SEC=10 \
  ghcr.io/airchainlive/file-record:0.1.0

docker stop tp
```

## Layer-cache hygiene

The builder stage is byte-for-byte identical across the four
Dockerfiles. As long as the `ARG` values (`MXL_REF`, `VCPKG_REF`,
`RUST_VERSION`, `DEBIAN_BASE`) stay in sync, BuildKit will reuse the
expensive `vcpkg bootstrap` / `cmake build` / `cargo build` layers
between images. If a build seems slow, double-check those args.

## Image-size budget

Target is **< 1 GB** per runtime image. The bulk comes from
`gstreamer1.0-plugins-bad/ugly/libav` (~250 MB combined) and `libmxl`
(~30 MB). If size becomes a problem:

- drop `gstreamer1.0-plugins-ugly` from the nodes that don't need
  H.264 decode/encode (test-pattern doesn't),
- consider an `alpine` runtime stage (requires a separate musl build
  pass for libmxl, which is non-trivial — leave for later).
