# syntax=docker/dockerfile:1.7

# The reviewed patch of each Python line a session runs (w4/m544): every
# bookworm line of lego/types/toolchains/python.go, whose python-3.X stages
# below take it from the same digest. The final stage's check fails the build
# unless each interpreter reports its patch, and lego/backend/cmd/agent-toolchain's
# tests fail when either drifts from the table.
ARG PYTHON_VERSIONS="3.8.20 3.9.25 3.10.22 3.11.18 3.12.16 3.13.18 3.14.10 3.15.3"
# Tools baked in beside the language toolchains (w10/m513), each pinned by
# version here and by digest, SHA-256 or module sum where it is fetched. The
# final stage's check fails the build unless each reports its pin.
ARG UV_VERSION=0.13.9
ARG GITLEAKS_VERSION=8.30.1
ARG GH_VERSION=2.105.0
# The runtimes Devin's base image preinstalls (w10/024).
ARG JDK17_VERSION=17.0.21
ARG RUSTUP_VERSION=1.29.3
ARG RUST_VERSION=1.100.0
ARG AWSCLI_VERSION=2.41.2
ARG NVM_VERSION=0.41.0
ARG DIRENV_VERSION=2.38.2
# Docker for a session (w9-routine/m1116).
ARG DOCKER_VERSION=29.10.2
ARG COMPOSE_VERSION=5.8.1
ARG BUILDX_VERSION=0.39.1
# The npm a session's shell runs and the agent CLIs install with.
ARG NPM_VERSION=11.19.0
# The Debian packages the final stage installs, and apt-plan lists.
ARG AGENT_APT_PACKAGES="build-essential ca-certificates curl git openssh-client openssh-sftp-server python3 python3-pip python3-venv iproute2 iptables jq"

FROM golang:1.27.5-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f AS go-toolchain

# The driver is TypeScript; this stage compiles it to plain JS so devDependencies
# (typescript) never reach the runtime image below.
# Platform-independent output (tsc to JS, npm ci --ignore-scripts): build it
# natively on the build host instead of under emulation.
FROM --platform=$BUILDPLATFORM node:22.23.4-bookworm-slim@sha256:de170b39439eb0e5a3444ad7d60b015614a381e10fecae2e30ec9e735122f38d AS driver-build

WORKDIR /opt/bex-agent-driver
COPY agent-image/driver/package.json agent-image/driver/package-lock.json ./
RUN npm ci --ignore-scripts
COPY agent-image/driver/tsconfig.json ./
COPY agent-image/driver/src ./src
RUN npm run build && chmod 0755 dist/main.js

# The profile installer alone (w22/m1173): install-profiles.ts and the two
# modules it imports, compiled as the driver is. The agent-profiles stage
# takes nothing else of the driver, so a driver change leaves the agent CLIs'
# layer alone; an import added to these files fails this build until it is
# copied here too.
FROM --platform=$BUILDPLATFORM node:22.23.4-bookworm-slim@sha256:de170b39439eb0e5a3444ad7d60b015614a381e10fecae2e30ec9e735122f38d AS profile-installer
WORKDIR /opt/bex-agent-driver
COPY agent-image/driver/package.json agent-image/driver/package-lock.json ./
RUN npm ci --ignore-scripts
COPY agent-image/driver/tsconfig.json ./
COPY agent-image/driver/src/install-profiles.ts agent-image/driver/src/profiles.ts agent-image/driver/src/fs-util.ts ./src/
RUN npm run build

# The driver's runtime packages, keyed on its package files alone (w22/m1173).
FROM node:22.23.4-bookworm-slim@sha256:de170b39439eb0e5a3444ad7d60b015614a381e10fecae2e30ec9e735122f38d AS driver-deps
WORKDIR /opt/bex-agent-driver
COPY agent-image/driver/package.json agent-image/driver/package-lock.json ./
RUN npm ci --omit=dev --ignore-scripts

# Warm Go dependency cache (ADR105 § Until the AX42-1 arrives). This stage
# builds the third-party packages listed in agent-image/go-deps.txt (deploy.yml
# writes it with `go list -deps -test` over the four modules) in workspace mode,
# with the toolchain the image ships, so that a session building this
# repository with default flags reuses them. GOMODCACHE and GOCACHE must equal
# the final stage's: build cache keys include each package's directory. A build
# without the list (a local one) leaves the cache empty.
FROM go-toolchain AS go-deps
ENV GOMODCACHE=/opt/bex-go/mod \
    GOCACHE=/opt/bex-go/cache \
    GOFLAGS= \
    GOTOOLCHAIN=local
WORKDIR /workspace/lego
COPY go.work go.work.sum agent-image/go-deps.tx[t] ./
COPY types/go.mod types/go.sum ./types/
COPY operator/go.mod operator/go.sum ./operator/
COPY backend/go.mod backend/go.sum ./backend/
COPY cli/go.mod cli/go.sum ./cli/
# Every listed package builds in a session too, so a failure here is real; the
# retries cover the module proxy. `go vet` in a session computes facts for every
# dependency, so a throwaway package importing each importable one is vetted to
# cache those too. The module zips are dropped: a build reads the extracted
# trees. Entries get a far-future mtime, so Go neither trims them (it trims by
# mtime) nor rewrites their mtime on use, which on an image layer would copy
# every used file into the sandbox's writable layer.
RUN set -e; \
    mkdir -p "$GOMODCACHE" "$GOCACHE"; \
    if [ -s go-deps.txt ]; then \
      n=0; until xargs go build < go-deps.txt; do \
        n=$((n+1)); [ "$n" -lt 3 ] || exit 1; sleep $((n*15)); \
      done; \
      mkdir backend/zzwarmvet; \
      { echo 'package zzwarmvet'; echo 'import ('; \
        grep -Ev '(^|/)internal(/|$)' go-deps.txt | sed 's/.*/\t_ "&"/'; \
        echo ')'; } > backend/zzwarmvet/warm.go; \
      go vet ./backend/zzwarmvet || echo "warning: vet facts are partial"; \
      rm -rf backend/zzwarmvet; \
    fi; \
    if [ -d "$GOMODCACHE/cache/download" ]; then find "$GOMODCACHE/cache/download" -name '*.zip' -delete; fi; \
    find "$GOCACHE" -type f -name '*-[ad]' -exec touch -d @4102444800 {} +; \
    du -sh "$GOMODCACHE" "$GOCACHE"

# Native provider CLIs the profile manifest pins by URL and SHA-256 (ADR108
# D2, Muse Code). native-pins keeps only the nativeBinary entries, so an edit to
# another profile leaves native-binaries' input unchanged: the registry build
# cache serves the download, and the linked COPY below keeps the layer, until
# a pin changes.
FROM --platform=$BUILDPLATFORM node:22.23.4-bookworm-slim@sha256:de170b39439eb0e5a3444ad7d60b015614a381e10fecae2e30ec9e735122f38d AS native-pins
WORKDIR /build
COPY backend/internal/agentsession/agent-profiles.json ./
RUN node -e 'const fs = require("fs"); const { profiles } = JSON.parse(fs.readFileSync("agent-profiles.json", "utf8")); fs.writeFileSync("native-pins.json", JSON.stringify({ profiles: profiles.filter((p) => p.nativeBinary).map(({ id, nativeBinary }) => ({ id, nativeBinary })) }))'

FROM --platform=$BUILDPLATFORM node:22.23.4-bookworm-slim@sha256:de170b39439eb0e5a3444ad7d60b015614a381e10fecae2e30ec9e735122f38d AS native-binaries
ARG TARGETARCH
WORKDIR /build
COPY agent-image/fetch-native-binaries.mjs ./
COPY --from=native-pins /build/native-pins.json ./
RUN node fetch-native-binaries.mjs native-pins.json /native "${TARGETARCH}"

# The official Python builds a session runs (w4/m544), next to Debian's 3.11:
# each from the image a native build of that line runs on, for the same
# Debian release, so the same glibc, OpenSSL and shared libraries, and with
# GNU readline (python-build-standalone links libedit). Only versioned names
# are copied (python3.X, pip3.X), so /usr/bin/python3 stays bookworm's 3.11;
# the driver points python, python3, pip and pip3 at the session's selection
# in /opt/bex-python/bin. Each interpreter finds its libpython through its
# $ORIGIN/../lib run path, and uv finds them on PATH for `--python 3.X`. One
# stage and one linked layer per line, so a line's new digest pulls and
# replaces that line alone (python-tree.sh assembles it).
FROM python:3.8-bookworm@sha256:d411270700143fa2683cc8264d9fa5d3279fd3b6afff62ae81ea2f9d070e390c AS python-3.8
RUN --mount=type=bind,source=agent-image/python-tree.sh,target=/python-tree.sh sh /python-tree.sh 3.8
FROM python:3.9-bookworm@sha256:ff12c273af1e1814efcd8dfdefe16a70a4d901afe94dce721ffed8a34176f285 AS python-3.9
RUN --mount=type=bind,source=agent-image/python-tree.sh,target=/python-tree.sh sh /python-tree.sh 3.9
FROM python:3.10-bookworm@sha256:f72a86806f92fe13a49f49aeca1db0b19ea5cf4a0470b842a01b0e14314945b8 AS python-3.10
RUN --mount=type=bind,source=agent-image/python-tree.sh,target=/python-tree.sh sh /python-tree.sh 3.10
FROM python:3.11-bookworm@sha256:59ce5371bb6eb927616f5882ac7a38a9230df547ef128c25f2e52327c2639fc6 AS python-3.11
RUN --mount=type=bind,source=agent-image/python-tree.sh,target=/python-tree.sh sh /python-tree.sh 3.11
FROM python:3.12-bookworm@sha256:1881c05f01b230414fa4b1fc23f0ac4890a34d1ebdfddbf8e06324dc0bf02ff3 AS python-3.12
RUN --mount=type=bind,source=agent-image/python-tree.sh,target=/python-tree.sh sh /python-tree.sh 3.12
FROM python:3.13-bookworm@sha256:13fd93ea124518ab0c504b2eabd13e11d22706a958c82c0091b0399f22c2f82f AS python-3.13
RUN --mount=type=bind,source=agent-image/python-tree.sh,target=/python-tree.sh sh /python-tree.sh 3.13
# The 3.14 line has moved past Render's current default, 3.14.10, so its
# stage bakes the default's own build instead (toolchains.SessionBake).
FROM python:3.14.10-bookworm@sha256:13a57226943464d23f343a209504f1c2771d497f23b3306c3eda85ec214ac9ca AS python-3.14
RUN --mount=type=bind,source=agent-image/python-tree.sh,target=/python-tree.sh sh /python-tree.sh 3.14
FROM python:3.15-bookworm@sha256:24821a1f4b9c4e486aa3f4229dee2c509587aa71e52141ed8bb7aca96f83ab14 AS python-3.15
RUN --mount=type=bind,source=agent-image/python-tree.sh,target=/python-tree.sh sh /python-tree.sh 3.15

# The resolver the driver asks which Python a session runs (w4/m544): the
# table and Render's rules a native build applies, from lego/types/toolchains.
FROM --platform=$BUILDPLATFORM golang:1.27.5-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f AS agent-toolchain
ARG TARGETARCH
ENV CGO_ENABLED=0 GOFLAGS=-trimpath GOTOOLCHAIN=local GOWORK=off
WORKDIR /src
COPY types/go.mod types/go.sum ./types/
COPY types/toolchains ./types/toolchains
COPY backend/go.mod backend/go.sum ./backend/
COPY backend/cmd/agent-toolchain ./backend/cmd/agent-toolchain
RUN cd backend && GOOS=linux GOARCH="$TARGETARCH" go build -ldflags "-s -w" -o /out/usr/local/bin/agent-toolchain ./cmd/agent-toolchain

# gitleaks (w10/m513) and direnv (w10/024), built from their modules with this
# image's Go toolchain: the release binaries are built with older Go releases,
# whose standard library carries fixed CRITICAL findings deploy.yml's Trivy
# gate refuses (gitleaks 8.30.1's Go 1.24). Each module is pinned by its go.sum
# hash, checked before the build, as well as by the checksum database go
# install consults.
FROM --platform=$BUILDPLATFORM golang:1.27.5-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f AS go-tools
ARG TARGETARCH
ARG GITLEAKS_VERSION
ARG DIRENV_VERSION
ENV CGO_ENABLED=0 GOFLAGS=-trimpath GOTOOLCHAIN=local
RUN set -e; \
    build() { \
      sum="$(go mod download -json "$1@v$2" | sed -n 's/^\t"Sum": "\(.*\)",$/\1/p')"; \
      [ "$sum" = "$3" ] || { echo "$1@v$2 module sum is '$sum', not the pinned one" >&2; exit 1; }; \
      GOOS=linux GOARCH="$TARGETARCH" go install -ldflags "-s -w $5" "$1@v$2"; \
      bin="$(go env GOPATH)/bin"; [ -f "$bin/$4" ] || bin="$bin/linux_$TARGETARCH"; \
      install -D -m 0755 "$bin/$4" "/out/usr/local/bin/$4"; \
    }; \
    build github.com/zricethezav/gitleaks/v8 "$GITLEAKS_VERSION" "h1:PmEvCfVI7ti9dV3s5aMZUY7sS2GxRvG3yzih7E+cS3w=" gitleaks \
      "-X github.com/zricethezav/gitleaks/v8/version.Version=$GITLEAKS_VERSION"; \
    build github.com/direnv/direnv/v2 "$DIRENV_VERSION" "h1:aoJ2aYwkmdByAhejeq19WnEm1ii9cB7fAlCROKZIS6Q=" direnv \
      "-X main.bashPath=/bin/bash"

# JDK 17 (w10/024), as on Devin's base image: Eclipse Temurin's build, from its
# digest-pinned official image. Only /opt/java/openjdk is copied. Its
# binaries need glibc 2.17 or later, so the Ubuntu base does not matter. The
# jmods (jlink's input, 77 MB) are left out, as Debian's
# openjdk-17-jdk-headless leaves them to openjdk-17-jmods.
FROM eclipse-temurin:17.0.21_9-jdk-noble@sha256:f7f22e46d0f60856d74d602d6b61db29ece3d011e85183a718bea8341734cd52 AS jdk-17
RUN rm -r /opt/java/openjdk/jmods

# Rust and Cargo through rustup (w10/024), as on Devin's base image, in the
# official rust image's layout: the pinned rustup-init, checked by SHA-256,
# installs the pinned toolchain with clippy and rustfmt. rustup checks every
# component against the release's manifest. The final stage gives both
# directories to uid 10001, so the session's rustup installs the toolchain a
# repository's rust-toolchain.toml names, and cargo keeps its registry cache.
FROM golang:1.27.5-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f AS rust
ARG TARGETARCH
ARG RUSTUP_VERSION
ARG RUST_VERSION
ENV RUSTUP_HOME=/usr/local/rustup CARGO_HOME=/usr/local/cargo
RUN set -e; \
    case "$TARGETARCH" in \
      amd64) triple=x86_64-unknown-linux-gnu; sha=b1c8cb14e30889e7e2999e6b69e62d9e9b9ffc0f4df8180564d306d9680e6c55 ;; \
      arm64) triple=aarch64-unknown-linux-gnu; sha=9f608c142e0e38a78957d0661ba1dfaf0b6fb37184cfaa4b9a0aa57af6184282 ;; \
      *) echo "no pinned rustup-init for $TARGETARCH" >&2; exit 1 ;; \
    esac; \
    curl -fsSL --retry 3 --retry-all-errors -o /tmp/rustup-init "https://static.rust-lang.org/rustup/archive/$RUSTUP_VERSION/$triple/rustup-init"; \
    echo "$sha  /tmp/rustup-init" | sha256sum -c -; \
    chmod 0755 /tmp/rustup-init; \
    /tmp/rustup-init -y --no-modify-path --profile minimal --component clippy,rustfmt \
      --default-toolchain "$RUST_VERSION" --default-host "$triple"; \
    rm /tmp/rustup-init; \
    "$CARGO_HOME/bin/cargo" --version

# The AWS CLI v2 (w10/024), as on Devin's base image: AWS's installer for the
# target architecture, checked by SHA-256 (its PGP signature from the AWS CLI
# Team key FB5DB77FD5C118B80511ADA8A6310ACC4672475C verified when it was
# pinned). The installer runs the CLI it installs, so this stage runs on the
# target platform.
FROM golang:1.27.5-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f AS awscli
ARG TARGETARCH
ARG AWSCLI_VERSION
WORKDIR /build
RUN set -e; \
    case "$TARGETARCH" in \
      amd64) arch=x86_64; sha=2db6f80635cf554a506f3b3c1d070937b87526193fb37e0ac80c8705398219da ;; \
      arm64) arch=aarch64; sha=710601ab1a7d15622416e3a6c238dc04a58cce6d920cae3307dbe4667d4f96bb ;; \
      *) echo "no pinned AWS CLI for $TARGETARCH" >&2; exit 1 ;; \
    esac; \
    apt-get update; \
    apt-get install --no-install-recommends -y unzip; \
    curl -fsSL --retry 3 --retry-all-errors -o awscli.zip "https://awscli.amazonaws.com/awscli-exe-linux-$arch-$AWSCLI_VERSION.zip"; \
    echo "$sha  awscli.zip" | sha256sum -c -; \
    unzip -q awscli.zip; \
    ./aws/install --install-dir /usr/local/aws-cli --bin-dir /usr/local/bin; \
    mkdir -p /out/usr/local/bin; \
    cp -a /usr/local/aws-cli /out/usr/local/; \
    cp -a /usr/local/bin/aws /usr/local/bin/aws_completer /out/usr/local/bin/

# uv/uvx and gh (w10/m513): release tarballs for the target architecture,
# refused unless their SHA-256 matches the pin. nvm (w10/024), a shell
# function: the three files its installer fetches, from the release tag, each
# pinned by SHA-256.
FROM --platform=$BUILDPLATFORM golang:1.27.5-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f AS cli-tools
ARG TARGETARCH
ARG UV_VERSION
ARG GH_VERSION
ARG NVM_VERSION
WORKDIR /build
RUN set -e; \
    mkdir /nvm; \
    for pin in e7ffd3d192735da61e5eb04e68f1aca4a293af4cd0000864568d6de7aa8f6fc4:nvm.sh \
               eda3c10d8bcff0d328d2cdd15235c7806f9797031631cfca34a2c26c64d5ed86:nvm-exec \
               39c3c38294e9f579f23744e9b6b023e6e530352ca0143380ebc5c1f7b6786b68:bash_completion; do \
      file="${pin#*:}"; \
      curl -fsSL --retry 3 --retry-all-errors -o "/nvm/$file" "https://raw.githubusercontent.com/nvm-sh/nvm/v$NVM_VERSION/$file"; \
      echo "${pin%%:*}  /nvm/$file" | sha256sum -c -; \
    done; \
    chmod 0755 /nvm/nvm-exec
RUN set -e; \
    case "$TARGETARCH" in \
      amd64) uv_arch=x86_64; \
             uv_sha=a7fbaff2b9a271d85c1bdb540941090fd1ce011797b4abeb48e4dcd39c2471d5; \
             gh_sha=79e7ab5db738c48777b696e374f8b428f0647debfb424f44d2f426370407fe2f ;; \
      arm64) uv_arch=aarch64; \
             uv_sha=0797542018e541a9288855df555c8077eed06f7a47d206362030480e8ecc9f3d; \
             gh_sha=b1278c75107423d818f1937fd92cafc9e5e9b606631568f68d7fb816f5885a02 ;; \
      *) echo "no pinned uv or gh for $TARGETARCH" >&2; exit 1 ;; \
    esac; \
    fetch() { curl -fsSL --retry 3 --retry-all-errors -o "$2" "$1" && echo "$3  $2" | sha256sum -c -; }; \
    fetch "https://github.com/astral-sh/uv/releases/download/$UV_VERSION/uv-$uv_arch-unknown-linux-gnu.tar.gz" uv.tar.gz "$uv_sha"; \
    fetch "https://github.com/cli/cli/releases/download/v$GH_VERSION/gh_${GH_VERSION}_linux_$TARGETARCH.tar.gz" gh.tar.gz "$gh_sha"; \
    mkdir -p /out/usr/local/bin; \
    tar -xzf uv.tar.gz -C /out/usr/local/bin --no-same-owner --strip-components=1 "uv-$uv_arch-unknown-linux-gnu/uv" "uv-$uv_arch-unknown-linux-gnu/uvx"; \
    tar -xzf gh.tar.gz -C /out/usr/local/bin --no-same-owner --strip-components=2 "gh_${GH_VERSION}_linux_$TARGETARCH/bin/gh"

# Docker (ADR104 D6, w9-routine/m1116): its static release, Compose and Buildx,
# refused unless their SHA-256 matches the pin. agent-image/docker holds what
# makes them work in a sandbox: dockerd is a wrapper around the daemon at
# dockerd.distrib, which also puts Docker's data back after a resume,
# /usr/local/bin/docker starts it on first use, and a helper starts it as root
# from uid 10001. The helper's xattr is what
# `setcap cap_setuid,cap_setgid+ep` writes (struct vfs_cap_data, revision 2).
FROM golang:1.27.5-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f AS docker
ARG TARGETARCH
ARG DOCKER_VERSION
ARG COMPOSE_VERSION
ARG BUILDX_VERSION
WORKDIR /build
COPY agent-image/docker/ ./
RUN set -e; \
    case "$TARGETARCH" in \
      amd64) arch=x86_64; \
             docker_sha=6813af07af22b513006ef8c5a06ce9de8e19342274fdd300999ebd11ef5501d9; \
             compose_sha=cf2713394ca63900da5d00e0be12045634cea93a504e1ab2f2ae24eed7f2d359; \
             buildx_sha=903090816da68f8bc1a2ff5346dd163a5adacfce4548d003c75df42cd47a9bf4 ;; \
      arm64) arch=aarch64; \
             docker_sha=99b00c61e432feedd1c723fb95c9d8b639e7d46948d527346764f467611d205f; \
             compose_sha=e169103deb35aa6633a78eca0a2a0658275d573dd689a33c839c71badfa00cce; \
             buildx_sha=05c88e0f9152825e609a1cdb391faf14d5f94d23d071eaecb87bae69d98da8b8 ;; \
      *) echo "no pinned Docker for $TARGETARCH" >&2; exit 1 ;; \
    esac; \
    fetch() { curl -fsSL --retry 3 --retry-all-errors -o "$2" "$1" && echo "$3  $2" | sha256sum -c -; }; \
    fetch "https://download.docker.com/linux/static/stable/$arch/docker-$DOCKER_VERSION.tgz" docker.tgz "$docker_sha"; \
    fetch "https://github.com/docker/compose/releases/download/v$COMPOSE_VERSION/docker-compose-linux-$arch" docker-compose "$compose_sha"; \
    fetch "https://github.com/docker/buildx/releases/download/v$BUILDX_VERSION/buildx-v$BUILDX_VERSION.linux-$TARGETARCH" docker-buildx "$buildx_sha"; \
    plugins=/out/usr/local/lib/docker/cli-plugins; \
    mkdir -p /out/usr/bin /out/usr/local/bin /out/usr/local/libexec /out/etc/docker "$plugins"; \
    tar -xzf docker.tgz -C /out/usr/bin --no-same-owner --strip-components=1 --exclude=docker/ctr; \
    mv /out/usr/bin/dockerd /out/usr/bin/dockerd.distrib; \
    install -m 0755 dockerd /out/usr/local/libexec/bex-dockerd; \
    ln -s /usr/local/libexec/bex-dockerd /out/usr/bin/dockerd; \
    install -m 0755 docker /out/usr/local/bin/docker; \
    install -m 0755 docker-compose docker-buildx "$plugins/"; \
    echo '{"group": "bex"}' > /out/etc/docker/daemon.json; \
    gcc -static -Os -s -Wall -Werror -o /out/usr/local/libexec/bex-dockerd-root dockerd-root.c; \
    python3 -c 'import os, struct; os.setxattr("/out/usr/local/libexec/bex-dockerd-root", "security.capability", struct.pack("<5I", 0x02000001, 1 << 6 | 1 << 7, 0, 0, 0))'

# DeepSeek Harness needs Node 24 (ADR114 D2). Its profile's nodeRuntime runs
# the adapter on this binary; /usr/local/bin/node, the agent's shell's Node,
# stays the image's 22. Same Debian release, so the same glibc and libstdc++.
FROM node:24.22.2-bookworm-slim@sha256:01d566e8d94d8c619591d78652babfccd3c6992a3dffa9ed5ab39e11cf6c70e9 AS node-24

# The agent CLIs the profile manifest pins (ADR047 D7), installed with the
# pinned npm and checked by install-profiles against the native binaries and
# Node 24 the final stage carries. Its inputs are the manifest, the installer
# and those pins, so its layer (about 0.5 GB compressed) changes only when a
# profile does (w22/m1173). /out keeps what the install added under
# /usr/local: the packages, and the links npm made to them, which no longer
# resolve once the packages move. npm and corepack stay out: the final stage
# has its own.
FROM node:22.23.4-bookworm-slim@sha256:de170b39439eb0e5a3444ad7d60b015614a381e10fecae2e30ec9e735122f38d AS agent-profiles
ARG NPM_VERSION
WORKDIR /opt/bex-agent-driver
COPY --from=profile-installer /opt/bex-agent-driver/dist ./dist
COPY backend/internal/agentsession/agent-profiles.json ./agent-profiles.json
COPY --link --from=native-binaries /native/ /
COPY --link --from=node-24 /usr/local/bin/node /opt/node24/bin/node
RUN set -e; \
    echo '{"type":"module"}' > package.json; \
    npm install --global --ignore-scripts "npm@${NPM_VERSION}"; \
    node dist/install-profiles.js; \
    mkdir -p /out/usr/local/lib/node_modules; \
    for dir in /usr/local/lib/node_modules/*; do \
      case "${dir##*/}" in npm|corepack) ;; *) mv "$dir" /out/usr/local/lib/node_modules/ ;; esac; \
    done; \
    for link in $(find /usr/local -xtype l); do \
      mkdir -p "/out${link%/*}"; mv "$link" "/out$link"; \
    done; \
    ls /out/usr/local/bin

# What the final stage's apt-get would fetch today (w22/m1173): each .deb's
# URI, file name, size and SHA-256, so a new version of any package it
# installs, a security update included, changes the list. deploy.yml passes
# the commit as AGENT_APT_CHECK, so this stage runs on every build; the final
# stage's install is cached on the list, so its layer changes when Debian
# ships an update, not on every deploy.
FROM node:22.23.4-bookworm-slim@sha256:de170b39439eb0e5a3444ad7d60b015614a381e10fecae2e30ec9e735122f38d AS apt-plan
ARG AGENT_APT_CHECK=
ARG AGENT_APT_PACKAGES
RUN set -e; \
    echo "apt check ${AGENT_APT_CHECK}"; \
    apt-get update; \
    apt-get install --no-install-recommends -y --print-uris -qq $AGENT_APT_PACKAGES > /tmp/uris; \
    sort /tmp/uris > /apt-plan; \
    test -s /apt-plan; \
    rm -rf /tmp/uris /var/lib/apt/lists/*

FROM node:22.23.4-bookworm-slim@sha256:de170b39439eb0e5a3444ad7d60b015614a381e10fecae2e30ec9e735122f38d

ARG NPM_VERSION
ARG AGENT_APT_PACKAGES
# The first layer, and the only one apt-plan's list keys: it is rebuilt, and
# apt packages refresh, when that list changes.
RUN --mount=type=bind,from=apt-plan,source=/apt-plan,target=/tmp/apt-plan \
    echo "installing $(wc -l < /tmp/apt-plan) Debian packages" \
    && apt-get update \
    && apt-get install --no-install-recommends -y $AGENT_APT_PACKAGES \
    && rm -rf /var/lib/apt/lists/*

# Every layer from here to the driver at the end is linked, or a small RUN
# rebuilt only when a layer above it changes, so a deploy that changes only
# bex's code ships only the driver's few megabytes (w22/m1173).
COPY --link --from=go-toolchain /usr/local/go /usr/local/go
ENV PATH="/usr/local/go/bin:${PATH}"

ARG PYTHON_VERSIONS
ARG UV_VERSION
ARG GITLEAKS_VERSION
ARG GH_VERSION
ARG JDK17_VERSION
ARG RUSTUP_VERSION
ARG RUST_VERSION
ARG AWSCLI_VERSION
ARG NVM_VERSION
ARG DIRENV_VERSION
ARG DOCKER_VERSION
ARG COMPOSE_VERSION
ARG BUILDX_VERSION
COPY --link --from=python-3.8 /out/ /
COPY --link --from=python-3.9 /out/ /
COPY --link --from=python-3.10 /out/ /
COPY --link --from=python-3.11 /out/ /
COPY --link --from=python-3.12 /out/ /
COPY --link --from=python-3.13 /out/ /
COPY --link --from=python-3.14 /out/ /
COPY --link --from=python-3.15 /out/ /
COPY --link --from=agent-toolchain /out/ /
COPY --link --from=cli-tools /out/ /
COPY --link --from=go-tools /out/ /
COPY --link --from=jdk-17 /opt/java/openjdk /opt/java/openjdk
COPY --link --from=awscli /out/ /
COPY --link --from=docker /out/ /
# uid 10001 owns the Rust and nvm homes, so a session installs the toolchain
# or Node version a repository names (rust-toolchain.toml, .nvmrc) and cargo
# keeps its registry cache. The final check below proves it.
COPY --link --chown=10001:10001 --from=rust /usr/local/rustup /usr/local/rustup
COPY --link --chown=10001:10001 --from=rust /usr/local/cargo /usr/local/cargo
COPY --link --chown=10001:10001 --from=cli-tools /nvm /usr/local/nvm
COPY --link agent-image/bex-agent-tools.sh /etc/profile.d/bex-agent-tools.sh
COPY --link agent-image/mavenrc /etc/mavenrc
# /opt/bex-python/bin is the session's selected Python (w4/m544), which the
# driver fills after checkout, so it comes first; until then it is empty.
ENV JAVA_HOME=/opt/java/openjdk \
    RUSTUP_HOME=/usr/local/rustup \
    CARGO_HOME=/usr/local/cargo \
    NVM_DIR=/usr/local/nvm \
    PATH="/opt/bex-python/bin:/usr/local/cargo/bin:/opt/java/openjdk/bin:${PATH}"
# The build fails unless every baked tool reports its pin, python3 is still
# Debian's 3.11, each Python line reports its reviewed patch and has its
# extension modules, GNU readline (not libedit), pip and a venv (3.12's with
# its own pip), uv finds 3.12 with downloads disabled (as a registries-tier
# session without the release-asset host would), and agent-toolchain gives a
# session created today Render's default without a download: a baked patch.
# The check writes no bytecode, so its layer stays small.
RUN set -e; \
    export PYTHONDONTWRITEBYTECODE=1; \
    ldconfig; \
    python3 --version | grep -Eqx 'Python 3\.11\.[0-9]+'; \
    for version in $PYTHON_VERSIONS; do \
      py="python${version%.*}"; \
      [ "$($py --version)" = "Python $version" ]; \
      $py -c 'import bz2, ctypes, curses, decimal, ensurepip, hashlib, lzma, readline, sqlite3, ssl, uuid, venv, xml.parsers.expat, zlib; assert getattr(readline, "backend", "readline") == "readline" and "libedit" not in (readline.__doc__ or ""), readline.__doc__; ensurepip.version()'; \
      $py -m pip --version >/dev/null; \
      $py -m venv --without-pip /tmp/venv; /tmp/venv/bin/python -c 'import sys; assert sys.prefix != sys.base_prefix'; rm -rf /tmp/venv; \
    done; \
    python3.12 -m venv /tmp/venv312; /tmp/venv312/bin/python -m pip --version; rm -rf /tmp/venv312; \
    [ "$(uv --version | cut -d' ' -f2)" = "$UV_VERSION" ]; \
    [ "$(uvx --version | cut -d' ' -f2)" = "$UV_VERSION" ]; \
    UV_PYTHON_DOWNLOADS=never UV_CACHE_DIR=/tmp/uv-cache uv venv --python 3.12 /tmp/uv-venv; \
    /tmp/uv-venv/bin/python --version | grep -Eqx 'Python 3\.12\.[0-9]+'; \
    rm -rf /tmp/uv-venv /tmp/uv-cache; \
    mkdir /tmp/empty-checkout; \
    selected="$(BEX_AGENT_SESSION_CREATED_AT="$(date -u +%Y-%m-%dT%H:%M:%SZ)" agent-toolchain python /tmp/empty-checkout \
      | python3 -c 'import json, sys; s = json.load(sys.stdin); assert s["source"] == "default" and "image" not in s, s; print(s["line"], s["version"])')"; \
    set -- $selected; \
    [ "$("python$1" --version)" = "Python $2" ]; \
    echo "a session created today runs Python $2 by default"; \
    rmdir /tmp/empty-checkout; \
    [ "$(gitleaks version)" = "$GITLEAKS_VERSION" ]; \
    gh --version | head -n 1 | grep -q "^gh version $GH_VERSION "

RUN node -e "if(!/^\\d+\\.\\d+\\.\\d+$/.test(process.argv[1]))throw Error('npm must be exactly pinned')" "${NPM_VERSION}" \
    && npm install --global --ignore-scripts "npm@${NPM_VERSION}" \
    && npm cache clean --force

COPY --link --from=driver-deps /opt/bex-agent-driver/ /opt/bex-agent-driver/
COPY --link --from=agent-profiles /out/ /
COPY --link --from=native-binaries /native/ /
COPY --link --from=node-24 /usr/local/bin/node /opt/node24/bin/node

# /opt/bex-python is the driver's: bin/ holds the session's python, python3,
# pip and pip3 (w4/m544), and an exact patch the image lacks is fetched into
# /opt/bex-python/<version>.
# /attachments is where the agent finds the session's uploaded files
# (ADR095 D4). bex-api extracts them through the gateway as one directory,
# /var/lib/bex-agent/attachments, replacing the one a kept disk holds; the link
# dangles until the first copy. It sits outside /workspace so the files are never
# committed. /bex/skills is the workspace's skills (ADR099 D5), extracted the
# same way into /var/lib/bex-agent/skills. ~/.cargo and ~/.rustup point at the
# Rust homes, so the usual `. "$HOME/.cargo/env"` works, and interactive
# shells (the web Shell, SSH, Zed) load nvm and the direnv hook.
RUN useradd --create-home --home-dir /home/bex --uid 10001 --shell /bin/bash bex \
    && mkdir -p /workspace /var/lib/bex-agent /run/bex-agent /var/log/bex-agent /var/run/bex-agent /bex /var/tmp/go-tmp /opt/bex-python/bin \
    && ln -s /var/lib/bex-agent/attachments /attachments \
    && ln -s /var/lib/bex-agent/skills /bex/skills \
    && ln -s /usr/local/cargo /home/bex/.cargo \
    && ln -s /usr/local/rustup /home/bex/.rustup \
    && printf '\n# The agent image toolchains, nvm and direnv (w10/024).\n. /etc/profile.d/bex-agent-tools.sh\n' >> /etc/bash.bashrc \
    && chown -R bex:bex /workspace /var/lib/bex-agent /run/bex-agent /var/log/bex-agent /var/run/bex-agent /home/bex /var/tmp/go-tmp /opt/bex-python

# A linked layer does not depend on the layers above it, so the registry build
# cache reuses it, and a node keeps it, until the dependency list changes; a
# deploy that leaves the list alone never pulls it again.
COPY --link --from=go-deps --chown=10001:10001 /opt/bex-go /opt/bex-go

# Neither listener has an edge route. OpenSandbox supplies the remaining
# non-secret BEX_AGENT_* session binding values per sandbox.
# GOTMPDIR and TMPDIR keep temporary files on the rootfs, which the
# ephemeral-storage limit bounds: under gVisor /tmp was a tmpfs that counted
# against the sandbox's memory limit until w4/m819, and still is in a session
# sandbox created before it. A full build and test of a large repository
# there ran an 8 GiB sandbox out of memory (w6/124). GOTMPDIR holds
# the go command's work directory (compiled packages, link outputs, test
# binaries). TMPDIR covers everything that asks the OS, including Node's
# os.tmpdir() and so Claude Code's own temp files and background-task output
# (w6/127). BASH_ENV gives every non-interactive bash (a setup step, an
# agent's command) the tool setup login and interactive shells read, and ENV
# gives it to an interactive sh: the web Shell and an SSH session start
# /bin/sh, which is dash (w10/027).
ENV HOME=/home/bex \
    GOMODCACHE=/opt/bex-go/mod \
    GOCACHE=/opt/bex-go/cache \
    GOTMPDIR=/var/tmp/go-tmp \
    TMPDIR=/var/tmp \
    BASH_ENV=/etc/profile.d/bex-agent-tools.sh \
    ENV=/etc/profile.d/bex-agent-tools.sh \
    BEX_AGENT_CWD=/workspace \
    BEX_AGENT_LISTEN_HOST=0.0.0.0 \
    BEX_AGENT_LISTEN_PORT=8787

USER 10001:10001
# The build fails unless, as uid 10001, each runtime Devin's base image has
# (w10/024) reports its pin and works: Java compiles and runs a class, cargo
# builds a crate offline, clippy and rustfmt run, the Rust and nvm homes are
# writable, and nvm, the toolchains and the direnv hook reach every kind of
# bash. A repo session's gh settings (w10/027) reach the web Shell's and SSH's
# interactive sh, a login sh (SSH with a command, Zed) and every bash, and a
# session without them gets none. So do a full-tier session's JVM proxy
# properties (w10/032): they go in front of JAVA_TOOL_OPTIONS once, the JVM
# takes them, and /etc/mavenrc hands mvn global settings naming the proxy
# unless it was given its own -gs. Once the driver's relay writes java/env.sh
# beside BEX_AGENT_STATUS_FILE (w10/038), its properties take their place,
# also in front of a shell's that predates it, and mavenrc names the relay.
# The session's Python (w4/m544), once the driver points /opt/bex-python/bin
# at it, is python3, python, pip and pip3 in every kind of shell, and
# /usr/bin/python3 stays Debian's. Cargo, Java and mavenrc write only under
# /tmp and /var/tmp/bex-maven-10001, and the Python check only its links,
# which the check removes.
RUN set -e; \
    for name in python python3; do ln -s /usr/local/bin/python3.13 "/opt/bex-python/bin/$name"; done; \
    printf '#!/bin/sh\nexec /usr/local/bin/python3.13 -m pip "$@"\n' > /opt/bex-python/bin/pip; chmod 0755 /opt/bex-python/bin/pip; \
    selected="$(python3.13 --version)"; \
    for shell in 'sh -c' 'sh -ic' 'sh -lc' 'bash -c' 'bash -lc' 'bash -ic'; do \
      [ "$($shell 'python3 --version' 2>/dev/null)" = "$selected" ] || exit 1; \
      [ "$($shell 'python --version' 2>/dev/null)" = "$selected" ] || exit 1; \
    done; \
    bash -lc 'pip --version' | grep -q '(python 3\.13)$'; \
    /usr/bin/python3 --version | grep -Eqx 'Python 3\.11\.[0-9]+'; \
    rm /opt/bex-python/bin/python /opt/bex-python/bin/python3 /opt/bex-python/bin/pip; \
    java -version 2>&1 | head -n 1 | grep -q "\"$JDK17_VERSION\""; \
    [ "$(javac -version 2>&1)" = "javac $JDK17_VERSION" ]; \
    mkdir /tmp/java-check; printf 'class Check { public static void main(String[] a) { System.out.println("ok"); } }\n' > /tmp/java-check/Check.java; \
    javac -d /tmp/java-check /tmp/java-check/Check.java; [ "$(java -cp /tmp/java-check Check)" = ok ]; \
    [ "$(rustup --version 2>/dev/null | cut -d' ' -f2)" = "$RUSTUP_VERSION" ]; \
    [ "$(rustc --version | cut -d' ' -f2)" = "$RUST_VERSION" ]; \
    [ "$(cargo --version | cut -d' ' -f2)" = "$RUST_VERSION" ]; \
    cargo clippy --version >/dev/null; rustfmt --version >/dev/null; \
    CARGO_HOME=/tmp/cargo-home cargo new --quiet --vcs none /tmp/rust-check; \
    (cd /tmp/rust-check && CARGO_HOME=/tmp/cargo-home cargo run --quiet --offline >/dev/null); \
    for dir in "$RUSTUP_HOME" "$CARGO_HOME" "$CARGO_HOME/bin" "$NVM_DIR"; do [ -w "$dir" ] || exit 1; done; \
    [ "$(aws --version | cut -d' ' -f1)" = "aws-cli/$AWSCLI_VERSION" ]; \
    [ "$(direnv version)" = "$DIRENV_VERSION" ]; \
    [ "$(command -v docker) $(command -v dockerd)" = "/usr/local/bin/docker /usr/bin/dockerd" ]; \
    docker --version | grep -q "^Docker version $DOCKER_VERSION,"; \
    dockerd --version | grep -q "^Docker version $DOCKER_VERSION,"; \
    [ "$(readlink /usr/bin/dockerd)" = /usr/local/libexec/bex-dockerd ]; \
    /usr/bin/docker compose version --short | grep -qx "$COMPOSE_VERSION"; \
    /usr/bin/docker buildx version | grep -q " v$BUILDX_VERSION "; \
    command -v iptables-legacy ip jq setsid flock >/dev/null; \
    python3.13 -c 'import os, struct; assert struct.unpack("<5I", os.getxattr("/usr/local/libexec/bex-dockerd-root", "security.capability"))[1] == 0xc0'; \
    [ "$(bash -c 'nvm --version')" = "$NVM_VERSION" ]; \
    [ "$(bash -lc 'nvm --version')" = "$NVM_VERSION" ]; \
    [ "$(bash -ic 'nvm --version' 2>/dev/null)" = "$NVM_VERSION" ]; \
    bash -ic 'declare -F _direnv_hook' >/dev/null 2>&1; \
    bash -lc 'for tool in go cargo java aws; do command -v "$tool" >/dev/null || exit 1; done'; \
    bash -lc '. "$HOME/.cargo/env" && cargo --version' >/dev/null; \
    mkdir -p /tmp/gh-check/gh; echo 'export GH_REPO=acme/widgets' > /tmp/gh-check/gh/env.sh; \
    for shell in 'sh -ic' 'sh -lc' 'bash -c' 'bash -lc' 'bash -ic'; do \
      [ "$(BEX_AGENT_STATUS_FILE=/tmp/gh-check/status.json $shell 'echo "${GH_REPO-}"' 2>/dev/null)" = acme/widgets ] || exit 1; \
      [ -z "$(BEX_AGENT_STATUS_FILE=/tmp/no-gh/status.json $shell 'echo "${GH_REPO-}"' 2>/dev/null)" ] || exit 1; \
    done; \
    proxy='-Dhttps.proxyHost=gw.example -Dhttps.proxyPort=8085 -Dhttps.proxyUser=bnM -Dhttps.proxyPassword=c2Vzc2lvbg -Dhttp.nonProxyHosts=localhost|127.*|gw.example -Djdk.http.auth.tunneling.disabledSchemes='; \
    for shell in 'sh -ic' 'sh -lc' 'bash -c' 'bash -lc' 'bash -ic'; do \
      [ "$(BEX_AGENT_JAVA_PROXY_OPTIONS="$proxy" $shell 'echo "$JAVA_TOOL_OPTIONS"' 2>/dev/null)" = "$proxy" ] || exit 1; \
      [ "$(BEX_AGENT_JAVA_PROXY_OPTIONS="$proxy" JAVA_TOOL_OPTIONS=-Down=1 $shell 'echo "$JAVA_TOOL_OPTIONS"' 2>/dev/null)" = "$proxy -Down=1" ] || exit 1; \
      [ -z "$($shell 'echo "${JAVA_TOOL_OPTIONS-}"' 2>/dev/null)" ] || exit 1; \
    done; \
    mkdir /tmp/jvm-check; echo 'echo "$JAVA_TOOL_OPTIONS"' > /tmp/jvm-check/options.sh; \
    [ "$(BEX_AGENT_JAVA_PROXY_OPTIONS="$proxy" bash -c 'sh -ic "bash /tmp/jvm-check/options.sh"' 2>/dev/null)" = "$proxy" ]; \
    BEX_AGENT_JAVA_PROXY_OPTIONS="$proxy" bash -c 'java -XshowSettings:properties -version' 2>&1 | grep -q 'https.proxyHost = gw.example'; \
    [ "$(sh -c '. /etc/mavenrc; echo "$*"' mvn -B)" = -B ]; \
    [ "$(BEX_AGENT_JAVA_PROXY_OPTIONS="$proxy" sh -c '. /etc/mavenrc; echo "$*"' mvn -B)" = "-gs $TMPDIR/bex-maven-10001/settings.xml -B" ]; \
    [ "$(BEX_AGENT_JAVA_PROXY_OPTIONS="$proxy" sh -c '. /etc/mavenrc; echo "$*"' mvn -gs own.xml -B)" = "-gs own.xml -B" ]; \
    python3 -c 'import sys, xml.dom.minidom as m; p = m.parse(sys.argv[1]).getElementsByTagName("proxy")[0]; v = lambda t: p.getElementsByTagName(t)[0].firstChild.data; assert (v("host"), v("port"), v("username"), v("password"), v("nonProxyHosts")) == ("gw.example", "8085", "bnM", "c2Vzc2lvbg", "localhost|127.*|gw.example")' "$TMPDIR/bex-maven-10001/settings.xml"; \
    relay='-Dhttps.proxyHost=127.0.0.1 -Dhttps.proxyPort=41234 -Dhttps.proxyUser=bnM -Dhttps.proxyPassword=c2Vzc2lvbg -Dhttp.nonProxyHosts=localhost|127.*|gw.example -Djdk.http.auth.tunneling.disabledSchemes='; \
    mkdir -p /tmp/relay-check/java; printf "export BEX_AGENT_JAVA_PROXY_OPTIONS='%s'\n" "$relay" > /tmp/relay-check/java/env.sh; \
    for shell in 'sh -ic' 'sh -lc' 'bash -c' 'bash -lc' 'bash -ic'; do \
      [ "$(BEX_AGENT_STATUS_FILE=/tmp/relay-check/status.json BEX_AGENT_JAVA_PROXY_OPTIONS="$proxy" $shell 'echo "$JAVA_TOOL_OPTIONS"' 2>/dev/null)" = "$relay" ] || exit 1; \
      [ "$(BEX_AGENT_STATUS_FILE=/tmp/relay-check/status.json BEX_AGENT_JAVA_PROXY_OPTIONS="$proxy" JAVA_TOOL_OPTIONS="$proxy -Down=1" $shell 'echo "$JAVA_TOOL_OPTIONS"' 2>/dev/null)" = "$relay -Down=1" ] || exit 1; \
    done; \
    [ "$(BEX_AGENT_STATUS_FILE=/tmp/relay-check/status.json BEX_AGENT_JAVA_PROXY_OPTIONS="$proxy" sh -c '. /etc/mavenrc; echo "$*"' mvn -B)" = "-gs $TMPDIR/bex-maven-10001/settings.xml -B" ]; \
    grep -q '<host>127.0.0.1</host>' "$TMPDIR/bex-maven-10001/settings.xml"; grep -q '<port>41234</port>' "$TMPDIR/bex-maven-10001/settings.xml"; \
    rm -rf /tmp/java-check /tmp/rust-check /tmp/cargo-home /tmp/gh-check /tmp/jvm-check /tmp/relay-check "$TMPDIR/bex-maven-10001"

# bex's own code comes last (w22/m1173): the driver and the profile manifest
# it reads are the only layers a driver change rebuilds, a few megabytes, and
# the check confirms the agent CLIs the agent-profiles layer brought are the
# ones the manifest pins, without installing anything.
USER root
WORKDIR /opt/bex-agent-driver
COPY backend/internal/agentsession/agent-profiles.json ./agent-profiles.json
COPY --from=driver-build /opt/bex-agent-driver/dist ./dist
RUN ln -s /opt/bex-agent-driver/dist/main.js /usr/local/bin/bex-agent-driver \
    && node dist/install-profiles.js --check
USER 10001:10001
WORKDIR /workspace
EXPOSE 8787
ENTRYPOINT ["bex-agent-driver"]
