#!/usr/bin/env bash
# Make the native builds' ready copy (docs/ADR060 D3 amendment (w33/m984)): an
# image whose one layer is a BuildKit state that has already solved the
# toolchain of the services bex builds most, for the build nodes to hold. It
# solves them as main's operator asks for them and as every operator that
# production may run before the next copy does (native_ready.py operators), so
# that a moved pin and the deploy that brings its operator each find them there.
#
#   scripts/native-ready-image.sh files <directory>  what it is made from, and its key
#   scripts/native-ready-image.sh make <directory>   the same, then the image, as
#                                                    <directory>/image (an OCI layout)
#
# native-ready-image.yml runs it, publishes the image and moves its pin. It
# needs Go and Docker, and about 25 GB of Docker's disk while it runs.
# BEX_READY_PLATFORM is what the image is for (default linux/amd64, what
# production's build nodes run).
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
platform="${BEX_READY_PLATFORM:-linux/amd64}"
usage() {
  sed -n '2,/^set /{/^set /d;s/^# \{0,1\}//;p;}' "${BASH_SOURCE[0]}" >&2
  exit 2
}
[ $# -eq 2 ] || usage
case $1 in files | make) ;; *) usage ;; esac
mkdir -p "$2"
out="$(cd "$2" && pwd)"

sources="$(mktemp -d)"
trap 'rm -rf "$sources"' EXIT
# operator <its commit> <its module>: write what a copy for it is made from. The
# module alone, as its image is built: go.work can ask for a newer Go than it.
directories=()
operator() {
  (cd "$2" && GOWORK=off go run ./cmd/native-ready "$sources/files/$1")
  directories+=("$sources/files/$1")
}
commits="$(python3 "$root/scripts/lib/native_ready.py" operators "$root")"
for commit in $commits; do
  mkdir -p "$sources/$commit"
  git -C "$root" archive "$commit" lego/operator lego/types | tar -xf - -C "$sources/$commit"
  operator "$commit" "$sources/$commit/lego/operator"
done
operator "$(git -C "$root" rev-parse --short=12 HEAD)" "$root/lego/operator"
python3 "$root/scripts/lib/native_ready.py" merge "$out" "${directories[@]}"
echo "native-ready-image: $(wc -l <"$out/toolchains") toolchains, key $(cat "$out/key"), for $(sed -n 's/^operator //p' "$out/holds" | paste -sd ' ' -)"
[ "$1" = make ] || exit 0
rm -rf "$sources"

# pull <image>: pull it and print the name it now has here. Docker Hub's pulls
# stall on hosted runners (deploy.yml), so each try has a limit, and Google's
# mirror serves the same bytes for a digest.
pull() {
  local ref mirror="$1"
  case $1 in */*) ;; *) mirror="library/$1" ;; esac
  for ref in "$1" "mirror.gcr.io/$mirror"; do
    if timeout 900 bash "$root/scripts/lib/docker-pull.sh" "$ref"; then
      echo "$ref"
      return
    fi
  done
  return 1
}
buildkit_image="$(cat "$out/buildkit-image")"
buildkit="$(pull "$buildkit_image")"
tools="$(pull "$(cat "$out/tools-image")")"

run="native-ready-$$"
cleanup() {
  docker rm -f "$run" "$run-buildkit" >/dev/null 2>&1 || true
  docker volume rm -f "$run" >/dev/null 2>&1 || true
}
trap cleanup EXIT
mkdir -p "$out/buildkit"
docker create --name "$run-buildkit" "$buildkit" >/dev/null
docker cp -q "$run-buildkit:/usr/bin/." "$out/buildkit"
# BuildKit's own programs are static; the image's others need its libraries.
find "$out/buildkit" -mindepth 1 ! -name 'build*' -delete
cp "$root/scripts/lib/native_ready.py" "$root/scripts/lib/native-ready-inside.sh" "$out/"

# Privileged, for the user namespace BuildKit runs in there (as in a build
# pod) and its mounts. What it runs is bex's own toolchain steps.
docker run --name "$run" --privileged -v "$run:/state" -v "$out:/work" \
  -e PLATFORM="$platform" -e BUILDKIT_IMAGE="$buildkit_image" -e OWNER="$(id -u):$(id -g)" \
  "$tools" bash /work/native-ready-inside.sh
echo "native-ready-image: $out/image"
