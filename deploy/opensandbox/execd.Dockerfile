# OpenSandbox's execd image with bex's exec helper (w22/m790, ADR104 D7), no
# running execd (w22/m957), a bootstrap.sh that reads no environment variable
# (w22/m1088), the program that puts Docker's data back (w9-routine/m1196),
# the wrapper that starts Docker in a customer's own image (w9-routine/169) and
# the public CA certificates for an image without any (w3-routine/310).
#
# Every sandbox pod's execd-installer init container copies execd and
# bootstrap.sh out of `execd_image` into /opt/opensandbox, and with bex's
# server patch (patches/server-execd-installer-bex-exec.py) bex-exec too,
# whatever image the sandbox itself runs. The exec wrapper hands each command
# to /opt/opensandbox/bex-exec when it is there (internal/sandbox
# execDispatch), so a command costs the sandbox about a quarter of the CPU the
# shell wrapper does under gVisor. It also copies files and directories in and
# out, which then needs no program of the image's (w3-routine/312,
# w3-routine/315). The helper stays out of the user's image and out of every
# snapshot of it.
#
# bex-docker-restore comes the same way (ADR104 D6 § Docker's data). Docker's
# volume starts empty after a resume, and the saved image brings its content as
# /.bex/docker.tar.gz. In bex's own images the dockerd wrapper
# (/usr/local/libexec/bex-dockerd) restores it before it starts the daemon. In
# any other image that runs as root nothing of bex's sees dockerd start, so
# bootstrap.sh restores before the entrypoint, and a command waits for it
# (internal/sandboxdir DockerWait). It also gives Docker's bridge its address
# for the wrapper (bridge.go), because an image may have no ip command.
#
# bex-dockerd is the wrapper bex's own images carry as their dockerd
# (lego/agent-image/docker/dockerd). gVisor needs settings that dockerd does not
# have by default, and dockerd refuses one given both as a flag and in
# /etc/docker/daemon.json, so a daemon.json of bex's would break the flags a
# customer passes. In a customer's image bootstrap.sh puts a small dockerd ahead
# of the image's own on the PATH instead, and that one runs the wrapper, which
# adds only what the customer has not set. It is there from the first boot, also
# where Docker is still to be installed (w9-routine/179), so it is in the
# sandbox's snapshots, and it holds no setting: the wrapper reads the version and
# the network each time Docker starts.
#
# bex-ca-roots.crt is Debian's bundle of Mozilla's public CAs, as the builder's
# image has it. In a sandbox from an image with no CA bundle, such as debian or
# ubuntu, the TLS variables would otherwise name a file with the credential
# broker's certificate alone, and pip would refuse every public host
# (internal/sandbox brokerCABootstrapScript). The roots are renewed with the
# builder's digest: bump it, and pin the image that comes of it.
#
# execd itself is replaced by a script that exits at once. OpenSandbox's
# bootstrap.sh starts `$EXECD &` before the user's command, and execd listens
# on TCP 44772 with no socket option, so it took a port Render leaves to the
# user. Nothing bex runs calls it: commands and files go through pods/exec
# (ADR104 § Ports and public URLs, w22/m957 t001). With the script a sandbox
# pod listens on nothing until the user's process does, and the installer and
# bootstrap.sh run unchanged: the script is backgrounded and nothing waits on
# it. A script rather than a binary serves both platforms, and bootstrap.sh
# already needs /bin/sh in the user's image.
#
# bootstrap.sh is bex's own (below). The server starts every sandbox's main
# container as `/opt/opensandbox/bootstrap.sh <entrypoint>` with the create's
# env, and OpenSandbox's script read five of the caller's names before the
# entrypoint ran: BOOTSTRAP_CMD ran in its place (BOOTSTRAP_SHELL chose the
# shell), EXECD named what it started, EXECD_ENVS a file it created, and a
# truthy OPENSANDBOX_EGRESS_MITMPROXY_TRANSPARENT made it wait 30 s for a CA
# file. Render reserves no env name, so bex's script reads none and keeps the
# one duty bex needs: the entrypoint runs as its child and a TERM reaches it
# (a `sleep` as PID 1 would ignore TERM, and every delete or suspend would
# wait out the grace period), after which it exits 0; otherwise it exits with
# the entrypoint's status. It starts no execd and takes no `-c` form: bex
# always passes an entrypoint (internal/sandbox resolveCreate).
#
# Build (CI: sandbox-execd-image.yml, on main, for linux/amd64 and arm64; the
# context is lego/):
#   docker build -f deploy/opensandbox/execd.Dockerfile -t <ref> lego
#
# The upstream image is the one sandbox-cluster.toml pinned before; bump the
# two together, and pin this image's published digest as `execd_image`.

# The helpers are static, standard-library-only binaries: they build from their
# own source and go.mod with no module download, cross-compiled on the build host.
FROM --platform=$BUILDPLATFORM golang:1.26.12@sha256:2c0eaf6743e8e92dbd002be17345b4abe0579a4c76cb393d2bd7cf1c6d23f8bb AS builder
ARG TARGETOS
ARG TARGETARCH
WORKDIR /workspace/backend
COPY backend/go.mod backend/go.sum ./
COPY backend/cmd/bex-exec/ ./cmd/bex-exec/
COPY backend/cmd/bex-docker-restore/ ./cmd/bex-docker-restore/
RUN CGO_ENABLED=0 GOOS="${TARGETOS:-linux}" GOARCH="${TARGETARCH}" GOPROXY=off \
    go build -trimpath -ldflags='-s -w' -o /workspace/ ./cmd/bex-exec ./cmd/bex-docker-restore
RUN printf '%s\n' '#!/bin/sh' '# bex starts no command runner in a sandbox (w22/m957).' 'exit 0' >/workspace/execd

FROM opensandbox/execd:v1.0.16@sha256:af7b55c861926c1304371c4578007fbaa424538219154a6a49a5d636217d2a3a
# execd's working directory, where the installer copies from.
COPY --from=builder --chmod=0755 /workspace/bex-exec /bex-exec
COPY --from=builder --chmod=0755 /workspace/bex-docker-restore /bex-docker-restore
COPY --chmod=0755 agent-image/docker/dockerd /bex-dockerd
COPY --from=builder --chmod=0644 /etc/ssl/certs/ca-certificates.crt /bex-ca-roots.crt
COPY --from=builder --chmod=0755 /workspace/execd /execd
COPY --chmod=0755 <<'EOF' /bootstrap.sh
#!/bin/sh
# bex's sandbox start (w22/m1088, deploy/opensandbox/execd.Dockerfile). No
# environment variable changes what it does, and it sets none, so the
# entrypoint and every command see exactly the env the sandbox was created
# with (PATH finds the entrypoint, as for any command). The entrypoint's pid is
# kept in $1, which no caller's variable can hold, and the trap is in place
# before it starts.
#
# Docker's volume (ADR104 D6): with nothing to put back, root marks it, so that
# the next save takes what Docker writes there. With something to put back, an
# image without bex's dockerd gets it before its entrypoint. Neither starts a
# process in a sandbox that never saved Docker's data.
#
# Docker in a customer's own image (w9-routine/169): its dockerd gets one ahead of
# it on the PATH that starts it with what gVisor needs. An image without Docker
# gets it too, because Docker can be installed later (w9-routine/179) and nothing
# of bex's sees that; until then it says that Docker is not installed. A
# daemon.json of the image's stays as it is, and what it sets is not set again
# (w9-routine/177). An image with a dockerd in that place is left as it is. When
# this fails, Docker starts as the image has it.
if [ "$#" -eq 0 ]; then
	echo "bootstrap.sh: no entrypoint to run" >&2
	exit 64
fi
trap 'kill -TERM "$1" 2>/dev/null; wait "$1" 2>/dev/null; exit 0' TERM
if [ -O / ] && [ -d /var/lib/docker ] &&
	[ -x /opt/opensandbox/bex-dockerd ] && [ ! -e /usr/local/libexec/bex-dockerd ] &&
	[ ! -e /usr/local/sbin/dockerd ] && [ ! -L /usr/local/sbin/dockerd ]; then
	(
		umask 022
		mkdir -p /usr/local/sbin && cd /usr/local/sbin && cat >.dockerd.bex <<'DOCKERD' && chmod 755 .dockerd.bex && mv .dockerd.bex dockerd
#!/bin/sh
# bex: starts this image's own dockerd with the settings it needs in a sandbox.
# Yours, on the command line or in /etc/docker/daemon.json, win over them.
for run in /opt/opensandbox/bex-dockerd /usr/local/bin/dockerd /usr/bin/dockerd /usr/sbin/dockerd; do
	if [ -x "$run" ] && ! [ "$run" -ef "$0" ]; then exec "$run" "$@"; fi
done
echo "dockerd: Docker is not installed" >&2
exit 127
DOCKERD
	) 2>/dev/null
fi
if [ ! -O / ] || [ ! -d /var/lib/docker ] || [ -e /var/lib/docker/.bex-restored ]; then
	"$@" &
elif [ ! -e /.bex/docker.tar.gz ]; then
	{ echo none >/var/lib/docker/.bex-restored; } 2>/dev/null
	"$@" &
elif [ -e /usr/local/libexec/bex-dockerd ]; then
	"$@" &
else
	{ /opt/opensandbox/bex-docker-restore --start; exec "$@"; } &
fi
set -- "$!"
wait "$1"
EOF
