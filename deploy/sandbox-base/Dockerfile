# bex's default sandbox image: what a sandbox created with no image runs
# (ADR104 D2 "Image", w22/m447).
#
# Render's three first-party agent templates (Claude Managed Agents, Cursor
# Cloud Agents, OpenAI Agents API) create a sandbox with no image, upload an
# install script and run it unchanged. Read 2026-11-23, they need of the image:
#   - glibc: Cursor's agent bundles a Node binary linked against glibc 2.28
#     (x64) / 2.34 (arm64) and libstdc++ (the Alpine/musl image fails with
#     "cannot execute: required file not found");
#   - Node.js and npm: the OpenAI template installs `@openai/codex` with npm;
#   - curl, GNU `sha256sum --check`, GNU `find -printf`, `base64 -w0`, tar
#     with gzip, bash at /bin/bash and /usr/bin/env bash.
# Node 24 on Debian 12 is the pairing Render's own sandbox images use
# (render-examples/sandbox-images, `node:24-bookworm`), and this base digest
# is the one lego/agent-image already pins for its Node 24 stage.
#
# wget and busybox stay because sandboxes had them before (Alpine, w32/m348)
# and the isolation matrix runs `/bin/busybox` and `wget` inside a sandbox.
# Debian's GNU tools come first on PATH; a busybox applet with no Debian
# command of the same name (httpd, nc, vi, ps, ping, unzip, ...) is linked
# into /opt/busybox/bin, the last PATH entry, so nothing it links can shadow a
# command installed later. git is there because coding agents clone with it.
#
# The user stays root. The image defines no WORKDIR, USER or HOME, so a
# sandbox's commands start in /root, root's home and Render's starting
# directory for its default image: the base template's entrypoint reads the
# directory the runtime starts it in (/ here) and records /root at the first
# boot (lego/backend/cmd/api/main.go, internal/sandboxdir; w3/m761). It still
# creates /home/render, where commands started from w32/019 until then.
# check.sh is the publication gate: every tool above must answer in the
# pushed image, and it must still define no WORKDIR.
FROM node:24.22.2-bookworm-slim@sha256:01d566e8d94d8c619591d78652babfccd3c6992a3dffa9ed5ab39e11cf6c70e9

RUN apt-get update \
  && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
    busybox ca-certificates curl git wget \
  && apt-get clean \
  && rm -rf /var/lib/apt/lists/* /var/cache/apt/archives/*.deb /var/log/apt /var/log/dpkg.log \
  && mkdir -p /opt/busybox/bin \
  && for applet in $(busybox --list); do \
    command -v "$applet" >/dev/null 2>&1 || ln -s /bin/busybox "/opt/busybox/bin/$applet"; \
  done

# Docker (ADR104 D6, w9-routine/m1116): not installed, as Render lists none in
# its default image, but `apt-get install` of either Docker's own packages or
# Debian's works and starts with no option. The diversions make those packages
# put their daemon at dockerd.distrib, beside the wrapper that starts it with
# what gVisor needs and, after a resume, puts Docker's data back first
# (w9-routine/m1196). The wrapper is the agent image's, from the build context
# `docker-wrapper` (lego/agent-image/docker).
COPY --from=docker-wrapper --chmod=0755 dockerd /usr/local/libexec/bex-dockerd
RUN ln -s /usr/local/libexec/bex-dockerd /usr/bin/dockerd \
  && ln -s /usr/local/libexec/bex-dockerd /usr/sbin/dockerd \
  && for dir in /usr/bin /usr/sbin; do \
    dpkg-divert --local --no-rename --divert "$dir/dockerd.distrib" --add "$dir/dockerd"; \
  done

ENV PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:/opt/busybox/bin

# The node image starts `docker-entrypoint.sh node`; a sandbox's template sets
# its own command, and a plain `docker run` opens bash, as the bash image did.
ENTRYPOINT []
CMD ["bash"]
