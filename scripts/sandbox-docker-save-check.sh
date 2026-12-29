#!/usr/bin/env bash
# Docker's data through a suspension and a snapshot, end to end (ADR104 D6
# § Docker's data, w9-routine/m1196): the images this checkout builds (the
# OpenSandbox controller, the committer, execd and the default sandbox image) in
# a throwaway kind cluster, with the gVisor the sandbox pool installs and its
# runsc-docker handler's flags. In each kind of sandbox image it fills Docker
# (an image that deletes and replaces files of its base, a stopped container, a
# Postgres volume, files a hostile tenant could make), suspends and resumes
# the sandbox, reads everything back, and looks at what reached the node.
#
#   bash scripts/sandbox-docker-save-check.sh [options]
#     --docker "29 28 27"  the Docker versions to run (default 29)
#     --runsc DIR          a gVisor for this computer's architecture, in place
#                          of the pool's, which is x86_64 only
#     --measure GB         instead of the checks, time a suspension and a resume
#                          of a sandbox with that much incompressible data in a
#                          Docker volume. The node holds it up to four times,
#                          and the registry once
#     --keep DIR           keep the cluster and the registry, described in DIR,
#                          for a later run with the same DIR
#
# Everything it makes is its own: the kind cluster bex-docker-save, the
# container bex-docker-save-zot and images named bex-docker-save/*. It needs
# Docker, kind, helm, kubectl, jq and curl, and about 15 GB of free disk.
set -euo pipefail

versions=29 runsc='' keep='' measure='' failures=1
while [ $# -gt 0 ]; do
  case "$1" in
    --docker) versions="${2:?}"; shift 2 ;;
    --runsc) runsc="${2:?}"; shift 2 ;;
    --measure) measure="${2:?}"; shift 2 ;;
    --keep) keep="${2:?}"; shift 2 ;;
    *) sed -n '2,25p' "$0" >&2; exit 2 ;;
  esac
done

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo_root"
name=bex-docker-save zot=bex-docker-save-zot ns=check-sandbox
pool=infra/clusterapi/overlays/hetzner-caph/sandbox-pool.yaml
dir="${keep:-$(mktemp -d)}"
mkdir -p "$dir"
chmod 755 "$dir"
export KUBECONFIG="$dir/kubeconfig"
. scripts/lib/sandbox-pool-runsc.sh

cleanup() {
  status=$?
  if [ "$status" != 0 ]; then
    kubectl get pods -A -o wide 2>/dev/null || :
    kubectl -n "$ns" get batchsandboxes,sandboxsnapshots -o yaml 2>/dev/null | grep -A12 '^  status:' || :
    kubectl -n opensandbox-snapshot logs -l sandbox.opensandbox.io/sandbox-snapshot-name --tail 60 --prefix 2>/dev/null || :
  fi
  if [ -z "$keep" ]; then
    kind delete cluster --name "$name" >/dev/null 2>&1 || :
    docker rm -f -v "$zot" >/dev/null 2>&1 || :
    rm -rf "$dir"
  else
    echo "kept: kind cluster $name, container $zot, KUBECONFIG=$KUBECONFIG"
  fi
}
trap cleanup EXIT

say() { printf '\n==> %s\n' "$*"; }
fail() { printf 'FAIL %s\n' "$*" >&2; exit 1; }
ok() { printf 'ok   %s\n' "$*"; }
node() { docker exec "$name-control-plane" "$@"; }

say "images"
build() { docker build -q -t "bex-docker-save/$1" "${@:2}" >/dev/null || fail "build $1"; }
build committer -f deploy/opensandbox/image-committer.Dockerfile deploy/opensandbox &
build controller -f deploy/opensandbox/controller.Dockerfile deploy/opensandbox &
build execd -f deploy/opensandbox/execd.Dockerfile lego &
build base --build-context docker-wrapper=lego/agent-image/docker deploy/sandbox-base &
build docker-static --target docker -f lego/agent-image/Dockerfile lego &
for job in $(jobs -p); do wait "$job"; done
loaded=(bex-docker-save/committer bex-docker-save/controller bex-docker-save/execd)
loaded+=(bex-docker-save/base)
for v in $versions; do
  # A customer's default sandbox after `curl https://get.docker.com | sh`.
  build "default:$v" - <<DOCKERFILE &
FROM bex-docker-save/base
RUN curl -fsSL https://get.docker.com | VERSION=$v sh >/dev/null
DOCKERFILE
  # A customer's own image, which has nothing of bex's but what the
  # execd-installer copies.
  build "custom:$v" - <<<"FROM docker:$v-dind" &
  loaded+=("bex-docker-save/default:$v" "bex-docker-save/custom:$v")
done
# The agent image as far as Docker goes: uid 10001 and the docker command that
# starts the daemon.
build agent:pinned - <<'DOCKERFILE' &
FROM bex-docker-save/base
RUN apt-get update -qq && apt-get install -qq -y --no-install-recommends iptables iproute2 procps util-linux >/dev/null \
  && groupadd -g 10001 bex && useradd -m -u 10001 -g 10001 bex && install -d -o 10001 /var/log/bex-agent
COPY --from=bex-docker-save/docker-static /out/ /
USER 10001
DOCKERFILE
for job in $(jobs -p); do wait "$job"; done
loaded+=(bex-docker-save/agent:pinned)

cluster() {
say "a kind cluster with the pool's gVisor"
if [ -z "$runsc" ]; then
  install_pool_runsc "$pool" "$dir"
  runsc="$dir/bin"
fi
{
  echo '[runsc_config]'
  pool_runsc_flags "$pool" runsc-docker | sed -E 's/^--([^=]*)=(.*)$/  \1 = "\2"/'
} >"$dir/runsc-docker.toml"
cat "$dir/runsc-docker.toml"
cat >"$dir/kind.yaml" <<KIND
kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
nodes:
  - role: control-plane
    extraMounts:
      - { hostPath: "$runsc", containerPath: /opt/gvisor, readOnly: true }
      - { hostPath: "$dir/runsc-docker.toml", containerPath: /etc/containerd/runsc-docker.toml, readOnly: true }
containerdConfigPatches:
  # kind drops the layers it has unpacked; the pool keeps containerd's default,
  # and the next save of a resumed sandbox needs them. The registry's directory
  # is the pool's too.
  - |
    [plugins."io.containerd.grpc.v1.cri".containerd]
      discard_unpacked_layers = false
    [plugins."io.containerd.grpc.v1.cri".registry]
      config_path = "/etc/containerd/certs.d"
    [plugins."io.containerd.cri.v1.runtime".containerd.runtimes.runsc-docker]
      runtime_type = "io.containerd.runsc.v1"
      [plugins."io.containerd.cri.v1.runtime".containerd.runtimes.runsc-docker.options]
        TypeUrl = "io.containerd.runsc.v1.options"
        ConfigPath = "/etc/containerd/runsc-docker.toml"
KIND
kind create cluster --name "$name" --image "${KIND_NODE_IMAGE:-kindest/node:v1.35.0}" --config "$dir/kind.yaml" --wait 120s
node sh -c 'cp -a /opt/gvisor/. /usr/local/bin/ && runsc --version'

say "a registry that asks for a password, as production's"
password="$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')"
committer_password="$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')"
for user in "bex-builder $password" "bex-sandbox-committer $committer_password"; do
  docker run --rm --entrypoint htpasswd httpd:2.4-alpine -nbB "${user% *}" "${user#* }" | sed '/^$/d'
done >"$dir/htpasswd"
# The commit Jobs push as production's do: the operator's committer, which acts
# on snapshots/** only (lego/operator/internal/registry/sandbox_meter_creds.go).
cat >"$dir/zot.json" <<'ZOT'
{"distSpecVersion": "1.1.0",
 "storage": {"rootDirectory": "/var/lib/registry", "dedupe": true, "gc": true, "gcDelay": "3h", "gcInterval": "3h"},
 "http": {"address": "0.0.0.0", "port": "5000", "compat": ["docker2s2"], "readTimeout": "10m", "writeTimeout": "10m",
          "auth": {"htpasswd": {"path": "/etc/zot/htpasswd"}},
          "accessControl": {"repositories": {"**": {"defaultPolicy": []},
                                             "snapshots/**": {"policies": [{"users": ["bex-sandbox-committer"], "actions": ["read", "create", "update", "delete"]}]}},
                            "adminPolicy": {"users": ["bex-builder"], "actions": ["read", "create", "update", "delete"]}}},
 "log": {"level": "warn"}}
ZOT
docker run -d --name "$zot" --network kind -p 127.0.0.1::5000 -v "$dir/zot.json:/etc/zot/config.json:ro" -v "$dir/htpasswd:/etc/zot/htpasswd:ro" \
  -v /var/lib/registry "$(sed -n 's/^FROM \([^ ]*zot[^ ]*\).*/\1/p' deploy/zot/Dockerfile)" serve /etc/zot/config.json >/dev/null
curl -fsS --retry 30 --retry-all-errors --retry-delay 1 -o /dev/null -u "bex-builder:$password" "http://$(docker port "$zot" 5000)/v2/" 2>/dev/null
echo "$password" >"$dir/password"
node sh -c "mkdir -p /etc/containerd/certs.d/$zot:5000 && printf 'server = \"http://$zot:5000\"\n[host.\"http://$zot:5000\"]\n' >/etc/containerd/certs.d/$zot:5000/hosts.toml"

kubectl create namespace "$ns"
kubectl create namespace opensandbox-system
kubectl apply -f - <<YAML
apiVersion: node.k8s.io/v1
kind: RuntimeClass
metadata: { name: gvisor-docker }
handler: runsc-docker
YAML
# The role a workspace's sandbox namespace gives the controller, bound as
# bex-api binds it (internal/store/namespaces.go).
kubectl apply -f deploy/gitops/base/tenant-namespace-clusterroles.yaml >/dev/null
kubectl -n "$ns" create rolebinding bex-tenant-sandbox-controller --clusterrole=bex-tenant-sandbox-controller \
  --serviceaccount=opensandbox-system:opensandbox-controller-manager
helm template opensandbox deploy/gitops/charts/opensandbox-controller --namespace opensandbox-system \
  --set controller.image.repository=docker.io/bex-docker-save/controller,controller.image.tag=latest,controller.leaderElection.enabled=false \
  --set controller.snapshot.imageCommitterImage=docker.io/bex-docker-save/committer:latest,controller.snapshot.jobNamespace=opensandbox-snapshot \
  --set "controller.snapshot.registry=$zot:5000/snapshots,controller.snapshot.registryInsecure=true,controller.snapshot.freezeFirstPause=true" \
  --set controller.snapshot.snapshotPushSecret=bex-snapshot-push,controller.snapshot.resumePullSecret=bex-snapshot-pull,controller.snapshot.commitJobTimeout=20m \
  | kubectl apply --server-side -f - >/dev/null
kubectl -n opensandbox-snapshot create secret docker-registry bex-snapshot-push --docker-server="$zot:5000" \
  --docker-username=bex-sandbox-committer --docker-password="$committer_password" >/dev/null
kubectl -n "$ns" create secret docker-registry bex-snapshot-pull --docker-server="$zot:5000" \
  --docker-username=bex-builder --docker-password="$password" >/dev/null
}
if [ ! -e "$dir/ready" ]; then cluster; touch "$dir/ready"; fi
kind load docker-image --name "$name" "${loaded[@]}" >"$dir/load.log" 2>&1 || { cat "$dir/load.log" >&2; fail "kind load"; }
kubectl -n opensandbox-system rollout restart deployment >/dev/null
kubectl -n opensandbox-system rollout status deployment --timeout 120s
password="$(cat "$dir/password")"
find_registry() {
  registry="http://$(docker port "$zot" 5000)"
  curl -fsS --retry 30 --retry-all-errors --retry-delay 1 -o /dev/null -u "bex-builder:$password" "$registry/v2/" 2>/dev/null
}
find_registry
zot_get() { curl -fsS -u "bex-builder:$password" "$@"; }

# --- a sandbox, as the OpenSandbox server makes one ---------------------------

# sandbox NAME IMAGE [no-mark]
sandbox() {
  local mark='bex.co/docker-data: save'
  [ "${3:-}" != no-mark ] || mark='bex.co/other: "1"'
  kubectl apply -f - >/dev/null <<YAML
apiVersion: sandbox.opensandbox.io/v1alpha1
kind: BatchSandbox
metadata: { name: $1, namespace: $ns }
spec:
  replicas: 1
  template:
    metadata:
      labels: { app.bex.co/regime: sandbox }
      annotations: { $mark }
    spec:
      runtimeClassName: gvisor-docker
      automountServiceAccountToken: false
      restartPolicy: Never
      terminationGracePeriodSeconds: 5
      imagePullSecrets: [{ name: bex-snapshot-pull }]
      initContainers:
        - name: execd-installer
          image: docker.io/bex-docker-save/execd:latest
          imagePullPolicy: IfNotPresent
          command: [/bin/sh, -c]
          args: ["cp ./bootstrap.sh ./bex-exec ./bex-docker-restore ./bex-dockerd /opt/opensandbox/ && chmod +x /opt/opensandbox/*"]
          volumeMounts: [{ name: opensandbox-bin, mountPath: /opt/opensandbox }]
      containers:
        - name: sandbox
          image: $2
          imagePullPolicy: IfNotPresent
          workingDir: /
          command: [/opt/opensandbox/bootstrap.sh, /bin/sh, -c, "exec sleep 2147483647"]
          securityContext: { capabilities: { add: [SYS_ADMIN, NET_ADMIN] } }
          resources: { limits: { ephemeral-storage: 40Gi } }
          volumeMounts:
            - { name: opensandbox-bin, mountPath: /opt/opensandbox }
            - { name: bex-docker-data, mountPath: /var/lib/docker }
      volumes:
        - { name: opensandbox-bin, emptyDir: {} }
        - { name: bex-docker-data, emptyDir: {} }
YAML
  running "$1"
}

running() {
  for _ in $(seq 600); do
    pod="$(kubectl -n "$ns" get pods -o json | jq -r --arg name "$1" \
      '.items[] | select(.metadata.ownerReferences[0].name == $name and .metadata.deletionTimestamp == null and .status.containerStatuses[0].state.running) | .metadata.name')"
    [ -z "$pod" ] || return 0
    sleep 0.5
  done
  fail "$1 did not start"
}

# docker_wait is what bex-api puts before a command (internal/sandboxdir).
docker_wait="$(sed -n '/^const DockerWait = `/,/^`/p' lego/backend/internal/sandboxdir/sandboxdir.go | sed -e 's/^const DockerWait = `//' -e '/^`$/d')"
[ -n "$docker_wait" ] || fail "no DockerWait in internal/sandboxdir"
run() { # run NAME SCRIPT: a command of the sandbox's
  local pod
  running "$1"
  kubectl -n "$ns" exec "$pod" -c sandbox -- /bin/sh -c "$docker_wait
$2"
}

start_docker='if [ "$(id -u)" = 0 ]; then setsid dockerd >/tmp/dockerd.log 2>&1 </dev/null & fi
i=0; until docker info >/dev/null 2>/tmp/info.err; do i=$((i + 1)); [ $i -lt 120 ] || { cat /tmp/info.err /tmp/dockerd.log >&2; exit 1; }; sleep 0.5; done'
in_docker() { run "$1" "set -eu
$start_docker
$2"; }

tag_of() { # the newest suspension's image tag of sandbox $1, "" for none
  zot_get "$registry/v2/snapshots/$ns/$1-sandbox/tags/list" 2>/dev/null | jq -r '[.tags[]? | select(test("^snap-gen"))] | sort_by(sub("snap-gen"; "") | tonumber) | last // ""'
}

suspend() {
  local before started
  before="$(tag_of "$1" || :)"
  started=$(date +%s)
  kubectl -n "$ns" patch batchsandbox "$1" --type merge -p '{"spec":{"pause":true}}' >/dev/null
  for _ in $(seq 1200); do
    tag="$(tag_of "$1" || :)"
    if [ -n "$tag" ] && [ "$tag" != "$before" ] && [ -z "$(kubectl -n "$ns" get pods -o name)" ]; then
      echo "     suspended in $(($(date +%s) - started)) s: $tag"
      return 0
    fi
    sleep 1
  done
  fail "$1 was not suspended"
}

resume() { # the sandbox $1, last suspended as $tag
  local started image
  started=$(date +%s)
  kubectl -n "$ns" patch batchsandbox "$1" --type merge -p '{"spec":{"pause":false}}' >/dev/null
  running "$1"
  image="$(kubectl -n "$ns" get pod "$pod" -o jsonpath='{.spec.containers[0].image}')"
  [[ "$image" =~ /$1-sandbox:$tag@sha256:[0-9a-f]{64}$ ]] || fail "$1 resumed from $image, which does not pin what $tag was"
  echo "     resumed in $(($(date +%s) - started)) s"
}

# overwrite NAME TAG: writes another image, one that cannot start, under a tag of
# sandbox $1.
overwrite() {
  local manifest type='application/vnd.docker.distribution.manifest.v2+json'
  manifest="$registry/v2/snapshots/$ns/$1-sandbox/manifests/$2"
  zot_get -H "Accept: $type" "$manifest" | jq -c '.layers |= .[:-1]' |
    zot_get -o /dev/null -X PUT -H "Content-Type: $type" --data-binary @- "$manifest"
}

# refused NAME [stop|pause]: a save that fails leaves the same sandbox running
# and its saved images as they were. The Job gets one attempt. `stop` takes the
# registry away meanwhile, and `pause` keeps it from answering, so that the save
# is still under way when its Job's time, 10 s here, is up.
refused() {
  local pod tags job deadline=''
  running "$1"
  tags="$(zot_get "$registry/v2/snapshots/$ns/$1-sandbox/tags/list" 2>/dev/null || :)"
  # An earlier failed save's Jobs stay for five minutes.
  kubectl -n opensandbox-snapshot delete jobs -l "sandbox.opensandbox.io/sandbox-snapshot-name=$1-pause" >/dev/null
  case "${2:-}" in
    stop) docker stop -t 1 "$zot" >/dev/null ;;
    pause) docker pause "$zot" >/dev/null; deadline=',"activeDeadlineSeconds":10' ;;
  esac
  kubectl -n "$ns" patch batchsandbox "$1" --type merge -p '{"spec":{"pause":true}}' >/dev/null
  for _ in $(seq 300); do
    job="$(kubectl -n opensandbox-snapshot get jobs -o name | grep "/$1-pause-commit-" || :)"
    [ -z "$job" ] || break
    sleep 0.2
  done
  kubectl -n opensandbox-snapshot patch "$job" --type merge -p "{\"spec\":{\"backoffLimit\":0$deadline}}" >/dev/null
  for _ in $(seq 300); do
    [ "$(kubectl -n "$ns" get sandboxsnapshot "$1-pause" -o jsonpath='{.status.phase}')" != Failed ] || break
    sleep 1
  done
  case "${2:-}" in
    stop) docker start "$zot" >/dev/null; find_registry ;;
    pause) docker unpause "$zot" >/dev/null ;;
  esac
  kubectl -n "$ns" get sandboxsnapshot "$1-pause" -o jsonpath='{.status.phase}: {.status.conditions[*].message}{"\n"}' | cut -c1-300
  kubectl -n "$ns" patch batchsandbox "$1" --type merge -p '{"spec":{"pause":false}}' >/dev/null
  [ "$(kubectl -n "$ns" exec "$pod" -c sandbox -- docker inspect -f '{{.State.Running}}' db)" = true ] || fail "the sandbox does not run on"
  [ "$(zot_get "$registry/v2/snapshots/$ns/$1-sandbox/tags/list" 2>/dev/null || :)" = "$tags" ] || fail "the saved images changed"
}

# layers REPOSITORY TAG: the digests of the layers of Docker's data, each an
# uncompressed tar of exactly /.bex and /.bex/docker.tar.gz.
layers() {
  local digest digests listing
  digests="$(zot_get -H 'Accept: application/vnd.docker.distribution.manifest.v2+json, application/vnd.oci.image.manifest.v1+json' \
    "$registry/v2/$1/manifests/$2" | jq -er '[.layers[] | select(.mediaType | test("tar$")) | .digest] | join(" ")')" || fail "the manifest of $2 cannot be read"
  for digest in $digests; do
    listing="$(zot_get "$registry/v2/$1/blobs/$digest" | tar -tvf - | awk '{ print $1, $NF }' | tr '\n' ' ')"
    [ "$listing" = "drwx------ .bex/ -rw------- .bex/docker.tar.gz " ] || fail "a layer of $2 holds $listing"
    echo "$digest"
  done
}
# no_layer NAME TAG WHY. A `fail` in a substitution ends only its subshell.
no_layer() {
  local found
  found="$(layers "snapshots/$ns/$1-sandbox" "$2")" || exit 1
  [ -z "$found" ] || fail "$3"
}
one_layer() { [ "$(layers "snapshots/$ns/$1-sandbox" "$2" | wc -l | tr -d ' ')" = 1 ] || fail "$1 $2 has not one layer of Docker's data"; }

# --- what the sandboxes do ----------------------------------------------------

# shellcheck disable=SC2016
fill='
mkdir -p /tmp/app && cd /tmp/app
cat >Dockerfile <<END
FROM alpine:3.23
RUN mkdir /d && echo old >/d/old && echo gone >/gone && echo kept >/kept
RUN rm -rf /d /gone && mkdir /d && echo new >/d/new
END
docker build -q -t app . >/dev/null
docker run --name stopped app sh -c "rm -rf /d /kept && mkdir /d && echo mine >/d/mine"
docker volume create facts >/dev/null
docker pull -q postgres:17-alpine >/dev/null
docker run -d --name db -e POSTGRES_PASSWORD=x -v facts:/var/lib/postgresql/data -p 5432:5432 postgres:17-alpine >/dev/null
sql() { docker exec db psql -U postgres -tAc "$1"; }
i=0; until sql "select 1" >/dev/null 2>&1; do i=$((i + 1)); [ $i -lt 120 ] || { docker logs db >&2; exit 1; }; sleep 0.5; done; sleep 2
until sql "select 1" >/dev/null 2>&1; do sleep 0.5; done
sql "create table facts (id int primary key, fact text)" >/dev/null
sql "insert into facts select n, md5(n::text) from generate_series(1, 100000) n" >/dev/null
docker images --no-trunc --format "{{.Repository}} {{.ID}}" | sort >"$HOME/images"'
# shellcheck disable=SC2016
check='
images="$(cat "$HOME/images")"
[ "$(docker images --no-trunc --format "{{.Repository}} {{.ID}}" | sort)" = "$images" ] || { docker images >&2; echo "the images are not those of before: $images" >&2; exit 1; }
[ "$(docker run --rm app sh -c "ls /d /kept; ls /gone 2>/dev/null || :" | tr "\n" " ")" = "/kept  /d: new " ] || { docker run --rm app ls -lR /d / >&2; echo "the image has other files" >&2; exit 1; }
[ "$(docker export stopped | tar -t | grep -E "^(d/|kept|gone)" | sort | tr "\n" " ")" = "d/ d/mine " ] || { docker export stopped | tar -t | grep -E "^(d/|kept|gone)" >&2; echo "the stopped container has other files" >&2; exit 1; }
docker start db >/dev/null
sql() { docker exec db psql -U postgres -tAc "$1"; }
i=0; until sql "select 1" >/dev/null 2>&1; do i=$((i + 1)); [ $i -lt 120 ] || { docker logs db >&2; exit 1; }; sleep 0.5; done
[ "$(sql "select count(*), count(*) filter (where fact = md5(id::text)) from facts")" = "100000|100000" ] || { echo "rows are missing" >&2; exit 1; }'

# round KIND: a sandbox of the image KIND through three suspensions.
round() {
  local kind="$1" first
  box="${kind/:/-}-$RANDOM"
  say "$kind"
  sandbox "$box" "docker.io/bex-docker-save/$kind"
  in_docker "$box" "$fill"
  suspend "$box"
  one_layer "$box" "$tag"
  resume "$box"
  in_docker "$box" "$check"
  ok "everything is back after a suspension"

  # A sandbox that does not start Docker keeps the copy it has: bex's own images
  # restore when Docker starts, and others with the sandbox.
  suspend "$box"
  first="$(layers "snapshots/$ns/$box-sandbox" "$tag")"
  resume "$box"
  run "$box" true
  suspend "$box"
  one_layer "$box" "$tag"
  if [ "${kind%%:*}" != custom ] && [ "$(layers "snapshots/$ns/$box-sandbox" "$tag")" != "$first" ]; then
    fail "a save without a restore replaced Docker's data"
  fi
  resume "$box"
  in_docker "$box" "$check"
  ok "everything is back after three"
}
delete() { kubectl -n "$ns" delete batchsandbox "$1" --wait >/dev/null; }

# What root in a sandbox can leave on the volume. Devices, pipes and sockets are
# not kept.
# shellcheck disable=SC2016
hostile='
mkdir /var/lib/docker/volumes/odd && cd /var/lib/docker/volumes/odd
ln -s /etc/shadow shadow; ln -s ../../../../../../.. up; ln -s /nowhere nowhere
cp /bin/sh setuid; chmod 4755 setuid; echo owned >owned; chown 1234:5678 owned; chmod 0 owned
name="$(printf "a\nb\\ \033")"; echo odd >"$name"; echo odd >"$(printf "%0255d" 0)"; echo odd >-rf; echo odd >.wh..wh..opq
truncate -s 3G sparse; echo end >>sparse
echo one >one; ln one two; touch -d @1.5 one; mkdir sticky; chmod 7777 sticky
mkfifo pipe; mknod null c 1 3 2>/dev/null || :'
# shellcheck disable=SC2016
listing='cd /var/lib/docker/volumes/odd && {
find . ! -type p ! -type c -printf "%P %y %m %U %G %s %n %l %T@\0" | sort -z | tr "\0" "\n"
find . -type f -size -1G -print0 | sort -z | xargs -0 sha256sum; tail -c 4 sparse; }'

if [ -n "$measure" ]; then
  say "$measure GB"
  box="measure-$RANDOM"
  sandbox "$box" "docker.io/bex-docker-save/default:${versions%% *}"
  # shellcheck disable=SC2016
  in_docker "$box" "docker volume create big >/dev/null; cd /var/lib/docker/volumes/big/_data
i=0; while [ \$i -lt $measure ]; do head -c 1000000000 /dev/urandom >\$i; i=\$((i + 1)); done; sync; sha256sum * >/root/sums"
  {
    until kubectl -n opensandbox-snapshot logs -f -l "batch.kubernetes.io/job-name" --tail=-1 2>/dev/null | grep -E 'Archived|Freeze|pushed|SNAPSHOT_DIGEST|WARNING|ERROR'; do sleep 1; done
  } &
  suspend "$box"
  wait
  layers "snapshots/$ns/$box-sandbox" "$tag" >/dev/null
  resume "$box"
  started=$(date +%s)
  run "$box" /opt/opensandbox/bex-docker-restore
  echo "     put back in $(($(date +%s) - started)) s"
  run "$box" 'cd /var/lib/docker/volumes/big/_data && sha256sum -c --quiet /root/sums'
  delete "$box"
  exit 0
fi

for v in $versions; do
  round "default:$v"
  if [ -n "$failures" ]; then
    failures=''
    # A save that fails, in the sandbox above, which has a good one.
    before="$(run "$box" "$hostile
$listing")"
    deep=/var/lib/docker/volumes/deep
    # shellcheck disable=SC2016
    run "$box" "d=$deep; for i in \$(seq 300); do d=\$d/d; done; mkdir -p \$d"
    refused "$box"
    ok "a save whose archive fails"
    run "$box" "rm -rf $deep"
    refused "$box" stop
    ok "a save the registry does not take"
    refused "$box" pause
    ok "a save that is out of time"

    suspend "$box"
    one_layer "$box" "$tag"
    resume "$box"
    in_docker "$box" "$check"
    [ "$(run "$box" "$listing")" = "$before" ] || fail "files changed: $(diff <(echo "$before") <(run "$box" "$listing"))"
    ok "every name, mode, owner, time and link is back"
    # On the node the image holds the archive, and none of what is in it.
    found="$(node sh -c 'cd /var/lib/containerd/io.containerd.snapshotter.v1.overlayfs/snapshots && find . -path "*/.bex*" -printf "%f %m %U:%G\n" | sort -u' | tr '\n' ',')"
    [ "$found" = ".bex 700 0:0,docker.tar.gz 600 0:0," ] || fail "the node has $found"
    ok "the node holds nothing but the archive"

    # A snapshot, while the sandbox runs on, and a new sandbox from it.
    kubectl apply -f - >/dev/null <<YAML
apiVersion: sandbox.opensandbox.io/v1alpha1
kind: SandboxSnapshot
metadata: { name: $box-copy, namespace: $ns }
spec: { sandboxName: $box }
YAML
    kubectl -n "$ns" wait sandboxsnapshot "$box-copy" --for=jsonpath='{.status.phase}'=Succeed --timeout 300s >/dev/null
    image="$(kubectl -n "$ns" get sandboxsnapshot "$box-copy" -o jsonpath='{.status.containers[0].imageUri}')"
    run "$box" 'docker volume create later >/dev/null'
    sandbox "$box-copy" "$image"
    in_docker "$box-copy" "$check
docker volume inspect facts >/dev/null; ! docker volume inspect later >/dev/null 2>&1"
    delete "$box-copy"
    ok "a sandbox made from a snapshot has the data of that time"

    # Emptied by hand, it stays empty, and the next save drops the old copy.
    run "$box" 'pkill -x dockerd.distrib; while pgrep -x dockerd.distrib >/dev/null; do sleep 0.2; done
umount -l /var/lib/docker/* 2>/dev/null; find /var/lib/docker -mindepth 1 -delete && /opt/opensandbox/bex-docker-restore'
    suspend "$box"
    no_layer "$box" "$tag" "the emptied volume's old copy is still saved"
    ok "an emptied volume is saved empty"
  fi
  delete "$box"
  round "custom:$v"
  delete "$box"
done
round agent:pinned
delete "$box"

say "sandboxes without Docker's data"
sandbox plain docker.io/bex-docker-save/base:latest
run plain 'echo kept >/root/kept'
suspend plain
no_layer plain "$tag" "a sandbox without Docker has a layer of its data"
overwrite plain "$tag"
resume plain
[ "$(run plain 'cat /root/kept')" = kept ] || fail "the sandbox lost a file"
delete plain
ok "a sandbox without Docker is saved as ever, and resumes from its own image whatever the tag names"
sandbox unmarked "docker.io/bex-docker-save/default:${versions%% *}" no-mark
in_docker unmarked 'docker volume create facts >/dev/null'
suspend unmarked
no_layer unmarked "$tag" "a sandbox without the mark has a layer of Docker's data"
delete unmarked
ok "a sandbox without the mark is saved as before"
say "all checks passed"
