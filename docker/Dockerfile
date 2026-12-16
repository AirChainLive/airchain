# SPDX-FileCopyrightText: 2026 airchain contributors
# SPDX-License-Identifier: Apache-2.0
#
# The four reference node images, from one file. Each image is a target:
#
#   docker build --target test-pattern  -t airchain-test-pattern:dev  docker
#   docker build --target file-loop     -t airchain-file-loop:dev     docker
#   docker build --target file-playlist -t airchain-file-playlist:dev docker
#   docker build --target file-record   -t airchain-file-record:dev   docker
#
# The build context is the docker/ directory. The four targets share the
# base, builder, wrapper, nvnmos-cpp, nvnmos, notices and node stages, so
# the expensive stages build once. Each RUN that compiles also collects the
# licence texts of what it links in (notices/notices.py), then deletes its
# sources, build trees, download caches and target directories before it
# ends, so no layer keeps them. README.md describes the images.

ARG DEBIAN_BASE=debian:trixie-slim
ARG GO_VERSION=1.25.5
# NvNmos: the commit its NMOS daemon and GStreamer elements are built from.
ARG NVNMOS_REPO=https://github.com/NVIDIA/nvnmos.git
ARG NVNMOS_REF=da6f5ec7ba6f92cfa1f6b0dd722fda532b761950

# =========================================================================
# Stage: base. The GStreamer runtime the images and the builder share, and
# the Avahi libraries that libnvnmos loads.
# =========================================================================
FROM ${DEBIAN_BASE} AS base

ENV DEBIAN_FRONTEND=noninteractive

RUN apt-get update && apt-get install -y --no-install-recommends \
        ca-certificates \
        dumb-init \
        gstreamer1.0-tools \
        gstreamer1.0-plugins-base \
        gstreamer1.0-plugins-good \
        gstreamer1.0-plugins-bad \
        gstreamer1.0-plugins-ugly \
        gstreamer1.0-libav \
        libavahi-compat-libdnssd1 \
        libglib2.0-0 \
    && rm -rf /var/lib/apt/lists/*

RUN useradd --create-home --uid 1000 --user-group mxl

# =========================================================================
# Stage: builder. MXL: libmxl, its tools and the gst-mxl-rs plugin.
# Everything it keeps is under /home/mxl/out, and the licence material of
# what it links in under /home/mxl/notices.
# =========================================================================
FROM base AS builder

ARG MXL_REPO=https://github.com/dmf-mxl/mxl.git
# MXL v1.1.0 GA tag (2026-09-09).
ARG MXL_REF=8f3f1096e804bfb822eb959cdf2fc23199a7d15d
# MXL's vcpkg.json names a builtin-baseline and minimum versions newer than
# that baseline. vcpkg needs a release that holds those versions, with the
# history back to the baseline, so the clone is a full one.
ARG VCPKG_REF=2026.07.29
# MXL's Rust workspace needs 1.87 or newer. NvNmos pins 1.92.
ARG RUST_VERSION=1.92.0
# Parallel compile jobs. Each C++ job can take more than 1 GB of memory.
ARG BUILD_JOBS=4

RUN apt-get update && apt-get install -y --no-install-recommends \
        build-essential \
        bison flex \
        ca-certificates \
        clang lld \
        cmake ninja-build \
        curl \
        git \
        pkg-config \
        zip unzip tar \
        libgstreamer1.0-dev \
        libgstreamer-plugins-base1.0-dev \
        libssl-dev \
    && rm -rf /var/lib/apt/lists/*

# vcpkg, the MXL presets and cargo all run as the mxl user, so the toolchain
# is that user's.
USER mxl
WORKDIR /home/mxl

RUN curl --proto '=https' --tlsv1.2 -sSf https://sh.rustup.rs \
        | sh -s -- -y --default-toolchain ${RUST_VERSION} --profile minimal
ENV PATH=/home/mxl/.cargo/bin:${PATH}

# Collects licence texts and dependency data in the build RUNs.
COPY notices/notices.py /opt/notices/notices.py

# One RUN: fetch, build, keep the results in out/ and the licence material
# in notices/, delete the rest.
# The CMake preset builds libmxl and the MXL tools. cargo builds gst-mxl-rs;
# its mxl-sys build script runs the same preset again and takes the vcpkg
# packages from the binary cache the first build filled.
RUN set -eux; \
    git clone --quiet https://github.com/microsoft/vcpkg.git vcpkg; \
    git -C vcpkg checkout --quiet ${VCPKG_REF}; \
    vcpkg/bootstrap-vcpkg.sh -disableMetrics; \
    git init --quiet mxl; \
    git -C mxl fetch --quiet --depth 1 ${MXL_REPO} ${MXL_REF}; \
    git -C mxl checkout --quiet FETCH_HEAD; \
    export VCPKG_ROOT=/home/mxl/vcpkg VCPKG_MAX_CONCURRENCY=${BUILD_JOBS} \
        CMAKE_BUILD_PARALLEL_LEVEL=${BUILD_JOBS} CARGO_BUILD_JOBS=${BUILD_JOBS}; \
    cmake -S mxl --preset Linux-Clang-Release \
        -DCMAKE_INSTALL_PREFIX=/usr -DBUILD_DOCS=OFF -DBUILD_TESTS=OFF; \
    ninja -C mxl/build/Linux-Clang-Release -j ${BUILD_JOBS}; \
    DESTDIR=/home/mxl/out ninja -C mxl/build/Linux-Clang-Release install; \
    python3 /opt/notices/notices.py vcpkg --out notices \
        --build mxl/build/Linux-Clang-Release --buildtrees vcpkg/buildtrees \
        --target 'lib/libmxl.so=/usr/lib/libmxl.so*' \
        --target 'tools/mxl-info/mxl-info=/usr/bin/mxl-info'; \
    python3 /opt/notices/notices.py project --out notices \
        --name MXL --license Apache-2.0 --texts mxl --source-dir mxl \
        --version "$(sed -n 's/^CMAKE_PROJECT_VERSION:STATIC=//p' mxl/build/Linux-Clang-Release/CMakeCache.txt)" \
        --repo ${MXL_REPO} --ref "$(git -C mxl rev-parse HEAD)" \
        --file '/usr/lib/libmxl.so*' --file /usr/bin/mxl-info \
        --file /usr/lib/gstreamer-1.0/libgstmxl.so; \
    cargo build --manifest-path mxl/rust/Cargo.toml --release --locked -p gst-mxl-rs; \
    install -D -m 0644 mxl/rust/target/release/libgstmxl.so out/usr/lib/gstreamer-1.0/libgstmxl.so; \
    python3 /opt/notices/notices.py cargo --out notices \
        --manifest-path mxl/rust/Cargo.toml \
        --package gst-mxl-rs=/usr/lib/gstreamer-1.0/libgstmxl.so; \
    python3 /opt/notices/notices.py rust --out notices \
        --file /usr/lib/gstreamer-1.0/libgstmxl.so; \
    rm -rf vcpkg mxl .cache .cargo/registry .cargo/git

# =========================================================================
# Stage: wrapper. The settings wrapper, one static binary.
# =========================================================================
FROM golang:${GO_VERSION}-trixie AS wrapper

WORKDIR /src
COPY settings-wrapper/ ./
# go build links the Go standard library and runtime into the binary; their
# licence is the Go distribution's. The wrapper uses no module outside the
# standard library, and the RUN fails if it links one, so that no licence
# goes uncollected.
RUN set -eu; \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/settings-wrapper .; \
    if go version -m /out/settings-wrapper | grep -q '^[[:space:]]dep[[:space:]]'; then \
        echo "settings-wrapper links Go modules; collect their licences" >&2; exit 1; \
    fi; \
    goroot="$(go env GOROOT)"; goversion="$(go env GOVERSION)"; \
    mkdir -p /out/notices/licenses/go; \
    cp "${goroot}/LICENSE" /out/notices/licenses/go/; \
    if [ -f "${goroot}/PATENTS" ]; then cp "${goroot}/PATENTS" /out/notices/licenses/go/; fi; \
    printf '[{"group": "runtime", "name": "Go standard library", "version": "%s", "license": "BSD-3-Clause", "files": ["/usr/local/bin/settings-wrapper"], "source": "https://go.googlesource.com/go, tag %s", "texts": "go"}]\n' \
        "${goversion}" "${goversion}" > /out/notices/components.json

# =========================================================================
# Stage: nvnmos-cpp. libnvnmos, the C library of NvNmos, with nmos-cpp and
# its dependencies from Conan Center linked into it. Avahi (LGPL) is the
# exception: libnvnmos links to it as a shared library, libdns_sd.so.1,
# which the Debian base provides. It builds on Ubuntu 24.04, the platform
# NvNmos is tested on, and runs on the Debian base.
# =========================================================================
FROM ubuntu:24.04 AS nvnmos-cpp

ARG NVNMOS_REPO
ARG NVNMOS_REF
ARG BUILD_JOBS=4
# The source of the Conan package libmount, as its recipe names it.
ARG UTIL_LINUX=v2.39/util-linux-2.39.2.tar.xz
ARG UTIL_LINUX_SHA256=87abdfaa8e490f8be6dde976f7c80b9b5ff9f301e1b67e3899e1f05a59a1531f
ENV DEBIAN_FRONTEND=noninteractive PIP_BREAK_SYSTEM_PACKAGES=1

RUN apt-get update && apt-get install -y --no-install-recommends \
        build-essential ca-certificates curl git python3-pip \
    && rm -rf /var/lib/apt/lists/*

COPY notices/notices.py /opt/notices/notices.py

# One RUN: the Conan cache, the sources and the build tree are deleted
# before it ends. Only /out and the licence material in /notices are kept.
# conan install writes its dependency graph as JSON, and the linker writes
# a map of each file it links into /tmp/link-maps; notices.py reads both.
# libmount's recipe downloads its source from mirrors.edge.kernel.org only.
# The loop gets the same file from www.kernel.org or cdn.kernel.org, checks
# its SHA-256 and puts it where Conan looks before it downloads a source,
# <download_cache>/s/<sha256>. When neither host has it, Conan downloads it
# from the recipe's host.
RUN set -eux; \
    pip install --no-cache-dir "cmake~=3.17" "conan~=2.2"; \
    conan profile detect; \
    git init --quiet /nvnmos; \
    git -C /nvnmos fetch --quiet --depth 1 ${NVNMOS_REPO} ${NVNMOS_REF}; \
    git -C /nvnmos checkout --quiet FETCH_HEAD; \
    cd /nvnmos; \
    mkdir -p /root/.conan2/sources/s; \
    for host in www.kernel.org cdn.kernel.org; do \
        if curl -fsSL --connect-timeout 20 --max-time 300 --retry 2 -o /tmp/util-linux \
                "https://${host}/pub/linux/utils/util-linux/${UTIL_LINUX}" \
            && echo "${UTIL_LINUX_SHA256}  /tmp/util-linux" | sha256sum --check; then \
            mv /tmp/util-linux "/root/.conan2/sources/s/${UTIL_LINUX_SHA256}"; \
            break; \
        fi; \
    done; \
    conan install src -vwarning --settings:all build_type=Release --build=missing \
        --options='avahi/*:shared=True' \
        --output-folder=src/conan --lockfile=src/conan.lock \
        -cc core.sources:download_cache=/root/.conan2/sources \
        -c tools.build:jobs=${BUILD_JOBS} --format=json > /tmp/conan-graph.json; \
    mkdir -p /tmp/link-maps; \
    LDFLAGS=-Wl,-Map=/tmp/link-maps cmake -B build \
        -DCMAKE_TOOLCHAIN_FILE=conan/conan_toolchain.cmake \
        -DCMAKE_BUILD_TYPE=Release -DBUILD_SHARED_LIBS=ON \
        -DCMAKE_SKIP_BUILD_RPATH=ON -DNVNMOS_BUILD_EXAMPLES=OFF src; \
    cmake --build build --parallel ${BUILD_JOBS}; \
    mkdir -p /out; \
    cp -a build/libnvnmos.so* /out/; \
    python3 /opt/notices/notices.py conan --out /notices \
        --graph /tmp/conan-graph.json --map /tmp/link-maps/libnvnmos.so.*.map \
        --library /out/libnvnmos.so --file '/usr/lib/libnvnmos.so*' --stage nvnmos-cpp \
        --repo ${NVNMOS_REPO} --ref "$(git -C /nvnmos rev-parse HEAD)"; \
    cd /; \
    rm -rf /nvnmos /root/.conan2 /root/.cache /tmp/conan-graph.json \
        /tmp/link-maps /tmp/util-linux

# =========================================================================
# Stage: nvnmos. nvnmosd, the NMOS daemon of NvNmos, and its GStreamer
# plugin gst-nmos-rs (nmossink, nmossrc), with the builder's Rust
# toolchain. Everything it keeps is under /home/mxl/nvnmos-out, and the
# licence material of what it links in under /home/mxl/nvnmos-notices.
# =========================================================================
FROM builder AS nvnmos

ARG NVNMOS_REPO
ARG NVNMOS_REF
ARG BUILD_JOBS=4

COPY --from=nvnmos-cpp --chown=mxl:mxl /out/ /home/mxl/nvnmos-lib/

RUN set -eux; \
    git init --quiet nvnmos; \
    git -C nvnmos fetch --quiet --depth 1 ${NVNMOS_REPO} ${NVNMOS_REF}; \
    git -C nvnmos checkout --quiet FETCH_HEAD; \
    export RUSTUP_TOOLCHAIN="$(rustc --version | cut -d' ' -f2)" \
        CARGO_BUILD_JOBS=${BUILD_JOBS} NVNMOS_LIB_DIR=/home/mxl/nvnmos-lib; \
    cargo build --manifest-path nvnmos/rust/Cargo.toml --release --locked \
        -p nvnmosd -p gst-nmos-rs; \
    install -D -m 0755 nvnmos/rust/target/release/nvnmosd nvnmos-out/usr/local/bin/nvnmosd; \
    install -D -m 0644 nvnmos/rust/target/release/libgstnmos.so \
        nvnmos-out/usr/lib/gstreamer-1.0/libgstnmos.so; \
    cp -a nvnmos-lib/libnvnmos.so* nvnmos-out/usr/lib/; \
    python3 /opt/notices/notices.py project --out nvnmos-notices \
        --name NvNmos --license Apache-2.0 --texts nvnmos --source-dir nvnmos \
        --version "$(sed -n 's/^#define NVNMOS_VERSION_STRING "\([^"]*\)".*/\1/p' nvnmos/src/nvnmos.h)" \
        --repo ${NVNMOS_REPO} --ref "$(git -C nvnmos rev-parse HEAD)" \
        --file '/usr/lib/libnvnmos.so*' --file /usr/local/bin/nvnmosd \
        --file /usr/lib/gstreamer-1.0/libgstnmos.so; \
    python3 /opt/notices/notices.py cargo --out nvnmos-notices \
        --manifest-path nvnmos/rust/Cargo.toml \
        --package nvnmosd=/usr/local/bin/nvnmosd \
        --package gst-nmos-rs=/usr/lib/gstreamer-1.0/libgstnmos.so; \
    python3 /opt/notices/notices.py rust --out nvnmos-notices \
        --file /usr/local/bin/nvnmosd --file /usr/lib/gstreamer-1.0/libgstnmos.so; \
    rm -rf nvnmos .cargo/registry .cargo/git

# =========================================================================
# Stage: notices. One licence tree for /usr/share/licenses, from what the
# build stages collected, with THIRD-PARTY-NOTICES.txt, the index of every
# component, and airchain's own licence.
# =========================================================================
FROM builder AS notices

COPY --from=nvnmos-cpp /notices/ /home/mxl/notices-nvnmos-cpp/
COPY --from=nvnmos /home/mxl/nvnmos-notices/ /home/mxl/notices-nvnmos/
COPY --from=wrapper /out/notices/ /home/mxl/notices-wrapper/
RUN python3 /opt/notices/notices.py assemble --out /home/mxl/licenses \
        --own-license /usr/share/common-licenses/Apache-2.0 \
        /home/mxl/notices /home/mxl/notices-nvnmos-cpp \
        /home/mxl/notices-nvnmos /home/mxl/notices-wrapper

# =========================================================================
# Stage: node. What the four images share: libmxl and gst-mxl-rs, the
# NvNmos daemon and elements, mxl-info, and the settings wrapper as the
# entrypoint. The wrapper serves the settings endpoint on port 8080 and
# starts nvnmosd; the NMOS APIs are on port 3212 while the pipeline runs.
# =========================================================================
FROM base AS node

COPY --from=builder /home/mxl/out/usr/lib/*/libmxl.so* /usr/lib/
COPY --from=builder /home/mxl/out/usr/bin/mxl-info /usr/bin/mxl-info
COPY --from=builder /home/mxl/out/usr/lib/gstreamer-1.0/ /usr/lib/gstreamer-1.0/
COPY --from=nvnmos /home/mxl/nvnmos-out/ /
COPY --from=wrapper /out/settings-wrapper /usr/local/bin/settings-wrapper
COPY --from=notices /home/mxl/licenses/ /usr/share/licenses/

# AVAHI_COMPAT_NOWARN turns off the notice Avahi's libdns_sd prints in every
# program that uses it. Avahi's errors still reach the log.
ENV LD_LIBRARY_PATH=/usr/lib \
    GST_PLUGIN_PATH=/usr/lib/gstreamer-1.0 \
    AVAHI_COMPAT_NOWARN=1 \
    RUST_LOG=info

USER mxl
WORKDIR /home/mxl
EXPOSE 8080 3212

LABEL org.opencontainers.image.source="https://github.com/AirChainLive/airchain" \
      org.opencontainers.image.licenses="Apache-2.0" \
      org.opencontainers.image.vendor="airchain contributors" \
      org.opencontainers.image.version="0.1.0"

ENTRYPOINT ["/usr/bin/dumb-init", "--", "/usr/local/bin/settings-wrapper"]

# =========================================================================
# Target: test-pattern. videotestsrc and audiotestsrc into two nmossink.
# =========================================================================
FROM node AS test-pattern

COPY test-pattern/settings.json /etc/airchain/settings.json

LABEL org.opencontainers.image.title="airchain-test-pattern" \
      org.opencontainers.image.description="Test pattern and tone into two MXL flows, taken live over NMOS"

# =========================================================================
# Stage: player. The file player that file-loop and file-playlist run.
# =========================================================================
FROM node AS player

USER 0
RUN apt-get update && apt-get install -y --no-install-recommends \
        python3 python3-gi gir1.2-gstreamer-1.0 \
    && rm -rf /var/lib/apt/lists/*
COPY --chmod=0755 file-player/file-player.py /usr/local/bin/file-player
USER mxl

# =========================================================================
# Target: file-loop. The video of one file, again and again, into nmossink.
# =========================================================================
FROM player AS file-loop

COPY file-loop/settings.json /etc/airchain/settings.json

LABEL org.opencontainers.image.title="airchain-file-loop" \
      org.opencontainers.image.description="Loops the video of one media file into one MXL flow, taken live over NMOS"

# =========================================================================
# Target: file-playlist. A playlist of files, in order, into nmossink.
# =========================================================================
FROM player AS file-playlist

COPY file-playlist/settings.json /etc/airchain/settings.json

LABEL org.opencontainers.image.title="airchain-file-playlist" \
      org.opencontainers.image.description="Plays a playlist of media files into one MXL flow, taken live over NMOS"

# =========================================================================
# Target: file-record. Two nmossrc into H.264, AAC and one MP4 or MKV file.
# =========================================================================
FROM node AS file-record

COPY file-record/settings.json /etc/airchain/settings.json

LABEL org.opencontainers.image.title="airchain-file-record" \
      org.opencontainers.image.description="Records an MXL video flow and audio flow to MP4 or MKV, taken live over NMOS"
