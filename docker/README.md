<!--
SPDX-FileCopyrightText: 2026 airchain contributors
SPDX-License-Identifier: Apache-2.0
-->

# airchain reference node images

This directory builds the four reference airchain node images (publisher
`example`). Each image is a GStreamer pipeline whose MXL ends are the
`nmossink` and `nmossrc` elements of [NvNmos](https://github.com/NVIDIA/nvnmos).
Those elements wrap the `mxlsink` and `mxlsrc` elements of `gst-mxl-rs`
from [`dmf-mxl/mxl`](https://github.com/dmf-mxl/mxl) and give each MXL flow
an NMOS Sender or Receiver. A node serves its settings endpoint on port 8080
and its NMOS APIs (IS-04 Node API, IS-05 Connection API) on port 3212. A
platform pushes the settings with one `PUT`, then takes each flow live over
IS-05.

| Target          | Image                                       | Pipeline                                              | NMOS resources                   |
| --------------- | ------------------------------------------- | ----------------------------------------------------- | -------------------------------- |
| `test-pattern`  | `airchain.live/example/test-pattern:0.1.0`  | `videotestsrc` and `audiotestsrc` into two `nmossink` | Senders `video_out`, `audio_out` |
| `file-loop`     | `airchain.live/example/file-loop:0.1.0`     | one file, played again and again, into `nmossink`     | Sender `video_out`               |
| `file-playlist` | `airchain.live/example/file-playlist:0.1.0` | a JSON playlist of files into `nmossink`              | Sender `video_out`               |
| `file-record`   | `airchain.live/example/file-record:0.1.0`   | two `nmossrc` into H.264, AAC and an MP4 or MKV file  | Receivers `video_in`, `audio_in` |

| Path                 | What it is                                                                 |
| -------------------- | -------------------------------------------------------------------------- |
| `Dockerfile`         | All four images, one target each, on shared stages.                        |
| `settings-wrapper/`  | The entrypoint of every image: settings endpoint and process supervisor.   |
| `file-player/`       | The player that `file-loop` and `file-playlist` run.                       |
| `<image>/settings.json` | What the wrapper knows about that node, generated from its manifest.    |
| `notices/notices.py` | Collects the licence texts during the build and writes the notices index.  |
| `publish-images.sh`  | Pushes the images of both architectures to the registry.                   |
| `check-image.sh`     | Checks a built image: licence material, Debian copyright files, Avahi, programs. |

## What runs in an image

```
dumb-init
└── settings-wrapper        settings endpoint, port 8080, from the start
    ├── nvnmosd             NvNmos NMOS daemon, from the start
    └── the pipeline        after the first successful PUT:
                            gst-launch-1.0 (test-pattern, file-record)
                            or file-player (file-loop, file-playlist)
```

- `settings-wrapper` serves the settings endpoint (`GET` and `PUT`
  `/settings`, node-manifest.md section 8.2). It starts `nvnmosd` first and
  waits for its socket, `/tmp/nvnmosd.sock`. It starts the pipeline after
  the first successful `PUT`, with a command line it builds from the
  settings. When a later `PUT` changes a value, it stops the pipeline and
  starts it again. On `SIGTERM` it stops the pipeline with `SIGINT`, which
  ends its streams, closes its MXL writers and finishes its output file,
  then stops `nvnmosd`. It exits with the pipeline's status, or with 2 when
  `nvnmosd` stops on its own.
- `nvnmosd` is the NMOS daemon of NvNmos. It runs nmos-cpp, and serves the
  node's NMOS APIs on port 3212 while the pipeline is running. The NMOS
  elements of the pipeline open a session with it over the Unix socket.
- The pipeline's `nmossink` and `nmossrc` elements each add one Sender or
  Receiver to the node. When the pipeline stops, the node's Senders and
  Receivers go, and the NMOS APIs with them.

The image runs no D-Bus and no Avahi daemon. Without them nmos-cpp finds no
NMOS registry by DNS-SD and does not advertise the node, and the node's
NMOS APIs work all the same: a platform reads them at the address it gave
the node (node-manifest.md section 6.1). A few errors and warnings about
DNS-SD at the start of the pipeline are expected, such as
`DNSServiceBrowse reported error: -65537`. nmos-cpp searches again every
second and logs the same messages each time. The wrapper writes each of
them once and leaves the repeats out of the log, until a search finds an
API. Every other line of `nvnmosd` is in the log.

Two details of the pipelines keep an activation from failing. An
activation puts the MXL writer in place of a placeholder, and the stream
renegotiates: so a converter (`audioconvert`, `videoconvert`) stands right
before each `nmossink`, and the file player states the colorimetry, the
pixel aspect ratio and the interlace mode of its output.

## Taking a node live

1. The node starts. It serves its settings endpoint and applies no
   settings. It serves no NMOS API yet, and reads and writes no flow.
2. The platform pushes the complete set of settings. The pipeline starts,
   and within a few seconds the NMOS APIs on port 3212 list the node's
   Senders and Receivers. Every one is inactive.
3. The platform matches each Sender and Receiver to a manifest port by its
   group hint, `urn:x-nmos:tag:grouphint/v1.0`: `test-pattern:video_out` is
   the port `video_out` of the node `test-pattern`. The element's NMOS name
   (`urn:x-nvnmos:tag:name`) is the port id too.
4. The platform stages `mxl_domain_id` and `mxl_flow_id` on each Sender
   and Receiver over IS-05 and activates it. On a Sender `"auto"` lets the
   node choose the flow id, which the platform then reads from `/active`.
   The node writes or reads a flow only while its Sender or Receiver is
   active, and stops when the platform activates it with
   `master_enable: false`.

A settings change restarts the pipeline. The node's NMOS ids stay the same,
because they derive from the container's host name and the port ids, but
every Sender and Receiver is inactive again until the platform activates
it. [`../examples/quickstart/go-live.py`](../examples/quickstart/go-live.py)
is a platform that does all of this, in a page of Python.

## What the runtime gives each image

The Domain, its identity and the flow ids are not settings
(node-manifest.md section 3):

- `MXL_DOMAIN`, in the environment: the path of the MXL Domain directory.
- `domain_def.json` in the Domain, with the Domain's `id`. The NMOS
  elements read it, and it is the `mxl_domain_id` of every Sender and
  Receiver.
- Every flow id, over IS-05. No environment variable and no file carries
  one.

## How each setting reaches the pipeline

The mapping for each image is in `settings-wrapper/images.go`.

| Image           | Setting                                       | Reaches the pipeline as                                                                       |
| --------------- | --------------------------------------------- | --------------------------------------------------------------------------------------------- |
| `test-pattern`  | `width`, `height`, `frame_rate`               | the caps of `video_out`: `video/x-raw,format=v210,width=…,height=…,framerate=…`               |
|                 | `pattern`                                     | `videotestsrc pattern=<number>`                                                               |
| `file-loop`     | `input_file`                                  | `file-player --file`                                                                          |
|                 | `output_width`, `output_height`, `output_fps` | the raster and rate the player's sink converts to, and the caps of `video_out`                |
|                 | `loop_mode`                                   | `once`: `file-player --once`                                                                  |
| `file-playlist` | `playlist_file`                               | `file-player --playlist`                                                                      |
|                 | `output_width`, `output_height`, `output_fps` | as for `file-loop`                                                                            |
|                 | `playlist_loop`                               | `false`: `file-player --once`                                                                 |
| `file-record`   | `output_file`                                 | `filesink location`. The node refuses a file whose directory does not exist.                  |
|                 | `container_format`                            | `mp4mux` or `matroskamux`                                                                     |
|                 | `video_bitrate_kbps`, `video_preset`          | the `bitrate` and `speed-preset` of `x264enc`                                                 |
|                 | `audio_bitrate_kbps`                          | the `bitrate` of `avenc_aac`, in bit/s                                                        |
|                 | `width`, `height`, `frame_rate`               | the caps of `video_in`: the one video format its Receiver accepts                             |

Some of what a node does is fixed, and has no setting:

- `test-pattern` writes a 1 kHz sine at -18 dBFS on both audio channels,
  48 kHz.
- `file-loop` and `file-playlist` write one video flow and no audio flow,
  BT.709, progressive, with square pixels. `file-player` runs two
  pipelines in one process. `playbin` decodes the files, taking the next
  one before the current one ends, and hands each frame to an
  `intervideosink`. A live pipeline, `intervideosrc` into the `nmossink` of
  `video_out`, writes a frame at every tick of the output rate from the
  latest one. So the flow and the Sender run on from file to file.
- `file-record` writes one continuous file, H.264 4:2:0 and AAC. Its audio
  Receiver accepts 48 kHz, 2-channel float32.

`file-player` reads a playlist as a JSON array of `{"file", "loops"}`
entries. `loops` is how many times the file plays, 1 by default and -1 for
without end.

### The settings descriptions

The wrapper reads `/etc/airchain/settings.json` in the image. The file is
the node's `metadata.ref`, `metadata.name`, `spec.settingsEndpoint`,
`spec.integrations.nmos.endpoint` and `spec.config` from its manifest in
[`catalog/example/`](../catalog/example/), with each setting reduced to its
`id`, `type`, `required`, `default`, `values` and `range`. The node name is
the group name of every group hint. Each image's copy is
`<image>/settings.json`. The four files are generated, not written by hand:

```bash
cd docker/settings-wrapper/gen
go run .          # writes the four files from the manifests
go run . -check   # writes nothing; fails when a file differs from its manifest
go test ./...     # runs the same check
```

Run `go run .` after every change to `spec.config`, `spec.settingsEndpoint`
or `spec.integrations.nmos.endpoint` in a catalog manifest. A setting that
is added or renamed also needs its line in that image's mapping.

The wrapper is a Go module with no dependency outside the standard
library. The generator is a module of its own, because it reads YAML.

```bash
cd docker/settings-wrapper
go vet ./... && go test ./...
```

## The build

`Dockerfile` has these stages. The four targets share every stage but the
last one or two, so the expensive stages build once.

| Stage           | From                  | What it does                                                                                                      |
| --------------- | --------------------- | ----------------------------------------------------------------------------------------------------------------- |
| `base`          | `debian:trixie-slim`  | The GStreamer runtime (`base`, `good`, `bad`, `ugly`, `libav`), Debian's Avahi libraries, `dumb-init`, and the `mxl` user (uid 1000). |
| `builder`       | `base`                | vcpkg, libmxl and its tools with the `Linux-Clang-Release` preset, and `gst-mxl-rs` with cargo, with their licence material. |
| `wrapper`       | `golang:1.25.5-trixie`| `settings-wrapper`, one static binary, and the Go distribution's licence.                                           |
| `nvnmos-cpp`    | `ubuntu:24.04`        | `libnvnmos`, with nmos-cpp and its dependencies from Conan Center linked in, except Avahi, which it loads as a shared library, with their licence material. |
| `nvnmos`        | `builder`             | `nvnmosd` and the GStreamer plugin `gst-nmos-rs`, with cargo, with their licence material.                          |
| `notices`       | `builder`             | One licence tree from what the stages collected, with the notices index `THIRD-PARTY-NOTICES.txt`.                 |
| `node`          | `base`                | What every image ships: libmxl, `mxl-info`, `libgstmxl.so`, `libnvnmos.so`, `nvnmosd`, `libgstnmos.so`, the wrapper, the licence tree. |
| `player`        | `node`                | Python 3 with the GStreamer bindings, and `file-player`.                                                            |
| `test-pattern`, `file-record` | `node`  | The node's `settings.json`.                                                                                         |
| `file-loop`, `file-playlist`  | `player`| The node's `settings.json`.                                                                                         |

Each stage that compiles does it in one `RUN` that also collects the
licence material of what it links in (see [Licences in the images](#licences-in-the-images)),
then deletes its sources, build trees, download caches and cargo target
directory, so no layer keeps them. `libnvnmos` builds on Ubuntu 24.04, the platform NvNmos
is tested on. It needs the C and C++ runtime libraries and Avahi's
`libdns_sd.so.1`, and the Debian base has them all.

Avahi is under the LGPL, so `libnvnmos.so` loads it as a shared library and
holds none of its code. The Conan option `avahi/*:shared=True` makes the
link, and the images ship Debian's build of the same Avahi release, 0.8:
`libavahi-compat-libdnssd1`, with `libavahi-client3` and `libavahi-common3`,
which GStreamer's plugins bring into the image in any case. Avahi can be
replaced in an image without a new build of `libnvnmos.so`.

### Pinned versions

The pins are `ARG`s in `Dockerfile`:

```
ARG MXL_REF=8f3f1096e804bfb822eb959cdf2fc23199a7d15d     # dmf-mxl/mxl v1.1.0
ARG VCPKG_REF=2026.07.29                                 # vcpkg release
ARG RUST_VERSION=1.92.0
ARG GO_VERSION=1.25.5
ARG NVNMOS_REF=da6f5ec7ba6f92cfa1f6b0dd722fda532b761950  # NVIDIA/nvnmos, 0.3.0-alpha
```

NvNmos pins the Conan graph in its own `src/conan.lock`. The recipe of one
package in it, libmount, downloads util-linux from `mirrors.edge.kernel.org`
and names no other host. The `nvnmos-cpp` stage gets the same file from
`www.kernel.org` or `cdn.kernel.org`, checks the recipe's SHA-256 and puts
the file into Conan's source cache, where Conan looks first
(`core.sources:download_cache`). When both hosts fail, Conan downloads the
file from the recipe's host. `UTIL_LINUX` and `UTIL_LINUX_SHA256` in
`Dockerfile` name the file. MXL's `vcpkg.json`
names a vcpkg baseline and minimum versions newer than that baseline, so
vcpkg is a full clone at a release that holds those versions. Use
`--build-arg` to try other commits without editing the file. `BUILD_JOBS`
(default 4) is the number of parallel compile jobs.

## Licences in the images

Every image carries, under `/usr/share/licenses/`, the licence texts of
the code in its files that this repository did not write, and an index:

| Path                       | What it holds |
| -------------------------- | ------------- |
| `THIRD-PARTY-NOTICES.txt`  | The index. For each component: its name, version and licence (an SPDX expression where the component declares one), the shipped files that contain it, where its source comes from, and the directory of its licence texts. Its last section covers each component under the LGPL or the GPL. |
| `airchain/LICENSE`         | The Apache License 2.0 of this repository's code in the image, `settings-wrapper` and `file-player`: the text of `/usr/share/common-licenses/Apache-2.0`. |
| `mxl/`, `nvnmos/`          | MXL's and NvNmos's `LICENSE`, and the `LICENSES/` directory their SPDX tags name. |
| `vcpkg/<port>/`            | Each vcpkg port compiled into `libmxl.so` or `mxl-info`: the port's `copyright` file and the licence files at the top of its source. |
| `conan/<package>/`         | Each package of NvNmos's Conan graph: the package's `licenses/` directory. |
| `cargo/<crate>-<version>/` | Each crate compiled into `libgstmxl.so`, `libgstnmos.so` or `nvnmosd`: the licence files at the top of the crate. |
| `rust/`                    | The Rust standard library, which rustc links into those three files: the toolchain's `licenses/` and `COPYRIGHT-library.html`. |
| `go/`                      | The Go standard library and runtime in `settings-wrapper`: the Go distribution's `LICENSE` and `PATENTS`. |

`notices/notices.py` collects them inside the `RUN` that builds each
stage, from that build's own dependency data, before the `RUN` deletes
it. No version in the index is written by hand.

- vcpkg (stage `builder`): ninja's dependency log (`ninja -t query`,
  `ninja -t deps`) gives the headers and libraries that `libmxl.so` and
  `mxl-info` were compiled and linked with, and vcpkg's list of the files
  each port installed maps them to ports. The versions come from vcpkg's
  status file, the licences and source locations from each port's
  `vcpkg.spdx.json`. The ports that vcpkg installs for the build alone
  are named in the index, without texts.
- Conan (stage `nvnmos-cpp`): `conan install --format=json` writes the
  dependency graph, and the linker writes a map of `libnvnmos.so`
  (`LDFLAGS=-Wl,-Map=<directory>`). The index lists every host package of
  the graph, with the static libraries that the linker took object files
  from, the source archive and its SHA-256 from the Conan Center recipe,
  and the recipe revision that `src/conan.lock` pins. For a package that
  `libnvnmos.so` loads as a shared library (`readelf -d`), the `notices`
  stage asks `dpkg-query` which Debian packages provide the library, and
  the index gives their files, version and source package.
- Cargo (stages `builder` and `nvnmos`): `cargo tree --edges
  normal,no-proc-macro` for the package that builds each file, on the
  build's platform, and `cargo metadata` for each crate's directory,
  licence and repository. Build scripts, proc-macros and their
  dependencies run during the build and are not linked into the files,
  so the index does not list them.
- Go (stage `wrapper`): `go version -m` shows that the wrapper links no
  module outside the standard library. The `RUN` fails when it links
  one, so that no module's licence goes uncollected.

The `notices` stage merges what the stages collected into one tree and
writes the index. It fails when a group has no component, or when the
index names a directory of texts that the tree does not hold.

On linux/arm64, at the pinned commits, the `builder` stage collects 8
vcpkg ports in `libmxl.so` and `mxl-info` (vcpkg installs 5 more for the
build alone) and 60 crates in `libgstmxl.so`; NvNmos's crate graph gives
138 crates in `nvnmosd` or `libgstnmos.so`, 169 crates in all; and
NvNmos's Conan graph has 25 host packages. Nine of those packages name
the LGPL or the GPL in their recipes: Avahi (LGPL-2.1-only), GLib,
libdaemon and libmount (LGPL-2.1-or-later), libselinux, elfutils,
xz_utils, D-Bus (AFL-2.1 OR GPL-2.0-or-later) and gdbm
(GPL-3.0-or-later). The link map of `libnvnmos.so` shows object files
from none of the nine, on both architectures, and the index states it for
each one. `libnvnmos.so` loads Avahi's `libdns_sd.so.1`, and the index
names Debian's `libdns_sd.so.1`, `libavahi-client.so.3` and
`libavahi-common.so.3` as the files of Avahi. The D-Bus client that
`libavahi-client.so.3` needs is Debian's `libdbus-1.so.3`.

Each Debian package in an image keeps its copyright file,
`/usr/share/doc/<package>/copyright`: the dpkg configuration of the slim
base leaves out the rest of `/usr/share/doc` and keeps those files. The
index points to them, and `dpkg-query -W` lists the packages with their
versions.

## Building locally

From the airchain repo root:

```bash
docker build --target test-pattern  -t airchain-test-pattern:dev  docker
docker build --target file-loop     -t airchain-file-loop:dev     docker
docker build --target file-playlist -t airchain-file-playlist:dev docker
docker build --target file-record   -t airchain-file-record:dev   docker
```

The build context is the `docker/` directory. The Dockerfile fetches MXL,
vcpkg and NvNmos itself and depends on no other file in the airchain repo.

On an 8-core arm64 machine with 8 GB for Docker and 4 compile jobs, from
an empty cache, the stages take:

| Stage        | Time    |
| ------------ | ------- |
| `builder`    | 4.5 min: vcpkg's 13 packages, libmxl and its tools, `gst-mxl-rs` |
| `nvnmos-cpp` | 16 min: Conan builds nmos-cpp, Boost, cpprestsdk, OpenSSL, Avahi, D-Bus and GLib from source |
| `nvnmos`     | 4.5 min: `nvnmosd` and `gst-nmos-rs`, with `protoc` built from source |
| each target, once the shared stages exist | seconds |

Docker's disk use peaked at about 20 GB during the `nvnmos-cpp` stage
(images and build cache together), and the build cache holds about 8 GB
once the four images are built.

### Checking an image

`check-image.sh` checks one image, with docker alone:

```bash
docker/check-image.sh airchain-test-pattern:dev test-pattern
```

It checks the licence tree: every group, every directory of texts that
the index names, airchain's Apache-2.0 text, the Conan packages nmos-cpp,
Boost, cpprestsdk, OpenSSL, Avahi, D-Bus and GLib, the LGPL and GPL
section, and that the index names Avahi's own libraries as its files. It
checks that every Debian package has its copyright file. It checks that
`libnvnmos.so` loads Avahi's shared libraries with every symbol resolved,
and that no file of the airchain build holds Avahi object code. And it
checks that the programs start: `gst-inspect-1.0` finds `nmossink`,
`nmossrc`, `mxlsink` and `mxlsrc`, `nvnmosd --version` and
`mxl-info --version` run, `file-player --help` runs in `file-loop` and
`file-playlist`, and the wrapper answers `GET /settings`. It prints one
line for each check and exits 1 when one fails.

## Continuous integration

[`../.github/workflows/images.yml`](../.github/workflows/images.yml)
builds the four images on GitHub-hosted runners, natively on linux/amd64
(`ubuntu-24.04`) and linux/arm64 (`ubuntu-24.04-arm`). Each architecture
is one job, which builds the four targets in sequence with one
`docker-container` buildx builder, so the shared stages build once. The
job then runs `check-image.sh` on each image, prints the index's LGPL
and GPL section to its log, and runs
[`../examples/quickstart/check-quickstart.sh`](../examples/quickstart/check-quickstart.sh),
which fails unless the flows go live and the recording grows and plays.
It runs that script twice: with the images it built, and with the images
published on `airchain.live`, which `docker compose up` runs for the two
nodes of the quickstart.

- It runs for pull requests and pushes to `main` that change `docker/`,
  `examples/quickstart/` or the workflow, by hand (`workflow_dispatch`),
  and when the `publish images` workflow calls it. A newer run for the same pull request or branch
  cancels the one in progress.
- It reads the repository and nothing else: `permissions: contents:
  read`, no secrets, no registry login, no push. The images stay on the
  runner, or in an artifact for a day when they are to be published.
- It uses `actions/checkout`, `actions/cache` and
  `actions/upload-artifact`, pinned to commit SHAs,
  and the Docker, buildx and Compose CLIs of the runner image.
- The build cache of each architecture is a local buildx cache, kept in
  the GitHub Actions cache. The `file-loop` build exports it, since
  that build holds every stage that the other targets share and the
  player stage. A run restores the newest cache of its architecture and
  of the hash of `Dockerfile` and `notices/`, or else the newest cache
  of its architecture. A run that reuses every layer rebuilds none of
  the C++ and Rust stages and saves nothing.
- A run saves its cache when it built a layer: `Dockerfile` changed, or
  the tag of a base image (`debian:trixie-slim`, `ubuntu:24.04`, the Go
  image) points to a newer image. The stages on that base and the
  stages that take files from them are built once, and the next run
  reuses them. For `ubuntu:24.04` these are `nvnmos-cpp` and `nvnmos`,
  which took 15 minutes on linux/amd64 and 17 minutes on linux/arm64.
  A cache saved by a pull request serves that pull request, and a cache
  saved on `main` serves every run.
- Before the build it deletes the runner's preinstalled toolchains
  (Android, .NET, Haskell, Swift, Java and the tool cache), which the
  build does not use, and it prints `df -h` before and after the build.
- From an empty cache, the build step took 15 minutes on linux/amd64 and
  29 minutes on linux/arm64, and the cache of each architecture is
  about 1.3 GB. Each job has a timeout of 120 minutes.

## Multi-arch (linux/amd64 + linux/arm64)

The Debian and Ubuntu bases, vcpkg, Conan Center and the Rust toolchain
all support both architectures. `buildx` builds an image of both, here
into an OCI archive, `<node>.tar`:

```bash
docker buildx create --name airchain-builder --use   # one-time
docker buildx inspect --bootstrap

for node in test-pattern file-loop file-playlist file-record; do
  docker buildx build \
    --platform linux/amd64,linux/arm64 \
    --target ${node} \
    --output type=oci,dest=${node}.tar \
    docker
done
```

## Publishing the images

An image carries the name of its node, `airchain.live/example/<node>:<version>`,
which is the `spec.provisioning.image` of the node's manifest. The
[quickstart](../examples/quickstart/) pulls `test-pattern` and
`file-record` from there, and builds them locally with a second compose
file.

[`../.github/workflows/publish-images.yml`](../.github/workflows/publish-images.yml)
publishes the four images, for linux/amd64 and linux/arm64. A maintainer
starts it by hand from `main`:

```bash
gh workflow run publish-images.yml                    # a new version
gh workflow run publish-images.yml -f replace=true    # replaces an image under the same version
```

1. The `images` workflow builds and checks the images, and keeps each one
   as an OCI archive in an artifact for a day.
2. A job with the registry token runs [`publish-images.sh`](publish-images.sh)
   on the archives. It runs nothing of the code that built them. The script
   joins the two architectures of each node and pushes them. When a tag
   already holds another image, it stops before it pushes anything, unless
   it may replace.
3. Two jobs without the token, one for each architecture, pull every image
   and run `check-image.sh` on it. Then they run the quickstart with the
   published images.

The token is the secret `AIRCHAIN_PAT` of the repository's environment
`airchain-live`, which gives it to `main` only. It is a personal access
token with the `publish:write` scope, from a user who may publish under
`example`. On a pull request that changes the publishing, the same script
pushes to a registry on the runner, and the token stays out of it.

### By hand

A push goes to the registry's OCI endpoint, `/v2`
([registry-api.md §12.3](../docs/spec/registry-api.md#123-push)). The script
needs [`regctl`](https://regclient.org/cli/regctl/), `yq`, and one archive
for each node and architecture, named `<node>-amd64.tar` and
`<node>-arm64.tar`:

```bash
docker buildx build --platform linux/arm64 --target test-pattern \
  --provenance=false --output type=oci,dest=archives/test-pattern-arm64.tar docker

echo "${AIRCHAIN_PAT}" | regctl registry login airchain.live --user token --pass-stdin
docker/publish-images.sh archives
```

The registry reads the token and ignores the user name. One request holds
at most 64 MiB of a layer, so a larger layer goes up in pieces. `regctl`
does this once the registry's blob settings are set, as the script sets
them; by default it sends every layer in one request.

Until a node is published and its publisher is `public`, a pull from
outside the publisher is asked for a login and opens nothing
([§12.1](../docs/spec/registry-api.md#121-pull)). The four nodes are
`free`, so their `downloads` starts as `public`
([§2.1](../docs/spec/registry-api.md#21-visibility-and-downloads)), and
`docker pull airchain.live/example/<node>:0.1.0` works without a login.

## Running

[`../examples/quickstart`](../examples/quickstart/) runs `test-pattern`
into `file-record` with one `docker compose up`. By hand, with the images
built as above:

```bash
docker volume create --driver local \
  --opt type=tmpfs --opt device=none \
  --opt o=nosuid,strictatime,uid=1000,gid=1000,mode=0755 \
  airchain-mxl-domain

docker run --rm -d --name airchain-tp --hostname tp \
  -v airchain-mxl-domain:/mxl-domain -e MXL_DOMAIN=/mxl-domain \
  -p 127.0.0.1:8080:8080 -p 127.0.0.1:3212:3212 \
  airchain-test-pattern:dev

# The Domain's identity, as a runtime writes it. A tmpfs volume keeps its
# files only while a container has it mounted, so write it while the node runs.
docker exec airchain-tp sh -c 'printf "{\"id\": \"%s\", \"label\": \"%s\", \"description\": \"%s\"}\n" \
  "$(cat /proc/sys/kernel/random/uuid)" "local" "A local MXL Domain" > /mxl-domain/domain_def.json'

curl -X PUT -H 'Content-Type: application/json' \
  -d '{"width": 1920, "height": 1080, "frame_rate": 29.97, "pattern": 0}' \
  http://127.0.0.1:8080/settings

# The Senders, and the port each one writes.
curl -s http://127.0.0.1:3212/x-nmos/node/v1.3/senders/ \
  | jq '.[] | {id, port: .tags["urn:x-nmos:tag:grouphint/v1.0"][0]}'

# Take one live: the node chooses the flow id, and /active shows it.
curl -X PATCH -H 'Content-Type: application/json' \
  -d '{"master_enable": true, "activation": {"mode": "activate_immediate"},
       "transport_params": [{"mxl_domain_id": "auto", "mxl_flow_id": "auto"}]}' \
  http://127.0.0.1:3212/x-nmos/connection/v1.2/single/senders/<sender id>/staged
curl -s http://127.0.0.1:3212/x-nmos/connection/v1.2/single/senders/<sender id>/active
```

`mxl-info` in the image lists the flows of a Domain:
`docker exec airchain-tp mxl-info -d /mxl-domain -l`.

## Limits

- MXL's build compiles libmxl and its tools for x86-64-v3 on linux/amd64
  and for Armv8.5-A on linux/arm64. The images need a processor of at
  least that level.
- Deactivating the two Senders of `test-pattern` ended its pipeline once in
  the trial runs, with a flow error from `audiotestsrc` while `nmossink`
  put its placeholder back. Six further runs did not repeat it. The wrapper
  exits with the pipeline's status, so a runtime that restarts a failed
  container brings the node back, inactive.
- The notices index covers the code that vcpkg, Conan, Cargo and Go link
  into the image's files, and points to the copyright files of the Debian
  packages. The support code that the C and C++ compilers link into the
  files they build (`libgcc.a` and the `crt` objects, under
  GPL-3.0-or-later WITH GCC-exception-3.1) is not in it.

## Image size

Unpacked, on arm64:

| Image                          | Size    |
| ------------------------------ | ------- |
| `test-pattern`, `file-record`  | 1.15 GB |
| `file-loop`, `file-playlist`   | 1.21 GB (Python 3 and its GStreamer bindings) |

The GStreamer runtime of the `base` stage is most of it; libmxl,
`gst-mxl-rs`, NvNmos and the wrapper add about 50 MB. At run time,
`test-pattern` at 1080p59.94 takes about 110 MiB and a third of a core;
`file-record` takes about 90 MiB and most of a core for x264 at
1080p59.94. `nvnmosd` takes about 30 MB of it. If size becomes a problem,
drop `gstreamer1.0-plugins-ugly` and `gstreamer1.0-libav` from the images
that neither decode files nor encode H.264 (`test-pattern`).
