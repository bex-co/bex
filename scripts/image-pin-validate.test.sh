#!/usr/bin/env bash
# Red/green self-test for scripts/image-pin-validate.sh (w7/m85 t005).
#
# A pinning guard whose RED case was never exercised is decoration: it passes
# every run, including the run where someone reintroduced `node:22-alpine`. So
# every check below asserts BOTH directions on a fixture tree — the same
# discipline that has kept 42 SHA-pinned GitHub Actions pinned since w7/m65.
#
# Hermetic: fixtures are built in a temp dir and the guard is pointed at them
# with IMAGE_PIN_TREE. The canonical tree is checked by the guard itself in CI,
# not here.
set -euo pipefail
cd "$(dirname "$0")/.."

guard="$PWD/scripts/image-pin-validate.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

failures=0
DIGEST="sha256:$(printf 'a%.0s' {1..64})"

# run <tree> — the guard against a fixture tree, output captured, rc returned.
run() {
  local out rc=0
  out="$(IMAGE_PIN_TREE="$1" bash "$guard" 2>&1)" || rc=$?
  printf '%s' "$out"
  return "$rc"
}

expect_green() {
  local name="$1" tree="$2" out rc=0
  out="$(run "$tree")" || rc=$?
  if [ "$rc" -ne 0 ]; then
    echo "FAIL [$name]: pinned tree must pass, got rc=$rc:" >&2
    printf '%s\n' "$out" >&2
    failures=$((failures + 1))
  fi
}

# expect_red <name> <tree> <substring the failure must name>
expect_red() {
  local name="$1" tree="$2" needle="$3" out rc=0
  out="$(run "$tree")" || rc=$?
  if [ "$rc" -eq 0 ]; then
    echo "FAIL [$name]: unpinned tree passed the guard — the guard is not fail-closed" >&2
    failures=$((failures + 1))
    return
  fi
  if [[ "$out" != *"$needle"* ]]; then
    echo "FAIL [$name]: failure did not name '$needle':" >&2
    printf '%s\n' "$out" >&2
    failures=$((failures + 1))
  fi
}

# --- fixture -----------------------------------------------------------------
# One tree carrying all six syntaxes, every reference pinned. Each red case
# below copies it and de-pins exactly one line, so a failure is attributable.
green="$tmp/green"
mkdir -p "$green/.github/workflows" "$green/svc" "$green/scripts/ops"

cat >"$green/Dockerfile" <<EOF
FROM node:22-alpine@$DIGEST AS builder
RUN true
FROM --platform=\$BUILDPLATFORM golang:1.25@$DIGEST AS cross
RUN true
FROM node:22-alpine@$DIGEST
COPY --from=builder /app /app
COPY --from=cross /bin /bin
EOF

cat >"$green/svc/images.go" <<EOF
package svc

const defaultRuntimeImage = "valkey/valkey:8-alpine@$DIGEST"

const holderImage = "registry.example/pause:3.10.2@$DIGEST"

// A host and port are no image.
const registryHost = "registry.example:5000"

var versionImages = map[string]string{
	"7": "valkey/valkey:7-alpine@$DIGEST",
}

// A doc comment may quote a counter-example like "nginx:latest" without it
// becoming a reference the guard has to accept or reject.
func image() string { return defaultRuntimeImage }
EOF

cat >"$green/svc/deployment.yaml" <<EOF
apiVersion: apps/v1
kind: Deployment
spec:
  template:
    spec:
      containers:
        - name: app
          image: ghcr.io/example/app:v1.2.3@$DIGEST
          imagePullPolicy: Always
EOF

cat >"$green/.github/workflows/test.yml" <<EOF
jobs:
  test:
    services:
      postgres:
        image: postgres:17@$DIGEST
    steps:
      - name: start openfga
        run: |
          docker run -d --name openfga \\
            -p 8080:8080 \\
            openfga/openfga:latest@$DIGEST run
          docker run -d -u 1000:1000 -p 127.0.0.1::5000 -p 5353:53/udp registry:3@$DIGEST >/dev/null
EOF

cat >"$green/scripts/ops/restore-fixture.sh" <<EOF
#!/usr/bin/env bash
SNAPSHOT="latest"
IMAGE="registry.example/recovery:1.0@$DIGEST"
HELPER_IMAGE=registry.example/helper:2.0@$DIGEST # a second default
EOF

cat >"$green/scripts/ops/verify-fixture.sh" <<EOF
#!/usr/bin/env bash
# PROBE_IMAGE=registry.example/a-comment:1 is no reference.
PROBE_IMAGE="\${PROBE_IMAGE:-registry.example/probe:1.0@$DIGEST}"
python_image='registry.example/python:3@$DIGEST'
kubectl run a --image="\$PROBE_IMAGE" --overrides='{"spec":{"containers":[{"name":"a","image":"'"\$python_image"'"}]}}'
kubectl run b --image registry.example/flag:1.0@$DIGEST --overrides='{"spec":{"containers":[{"image":"registry.example/json:1.0@$DIGEST","name":"b"}]}}'
kubectl apply -f - <<YAML
spec:
  containers:
    - image: registry.example/inline:1.0@$DIGEST
    - {name: c, image: registry.example/flow:1.0@$DIGEST}
    - image: \${python_image}
YAML
EOF
cp "$green/scripts/ops/verify-fixture.sh" "$green/scripts/ops/verify-fixture.test.sh"
echo 'IMAGE=registry.example/in-a-test:1' >>"$green/scripts/ops/verify-fixture.test.sh"

expect_green "pinned tree" "$green"

# --- red: one syntax at a time ----------------------------------------------
# depin <name> <file> <literal-to-remove> <replacement> — copy the green tree to
# $tmp/red-<name> and de-pin exactly one line of it. A fixture whose target line
# has moved aborts the suite: a red case that silently edits nothing would
# "prove" the guard red while testing the untouched green tree.
depin() {
  local name="$1" file="$2" from="$3" to="$4" tree="$tmp/red-$1"
  rm -rf "$tree"
  cp -R "$green" "$tree"
  if ! grep -qF -- "$from" "$tree/$file"; then
    echo "FAIL [$name]: fixture no longer contains '$from'" >&2
    exit 1
  fi
  FROM_LITERAL="$from" TO_LITERAL="$to" perl -pi \
    -e 'BEGIN { $f = $ENV{FROM_LITERAL}; $t = $ENV{TO_LITERAL} } s/\Q$f\E/$t/' "$tree/$file"
}

depin dockerfile Dockerfile "node:22-alpine@$DIGEST AS builder" "node:22-alpine AS builder"
expect_red "Dockerfile FROM floating tag" "$tmp/red-dockerfile" "node:22-alpine"

# A --platform flag names a platform of the image after it, not an image.
depin crossdockerfile Dockerfile "golang:1.25@$DIGEST AS cross" "golang:1.25 AS cross"
expect_red "Dockerfile --platform FROM floating tag" "$tmp/red-crossdockerfile" "golang:1.25"

depin go svc/images.go "valkey/valkey:8-alpine@$DIGEST" "valkey/valkey:8-alpine"
expect_red "Go constant floating tag" "$tmp/red-go" "valkey/valkey:8-alpine"

# Digits and dots after a path are a tag, not a port.
depin gonumeric svc/images.go "registry.example/pause:3.10.2@$DIGEST" "registry.example/pause:3.10.2"
expect_red "Go constant numeric tag" "$tmp/red-gonumeric" "registry.example/pause:3.10.2	Go literal"

# The map VALUE carries no "image" in its own text — only the enclosing
# declaration does. It must still be caught, or de-pinning one entry of a
# version map is invisible.
depin gomap svc/images.go "valkey/valkey:7-alpine@$DIGEST" "valkey/valkey:7-alpine"
expect_red "Go map value floating tag" "$tmp/red-gomap" "valkey/valkey:7-alpine"

depin manifest svc/deployment.yaml "ghcr.io/example/app:v1.2.3@$DIGEST" "ghcr.io/example/app:v1.2.3"
expect_red "manifest version-only tag" "$tmp/red-manifest" "ghcr.io/example/app:v1.2.3"

depin service .github/workflows/test.yml "postgres:17@$DIGEST" "postgres:17"
expect_red "CI service container version-only tag" "$tmp/red-service" "postgres:17"

depin dockerrun .github/workflows/test.yml "openfga/openfga:latest@$DIGEST" "openfga/openfga:latest"
expect_red "CI docker run floating tag" "$tmp/red-dockerrun" "openfga/openfga:latest"

# An official image under a number for a tag, bare or quoted, is one too.
for ref in registry:3 '"registry:3"'; do
  depin dockerrunnumeric .github/workflows/test.yml "registry:3@$DIGEST" "$ref"
  expect_red "CI docker run numeric tag $ref" "$tmp/red-dockerrunnumeric" "registry:3	workflow docker run"
done

# A restore script's IMAGE= default runs over a decrypted backup; a tag-only
# default (the shape restore-etcd.sh and restore-keyvalue.sh once had) fails.
depin restore scripts/ops/restore-fixture.sh "registry.example/recovery:1.0@$DIGEST" "registry.example/recovery:1.0"
expect_red "restore script IMAGE default floating tag" "$tmp/red-restore" "registry.example/recovery:1.0"

depin restorehelper scripts/ops/restore-fixture.sh "registry.example/helper:2.0@$DIGEST" "registry.example/helper:2.0"
expect_red "restore script *_IMAGE default floating tag" "$tmp/red-restorehelper" "registry.example/helper:2.0"

# A default the scan cannot read as a plain reference is reported, not skipped.
# shellcheck disable=SC2016 # the shell expansion must remain literal
depin restoreexpansion scripts/ops/restore-fixture.sh "\"registry.example/recovery:1.0@$DIGEST\"" '"${RESTORE_IMAGE:-registry.example/recovery:1.0}"'
expect_red "restore script expansion default is not skipped" "$tmp/red-restoreexpansion" 'RESTORE_IMAGE'

# A verifier's probe pods run on production's nodes: each place a shell script
# names an image is read.
for ref in probe:1.0 python:3 flag:1.0 json:1.0 inline:1.0 flow:1.0; do
  depin "verifier-${ref%%:*}" scripts/ops/verify-fixture.sh "registry.example/$ref@$DIGEST" "registry.example/$ref"
  expect_red "verifier ${ref%%:*} image floating tag" "$tmp/red-verifier-${ref%%:*}" "registry.example/$ref	verifier probe image"
done
# An untagged name is as floating as a tagged one.
depin verifieruntagged scripts/ops/verify-fixture.sh "registry.example/inline:1.0@$DIGEST" busybox
expect_red "verifier image with no tag" "$tmp/red-verifieruntagged" "busybox	verifier probe image"
# Only a name ending in "image" has an assignment this scan reads.
# shellcheck disable=SC2016 # the shell expansion must remain literal
depin verifierexpansion scripts/ops/verify-fixture.sh "registry.example/inline:1.0@$DIGEST" '$WHOAMI'
# shellcheck disable=SC2016
expect_red "verifier expansion of another name is not skipped" "$tmp/red-verifierexpansion" '$WHOAMI	verifier probe image'

# --- red: the fail-closed properties ----------------------------------------

# An unresolvable reference must FAIL, not be skipped. A build ARG is the
# canonical case: the guard cannot see what ${BASE} expands to, and "cannot see"
# is exactly how the inventory drifted through six review rounds.
tree="$tmp/red-arg"; rm -rf "$tree"; cp -R "$green" "$tree"
# shellcheck disable=SC2016 # a literal build ARG reference is the point
printf 'ARG BASE\nFROM ${BASE}\n' >>"$tree/Dockerfile"
expect_red "unparseable FROM is not skipped" "$tree" 'BASE'

# Exemptions are canonical-tree-only. A fixture that spells `controller:latest`
# must fail even though the real tree exempts that exact string — otherwise an
# exemption written for one placeholder silently covers every other file.
tree="$tmp/red-exempt"; rm -rf "$tree"; cp -R "$green" "$tree"
FROM_LITERAL="ghcr.io/example/app:v1.2.3@$DIGEST" perl -pi \
  -e 'BEGIN { $f = $ENV{FROM_LITERAL} } s/\Q$f\E/controller:latest/' "$tree/svc/deployment.yaml"
expect_red "exemptions do not leak into other trees" "$tree" "controller:latest"

# The local common check resolves its one reviewed build argument by digest.
# Exercise canonical path matching in a disposable Git tree, then prove neither
# another placeholder nor the same placeholder in another file inherits it.
canonical="$tmp/canonical-common"
mkdir -p "$canonical/scripts/ops" "$canonical/deploy/native-common"
cp "$guard" "$canonical/scripts/image-pin-validate.sh"
# shellcheck disable=SC2016 # the Docker build argument must remain literal
printf 'ARG COMMON_IMAGE\nFROM ${COMMON_IMAGE}\n' >"$canonical/deploy/native-common/check-local.Dockerfile"
# The canonical scan requires at least one restore script and one verifier (the
# floors of scans 5 and 6).
cp "$green/scripts/ops/restore-fixture.sh" "$green/scripts/ops/verify-fixture.sh" "$canonical/scripts/ops/"
git -C "$canonical" init -q
git -C "$canonical" add scripts deploy/native-common/check-local.Dockerfile
out="$(env -u IMAGE_PIN_TREE bash "$canonical/scripts/image-pin-validate.sh" --list 2>&1)" || {
  echo "FAIL [canonical common placeholder]: $out" >&2
  failures=$((failures + 1))
}
for variant in wrong-placeholder wrong-path; do
  if [ "$variant" = wrong-placeholder ]; then
    # shellcheck disable=SC2016 # the Docker build argument must remain literal
    printf 'ARG BASE_IMAGE\nFROM ${BASE_IMAGE}\n' >"$canonical/deploy/native-common/check-local.Dockerfile"
  else
    # shellcheck disable=SC2016 # the Docker build argument must remain literal
    printf 'ARG COMMON_IMAGE\nFROM ${COMMON_IMAGE}\n' >"$canonical/deploy/native-common/check-local.Dockerfile"
    cp "$canonical/deploy/native-common/check-local.Dockerfile" "$canonical/deploy/native-common/other.Dockerfile"
    git -C "$canonical" add deploy/native-common/other.Dockerfile
  fi
  rc=0
  out="$(env -u IMAGE_PIN_TREE bash "$canonical/scripts/image-pin-validate.sh" 2>&1)" || rc=$?
  if [ "$rc" -eq 0 ] || [[ "$out" != *'FAIL: image references must be digest-pinned'* ]]; then
    echo "FAIL [common exemption $variant]: $out" >&2
    failures=$((failures + 1))
  fi
done

# The canonical tree without any restore script means scan 5 matched nothing.
git -C "$canonical" rm -q --cached scripts/ops/restore-fixture.sh
git -C "$canonical" rm -q --cached deploy/native-common/other.Dockerfile
rc=0
out="$(env -u IMAGE_PIN_TREE bash "$canonical/scripts/image-pin-validate.sh" 2>&1)" || rc=$?
if [ "$rc" -eq 0 ] || [[ "$out" != *'restore-default scan (5) has gone vacuous'* ]]; then
  echo "FAIL [restore scan floor]: $out" >&2
  failures=$((failures + 1))
fi
git -C "$canonical" add scripts/ops/restore-fixture.sh
git -C "$canonical" rm -q --cached scripts/ops/verify-fixture.sh
rc=0
out="$(env -u IMAGE_PIN_TREE bash "$canonical/scripts/image-pin-validate.sh" 2>&1)" || rc=$?
if [ "$rc" -eq 0 ] || [[ "$out" != *'verifier scan (6) has gone vacuous'* ]]; then
  echo "FAIL [verifier scan floor]: $out" >&2
  failures=$((failures + 1))
fi

# --changed (ship-gates.sh gate 32) scans only the listed tracked files, with
# the canonical exemptions and no floor a few files cannot meet; a listed
# guard, whose exemptions can unpin any file, scans the whole tree.
changed="$tmp/canonical-changed"
mkdir -p "$changed/scripts/ops" "$changed/svc" "$changed/lego/operator/config/manager"
cp "$guard" "$changed/scripts/image-pin-validate.sh"
cp "$green/scripts/ops/restore-fixture.sh" "$green/scripts/ops/verify-fixture.sh" "$changed/scripts/ops/"
for name in verify-registry-auth verify-build-isolation verify-elastic alerts-verify verify-local; do
  printf 'kubectl run a --image registry.example/%s:1.0\n' "$name" >"$changed/scripts/$name.sh"
done
printf 'FROM alpine:3.20\n' >"$changed/svc/Dockerfile"
printf 'FROM alpine:3.20@%s\n' "$DIGEST" >"$changed/svc/pinned.Dockerfile"
printf 'spec:\n  containers:\n    - image: controller:latest\n' >"$changed/lego/operator/config/manager/manager.yaml"
git -C "$changed" init -q
git -C "$changed" add .
changed_run() { # <expected rc> <name> <needle> <listed path>...
  local want=$1 name=$2 needle=$3 out rc=0
  shift 3
  out="$(printf '%s\n' "$@" | env -u IMAGE_PIN_TREE bash "$changed/scripts/image-pin-validate.sh" --changed 2>&1)" || rc=$?
  if [ "$rc" -ne "$want" ] || [[ "$out" != *"$needle"* ]]; then
    echo "FAIL [--changed: $name]: want rc=$want naming '$needle', got rc=$rc: $out" >&2
    failures=$((failures + 1))
  fi
}
changed_run 0 "a pinned file and an exempt one" "2 references in the listed files" svc/pinned.Dockerfile lego/operator/config/manager/manager.yaml
changed_run 1 "an unpinned file" "svc/Dockerfile	alpine:3.20" svc/Dockerfile svc/pinned.Dockerfile
changed_run 0 "files with no reference" "0 references in the listed files" docs/a.md svc/gone.yaml
changed_run 0 "a verifier" "6 references in the listed files" scripts/ops/verify-fixture.sh
for name in verify-registry-auth verify-build-isolation verify-elastic alerts-verify; do
  changed_run 1 "$name.sh" "scripts/$name.sh	registry.example/$name:1.0	verifier probe image" "scripts/$name.sh"
done
changed_run 0 "a script that is no production verifier" "0 references in the listed files" scripts/verify-local.sh
changed_run 1 "the guard itself" "svc/Dockerfile	alpine:3.20" scripts/image-pin-validate.sh

# A scan that matches nothing is a broken scan, not a clean tree.
mkdir -p "$tmp/empty"
expect_red "empty scan fails rather than passing" "$tmp/empty" "no image references found"

# --- the canonical exemption list stays reviewable ---------------------------
# Every exemption row must carry a reason. A row with an empty third field would
# pass the guard while documenting nothing, which is how blanket exemptions
# start.
if awk -F'\t' 'NF < 3 || $3 == "" { bad = 1 } END { exit !bad }' \
    < <(sed -n '/^exemptions() {/,/^EOF$/p' scripts/image-pin-validate.sh | sed '1,2d; $d'); then
  echo "FAIL: an exemption row has no reason" >&2
  failures=$((failures + 1))
fi

if [ "$failures" -ne 0 ]; then
  echo "image-pin-validate self-test: $failures failure(s)" >&2
  exit 1
fi
echo "image-pin-validate self-test: green tree passes, every syntax fails red"
