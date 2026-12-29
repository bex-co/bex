#!/usr/bin/env bash
set -euo pipefail

# Render's Python SDK Key Value provider from inside a bex service (w22/m985).
# render-sdk-compat.sh runs this when SDK_COMPAT_KV_INSIDE=1.
#
# Creates a free Key Value store `sdk-compat-kv-inside-<run>` and a free web
# service `sdk-compat-kv-svc-<run>` from a public Python image, whose start
# command installs the pinned render-sdk with redis and runs
# keyvalue_service.py. Inside the service RENDER=true, so the provider reads
# the store's internal URL. The service's response must show that URL
# (`redis://<store id>:6379`, no password) and the value it set, read back.
# The service and the store are deleted however the run ends; the API key
# given to the service is the caller's, so revoke it afterwards.
#
# Required: BEX_API_URL (bex-api origin, no /v1), RENDER_API_KEY,
# RENDER_WORKSPACE_ID. Optional: SDK_COMPAT_INSIDE_IMAGE (default
# docker.io/library/python:3.13-slim).
# Prints `PASS <step>` / `FAIL <step>: <error>`; exits with the failure count.

cd "$(dirname "$0")/../.."
: "${BEX_API_URL:?set BEX_API_URL to the bex-api origin}"
: "${RENDER_API_KEY:?set RENDER_API_KEY to a bex bearer token}"
: "${RENDER_WORKSPACE_ID:?set RENDER_WORKSPACE_ID to the fixture workspace}"
base="${BEX_API_URL%/}/v1"
image="${SDK_COMPAT_INSIDE_IMAGE:-docker.io/library/python:3.13-slim}"
python_sdk_version=$(sed -n 's/^python_sdk_version=//p' scripts/render-sdk-compat.sh)
run=$(openssl rand -hex 3)
store_name="sdk-compat-kv-inside-$run"
service_name="sdk-compat-kv-svc-$run"
work=$(mktemp -d)
store_id=""
service_id=""
failures=0
# The token goes to curl in a header file and a request body on stdin, and to
# jq in the environment, never in argv.
umask 077
printf 'Authorization: Bearer %s\n' "$RENDER_API_KEY" >"$work/auth"

api() { # method path [json body]; prints the body, fails on a non-2xx status
  local code data=()
  [ $# -lt 3 ] || data=(--data-binary @-)
  code=$(curl -sS -o "$work/body" -w '%{http_code}' -X "$1" -H @"$work/auth" \
    -H 'Content-Type: application/json' ${data[@]+"${data[@]}"} "$base$2" <<<"${3:-}")
  if [ "${code:0:1}" != 2 ]; then
    echo "$1 $2 -> $code $(head -c 300 "$work/body")" >&2
    return 1
  fi
  cat "$work/body"
}

cleanup() {
  if [ -n "$service_id" ]; then
    api DELETE "/services/$service_id" >/dev/null || echo "cleanup: could not delete $service_id" >&2
  fi
  if [ -n "$store_id" ]; then
    api DELETE "/key-value/$store_id" >/dev/null || echo "cleanup: could not delete $store_id" >&2
  fi
  rm -rf "$work"
}
trap cleanup EXIT

pass() { echo "PASS $1${2:+ ($2)}"; }
fail() {
  echo "FAIL $1: $2"
  failures=$((failures + 1))
}

until_status() { # what, seconds, command printing a status, wanted, failed-statuses regex
  local deadline=$((SECONDS + $2)) status=""
  while [ $SECONDS -lt $deadline ]; do
    status=$($3 || true)
    [ "$status" = "$4" ] && return 0
    if [ -n "$status" ] && [[ $status =~ $5 ]]; then
      echo "$1 reached $status" >&2
      return 1
    fi
    sleep 5
  done
  echo "$1 still ${status:-unknown} after $2 s" >&2
  return 1
}
store_status() { api GET "/key-value/$store_id" | jq -r .status; }
deploy_status() { api GET "/services/$service_id/deploys?limit=1" | jq -r '.[0].deploy.status // empty'; }

echo "store $store_name and service $service_name in $RENDER_WORKSPACE_ID"
body=$(jq -nc --arg name "$store_name" --arg owner "$RENDER_WORKSPACE_ID" '{name: $name, ownerId: $owner, plan: "free"}')
if store_id=$(api POST /key-value "$body" | jq -r .id) && until_status "$store_id" 600 store_status available '^(unavailable|suspended|deleting)$'; then
  pass "a free store, available" "$store_id"
else
  fail "a free store, available" "see above"
  exit "$failures"
fi

start="sh -c 'pip install --quiet --disable-pip-version-check render-sdk==$python_sdk_version redis && exec python -c \"\$KV_SERVICE_PY\"'"
body=$(jq -nc --arg name "$service_name" --arg owner "$RENDER_WORKSPACE_ID" --arg image "$image" \
  --arg start "$start" --arg store "$store_name" \
  --rawfile script scripts/render-sdk-compat/keyvalue_service.py \
  '{type: "web_service", name: $name, ownerId: $owner, image: {ownerId: $owner, imagePath: $image},
    serviceDetails: {runtime: "image", plan: "free", envSpecificDetails: {dockerCommand: $start}},
    envVars: [{key: "RENDER_API_KEY", value: env.RENDER_API_KEY}, {key: "RENDER_WORKSPACE_ID", value: $owner},
              {key: "KV_NAME", value: $store}, {key: "KV_SERVICE_PY", value: $script}]}')
if created=$(api POST /services "$body") && service_id=$(jq -r .service.id <<<"$created") &&
  until_status "$service_id" 900 deploy_status live '^(build_failed|update_failed|canceled|deactivated|pre_deploy_failed)$'; then
  pass "a free web service from $image, live" "$service_id"
else
  fail "a free web service from $image, live" "see above"
  exit "$failures"
fi

url=$(api GET "/services/$service_id" | jq -r .serviceDetails.url)
got=""
for _ in $(seq 1 30); do
  got=$(curl -sS --max-time 60 "$url/" || true)
  jq -e .got <<<"$got" >/dev/null 2>&1 && break
  sleep 5
done
want="redis://$store_id:6379"
if jq -e --arg host "$store_id" '.render == "true" and .host == $host and .port == 6379 and .scheme == "redis"
    and .credentialed == false and .set == .got' <<<"$got" >/dev/null 2>&1; then
  pass "the provider inside the service reads $want and SET/GET through it" "$(jq -c '{render, host, port, scheme, credentialed, set, got}' <<<"$got")"
else
  fail "the provider inside the service reads $want and SET/GET through it" "$url/ answered ${got:0:300}"
fi

if api DELETE "/services/$service_id" >/dev/null; then
  service_id=""
  pass "delete the service"
else
  fail "delete the service" "see above"
fi
if api DELETE "/key-value/$store_id" >/dev/null; then
  store_id=""
  pass "delete the store"
else
  fail "delete the store" "see above"
fi
exit "$failures"
