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
#   SDK_COMPAT_SUITE=sandboxes,objects  the walks to run, comma-separated
#                                       (default both)
#   SDK_COMPAT_PYTHON                   the interpreter for the Python SDK, 3.11
#                                       or newer as render-sdk requires
#                                       (default python3)
#   SDK_COMPAT_IMAGE                    public linux/amd64 Alpine image to
#                                       import, with a WORKDIR it holds
#                                       (default docker.io/library/caddy:2-alpine)
#   SDK_COMPAT_IMAGE_WORKDIR            that image's WORKDIR (default /srv)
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
#
# Walks every sandbox method of both SDKs and every typed error bex can raise
# (see the scenario files): creates short-lived deny-all sandboxes, two sandbox
# groups, two imported images, snapshots, credentials and a project with two
# environments, and removes them all at the end. It also creates the shared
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

cd "$(dirname "$0")/.."
: "${BEX_API_URL:?set BEX_API_URL to the bex-api origin}"
: "${RENDER_API_KEY:?set RENDER_API_KEY to a bex bearer token}"
: "${RENDER_WORKSPACE_ID:?set RENDER_WORKSPACE_ID to the fixture workspace}"
export BEX_API_URL="${BEX_API_URL%/}"

# The two languages release separately, so their newest versions differ.
python_sdk_version=1.14.0
typescript_sdk_version=1.15.0
only="${SDK_COMPAT_ONLY:-}"
suites=",${SDK_COMPAT_SUITE:-sandboxes,objects},"
for suite in ${suites//,/ }; do
  case "$suite" in sandboxes | objects) ;; *)
    echo "SDK_COMPAT_SUITE lists sandboxes and objects, comma-separated; got $suite" >&2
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

if [ -z "$only" ] || [ "$only" = python ]; then
  echo "==> Render Python SDK render-sdk==$python_sdk_version"
  python="${SDK_COMPAT_PYTHON:-python3}"
  if ! "$python" -c 'import sys; sys.exit(sys.version_info < (3, 11))'; then
    echo "render-sdk $python_sdk_version needs Python 3.11 or newer, and $python is $("$python" -V 2>&1); set SDK_COMPAT_PYTHON to one" >&2
    exit 2
  fi
  "$python" -m venv "$work/venv"
  "$work/venv/bin/pip" install --quiet --disable-pip-version-check "render-sdk==$python_sdk_version"
  if [ -n "$hosting" ]; then
    "$work/venv/bin/python" -I scripts/render-sdk-compat/hosting.py || status=$((status + $?))
  else
    if has_suite sandboxes; then
      "$work/venv/bin/python" -I scripts/render-sdk-compat/scenario.py || status=$((status + $?))
    fi
    if has_suite objects; then
      "$work/venv/bin/python" -I scripts/render-sdk-compat/objects.py || status=$((status + $?))
    fi
  fi
fi
if [ -z "$only" ] || [ "$only" = typescript ]; then
  echo "==> Render TypeScript SDK @renderinc/sdk@$typescript_sdk_version"
  mkdir -p "$work/ts"
  cp scripts/render-sdk-compat/scenario.mjs scripts/render-sdk-compat/objects.mjs "$work/ts/"
  (cd "$work/ts" && npm init -y >/dev/null && npm install --silent --no-audit --no-fund "@renderinc/sdk@$typescript_sdk_version" >/dev/null)
  if has_suite sandboxes; then
    (cd "$work/ts" && node scenario.mjs) || status=$((status + $?))
  fi
  if has_suite objects; then
    (cd "$work/ts" && node objects.mjs) || status=$((status + $?))
  fi
fi
exit "$status"
