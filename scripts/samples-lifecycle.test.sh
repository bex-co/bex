#!/usr/bin/env bash
# Pure-bash tests for samples-lifecycle.sh's cluster residue check (verify-gone
# step 3, w5/233). Production names an App "<workspace>-<name>" in its
# workspace's namespace, its pull Secret "reg-pull-<workspace>-<object name>"
# there and in bex-build, and its Zot user "app-<workspace>-<object name>". The
# check used to look for the bare service name in one fixed namespace, so it
# passed without looking at the App. Here the deploy leg reads the service from
# a fake bex-api, and a fake kubectl serves a fixture cluster under the
# production naming: each kind of leftover must FAIL the check, a cluster
# holding only another workspace's same-named App must PASS, and a kubectl that
# cannot look must never read as "gone".
set -euo pipefail
cd "$(dirname "$0")/.."

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

WS="tea-0000fixture000000000"    # the fixture service's workspace
OTHER="tea-0000otherws000000000" # another workspace with a same-named service
SRV="srv-0000fixture000000000"
CLUSTER="$tmp/cluster" # <ns>/pods/<pod> holds "key=value" label lines; <ns>/secrets/<name> its data
SERVICE_JSON=""        # what the fake bex-api answers for GET /v1/services/$SRV

# Fake Render CLI: `services create` answers the created service.
fake_render() { printf '{"id":"%s","name":"hello-go"}\n' "$SRV"; }

# Fake curl: serves GET /v1/services/$SRV from SERVICE_JSON, 404 otherwise.
curl() {
  printf '%s\n' "$*" >>"$tmp/curl.calls"
  case "${*: -1}" in
    */v1/services/"$SRV") printf '%s' "$SERVICE_JSON" ;;
    *) printf '{"message":"not found"}' ;;
  esac
}

_labels_match() {
  local file="$1" term terms
  IFS=',' read -ra terms <<<"$2"
  for term in "${terms[@]}"; do grep -qxF -- "$term" "$file" || return 1; done
}

# Fake kubectl over $CLUSTER: `get pods [-n NS|-A] -l SEL -o name`,
# `get secret NAME -n NS --ignore-not-found -o name` and
# `get secret NAME -o jsonpath={.data.htpasswd}`, exiting 1 on NotFound as
# kubectl does without --ignore-not-found. KUBE_DOWN fails every call;
# KUBE_GET_FAIL fails only `get`, as a forbidden or dropped list does.
kubectl() {
  printf '%s\n' "$*" >>"$tmp/kubectl.calls"
  if [ -n "${KUBE_DOWN:-}" ]; then echo "Unable to connect to the server: dial tcp: connection refused" >&2; return 1; fi
  local ns="" all=0 sel="" jsonpath="" kind="" name="" ignore=0
  while [ $# -gt 0 ]; do
    case "$1" in
      version) return 0 ;;
      config) echo fixture-context; return 0 ;;
      get) shift ;;
      -n) ns="$2"; shift 2 ;;
      -A) all=1; shift ;;
      -l) sel="$2"; shift 2 ;;
      -o) [[ "$2" == jsonpath=* ]] && jsonpath="${2#jsonpath=}"; shift 2 ;;
      --ignore-not-found) ignore=1; shift ;;
      *) if [ -z "$kind" ]; then kind="$1"; else name="$1"; fi; shift ;;
    esac
  done
  if [ -n "${KUBE_GET_FAIL:-}" ]; then echo 'Error from server (Forbidden): forbidden' >&2; return 1; fi
  case "$kind" in
    pods)
      local d f found=0
      for d in "$CLUSTER"/*/pods; do
        [ -d "$d" ] || continue
        [ "$all" -eq 1 ] || [ "$d" = "$CLUSTER/$ns/pods" ] || continue
        for f in "$d"/*; do
          [ -f "$f" ] && _labels_match "$f" "$sel" && { echo "pod/${f##*/}"; found=1; }
        done
      done
      [ "$found" -eq 1 ] || echo "No resources found in $ns namespace." >&2
      ;;
    secret)
      local f="$CLUSTER/$ns/secrets/$name"
      if [ ! -f "$f" ]; then
        [ "$ignore" -eq 1 ] && return 0
        echo "Error from server (NotFound): secrets \"$name\" not found" >&2
        return 1
      fi
      if [ "$jsonpath" = "{.data.htpasswd}" ]; then base64 <"$f" | tr -d '\n'; else echo "secret/$name"; fi
      ;;
    *) echo "fake kubectl: unexpected call" >&2; return 1 ;;
  esac
}

add_pod() { # add_pod <ns> <pod> <label>...
  mkdir -p "$CLUSTER/$1/pods"
  printf '%s\n' "${@:3}" >"$CLUSTER/$1/pods/$2"
}
add_secret() { # add_secret <ns> <name> [data]
  mkdir -p "$CLUSTER/$1/secrets"
  printf '%s' "${3-x}" >"$CLUSTER/$1/secrets/$2"
}
htpasswd_users() { # the Zot htpasswd file lists exactly these users
  local u data=""
  for u in "$@"; do data+="$u:\$2y\$05\$fixturehash"$'\n'; done
  add_secret bex-registry zot-htpasswd "$data"
}

# Another workspace's App with the same service name, stored the way production
# stores it, plus the platform's own htpasswd user: none of it is residue.
other_workspace_only() {
  rm -rf "$CLUSTER"
  add_pod "$OTHER" "$OTHER-hello-go-6d4f-abcde" "app.bex.co/app=$OTHER-hello-go" "bex.co/app-id=srv-0000otherws000000000"
  add_pod bex-build "build-$OTHER-hello-go-1" "app.bex.co/build=$OTHER-hello-go" "app.bex.co/workspace=$OTHER"
  add_secret "$OTHER" "reg-pull-$OTHER-$OTHER-hello-go"
  add_secret bex-build "reg-pull-$OTHER-$OTHER-hello-go"
  htpasswd_users bex-builder "app-$OTHER-$OTHER-hello-go"
}

export BASE_DOMAIN=fixture.test RENDER_HOST=https://api.fixture.test/v1/ RENDER_API_KEY=fixture-token
export RENDER_BIN=fake_render RESIDUE_KUBE=1
# Sourced, the script defines its functions and runs nothing.
# shellcheck source=/dev/null
source scripts/samples-lifecycle.sh >/dev/null

out="$tmp/out"
# check: the deploy leg (which reads where the App lives) and then the residue
# step of verify-gone, against the fixture cluster as it stands. FAILURES
# counts the residue step's failures only.
check() {
  : >"$tmp/kubectl.calls"
  : >"$tmp/curl.calls"
  load_spec hello-go
  leg_deploy >"$out" 2>&1
  FAILURES=0
  verify_no_residue >>"$out" 2>&1
}

fails=0
t_assert() {
  local description="$1"
  shift
  if "$@"; then
    echo "    ok: $description"
  else
    echo "FAIL: $description" >&2
    sed 's/^/      | /' "$out" >&2
    fails=$((fails + 1))
  fi
}
failed() { [ "$FAILURES" -gt 0 ]; }
passed() { [ "$FAILURES" -eq 0 ]; }
says() { grep -qF -- "$1" "$out"; }
no_get_calls() { ! grep -q 'get ' "$tmp/kubectl.calls"; }

SCOPED_JSON="{\"id\":\"$SRV\",\"name\":\"Hello Go\",\"immutableName\":\"hello-go\",\"ownerId\":\"$WS\",\"type\":\"web_service\"}"
APP="$WS-hello-go"

echo "==> production naming: the App is read from the API at deploy"
SERVICE_JSON="$SCOPED_JSON"
other_workspace_only
check
t_assert "the App is <ownerId>-<immutableName> in ns <ownerId>" test "$RES_NS/$RES_CR" = "$WS/$APP"
t_assert "only another workspace's same-named App: the check passes" passed
t_assert "it looked at the pull Secret's production name" says "gone: no Secret $WS/reg-pull-$WS-$APP"
t_assert "it looked at the Zot user's production name" says "gone: no htpasswd user app-$WS-$APP"

echo "==> a leftover pod or reg-pull Secret fails the check, and it passes once gone"
other_workspace_only
add_pod "$WS" "$APP-7c9d-xyz12" "app.bex.co/app=$APP" "app.bex.co/workspace=$WS" "bex.co/app-id=$SRV"
add_secret "$WS" "reg-pull-$WS-$APP"
check
t_assert "a leftover instance and pull Secret fail it" failed
t_assert "the pod is named" says "pods of App $WS/$APP still present: pod/$APP-7c9d-xyz12"
t_assert "the Secret is named" says "Secret $WS/reg-pull-$WS-$APP still present"
rm "$CLUSTER/$WS/pods/$APP-7c9d-xyz12"
check
t_assert "with the pod gone, the Secret alone still fails it" test "$FAILURES" -eq 1
rm "$CLUSTER/$WS/secrets/reg-pull-$WS-$APP"
check
t_assert "with both gone it passes" passed

echo "==> every other kind of leftover fails the check on its own"
other_workspace_only
add_pod "$WS" "$APP-predeploy-abc12" "app.bex.co/app=$APP" "app.bex.co/component=predeploy"
check
t_assert "a pre-deploy Job's pod (no service id label)" says "pods of App $WS/$APP still present"
other_workspace_only
add_pod default "$APP-7c9d-stray1" "app.bex.co/app=$APP" "bex.co/app-id=$SRV"
check
t_assert "an instance in another namespace" says "pods of service $SRV in any namespace still present"
other_workspace_only
add_pod bex-build "build-$APP-1" "app.bex.co/build=$APP" "app.bex.co/workspace=$WS"
check
t_assert "a build pod" says "build pods of $APP in ns/bex-build still present"
other_workspace_only
add_secret bex-build "reg-pull-$WS-$APP"
check
t_assert "the build namespace's copy of the pull Secret" says "Secret bex-build/reg-pull-$WS-$APP still present"
other_workspace_only
htpasswd_users bex-builder "app-$OTHER-$OTHER-hello-go" "app-$WS-$APP"
check
t_assert "the Zot htpasswd user" says "htpasswd user app-$WS-$APP still present"

echo "==> a check that cannot look never reads as gone"
other_workspace_only
export KUBE_GET_FAIL=1
check
unset KUBE_GET_FAIL
t_assert "kubectl get errors fail it" test "$FAILURES" -eq 6
t_assert "the error is shown" says "could not read pods of App $WS/$APP: Error from server (Forbidden)"
export KUBE_DOWN=1
check
unset KUBE_DOWN
t_assert "no reachable cluster fails it" says "kubectl reaches no cluster; nothing was checked"
t_assert "...as one failure" test "$FAILURES" -eq 1
other_workspace_only
rm "$CLUSTER/bex-registry/secrets/zot-htpasswd"
check
t_assert "an unreadable htpasswd file fails it" says "could not read the htpasswd file bex-registry/zot-htpasswd"
htpasswd_users
check
t_assert "an empty htpasswd file fails it" says "could not read the htpasswd file bex-registry/zot-htpasswd"
SERVICE_JSON='{"message":"service not found"}'
other_workspace_only
check
t_assert "a service the API does not describe fails it" says "was not read from the API at deploy; nothing was checked"
t_assert "...without listing anything" no_get_calls

echo "==> an unlabeled App (no ownerId) keeps its bare name in APPS_NAMESPACE"
SERVICE_JSON="{\"id\":\"$SRV\",\"name\":\"hello-go\",\"immutableName\":\"hello-go\"}"
rm -rf "$CLUSTER"
add_pod default hello-go-5b8f-qwert "app.bex.co/app=hello-go" "bex.co/app-id=$SRV"
add_secret default reg-pull-hello-go
htpasswd_users bex-builder app-hello-go
check
t_assert "resolved to default/hello-go" test "$RES_NS/$RES_CR" = "default/hello-go"
t_assert "its pod, Secret and Zot user fail it" says "Secret default/reg-pull-hello-go still present"
t_assert "...the Zot user too" says "htpasswd user app-hello-go still present"
rm -rf "$CLUSTER"
htpasswd_users bex-builder
check
t_assert "gone, it passes" passed

echo "==> RESIDUE_KUBE unset keeps the API-only path"
SERVICE_JSON="$SCOPED_JSON"
other_workspace_only
add_secret "$WS" "reg-pull-$WS-$APP"
RESIDUE_KUBE=""
check
RESIDUE_KUBE=1
t_assert "it passes with a note" says "residue check API-only"
t_assert "...touching no cluster" test ! -s "$tmp/kubectl.calls"
t_assert "...and reading no service" test ! -s "$tmp/curl.calls"

echo "==> BASE_DOMAIN's error names what to set"
msg="$(env -u BASE_DOMAIN bash scripts/samples-lifecycle.sh list 2>&1 >/dev/null || true)"
t_assert "it no longer says onbex.co hosts are disabled" test "${msg/disabled/}" = "$msg"
t_assert "it names the target's BEX_BASE_DOMAIN" grep -qF 'BEX_BASE_DOMAIN' <<<"$msg"

if [ "$fails" -ne 0 ]; then
  echo "$fails assertion(s) failed" >&2
  exit 1
fi
echo "all samples-lifecycle residue checks passed"
