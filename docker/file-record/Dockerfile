# SPDX-FileCopyrightText: 2026 airchain contributors
# SPDX-License-Identifier: Apache-2.0
#
# airchain-file-record
# --------------------------------------------------------------
# Reads one MXL video flow and/or one MXL audio flow and writes a
# muxed file (mp4 or mkv). Video is H.264 (x264enc), audio is AAC
# (avenc_aac). Provide both VIDEO_FLOW_ID and AUDIO_FLOW_ID to mux
# A/V into a single output.
#
# Usage:
#   docker run --rm -v mxl-domain:/mxl-domain \
#     -v "$PWD/out":/out \
#     -e MXL_DOMAIN=/mxl-domain \
#     -e VIDEO_FLOW_ID=5fbec3b1-1b0f-417d-9059-8b94a47197ed \
#     -e AUDIO_FLOW_ID=b3bb5be7-9fe9-4324-a5bb-4c70e1084449 \
#     -e OUTPUT_FILE=/out/recording.mp4 \
#     -e DURATION_SEC=30 \
#     ghcr.io/airchainlive/file-record:0.1.0
#
# See ./entrypoint.sh for the full env-var contract.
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

COPY entrypoint.sh /usr/local/bin/file-record
RUN chmod +x /usr/local/bin/file-record

ENV LD_LIBRARY_PATH=/usr/lib \
    GST_PLUGIN_PATH=/usr/lib/gstreamer-1.0 \
    GST_PLUGIN_SYSTEM_PATH=/usr/lib/gstreamer-1.0:/usr/lib/x86_64-linux-gnu/gstreamer-1.0:/usr/lib/aarch64-linux-gnu/gstreamer-1.0

USER mxl
WORKDIR /home/mxl

LABEL org.opencontainers.image.title="airchain-file-record" \
      org.opencontainers.image.description="Records MXL video/audio flows to mp4/mkv via x264 + AAC" \
      org.opencontainers.image.source="https://github.com/AirChainLive/airchain" \
      org.opencontainers.image.licenses="Apache-2.0" \
      org.opencontainers.image.vendor="airchain contributors" \
      org.opencontainers.image.version="0.1.0"

ENTRYPOINT ["/usr/bin/dumb-init", "--", "/usr/local/bin/file-record"]
