# SPDX-FileCopyrightText: 2026 airchain contributors
# SPDX-License-Identifier: Apache-2.0
#
# airchain-test-pattern
# --------------------------------------------------------------
# Wraps the mxl-gst-testsrc binary from dmf-mxl/mxl. Generates a
# SMPTE colour-bar video flow and/or a tone audio flow into an
# MXL domain, driven by JSON flow-config files.
#
# Usage:
#   docker run --rm -v mxl-domain:/mxl-domain \
#     -v "$PWD/flow-configs":/flow-configs \
#     ghcr.io/airchainlive/test-pattern:0.1.0 \
#     -d /mxl-domain -v /flow-configs/flow-video-v210.json
#
# The builder stage is intentionally identical across the four
# airchain node images so Docker can share the cached layers.
# Pinned MXL ref: see ARG MXL_REF below. Bump in lockstep.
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
# Stage: builder — clone dmf-mxl/mxl, build libmxl + tools + gst-mxl-rs
# =========================================================================
FROM base AS builder

# Pin to a known-good upstream commit. Bump in lockstep with the other
# airchain node Dockerfiles so vcpkg cache layers can be reused.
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

# Install Rust toolchain (needed for gst-mxl-rs). Pinned for reproducibility.
ARG RUST_VERSION=1.85.0
RUN curl --proto '=https' --tlsv1.2 -sSf https://sh.rustup.rs \
        | sh -s -- -y --default-toolchain ${RUST_VERSION} --profile minimal
ENV PATH=/root/.cargo/bin:${PATH}

# vcpkg bootstrap (as a non-root user keeps it consistent with upstream Dockerfile).
USER mxl
WORKDIR /home/mxl

RUN git clone --depth 1 --branch ${VCPKG_REF} https://github.com/microsoft/vcpkg.git /home/mxl/vcpkg \
    && /home/mxl/vcpkg/bootstrap-vcpkg.sh -disableMetrics

# Clone the pinned MXL source.
RUN git clone ${MXL_REPO} /home/mxl/mxl \
    && cd /home/mxl/mxl \
    && git checkout ${MXL_REF}

# Build the C++ side (libmxl + tools, including mxl-gst-testsrc /
# mxl-gst-looping-filesrc / mxl-gst-sink).
# Use the Clang preset so the cmake invocations triggered by mxl-sys's
# build.rs (which is hardcoded to Linux-Clang-Release) reuse the same
# vcpkg binary cache instead of building every C++ dep twice.
RUN cmake -S /home/mxl/mxl --preset Linux-Clang-Release \
        -DCMAKE_INSTALL_PREFIX=/usr \
        -DBUILD_DOCS=OFF \
        -DBUILD_TESTS=OFF \
    && ninja -C /home/mxl/mxl/build/Linux-Clang-Release

# Install the C++ artifacts as root.
USER 0:0
RUN ninja -C /home/mxl/mxl/build/Linux-Clang-Release install

# Build the GStreamer MXL Rust plugin (libgstmxl.so).
# mxl-sys's build.rs invokes CMake again (Linux-Clang-Release preset) to
# satisfy its own libmxl link-time dependency; the vcpkg binary cache means
# the C++ deps are not rebuilt. We only keep libgstmxl.so from this pass.
USER mxl
ENV VCPKG_ROOT=/home/mxl/vcpkg
RUN cd /home/mxl/mxl/rust \
    && cargo build --release -p gst-mxl-rs

# =========================================================================
# Stage: runtime — minimal image with libmxl, the gst plugin, and the tool
# =========================================================================
FROM base AS runtime

# C++ libmxl + the mxl-gst-testsrc binary (and friends).
COPY --from=builder /usr/lib/*/libmxl* /usr/lib/
COPY --from=builder /usr/bin/mxl-gst-testsrc /usr/bin/mxl-gst-testsrc

# GStreamer MXL Rust plugin.
COPY --from=builder /home/mxl/mxl/rust/target/release/libgstmxl.so /usr/lib/gstreamer-1.0/libgstmxl.so

# License files (preserve attribution for Apache-2.0 upstream).
COPY --from=builder /home/mxl/mxl/LICENSE.txt /usr/share/licenses/mxl/LICENSE.txt
COPY --from=builder /home/mxl/mxl/LICENSES /usr/share/licenses/mxl/LICENSES

ENV LD_LIBRARY_PATH=/usr/lib \
    GST_PLUGIN_PATH=/usr/lib/gstreamer-1.0 \
    GST_PLUGIN_SYSTEM_PATH=/usr/lib/gstreamer-1.0:/usr/lib/x86_64-linux-gnu/gstreamer-1.0:/usr/lib/aarch64-linux-gnu/gstreamer-1.0

USER mxl
WORKDIR /home/mxl

LABEL org.opencontainers.image.title="airchain-test-pattern" \
      org.opencontainers.image.description="MXL test-pattern source node (SMPTE bars + tone)" \
      org.opencontainers.image.source="https://github.com/AirChainLive/airchain" \
      org.opencontainers.image.licenses="Apache-2.0" \
      org.opencontainers.image.vendor="airchain contributors" \
      org.opencontainers.image.version="0.1.0"

ENTRYPOINT ["/usr/bin/dumb-init", "--", "/usr/bin/mxl-gst-testsrc"]
