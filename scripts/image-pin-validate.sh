#!/usr/bin/env bash
# Fail-closed supply-chain guard: every container image bex builds from, runs,
# or ships must resolve by digest (w7/m85).
#
# This finding was deferred through six consecutive security rounds — ADR055 F7
# → ADR061 #1 → ADR063 #12 → ADR066 #7 → ADR067 #8 → ADR068 #9 — because it
# reads like an inventory sweep, and an inventory sweep is only ever true on the
# day it is done. This script is the durable half: it re-derives the inventory
# on every CI run, so a floating tag reintroduced anywhere turns the build red
# instead of waiting for round seven.
#
# Six syntaxes, one policy — an image reference must carry `@sha256:<64hex>`:
#
#   1. Dockerfile   `FROM <ref>`               (also `--from=<ref>` mounts)
#   2. Go           string literals that are image references
#   3. manifests    `image:`, kustomize `images:` edits, Helm `repository:`/`tag:`
#   4. workflows    literal image references in `docker run`
#   5. restore      the `*IMAGE=` defaults of scripts/ops/restore-*.sh, which run
#                   over decrypted backups (scripts/ops/lib/restore.sh)
#   6. verifiers    the shell scripts that start probe pods on production, or
#                   hand one a credential: scripts/ops/verify-*.sh,
#                   verify-registry-auth.sh, verify-build-isolation.sh,
#                   verify-elastic.sh and alerts-verify.sh
#
# Reviewed boundaries (w7/041, 2026-09-05): shell harnesses that run only
# against local fixtures stay outside this scan. Credential-custody helpers are
# not covered by that rationale: disk-snapshot-secret.sh and
# backup-s3-credentials.sh pin their AWS_CLI_IMAGE defaults and reject
# non-digest overrides before invoking Docker.
# The JSON toolchain inventory is covered by TestToolchainInventoryMatchesCommittedPins.
# Static etcd/OpenBao backup jobs download age by a committed release checksum,
# verified before execution; gitops-validate.sh enforces that separate binary
# contract. A runtime binary download is not an unpinned container image.
#
# FAIL CLOSED is the whole point. Two rules keep it that way:
#
#   * A reference that cannot be classified is a FAILURE, never a skip. The
#     inventory drifted for six rounds precisely because unrecognized things
#     were quietly passed over.
#   * Exemptions are ENUMERATED file+reference pairs with a reason each (see
#     `exemptions` below), never a blanket pattern. A placeholder that moves to
#     a new file must be re-reviewed rather than silently inheriting a pass.
#
# Usage:
#   scripts/image-pin-validate.sh              # scan the tracked tree
#   scripts/image-pin-validate.sh --list       # print the classified inventory
#   scripts/image-pin-validate.sh --changed < paths
#                                              # scan only the listed tracked
#                                              # files (ship-gates.sh gate 32);
#                                              # the whole tree when this guard
#                                              # itself is listed
#   scripts/image-pin-validate.sh --verify-digests
#                                              # NETWORK: prove every pinned
#                                              # digest exists in the repository
#                                              # its reference names
#
# Complementary to scripts/gitops-validate.sh, which renders the gitops tree and
# checks the EFFECTIVE references a cluster would pull (so it catches a kustomize
# pin patch being dropped). This one reads source across the whole repo, which
# that render cannot see.
#
# IMAGE_PIN_TREE overrides the scanned tree; the self-test
# (image-pin-validate.test.sh) points it at fixtures to exercise both
# directions. Only the default, override-free invocation applies the canonical
# exemption list, which pins this repo's specific placeholder sites.
set -euo pipefail
cd "$(dirname "$0")/.."

# Fail loudly on an old shell rather than quietly scanning less. macOS still
# ships bash 3.2 as /bin/bash, where the per-file process substitutions below
# crash their subshells partway through the tree — which does not stop the run,
# it just silently shrinks the inventory. A guard that reports "all pinned"
# after examining half the repo is worse than no guard. CI and Homebrew bash
# are 5.x; run this with those.
if [ "${BASH_VERSINFO[0]:-0}" -lt 4 ]; then
  echo "FAIL: this guard needs bash 4+ (found ${BASH_VERSION:-unknown});" >&2
  echo "on macOS run it with Homebrew bash, not /bin/bash." >&2
  exit 1
fi

mode="scan"
only="" # --changed: the file that lists the only paths to scan, one per line
case "${1:-}" in
  "") ;;
  --list) mode="list" ;;
  --verify-digests) mode="verify" ;;
  --changed)
    listed=$(mktemp)
    trap 'rm -f "$listed"' EXIT
    cat >"$listed"
    # An edit of the exemptions below can unpin any file: judge them all.
    grep -qx 'scripts/image-pin-validate.sh' "$listed" || only=$listed
    ;;
  *) echo "usage: $0 [--list|--verify-digests|--changed < paths]" >&2; exit 2 ;;
esac

# The seam is "was an override supplied?", not a path compare, so an explicit
# IMAGE_PIN_TREE=. cannot silently drop the canonical exemptions.
if [ -n "${IMAGE_PIN_TREE:-}" ]; then
  canonical_tree=0
  tree="$IMAGE_PIN_TREE"
else
  canonical_tree=1
  tree="."
fi

# Tracked files only. Untracked worktrees (.claude/worktrees/**) and build
# output are not shipped, and scanning them would fail on other branches' code.
tracked() {
  if [ "$canonical_tree" -eq 1 ]; then
    git ls-files -z -- "$@" | tr '\0' '\n' | changed_only
    return
  fi
  # Fixture trees are not git repositories: match the same basename globs by hand.
  local path base spec
  find "$tree" -type f 2>/dev/null | while IFS= read -r path; do
    base="${path##*/}"
    for spec in "$@"; do
      # shellcheck disable=SC2053
      [[ "$base" == $spec ]] && { printf '%s\n' "$path"; break; }
    done
  done
}

# With --changed, only the listed paths pass; grep reads all, so pipefail sees git.
changed_only() {
  if [ -n "$only" ]; then grep -Fx -f "$only" || true; else cat; fi
}

pinned() { [[ "$1" =~ @sha256:[0-9a-f]{64}$ ]]; }

# --- exemptions -------------------------------------------------------------
# One `<path>\t<reference>\t<reason>` row per exempt site. Enumerated, not
# pattern-blanket: each row names the exact file and the exact reference, so the
# same string appearing somewhere new is a failure until a human writes a reason
# for it. Nothing here is an image bex resolves in production — every row is a
# placeholder rewritten before it runs, or example code a tenant is meant to
# copy and own.
exemptions() {
  cat <<'EOF'
scripts/dev-env/agent/opensandbox-server.yaml	opensandbox-server:0.2.2-local	local-dev-only image `dev-env.sh N agent-up` builds via opensandbox-server.local.Dockerfile for the arm64 CAPD mock (imagePullPolicy IfNotPresent) — never registry-pulled, so there is no digest to pin
scripts/dev-env/agent/ssh-gateway.yaml	bex-lego:dev	local-dev-only lego image `dev-env.sh N agent-up` builds from the working tree (imagePullPolicy IfNotPresent) — never registry-pulled, so there is no digest to pin
lego/operator/config/manager/manager.yaml	controller:latest	kustomize `images:` placeholder — deploy/gitops/base/bex.yaml rewrites it to the operator digest deploy.yml pushed
lego/operator/config/api/deployment.yaml	controller:latest	same manager image, /api entrypoint; rewritten by the same kustomize edit
lego/operator/config/ssh/deployment.yaml	controller:latest	same manager image, /ssh-gateway entrypoint; rewritten by the same kustomize edit
lego/operator/config/activator/deployment.yaml	controller:latest	same manager image, /activator entrypoint; rewritten by the same kustomize edit
lego/operator/config/staticserver/deployment.yaml	static-server:latest	kustomize `images:` placeholder for the manager image's /staticserver entrypoint under its own pin (w37/m1136) — deploy/gitops/base/bex.yaml rewrites it to an operator digest deploy.yml pushed, held while the binary is unchanged
lego/operator/config/objectgw/deployment.yaml	controller:latest	same manager image, /objectgw entrypoint; rewritten by the same kustomize edit
lego/operator/config/s3gw/deployment.yaml	controller:latest	same manager image, /s3gw entrypoint; rewritten by the same kustomize edit (config/default includes ../s3gw)
lego/operator/config/sandbox-ports/deployment.yaml	controller:latest	same manager image, /sandbox-ports entrypoint; rewritten by the same kustomize edit (config/default includes ../sandbox-ports, w22/m937)
lego/operator/config/pg-sni-proxy/daemonset.yaml	pg-sni-proxy:latest	kustomize `images:` placeholder for the manager image's /pg-sni-proxy entrypoint under its own pin (w6/m470) — deploy/gitops/base/bex.yaml rewrites it to an operator digest deploy.yml pushed, held while the binary is unchanged
lego/operator/config/kv-sni-proxy/daemonset.yaml	kv-sni-proxy:latest	kustomize `images:` placeholder for the manager image's /kv-sni-proxy entrypoint under its own pin (w6/m470) — deploy/gitops/base/bex.yaml rewrites it to an operator digest deploy.yml pushed, held while the binary is unchanged
lego/operator/config/egress-meter/daemonset.yaml	controller:latest	same manager image, /egress-meter entrypoint; rewritten by the same kustomize edit
lego/operator/config/listener-reader/daemonset.yaml	controller:latest	same manager image, /listener-reader entrypoint; rewritten by the same kustomize edit (w6/m530)
lego/operator/config/oidc-csi/daemonset.yaml	controller:latest	same manager image, /oidc-csi entrypoint; rewritten by the same kustomize edit (w41/m9)
lego/operator/config/api/agent-image-prewarm.yaml	agent-image:latest	kustomize `images:` placeholder for the agent image under its own pin (w33/m1199) — deploy/gitops/base/bex.yaml rewrites it to the digest deploy.yml pushed, config/agent-image copies it to bex-api's BEX_AGENT_SESSION_IMAGE, and scripts/gitops-validate.sh fails on the RENDERED output unless both are that digest
lego/operator/config/drain-guard/deployment.yaml	controller:latest	same manager image, /drain-guard entrypoint; rewritten by the same kustomize edit (config/prod)
lego/operator/config/apiserver-handoff/daemonset.yaml	apiserver-handoff:latest	kustomize `images:` placeholder for the manager image's /apiserver-handoff entrypoint under its own pin (ADR134 D3) — deploy/gitops/base/bex.yaml rewrites it to an operator digest deploy.yml pushed, held while the binary is unchanged
lego/operator/config/image-pull-proxy/deployment.yaml	controller:latest	same manager image, /image-pull-proxy entrypoint; rewritten by the same kustomize edit (config/prod, w4/m717)
lego/operator/config/node-fence/deployment.yaml	controller:latest	same manager image, /node-fence entrypoint; rewritten by the same kustomize edit (config/prod, w10/m779)
lego/operator/config/sfs-store/statefulset.yaml	sfs-agent:latest	kustomize `images:` placeholder for the manager image's /sfs-agent entrypoint under its own pin (ADR104) — deploy/gitops/base/bex.yaml rewrites it to an operator digest deploy.yml pushed, held while the binary is unchanged
lego/operator/config/logforwarder/deployment.yaml	controller:latest	same manager image, log-forwarder entrypoint; rewritten by the same kustomize edit (config/default includes ../logforwarder); production's bex-log-forwarder runs the operator digest
dashboard/deploy/deployment.yaml	dashboard:latest	kustomize `images:` placeholder — deploy/gitops/base/dashboard.yaml rewrites it to the dashboard digest deploy.yml pushed
deploy/opensandbox/server-in-cluster.yaml	opensandbox-server:0.2.2	kustomize `images:` placeholder — deploy/opensandbox/kustomization.yaml carries the digest
lego/operator/config/samples/app_v1alpha1_app.yaml	traefik/whoami	sample App CR: a TENANT's image choice in documentation, not an image bex resolves
lego/backend/internal/sshgateway/gatewaytest/serving.go	example/web:v2	test fixture (w4/m352): a TENANT App's image on the fake cluster the gateway tests serve, never pulled or resolved by bex
lego/operator/internal/controller/disk_holder.go	registry.k8s.io/pause:3.10.2	the tenant kubelets' own sandbox image, which containerd keeps on every node under this tag, so the holder starts with no pull (ADR082); a digest might make a node ask the registry in the middle of a deploy
lego/backend/internal/sandbox/meter.go	ghcr.io/bex-co/bex-operator:sandbox-base-	a tag PREFIX, never an image reference: sandboxChargeLabel strips it from a sandbox's image to print `sandbox-base-<commit>` on its charge label (w22/m447); bex resolves and pulls the sandbox image by digest elsewhere, and nothing pulls this string
lego/backend/internal/apps/postgres_admin_apps.go	docker.io/ankane/pghero:latest	a TENANT service's image (w4/m551, ADR009 § Admin apps): the PgHero app a workspace adds to its database is an image-backed service of that workspace, and Render's bundle deploys exactly ankane/pghero:latest, so pinning it would diverge from Render; bex pulls it into the tenant's namespace as any image a tenant names, never as a platform image
lego/backend/internal/apps/testdata/render-clickhouse/Dockerfile	yandex/clickhouse-server:21	verbatim render-examples/clickhouse@355817b fixture (ADR089): a TENANT's unchanged upstream Dockerfile whose byte-identity TestRenderClickHouseBlueprintUnchanged asserts — pinning it would defeat the fixture; bex never builds it
deploy/gitops/charts/opensandbox-controller/values.yaml	sandbox-registry.cn-zhangjiakou.cr.aliyuncs.com/opensandbox/controller	upstream chart default; deploy/gitops/base/values/opensandbox-controller.values.yaml overrides it with a digest
deploy/gitops/charts/opensandbox-controller/values.yaml	image-committer:dev	upstream chart default for a snapshot path production leaves disabled; the same base values file overrides it with a digest
lego/operator/config/deploy/kustomization.yaml	bex-operator:dev	disposable local overlay: `make docker-build` copies this beside config/default, points it at the just-built local IMG, and deletes the copy — it never reaches a cluster
lego/operator/config/deploy/kustomization.yaml	ghcr.io/bex-co/bex-agent-sandbox:latest	the same disposable local overlay: a local cluster takes the agent image the last production deploy built; production pins it by digest (deploy/gitops/base/bex.yaml)
deploy/cnb-run/node-check.Dockerfile	${RUN_IMAGE}	CI-only regression check, never pushed: .github/workflows/cnb-run-image.yml passes RUN_IMAGE as the just-built bex-cnb-run image BY DIGEST (`…@${{ steps.build.outputs.digest }}`), so the resolved reference is always digest-pinned
deploy/cnb-run/node-check.Dockerfile	check-${TARGETARCH}	internal stage reference: TARGETARCH selects one of the two stages declared above it in the same file (check-amd64 / check-arm64), never a registry pull
deploy/hugo/Dockerfile	tarball-${TARGETARCH}	internal stage reference: TARGETARCH selects one of the two stages declared above it in the same file (tarball-amd64 / tarball-arm64, each a checksum-pinned ADD from scratch), never a registry pull
deploy/sandbox-base/Dockerfile	docker-wrapper	named build context: .github/workflows/sandbox-base-image.yml passes docker-wrapper=lego/agent-image/docker, a directory of this repository, never a registry pull
deploy/hugo/version-check.Dockerfile	${HUGO_IMAGE}	CI-only regression check, never pushed: .github/workflows/hugo-image.yml passes HUGO_IMAGE as the just-built bex-hugo image BY DIGEST (`…@${{ needs.build.outputs.digest }}`), so the resolved reference is always digest-pinned
deploy/native-base/Dockerfile	${BASE_IMAGE}	publishing input: native-base-image.yml supplies the official image BY DIGEST from matrix.py, which rejects malformed or unpinned native.go inputs; adoption remains a separate reviewed digest pin
deploy/native-base/check.Dockerfile	${NATIVE_BASE}	CI-only regression check, never pushed: native-base-image.yml supplies the just-published native candidate BY DIGEST before signatures or discovery tags are published
deploy/native-common/Dockerfile	${BASE_IMAGE}	publishing input: native-common/matrix.py reads this file's own `ARG BASE_IMAGE=buildpack-deps:bookworm@sha256:…` default, rejects anything else, and native-base-image.yml passes it back BY DIGEST
deploy/native-common/check-local.Dockerfile	${COMMON_IMAGE}	local ARM64 smoke check, never pushed: native-common-image.yml supplies the just-built local-development candidate BY DIGEST from steps.build.outputs.digest; this exact placeholder does not permit tag-only images or other paths
deploy/native-erlang/Dockerfile	${BASE}	publishing input: native-image-copies.yml passes nativeCommonBase, which toolchain-freshness.py missing-erlangs reads from nativebases.go only when it is pinned BY DIGEST
deploy/native-erlang/Dockerfile	${OFFICIAL}	publishing input: native-image-copies.yml passes bex's copy of the official image BY DIGEST, as toolchain-freshness.py missing-erlangs names it
deploy/pg-operand/Dockerfile	${BASE_IMAGE}	publishing input: pg-operand-image.yml supplies .base from deploy/pg-operand/matrix.json, where every base is a CNPG image pinned BY DIGEST
deploy/pg-operand/Dockerfile	${DUCKDB_IMAGE}	publishing input: pg-operand-image.yml supplies .duckdb (else .base) from deploy/pg-operand/matrix.json, every value pinned BY DIGEST
scripts/ops/verify-sandbox-isolation.sh	session_image=$(...)	read at run time from the run's own sandbox Pod, which bex-api started from a digest
deploy/gitops/charts/barman-cloud-plugin/upstream/manifest-0.13.0.yaml	ghcr.io/cloudnative-pg/plugin-barman-cloud:v0.13.0	vendored upstream v0.13.0 release, kept byte-for-byte reproducible against the SHA-256 in its README; the EXECUTED reference is digest-pinned by the kustomize patch beside it, which scripts/gitops-validate.sh asserts on the RENDERED output
EOF
}

# Example Dockerfiles under examples/ are a tenant's own application build. They
# are documentation of what a USER writes, and pinning them would teach a
# digest-pinned base image as the shape of an ordinary app Dockerfile — so they
# are excluded from the scan rather than exempted reference by reference.
# scripts/fixtures/ is test input, built only by the test that owns it.
# .pm/ is the PM board: its evidence trees archive copies of source files and
# test overlays as review records, and nothing there is ever built or deployed.
skip_path() {
  case "$1" in
    ./.pm/* | .pm/*) return 0 ;;
    ./examples/* | examples/*) return 0 ;;
    ./scripts/fixtures/* | scripts/fixtures/*) return 0 ;;
  esac
  return 1
}

exempt_reason() {
  exemptions | awk -F'\t' -v p="$1" -v r="$2" '$1==p && $2==r {print $3; found=1} END{exit !found}'
}

findings=()   # "<path>\t<ref>\t<syntax>"
inventory=()  # "<status>\t<path>\t<ref>\t<syntax>"

record() {
  local path="$1" ref="$2" syntax="$3" reason
  if pinned "$ref"; then
    inventory+=("pinned	$path	$ref	$syntax")
    return
  fi
  if [ "$canonical_tree" -eq 1 ] && reason="$(exempt_reason "$path" "$ref")"; then
    inventory+=("exempt	$path	$ref	$syntax ($reason)")
    return
  fi
  inventory+=("UNPINNED	$path	$ref	$syntax")
  findings+=("$path	$ref	$syntax")
}

# --- 1. Dockerfile FROM -----------------------------------------------------
# Stage names defined earlier in the same file (`AS build`) are internal
# references, not registry pulls. `scratch` is the empty base and has no
# manifest. Everything else must be pinned. ARG-substituted refs (${FOO}) are
# NOT skipped — they are reported, because the guard cannot see what they
# resolve to and a silent skip is exactly the drift this exists to stop.
# FROM lines with the `--platform=` flag removed: it selects a platform of the
# image that follows, so the image is still the second word.
from_lines() {
  grep -iE '^[[:space:]]*FROM[[:space:]]' "$1" | sed -E 's/[[:space:]]--platform=[^[:space:]]+//' || true
}

scan_dockerfiles() {
  local path stages ref
  while IFS= read -r path; do
    [ -n "$path" ] || continue
    skip_path "$path" && continue
    stages=" $(from_lines "$path" | grep -ioE '^[[:space:]]*FROM[[:space:]]+\S+[[:space:]]+AS[[:space:]]+\S+' |
      awk '{print tolower($NF)}' | tr '\n' ' ' || true)"
    while IFS= read -r ref; do
      [ -n "$ref" ] || continue
      [ "$ref" = "scratch" ] && continue
      # `tr`, not ${ref,,}: macOS ships bash 3.2 and a developer running this
      # with /bin/bash must get the same answer CI does.
      [[ "$stages " == *" $(printf '%s' "$ref" | tr '[:upper:]' '[:lower:]') "* ]] && continue
      record "$path" "$ref" "Dockerfile"
    done < <({
      from_lines "$path" | awk '{print $2}'
      grep -ohE '\-\-from=[^ ]+' "$path" | sed 's/--from=//'
    } || true)
  done < <(tracked '*Dockerfile*')
}

# --- 2. Go string literals --------------------------------------------------
# Comments are stripped first: prose legitimately quotes unpinned examples
# ("nginx:latest" as a counter-example in a doc comment) and those are not code.
# What survives is classified as an image reference when it is a well-formed
# ref carrying a digest, a path and any tag ("registry.k8s.io/pause:3.10.2"), or
# the name of an official single-word image this repo actually uses and a
# NON-NUMERIC tag — the non-numeric rule is what keeps host:port strings
# ("zot.bex-registry.svc:5000") out.
go_literals() {
  local path="$1"
  sed -e 's;^[[:space:]]*//.*$;;' -e 's;[[:space:]]//[[:space:]].*$;;' "$path" |
    grep -ohE '"[^"[:space:]]+"' | tr -d '"' || true
}

image_form='^([a-z0-9][a-z0-9.-]*(:[0-9]+)?/)?[a-z0-9][a-z0-9._-]*(/[a-z0-9][a-z0-9._-]*)*(:[a-zA-Z0-9][a-zA-Z0-9._-]*)?(@sha256:[0-9a-f]{64})?$'

is_image_ref() {
  local ref="$1"
  [[ "$ref" =~ $image_form ]] || return 1
  [[ "$ref" == *@sha256:* ]] && return 0
  # What follows a path is a tag, never a port.
  [[ "$ref" == */*:* ]] && return 0
  # With no path, digits alone are a port, not a tag.
  [[ "$ref" =~ :[a-zA-Z0-9._-]*[a-zA-Z][a-zA-Z0-9._-]*$ ]] || return 1
  [[ "$ref" =~ ^(alpine|busybox|golang|node|python|redis|valkey|postgres|nginx|debian|ubuntu|traefik|mailpit)[:@] ]]
}

scan_go() {
  local path ref
  while IFS= read -r path; do
    [ -n "$path" ] || continue
    case "$path" in *_test.go) continue ;; esac
    skip_path "$path" && continue
    while IFS= read -r ref; do
      [ -n "$ref" ] || continue
      is_image_ref "$ref" || continue
      record "$path" "$ref" "Go literal"
    done < <(go_literals "$path" | sort -u || true)
  done < <(tracked '*.go')
}

# --- 3. manifest image references -------------------------------------------
# Four shapes, all in YAML:
#
#   image: <ref>            and any *Image*: key (sidecarImage, imageCommitterImage)
#   kustomize images:       `- <name>=<ref>` edits, and name/newName/digest|newTag triples
#   Helm values             `repository:` + the `tag:` beside it
#
# A Helm TEMPLATE value ({{ ... }}) carries no reference — it is rendered from a
# values file this scan reads directly — and a shell/env expansion likewise. Both
# are dropped here rather than reported, and nothing else is: an unrecognized
# value is reported so it has to be classified by a human.
manifest_refs() {
  awk '
    function emit(v) {
      gsub(/^[ \t]+|[ \t]+$/, "", v)
      gsub(/^["'"'"']|["'"'"']$/, "", v)
      if (v == "") return
      print v
    }
    function trim(v) { gsub(/^[ \t]+|[ \t]+$/, "", v); gsub(/^["'"'"']|["'"'"']$/, "", v); return v }
    function value(line) { return trim(substr(line, index(line, ":") + 1)) }
    function indent(line,   i) { i = match(line, /[^ ]/); return i ? i - 1 : 0 }
    {
      line = $0
      sub(/[ \t]+#.*$/, "", line)          # trailing comment
    }
    line ~ /^[ \t]*#/ { next }
    line ~ /^[ \t]*$/ { next }

    # Enter/leave a kustomize `images:` block by indentation.
    line ~ /^[ \t]*images:[ \t]*$/ { inimg = 1; imgind = indent(line); pending = ""; next }
    inimg && indent(line) <= imgind { inimg = 0 }

    inimg {
      if (line ~ /^[ \t]*-[ \t]*[A-Za-z0-9_.-]+=/) { emit(substr(line, index(line, "=") + 1)); next }
      if (line ~ /^[ \t]*-?[ \t]*(name|newName):[ \t]*/) { pending = value(line); next }
      if (line ~ /^[ \t]*digest:[ \t]*/) {
        if (pending != "") emit(pending "@" value(line))
        pending = ""; next
      }
      if (line ~ /^[ \t]*newTag:[ \t]*/) {
        if (pending != "") emit(pending ":" value(line))
        pending = ""; next
      }
    }

    # Helm values: repository + the tag at the same indentation.
    line ~ /^[ \t]*repository:[ \t]*/ { repo = value(line); repoind = indent(line); next }
    repo != "" && line ~ /^[ \t]*tag:[ \t]*/ && indent(line) == repoind {
      tag = value(line)
      emit(tag == "" ? repo : repo ":" tag)
      repo = ""; next
    }

    # Any key ENDING in "image": `image:`, `imageCommitterImage:`, `sidecarImage:`.
    # The suffix rule is what keeps `imagePullPolicy: Always` and
    # `imagePullSecrets: []` — settings, not references — out of the inventory,
    # along with CAPI `imageName:`, which names a Hetzner VM snapshot rather than
    # a container image (that supply chain is w7/m75 infra pinning, not this).
    line ~ /^[ \t]*-?[ \t]*([A-Za-z0-9_]*[Ii]mage|image):[ \t]*[^ \t]/ {
      emit(value(line))
    }
  ' "$1"
}

scan_manifests() {
  local path ref
  while IFS= read -r path; do
    [ -n "$path" ] || continue
    skip_path "$path" && continue
    while IFS= read -r ref; do
      [ -n "$ref" ] || continue
      # shellcheck disable=SC2016 # matching the literal characters, not expanding
      case "$ref" in *'{{'*|*'}}'*|*'$('*|*'${'*) continue ;; esac
      record "$path" "$ref" "manifest"
    done < <(manifest_refs "$path" | sort -u || true)
  done < <(tracked '*.yaml' '*.yml')
}

# --- 4. `docker run` in CI workflows ----------------------------------------
# Narrow by design: a workflow step that starts a container is part of the same
# supply chain as a `services:` block (backend-test.yml runs OpenFGA this way
# precisely because a service container cannot pass its `run` subcommand), so it
# gets the same rule. Every word of the command with the form of a `name:tag` is
# an image, whatever its name and tag, except a pair of numbers or addresses (a
# port mapping, `uid:gid`); an option whose value has that form is written
# `--option=value`. Harnesses under scripts/ that run only against local
# fixtures are outside this scan; credential-custody helpers enforce their own
# digest-only image contract before Docker runs. See the reviewed boundaries at
# the top of this file.
scan_workflow_containers() {
  local path ref
  while IFS= read -r path; do
    [ -n "$path" ] || continue
    case "$path" in *.github/workflows/*) ;; *) continue ;; esac
    while IFS= read -r ref; do
      [ -n "$ref" ] || continue
      case "$ref" in *'{{'*|*'$'*) continue ;; esac
      [[ "$ref" =~ $image_form && ! "$ref" =~ ^[0-9.-]+:[0-9-]+(/[a-z]+)?$ ]] || continue
      record "$path" "$ref" "workflow docker run"
    done < <(sed -e ':a' -e '/\\$/{N;s/\\\n//;ba' -e '}' "$path" |
      grep -hoE 'docker run [^|#]*' |
      tr -d "\"'" | tr -s ' \t' '\n' | grep -vE '^-' | grep -E ':|@sha256:' || true)
  done < <(tracked '*.yml' '*.yaml')
}

# --- 5. restore-script image defaults ---------------------------------------
# Each scripts/ops/restore-*.sh hands a decrypted backup to the container its
# top-level `IMAGE=` (or `*_IMAGE=`) default names, and refuses a tag-only
# --image override with restore_require_digest_image. The default itself is
# shell, outside the other four syntaxes, so it is read here: a new restore
# script cannot start from a tag. A default that cannot be read as a plain
# reference (an expansion) is reported, never skipped.
restore_scripts() {
  if [ "$canonical_tree" -eq 1 ]; then
    git ls-files -z -- 'scripts/ops/restore-*.sh' | tr '\0' '\n' | changed_only
    return
  fi
  find "$tree/scripts/ops" -maxdepth 1 -type f -name 'restore-*.sh' 2>/dev/null | LC_ALL=C sort
}

restore_scripts_scanned=0
scan_restore_defaults() {
  local path ref
  while IFS= read -r path; do
    [ -n "$path" ] || continue
    restore_scripts_scanned=$((restore_scripts_scanned + 1))
    while IFS= read -r ref; do
      [ -n "$ref" ] || continue
      record "$path" "$ref" "restore script default"
    done < <(sed -nE 's/^([A-Z0-9_]*_)?IMAGE=//p' "$path" |
      sed -E 's/[[:space:]]+#.*$//; s/^["'"'"']//; s/["'"'"']$//' || true)
  done < <(restore_scripts)
}

# --- 6. verifier probe images -----------------------------------------------
# Each verifier starts pods on a live cluster, so the image it names is one the
# nodes there pull. verifier_refs prints every reference in the four places a
# shell script writes one: an assignment to a name ending in "image" (its default,
# for ${NAME:-default}), an inline manifest's `image:`, `--image`, and a JSON
# override's "image". An expansion of such a name is left out, since its own
# assignment is read; every other expansion is reported as written.
verifier_scripts() {
  if [ "$canonical_tree" -eq 1 ]; then
    # Written as a pattern: script_callers.py takes a script's full name for a caller.
    git ls-files -z -- scripts | tr '\0' '\n' |
      grep -E '^scripts/(ops/verify-[^/]+|verify-(registry-auth|build-isolation|elastic)|alerts-verify)\.sh$' | changed_only
    return
  fi
  find "$tree/scripts/ops" -maxdepth 1 -type f -name 'verify-*' 2>/dev/null | LC_ALL=C sort
}

verifier_refs() {
  perl -ne '
    next if /^\s*#/;
    while (/(?:^|[\s;(])(\w*image)=(\S+)|--image[ =](\S+)|(?:(?:^|[\s{,])image:\s+|"image":\s*)((?:\$\{[^}]*\}|[^\s,}])+)/gi) {
      my ($name, $ref) = ($1, $2 // $3 // $4);
      $ref =~ tr/\x27"\\//d;
      $ref = $1 if $ref =~ /^\$\{\w+:-(.+)\}$/;
      next if $ref eq "" || $ref =~ /^\$(\w*image|\{\w*image\})$/i;
      $ref = "\$(...)" if $ref =~ /^\$\(/;
      print $ref =~ /\$/ && defined $name ? "$name=$ref" : $ref, "\n";
    }' "$1"
}

verifier_scripts_scanned=0
scan_verifiers() {
  local path ref
  while IFS= read -r path; do
    [ -n "$path" ] && [[ "$path" != *.test.sh ]] || continue
    verifier_scripts_scanned=$((verifier_scripts_scanned + 1))
    while IFS= read -r ref; do
      record "$path" "$ref" "verifier probe image"
    done < <(verifier_refs "$path" | sort -u)
  done < <(verifier_scripts)
}

scan_dockerfiles
scan_go
scan_manifests
scan_workflow_containers
scan_restore_defaults
scan_verifiers

# A few listed files may hold no reference at all: only a whole scan has floors.
if [ -z "$only" ] && [ "$canonical_tree" -eq 1 ] && [ "$restore_scripts_scanned" -eq 0 ]; then
  echo "FAIL: no scripts/ops/restore-*.sh found — the restore-default scan (5) has gone vacuous" >&2
  exit 1
fi
if [ -z "$only" ] && [ "$canonical_tree" -eq 1 ] && [ "$verifier_scripts_scanned" -eq 0 ]; then
  echo "FAIL: no scripts/ops/verify-* script found — the verifier scan (6) has gone vacuous" >&2
  exit 1
fi

if [ -z "$only" ] && [ "${#inventory[@]}" -eq 0 ]; then
  echo "FAIL: no image references found — the scan matched nothing, which is never true of this tree" >&2
  exit 1
fi

if [ "$mode" = "list" ]; then
  printf '%s\n' "${inventory[@]}" | sort
  exit 0
fi

if [ "$mode" = "verify" ]; then
  # Network mode. NOT a merge gate (it needs registry reachability); run it when
  # adding or bumping a pin. It answers the failure mode a tag comparison cannot:
  # a digest copy-pasted from a DIFFERENT image. It deliberately does not assert
  # that the digest is what the tag resolves to today — a moved tag is the pin
  # working, not a defect.
  rc=0
  while IFS=$'\t' read -r status path ref _; do
    [ "$status" = "pinned" ] || continue
    if scripts/lib/image-digest-exists.sh "$ref"; then
      printf 'ok       %s\t%s\n' "$path" "$ref"
    else
      printf 'MISSING  %s\t%s\n' "$path" "$ref" >&2
      rc=1
    fi
  done < <(printf '%s\n' "${inventory[@]}" | sort -u)
  [ "$rc" -eq 0 ] || echo "FAIL: a pinned digest does not exist in the repository its reference names" >&2
  exit "$rc"
fi

if [ "${#findings[@]}" -gt 0 ]; then
  echo "FAIL: image references must be digest-pinned (name:tag@sha256:...):" >&2
  printf '  %s\n' "${findings[@]}" >&2
  echo >&2
  echo "Pin it, or — if it is a placeholder or tenant example — add an enumerated" >&2
  echo "row WITH A REASON to exemptions() in scripts/image-pin-validate.sh." >&2
  exit 1
fi

echo "image pins OK: ${#inventory[@]} references${only:+ in the listed files}, all digest-pinned or enumerated as exempt"
