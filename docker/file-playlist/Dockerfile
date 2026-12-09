# SPDX-FileCopyrightText: 2026 airchain contributors
# SPDX-License-Identifier: Apache-2.0
#
# airchain-file-playlist
# --------------------------------------------------------------
# Sequential N-file playback into one MXL flow. Reads a JSON
# playlist (array of {file, loops}) and plays each entry the
# specified number of times before moving to the next. The whole
# playlist repeats forever unless PLAYLIST_ONCE=1 is set.
#
# Usage:
#   docker run --rm -v mxl-domain:/mxl-domain \
#     -v "$PWD/media":/media:ro \
#     -e PLAYLIST_FILE=/media/playlist.json \
#     -e MXL_DOMAIN=/mxl-domain \
#     -e FLOW_ID=5fbec3b1-1b0f-417d-9059-8b94a47197ed \
#     ghcr.io/airchainlive/file-playlist:0.1.0
#
# See ./playlist.py for the full env-var contract.
# --------------------------------------------------------------

ARG DEBIAN_BASE=debian:trixie-slim

# =========================================================================
# Stage: base — runtime deps shared by builder + final image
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
        libglib2.0-0 \
        python3 \
    && rm -rf /var/lib/apt/lists/*

RUN useradd --create-home --uid 1000 --user-group mxl

# =========================================================================
# Stage: builder — identical across all four airchain node images
# =========================================================================
FROM base AS builder

ARG MXL_REPO=https://github.com/dmf-mxl/mxl.git
# MXL v1.1.0 GA tag (2026-09-09). Decision D10, 2026-10-01.
ARG MXL_REF=8f3f1096e804bfb822eb959cdf2fc23199a7d15d
ARG VCPKG_REF=2025.06.13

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

ARG RUST_VERSION=1.85.0
RUN curl --proto '=https' --tlsv1.2 -sSf https://sh.rustup.rs \
        | sh -s -- -y --default-toolchain ${RUST_VERSION} --profile minimal
ENV PATH=/root/.cargo/bin:${PATH}

USER mxl
WORKDIR /home/mxl

RUN git clone --depth 1 --branch ${VCPKG_REF} https://github.com/microsoft/vcpkg.git /home/mxl/vcpkg \
    && /home/mxl/vcpkg/bootstrap-vcpkg.sh -disableMetrics

RUN git clone ${MXL_REPO} /home/mxl/mxl \
    && cd /home/mxl/mxl \
    && git checkout ${MXL_REF}

RUN cmake -S /home/mxl/mxl --preset Linux-Clang-Release \
        -DCMAKE_INSTALL_PREFIX=/usr \
        -DBUILD_DOCS=OFF \
        -DBUILD_TESTS=OFF \
    && ninja -C /home/mxl/mxl/build/Linux-Clang-Release

USER 0:0
RUN ninja -C /home/mxl/mxl/build/Linux-Clang-Release install

USER mxl
ENV VCPKG_ROOT=/home/mxl/vcpkg
RUN cd /home/mxl/mxl/rust \
    && cargo build --release -p gst-mxl-rs

# =========================================================================
# Stage: runtime — minimal image
# =========================================================================
FROM base AS runtime

COPY --from=builder /usr/lib/*/libmxl* /usr/lib/
COPY --from=builder /home/mxl/mxl/rust/target/release/libgstmxl.so /usr/lib/gstreamer-1.0/libgstmxl.so

COPY --from=builder /home/mxl/mxl/LICENSE.txt /usr/share/licenses/mxl/LICENSE.txt
COPY --from=builder /home/mxl/mxl/LICENSES /usr/share/licenses/mxl/LICENSES

COPY playlist.py /usr/local/bin/file-playlist
RUN chmod +x /usr/local/bin/file-playlist

ENV LD_LIBRARY_PATH=/usr/lib \
    GST_PLUGIN_PATH=/usr/lib/gstreamer-1.0 \
    GST_PLUGIN_SYSTEM_PATH=/usr/lib/gstreamer-1.0:/usr/lib/x86_64-linux-gnu/gstreamer-1.0:/usr/lib/aarch64-linux-gnu/gstreamer-1.0 \
    PYTHONUNBUFFERED=1

USER mxl
WORKDIR /home/mxl

LABEL org.opencontainers.image.title="airchain-file-playlist" \
      org.opencontainers.image.description="Sequential N-file playback into a single MXL flow" \
      org.opencontainers.image.source="https://github.com/AirChainLive/airchain" \
      org.opencontainers.image.licenses="Apache-2.0" \
      org.opencontainers.image.vendor="airchain contributors" \
      org.opencontainers.image.version="0.1.0"

ENTRYPOINT ["/usr/bin/dumb-init", "--", "/usr/local/bin/file-playlist"]
