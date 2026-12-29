#!/usr/bin/env bash
# The part of scripts/native-ready-image.sh that runs in its container: /work
# holds what the copy is made from and gets the image, /state is scratch.
set -euo pipefail

if [ "${1:-}" != inside ]; then
  # As in a build pod, BuildKit runs in a user namespace, where an overlay's
  # marks have the names a build's reads. Root stays root, so files keep their
  # owners.
  exec python3 /work/native_ready.py inside bash "$0" inside
fi

export PATH="/work/buildkit:$PATH" BUILDKIT_HOST=unix:///run/buildkit.sock
mkdir -p /etc/buildkit
printf '[registry."docker.io"]\n  mirrors = ["mirror.gcr.io"]\n' >/etc/buildkit/buildkitd.toml
shapes=()
for file in /work/*.Dockerfile; do
  shapes+=("$(basename "$file" .Dockerfile)")
done

daemon=
start() {
  buildkitd --root "$1" --oci-worker-gc=false --oci-worker-platform "$PLATFORM" --addr "$BUILDKIT_HOST" >"$2" 2>&1 &
  daemon=$!
  for _ in $(seq 100); do
    buildctl debug workers >/dev/null 2>&1 && return
    sleep 0.2
  done
  cat "$2" >&2
  return 1
}
stop() {
  kill "$daemon"
  wait "$daemon" || true
}
# solve <Dockerfile's directory> <log> <buildctl argument...>
solve() {
  local dir="$1" log="$2"
  shift 2
  buildctl build --progress plain --frontend dockerfile.v0 --local dockerfile="$dir" --local context="$dir" "$@" >"$log" 2>&1 && return
  tail -40 "$log" >&2
  return 1
}
dockerfile() {
  mkdir -p "/state/src/$1"
  { cat "/work/$1.Dockerfile" && printf '%s' "${2:-}"; } >"/state/src/$1/Dockerfile"
}

# 1. Run every toolchain, and export its steps as a build exports its cache:
# the same layers, compressed the same way.
start /state/run /state/run.log
for shape in "${shapes[@]}"; do
  dockerfile "$shape"
  solve "/state/src/$shape" "/state/$shape.log" \
    --export-cache "type=local,dest=/state/cache,tag=$shape,mode=max,image-manifest=true,compression=zstd"
  echo "native-ready-image: $shape made"
done
stop
rm -rf /state/run

# 2. A later copy's steps are newer than an earlier one's, and any copy's than
# an App's own.
python3 /work/native_ready.py date /state/cache "$(date -u -d '+100 years' +%Y-%m-%dT%H:%M:%SZ)"

# 3. Load those steps, and nothing they were made from, into an empty state.
mkdir -m 755 /state/copy
start /state/copy /state/copy.log
for shape in "${shapes[@]}"; do
  dockerfile "$shape"
  solve "/state/src/$shape" "/state/$shape.log" \
    --import-cache "type=local,src=/state/cache,tag=$shape" --output type=tar,dest=/dev/null
done
# What a build would write to is no part of a read-only copy.
for type in source.local exec.cachemount source.git.checkout; do
  buildctl prune --filter "type==$type" >/dev/null
done
if buildctl du -v | grep -E '^Mutable:[[:space:]]+true'; then
  echo "native-ready-image: the state holds a mutable record" >&2
  exit 1
fi
stop
rm -rf /state/cache

rm -rf /work/image
python3 /work/native_ready.py pack /state/copy /work/image "$BUILDKIT_IMAGE" "$PLATFORM" /work/toolchains
rm -rf /state/copy

# 4. Start a build's state from the image as the buildkit phase does, and see
# every toolchain served from it: no step runs, nothing is unpacked, and what a
# step removed stays removed.
mkdir -p /state/check /state/build /native-ready /var/lib/buildkit
# tar has no use for the header that says an attribute's value is not text.
python3 /work/native_ready.py cat /work/image |
  tar -xf - -C /state/check --numeric-owner --xattrs --xattrs-include='*' --warning=no-unknown-keyword
mount --bind /state/check /native-ready
mount -o remount,bind,ro /native-ready
# A volume of its own, as in a build pod: BuildKit's snapshots are overlays,
# which cannot sit on the container's own.
mount --bind /state/build /var/lib/buildkit
BEX_BUILDKIT_IMAGE="$BUILDKIT_IMAGE" sh -eu /work/seed
grep -qx 'ready yes' /tmp/bex-ready
start /var/lib/buildkit /state/check.log
buildctl debug workers -v | grep -q 'worker.snapshotter:[[:space:]]*overlayfs'
for shape in "${shapes[@]}"; do
  dockerfile "$shape" $'RUN --network=none [ ! -e /opt/bex-primary-os-release ] && [ -x /usr/local/bin/node ]\n'
  solve "/state/src/$shape" "/state/$shape.log"
  ran="$(grep -E '^#[0-9]+ \[stage-0 +[0-9]+/[0-9]+\] ' "/state/$shape.log" | grep -v '\] FROM ' | sort -u | wc -l)"
  cached="$(grep -cE '^#[0-9]+ CACHED$' "/state/$shape.log")"
  if grep -q ' extracting ' "/state/$shape.log" || [ "$ran" -gt $((cached + 1)) ]; then
    cat "/state/$shape.log" >&2
    echo "native-ready-image: $shape is not whole in the copy ($cached of $((ran - 1)) steps cached)" >&2
    exit 1
  fi
  # The build reads it off the list by this hash, and stores no layer cache.
  if ! { cat "/work/$shape.Dockerfile" && echo 'COPY . .'; } | sha256sum | cut -c1-64 | grep -qxFf - /native-ready/bex-toolchains; then
    echo "native-ready-image: the copy's list does not name $shape" >&2
    exit 1
  fi
  echo "native-ready-image: $shape starts from the copy, $cached steps"
done
stop
umount /native-ready /var/lib/buildkit
chown -R "$OWNER" /work
