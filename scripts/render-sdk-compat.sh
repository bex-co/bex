#!/usr/bin/env bash
set -euo pipefail

# Render SDK compatibility check (w32/m284): run the unmodified, pinned Render
# Python and TypeScript SDKs against a bex API base, as a client to verify (the
# same stance DO_NOT_DO.md takes for the Render CLI). Grades go to
# docs/cli-compatibility-checklist.md § Render SDK.
#
# Required:
#   BEX_API_URL           bex-api origin, e.g. https://api.bex.co (no /v1)
#   RENDER_API_KEY        a bex bearer token (an API key or an OAuth token) for
#                         the workspace
#   RENDER_WORKSPACE_ID   the workspace (tea-…) to create the fixture sandbox in
#                         (with SDK_COMPAT_HOSTING=1, the workspace to read)
# Optional:
#   SDK_COMPAT_ONLY=python|typescript   run one SDK
#   SDK_COMPAT_SUITE=sandboxes,objects,keyvalue
#                                       the walks to run, comma-separated
#                                       (default sandboxes,objects; keyvalue
#                                       is opt-in, see below)
#   SDK_COMPAT_KV_INSIDE=1              with the keyvalue walk, also deploy a
#                                       free web service that runs the Python
#                                       provider inside bex over the internal
#                                       URL (render-sdk-compat/keyvalue-inside.sh;
#                                       it holds RENDER_API_KEY, so use a
#                                       temporary key)
#   SDK_COMPAT_PYTHON                   the interpreter for the Python SDK, 3.11
#                                       or newer as render-sdk requires
#                                       (default python3)
#   SDK_COMPAT_IMAGE                    public linux/amd64 Alpine image to
#                                       import, with a WORKDIR it holds
#                                       (default docker.io/library/caddy:2-alpine)
#   SDK_COMPAT_IMAGE_WORKDIR            that image's WORKDIR (default /srv)
#   SDK_COMPAT_USER_IMAGE               public linux/amd64 image whose config
#                                       names a USER (default
#                                       docker.io/curlimages/curl:8.11.1)
#   SDK_COMPAT_SUSPEND=1                also wait out an idle suspension (~6 min)
#                                       and resume through the Python SDK
#   SDK_COMPAT_TRACE=1                  print each failure's traceback
#   SDK_COMPAT_ORG_ID, SDK_COMPAT_ORG_API_KEY
#                                       the organization the workspace belongs
#                                       to and one of its audit-log keys: the
#                                       Python leg also pages that
#                                       organization's audit log (skipped
#                                       without them)
#   SDK_COMPAT_HOSTING=1                run only the read-only hosting leg
#                                       (w22/m986, render-sdk-compat/hosting.py):
#                                       the Python SDK's generated client lists
#                                       and retrieves every hosting resource of
#                                       the workspace bex serves, printing a
#                                       grade per operation and no field value.
#                                       It creates and changes nothing, so it
#                                       can read a real workspace; the sandbox
#                                       walks below do not run.
#   SDK_COMPAT_HOSTING_FIXTURES=1       with SDK_COMPAT_HOSTING=1, first create
#                                       a free Postgres and an image build
#                                       source through the SDK, so the reads
#                                       reach a Postgres, then call the writes
#                                       render-sdk 1.15.0 added on them
#                                       (update_postgres' password_encryption,
#                                       link_services_to_build_source) and
#                                       delete both (w6/m1153). Needs a
#                                       workspace with no free Postgres yet.
#
# Walks every sandbox method of both SDKs and every typed error bex can raise
# (see the scenario files): creates short-lived deny-all sandboxes (and one with
# the default policy, from the image with a USER), two sandbox groups, three
# imported images, snapshots, credentials and a project with two environments,
# and removes them all at the end. It also creates the shared
# filesystem `sdk-compat-sfs` twice, lists it, and mounts it in two sandboxes
# that share a file (w6/m888). A shared filesystem cannot be deleted, so that
# one stays in the fixture workspace and every run reuses it; use a disposable
# workspace for RENDER_WORKSPACE_ID. The Python leg then pages the workspace's
# audit log over the run, which the TypeScript SDK has no call for.
#
# The objects walk (w22/074, render-sdk-compat/objects.py and objects.mjs) puts,
# lists, gets and deletes a 0 B, a 1 B and a 5 MiB object in frankfurt and
# oregon through each SDK's experimental object storage client, comparing
# sha256, then gets a deleted key. It deletes every key it put and checks that
# none is left.
#
# The keyvalue walk (w22/m985, render-sdk-compat/keyvalue.py and keyvalue.mjs)
# runs each SDK's Key Value provider from outside bex with `redis` installed
# beside it: it provisions `sdk-compat-kv-<sdk>-<run>` on the free plan, open
# to 0.0.0.0/0, finds it, syncs its eviction policy, connects over TLS and
# deletes it. It is opt-in because each public store requests its own Let's
# Encrypt certificate, from the 50 a week bex.co gets (w4/m357).

cd "$(dirname "$0")/.."
: "${BEX_API_URL:?set BEX_API_URL to the bex-api origin}"
: "${RENDER_API_KEY:?set RENDER_API_KEY to a bex bearer token}"
: "${RENDER_WORKSPACE_ID:?set RENDER_WORKSPACE_ID to the fixture workspace}"
export BEX_API_URL="${BEX_API_URL%/}"

# The two languages release separately, so their newest versions differ.
python_sdk_version=1.17.0
typescript_sdk_version=1.18.0
only="${SDK_COMPAT_ONLY:-}"
suites=",${SDK_COMPAT_SUITE:-sandboxes,objects},"
for suite in ${suites//,/ }; do
  case "$suite" in sandboxes | objects | keyvalue) ;; *)
    echo "SDK_COMPAT_SUITE lists sandboxes, objects and keyvalue, comma-separated; got $suite" >&2
    exit 2
    ;;
  esac
done
has_suite() { [[ "$suites" == *",$1,"* ]]; }
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
status=0
hosting="${SDK_COMPAT_HOSTING:-}"
[ -z "$hosting" ] || only=python

# Each Key Value leg creates a free store, and a workspace holds one. A store
# the previous leg deleted reads 404 at once but holds that slot until its
# teardown finishes (w6/m129), so a leg first waits, for up to 5 minutes,
# until a dry-run free create (`?dryRun=true`, which creates nothing) is
# admitted. Any other refusal fails the leg at once.
kv_free_slot() {
  local code deadline=$((SECONDS + 300))
  (umask 077 && printf 'Authorization: Bearer %s\n' "$RENDER_API_KEY" >"$work/auth")
  while :; do
    code=$(curl -sS -o "$work/slot" -w '%{http_code}' -X POST -H @"$work/auth" -H 'Content-Type: application/json' \
      --data-binary "{\"name\":\"sdk-compat-kv-slot\",\"ownerId\":\"$RENDER_WORKSPACE_ID\",\"plan\":\"free\"}" \
      "$BEX_API_URL/v1/key-value?dryRun=true") || code=000
    [ "$code" = 200 ] && return 0
    if ! grep -q 'still being deleted' "$work/slot" || [ $SECONDS -ge $deadline ]; then
      echo "FAIL the workspace's free Key Value slot: a dry-run free create answered $code $(head -c 300 "$work/slot")"
      return 1
    fi
    sleep 5
  done
}
kv_leg() { kv_free_slot && "$@"; }

if [ -z "$only" ] || [ "$only" = python ]; then
  echo "==> Render Python SDK render-sdk==$python_sdk_version"
  python="${SDK_COMPAT_PYTHON:-python3}"
  if ! "$python" -c 'import sys; sys.exit(sys.version_info < (3, 11))'; then
    echo "render-sdk $python_sdk_version needs Python 3.11 or newer, and $python is $("$python" -V 2>&1); set SDK_COMPAT_PYTHON to one" >&2
    exit 2
  fi
  "$python" -m venv "$work/venv"
  packages=("render-sdk==$python_sdk_version")
  # The Key Value provider needs redis-py, which render-sdk's README installs
  # beside it.
  if [ -z "$hosting" ] && has_suite keyvalue; then packages+=(redis); fi
  "$work/venv/bin/pip" install --quiet --disable-pip-version-check "${packages[@]}"
  if [ -n "$hosting" ]; then
    "$work/venv/bin/python" -I scripts/render-sdk-compat/hosting.py || status=$((status + $?))
  else
    if has_suite sandboxes; then
      "$work/venv/bin/python" -I scripts/render-sdk-compat/scenario.py || status=$((status + $?))
    fi
    if has_suite objects; then
      "$work/venv/bin/python" -I scripts/render-sdk-compat/objects.py || status=$((status + $?))
    fi
    if has_suite keyvalue; then
      kv_leg "$work/venv/bin/python" -I scripts/render-sdk-compat/keyvalue.py || status=$((status + $?))
      if [ -n "${SDK_COMPAT_KV_INSIDE:-}" ]; then
        kv_leg bash scripts/render-sdk-compat/keyvalue-inside.sh || status=$((status + $?))
      fi
    fi
  fi
fi
if [ -z "$only" ] || [ "$only" = typescript ]; then
  echo "==> Render TypeScript SDK @renderinc/sdk@$typescript_sdk_version"
  mkdir -p "$work/ts"
  cp scripts/render-sdk-compat/scenario.mjs scripts/render-sdk-compat/objects.mjs scripts/render-sdk-compat/keyvalue.mjs "$work/ts/"
  # @renderinc/sdk depends on node-redis itself, for its Key Value provider.
  (cd "$work/ts" && npm init -y >/dev/null && npm install --silent --no-audit --no-fund "@renderinc/sdk@$typescript_sdk_version" >/dev/null)
  if has_suite sandboxes; then
    (cd "$work/ts" && node scenario.mjs) || status=$((status + $?))
  fi
  if has_suite objects; then
    (cd "$work/ts" && node objects.mjs) || status=$((status + $?))
  fi
  if has_suite keyvalue; then
    (cd "$work/ts" && kv_leg node keyvalue.mjs) || status=$((status + $?))
  fi
fi
exit "$status"
