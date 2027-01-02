#!/usr/bin/env bash
# Unit test for scripts/ops/deploy-superseded.sh (w1/m59): pins the supersession
# path-filter/diff logic against a throwaway git repo, so a drift that would
# either pin stale images or falsely skip a build fails CI, not prod.
set -euo pipefail

SCRIPT="$(cd "$(dirname "$0")" && pwd)/deploy-superseded.sh"
[ -x "$SCRIPT" ] || { echo "FAIL: $SCRIPT not executable" >&2; exit 1; }

fails=0
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# A bare "origin" plus a working clone, isolated from the real repo/user config.
export GIT_CONFIG_GLOBAL="$tmp/gitconfig" GIT_CONFIG_SYSTEM=/dev/null
git config --global user.email t@t && git config --global user.name t
git config --global init.defaultBranch main
git init --bare -q "$tmp/origin.git"
git clone -q "$tmp/origin.git" "$tmp/wt"
cd "$tmp/wt"

seed() { # create a file at $1 with content $2, committing under a fresh dir tree
  mkdir -p "$(dirname "$1")"
  printf '%s\n' "$2" >"$1"
  git add -A && git commit -qm "$3"
}

# Base commit carries one file in a filtered path; push it as origin/main.
seed lego/app/main.go "package app // v1" "base"
seed lego/cli/main.go "package main // CLI v1" "base CLI"
# bex.yaml carries seven generated pins (w6/m470, w37/m1136, ADR134, ADR104,
# w33/m1199): <controller> <kv> <pg> <static-server> [agent image]
# [hand-off agent] [shared-filesystems agent] digit.
bex_yaml() {
  printf 'images:\n  - controller=ghcr.io/x@sha256:%s\n  - kv-sni-proxy=ghcr.io/x@sha256:%s\n  - pg-sni-proxy=ghcr.io/x@sha256:%s\n  - static-server=ghcr.io/x@sha256:%s\n  - apiserver-handoff=ghcr.io/x@sha256:%s\n  - sfs-agent=ghcr.io/x@sha256:%s\n  - agent-image=ghcr.io/bex-co/bex-agent-sandbox@sha256:%s' \
    "$(printf "$1%.0s" {1..64})" "$(printf "$2%.0s" {1..64})" "$(printf "$3%.0s" {1..64})" "$(printf "$4%.0s" {1..64})" "$(printf "${6:-a}%.0s" {1..64})" "$(printf "${7:-a}%.0s" {1..64})" "$(printf "${5:-a}%.0s" {1..64})"
}
seed deploy/gitops/base/bex.yaml "$(bex_yaml a a a a)" "base bex.yaml"
seed deploy/gitops/base/dashboard.yaml $'images:\n  - dashboard=ghcr.io/x@sha256:'"$(printf 'a%.0s' {1..64})" "base dashboard.yaml"
seed deploy/opensandbox/kustomization.yaml \
  $'images:\n  - name: opensandbox-server\n    newName: ghcr.io/x\n    digest: sha256:'"$(printf 'a%.0s' {1..64})" \
  "base opensandbox kustomization"
controller_values() {
  printf 'controller:\n  image:\n    repository: ghcr.io/x/controller\n    tag: %s@sha256:%s\n  snapshot:\n    imageCommitterImage: "%s@sha256:%s"' \
    "$1" "$(printf "$2%.0s" {1..64})" "$3" "$(printf "$4%.0s" {1..64})"
}
seed deploy/gitops/base/values/opensandbox-controller.values.yaml \
  "$(controller_values v0.2.0-bex-snapjobns-terminalpod a ghcr.io/x/controller:image-committer-v0.1.0-bex-freezefirst a)" \
  "base OpenSandbox controller values"
git push -q origin main
BASE="$(git rev-parse HEAD)"

# assert <label> <expected-rc> — reset origin to BASE, run the case body (which
# advances origin/main), then run the script with SHA=BASE and check its rc.
run_case() {
  local label="$1" want="$2"; shift 2
  git push -qf origin "$BASE":main # reset origin/main to the base
  "$@"                              # case body advances origin/main (or not)
  local output
  set +e
  output="$("$SCRIPT" "$BASE" 2>&1)"
  local got=$?
  set -e
  if [ "$got" -ne "$want" ]; then
    echo "FAIL: $label — exit $got, want $want" >&2
    [ -z "$output" ] || echo "$output" >&2
    fails=$((fails + 1))
  else
    echo "ok: $label (exit $got)"
  fi
}

advance() { # commit $2 at path $1 on top of origin/main and push
  git fetch -q origin main && git reset -q --hard origin/main
  seed "$1" "$2" "advance $1"
  git push -q origin main
}

advance_with_source() {
  advance lego/backend/cmd/api/main.go "package main // newer source"
  advance "$@"
}

advance_with_cli() {
  advance lego/cli/internal/launch/launch.go "package launch // CLI update"
  advance "$@"
}

rename_input() {
  git fetch -q origin main && git reset -q --hard origin/main
  mkdir -p "$(dirname "$2")"
  git mv "$1" "$2"
  git commit -qm "rename $1 to $2"
  git push -q origin main
}

remove_cli() {
  git fetch -q origin main && git reset -q --hard origin/main
  git rm -q lego/cli/main.go
  git commit -qm "remove CLI file"
  git push -q origin main
}

# current: origin/main unchanged from BASE → exit 1
run_case "current (no drift)" 1 true
# CLI releases do not schedule a replacement platform deploy.
run_case "CLI-only root file (excluded)" 1 advance lego/cli/go.mod "module cli"
run_case "CLI-only nested file (excluded)" 1 advance lego/cli/internal/launch/launch.go "package launch"
run_case "CLI-only deletion (excluded)" 1 remove_cli
run_case "platform file renamed into CLI" 3 rename_input lego/app/main.go lego/cli/internal/moved/main.go
run_case "CLI file renamed into platform" 3 rename_input lego/cli/main.go lego/backend/cmd/moved/main.go
run_case "CLI plus backend change" 3 advance_with_cli lego/backend/cmd/api/main.go "package main"
run_case "CLI plus dashboard change" 3 advance_with_cli dashboard/src/routes/index.tsx "export default function Home() {}"
# newer image source only → exit 3: a newer run is queued, and these images
# are safe to pin onto the unchanged manifests (w1/116)
run_case "newer source: lego change" 3 advance lego/app/main.go "package app // v2"
run_case "newer source: dashboard change" 3 advance dashboard/src/app.tsx "export {}"
# Newer manifests are already live through Argo on the older pinned images, so
# these images narrow the gap: pin them (exit 4) rather than starve (w4/439).
run_case "newer manifests: operator config (CRD) change" 4 advance lego/operator/config/crd/bases/apps.yaml "kind: CustomResourceDefinition"
run_case "newer manifests: gitops manifest change" 4 advance deploy/gitops/base/other.yaml "kind: ConfigMap"
run_case "newer manifests: manifest plus source change" 4 advance_with_source deploy/opensandbox/extra.yaml "kind: ConfigMap"
run_case "newer manifests: deploy.yml change" 4 advance .github/workflows/deploy.yml "name: deploy v2"
# a preceding run's generated digest write-back (bex.yaml digest only) → exit 1
run_case "generated digest only (excluded)" 1 advance deploy/gitops/base/bex.yaml "$(bex_yaml b b b b)"
run_case "CLI plus generated platform digest only (excluded)" 1 advance_with_cli deploy/gitops/base/bex.yaml "$(bex_yaml b b b b)"
# w6/m470: a write-back that moves controller= and holds both SNI proxy pins,
# or moves one SNI pin alone, is still only digests.
run_case "controller pin moved, SNI pins held (excluded)" 1 advance deploy/gitops/base/bex.yaml "$(bex_yaml b a a b)"
run_case "an SNI pin moved alone (excluded)" 1 advance deploy/gitops/base/bex.yaml "$(bex_yaml a b a a)"
# w37/m1136: so is one that holds the static server's pin, or moves it alone.
run_case "controller pin moved, static-server pin held (excluded)" 1 advance deploy/gitops/base/bex.yaml "$(bex_yaml b b b a)"
run_case "the static-server pin moved alone (excluded)" 1 advance deploy/gitops/base/bex.yaml "$(bex_yaml a a a b)"
# ADR134: and so is one that holds the hand-off agent's pin, or moves it alone.
run_case "controller pin moved, apiserver-handoff pin held (excluded)" 1 advance deploy/gitops/base/bex.yaml "$(bex_yaml b b b b b a)"
run_case "the apiserver-handoff pin moved alone (excluded)" 1 advance deploy/gitops/base/bex.yaml "$(bex_yaml a a a a a b)"
run_case "apiserver-handoff pin removed is a reshape" 0 advance deploy/gitops/base/bex.yaml \
  "$(bex_yaml a a a a | grep -v apiserver-handoff)"
# ADR104: and one that holds the shared-filesystems agent's pin, or moves it alone.
run_case "controller pin moved, sfs-agent pin held (excluded)" 1 advance deploy/gitops/base/bex.yaml "$(bex_yaml b b b b b b a)"
run_case "the sfs-agent pin moved alone (excluded)" 1 advance deploy/gitops/base/bex.yaml "$(bex_yaml a a a a a a b)"
run_case "sfs-agent pin removed is a reshape" 0 advance deploy/gitops/base/bex.yaml \
  "$(bex_yaml a a a a | grep -v sfs-agent)"
# w33/m1199: the agent image is pinned beside them.
run_case "the agent image's pin moved with the others (excluded)" 1 advance deploy/gitops/base/bex.yaml "$(bex_yaml b b b b b)"
run_case "the agent image's pin moved alone (excluded)" 1 advance deploy/gitops/base/bex.yaml "$(bex_yaml a a a a b)"
run_case "agent image pin removed is a reshape" 0 advance deploy/gitops/base/bex.yaml "$(bex_yaml a a a a | grep -v agent-image)"
run_case "agent image pin moved to another image is a reshape" 0 advance deploy/gitops/base/bex.yaml \
  "$(bex_yaml a a a a | sed 's#bex-agent-sandbox@#other-image@#')"
# A renamed or missing held pin is a reshape: the write-back would target the wrong line.
run_case "SNI pin renamed is a reshape" 0 advance deploy/gitops/base/bex.yaml \
  "$(bex_yaml a a a a | sed 's/kv-sni-proxy=/kv-proxy=/')"
run_case "SNI pin removed is a reshape" 0 advance deploy/gitops/base/bex.yaml \
  "$(bex_yaml a a a a | grep -v pg-sni-proxy)"
run_case "SNI pin repeated is a reshape" 0 advance deploy/gitops/base/bex.yaml \
  "$(bex_yaml a a a a; printf '\n  - pg-sni-proxy=ghcr.io/x@sha256:%s' "$(printf 'c%.0s' {1..64})")"
run_case "SNI pin moved to another image is a reshape" 0 advance deploy/gitops/base/bex.yaml \
  "$(bex_yaml a a a a | sed 's#pg-sni-proxy=ghcr.io/x#pg-sni-proxy=ghcr.io/y#')"
run_case "static-server pin removed is a reshape" 0 advance deploy/gitops/base/bex.yaml \
  "$(bex_yaml a a a a | grep -v static-server)"
run_case "static-server pin repeated is a reshape" 0 advance deploy/gitops/base/bex.yaml \
  "$(bex_yaml a a a a; printf '\n  - static-server=ghcr.io/x@sha256:%s' "$(printf 'c%.0s' {1..64})")"
# Anything else in bex.yaml is an ordinary manifest change, pinned like one (w4/465).
run_case "bex.yaml drift beyond its seven digests" 4 advance deploy/gitops/base/bex.yaml \
  "$(bex_yaml b a a a; printf '\nsyncPolicy: {}')"
# the patched controller's and image-committer's generated digest write-backs are excluded too
run_case "generated controller digest only (excluded)" 1 advance \
  deploy/gitops/base/values/opensandbox-controller.values.yaml \
  "$(controller_values v0.2.0-bex-snapjobns-terminalpod b ghcr.io/x/controller:image-committer-v0.1.0-bex-freezefirst b)"
run_case "controller tag change is substantive" 0 advance \
  deploy/gitops/base/values/opensandbox-controller.values.yaml \
  "$(controller_values v0.2.0-bex-next b ghcr.io/x/controller:image-committer-v0.1.0-bex-freezefirst a)"
run_case "committer tag change is substantive" 0 advance \
  deploy/gitops/base/values/opensandbox-controller.values.yaml \
  "$(controller_values v0.2.0-bex-snapjobns-terminalpod a ghcr.io/x/controller:image-committer-next b)"
# The agent image was pinned in config/api until w33/m1199: that file is an
# ordinary manifest now.
run_case "config/api is no generated field" 4 advance lego/operator/config/api/deployment.yaml \
  "  value: ghcr.io/bex-co/bex-agent-sandbox@sha256:$(printf 'd%.0s' {1..64})"
# a non-deploy-triggering change (docs) → exit 1
run_case "non-triggering (docs)" 1 advance docs/notes.md "hello"

pin() { # the write-back's commit pinning producer $1, on top of origin/main
  git fetch -q origin main && git reset -q --hard origin/main
  local digest
  digest="$(printf '%s' "$1" | sha256sum | cut -c1-64)"
  printf 'images:\n  - controller=ghcr.io/x@sha256:%s\n  - kv-sni-proxy=ghcr.io/x@sha256:%s\n  - pg-sni-proxy=ghcr.io/x@sha256:%s\n  - static-server=ghcr.io/x@sha256:%s\n  - apiserver-handoff=ghcr.io/x@sha256:%s\n  - sfs-agent=ghcr.io/x@sha256:%s\n  - agent-image=ghcr.io/bex-co/bex-agent-sandbox@sha256:%s\n' \
    "$digest" "$digest" "$digest" "$digest" "$digest" "$digest" "$digest" >deploy/gitops/base/bex.yaml
  git add -A && git commit -qm "chore(deploy): pin platform images to ${1::12} [skip ci]"
  git push -q origin main
}

# A re-run of an old run must never roll production back over a newer pin.
pin_newer_producer() {
  advance lego/app/main.go "package app // newer"
  pin "$(git rev-parse HEAD)"
  advance deploy/gitops/base/other.yaml "kind: ConfigMap # newer"
}
run_case "older than the current pin" 0 pin_newer_producer
pin_this_producer() {
  pin "$BASE"
  advance deploy/gitops/base/other.yaml "kind: ConfigMap # after pin"
}
run_case "newer manifests after this commit's own pin" 4 pin_this_producer

# A reshaped field supersedes the runs before it, never the commit that
# reshaped it: that one's run pins and does every step the others skipped.
git push -qf origin "$BASE":main
pin "$BASE"
advance deploy/gitops/base/bex.yaml "$(bex_yaml a a a a | sed 's#pg-sni-proxy=ghcr.io/x#pg-sni-proxy=ghcr.io/y#')"
reshaped="$(git rev-parse HEAD)"
advance lego/app/main.go "package app // after the reshape"
for case in "$BASE 0" "$reshaped 3"; do
  got=0
  "$SCRIPT" "${case% *}" >/dev/null 2>&1 || got=$?
  if [ "$got" -ne "${case#* }" ]; then
    echo "FAIL: a run at ${case% *} around the reshape $reshaped — exit $got, want ${case#* }" >&2
    fails=$((fails + 1))
  fi
done
echo "ok: a reshape supersedes the run before it and not its own"

# w4/439: under steady manifest pushes, each finished run still pins. Every
# run's build overlaps a manifest commit and a source commit; each must pin, so
# production trails main by at most one run.
git push -qf origin "$BASE":main
producer="$BASE"
for round in 1 2 3; do
  advance deploy/gitops/base/other.yaml "kind: ConfigMap # round $round"
  advance lego/app/main.go "package app // round $round"
  next="$(git rev-parse HEAD)"
  set +e
  "$SCRIPT" "$producer" >/dev/null 2>&1
  got=$?
  set -e
  if [ "$got" -ne 4 ]; then
    echo "FAIL: steady manifest pushes round $round — exit $got, want 4 (pin)" >&2
    fails=$((fails + 1))
  fi
  pin "$producer"
  producer="$next"
done
echo "ok: steady manifest pushes pin every run"

# w2/050: the message names the commit that moved the manifests, not a newer
# docs-only tip that merely sits on top of it.
git push -qf origin "$BASE":main
advance lego/operator/config/crd/bases/apps.yaml "kind: CustomResourceDefinition # v2"
manifest_commit="$(git rev-parse --short HEAD)"
advance docs/notes.md "docs on top"
docs_tip="$(git rev-parse --short HEAD)"
set +e
named="$("$SCRIPT" "$BASE" 2>&1)"
set -e
if [[ "$named" == *"changed by: $manifest_commit"* && "$named" != *"$docs_tip"* ]]; then
  echo "ok: superseded message names the manifest commit, not the docs tip"
else
  echo "FAIL: superseded message should name $manifest_commit and not $docs_tip, got: $named" >&2
  fails=$((fails + 1))
fi

# Run deploy.yml's actual write-back against the same local origin. The other
# clone advances main between the bot's commit and push, once or on every try.
cat >"$tmp/write-back.sh" <<'SH'
sleep() { :; }
# The step runs on Linux, whose sed -i takes no suffix; macOS's needs one.
if ! sed --version >/dev/null 2>&1; then
  sed() {
    local arg args=()
    for arg; do
      case "$arg" in
        -i | -[A-Za-z]*i) [ "$arg" = -i ] || args+=("${arg%i}"); args+=(-i '') ;;
        *) args+=("$arg") ;;
      esac
    done
    command sed "${args[@]}"
  }
fi
git() {
  if [ "$1" = push ]; then
    echo push >>attempts
    if [ "$RACE" = always ] || [ "$(wc -l <attempts)" -eq 1 ]; then
      case "$RACE" in
        refused) echo 'push refused' >&2; return 1 ;;
        # Any other remote rejection is not a stale tip and stays fatal.
        declined)
          printf 'To origin\n!\tHEAD:refs/heads/main\t[remote rejected] (protected branch hook declined)\nDone\n'
          return 1 ;;
        manifest) echo 'replicas: 2' >>../wt/deploy/gitops/base/bex.yaml ;;
        reshape) echo '  - controller=ghcr.io/x@'"$OP_DIGEST" >>../wt/deploy/gitops/base/bex.yaml ;;
        *) echo docs >>../wt/notes.md ;;
      esac
      command git -C ../wt add -A
      command git -C ../wt commit -qm 'concurrent change'
      command git -C ../wt push -q origin main
      # With the new commit already known, Git reports non-fast-forward.
      if [ "$RACE" = known ]; then command git fetch -q origin main; fi
      # When main moves while GitHub applies the push, it cannot lock the ref
      # (run 50691286928).
      if [ "$RACE" = locked ]; then
        printf "To origin\n!\tHEAD:refs/heads/main\t[remote rejected] (cannot lock ref 'refs/heads/main': is at %s but expected %s)\nDone\n" \
          "$(command git -C ../wt rev-parse HEAD)" "$(command git rev-parse origin/main)"
        return 1
      fi
    fi
  fi
  command git "$@"
}
export -f git # push-main.sh pushes from a process of its own
SH
awk '
  /- name: pin image digests in GitOps/ { step=1 }
  step && /^        run: \|$/ { body=1; next }
  body && NF && !/^          / { exit }
  body { sub(/^          /, ""); print }
' "$(dirname "$SCRIPT")/../../.github/workflows/deploy.yml" >>"$tmp/write-back.sh"

write_back_case() (
  local mode=$1 expected=$2 count=$3 rc=0
  git reset -q --hard "$BASE"
  git push -qf origin "$BASE":main
  git clone -q "$tmp/origin.git" "$tmp/runner-$mode"
  cd "$tmp/runner-$mode"
  git switch -q --detach "$BASE"
  # A newer run pins while this one, already checked out, waits for its turn.
  if [ "$mode" = newer ]; then (cd "$tmp/wt" && pin_newer_producer); fi
  mkdir -p scripts/ops
  cp -R "$SCRIPT" "$(dirname "$SCRIPT")"/{operator-pins.sh,push-main.sh,lib} scripts/ops/
  : >attempts
  export GITHUB_SHA="$BASE" GITHUB_ENV="$PWD/env" RACE="$mode" UNCHANGED_PINS=""
  export IMAGE=ghcr.io/x DASHBOARD_IMAGE=ghcr.io/x AGENT_SANDBOX_IMAGE=ghcr.io/bex-co/bex-agent-sandbox
  export OPENSANDBOX_CONTROLLER_IMAGE=ghcr.io/x/controller OPENSANDBOX_CONTROLLER_TAG=v0.2.0-bex-snapjobns-terminalpod
  export OPENSANDBOX_IMAGE_COMMITTER_TAG=image-committer-v0.1.0-bex-freezefirst
  digest="sha256:$(printf 'd%.0s' {1..64})"
  export OP_DIGEST="$digest" DASH_DIGEST="$digest" OPENSANDBOX_DIGEST="$digest"
  export CONTROLLER_DIGEST="$digest" COMMITTER_DIGEST="$digest" AGENT_DIGEST="$digest"
  bash -e "$tmp/write-back.sh" >output 2>&1 || rc=$?
  if [ "$rc" -ne "$expected" ] || [ "$(wc -l <attempts)" -ne "$count" ]; then
    cat output >&2
    echo "FAIL: $mode write-back exited $rc after $(wc -l <attempts) pushes, want $expected after $count" >&2
    exit 1
  fi
  case "$mode" in
    once|known|locked)
      [ "$(git rev-list --count "$BASE..origin/main")" = 2 ]
      git show origin/main:deploy/gitops/base/bex.yaml | grep -qF "controller=$IMAGE@$digest"
      git show origin/main:deploy/gitops/base/bex.yaml | grep -qF "agent-image=$AGENT_SANDBOX_IMAGE@$digest"
      [ -z "$(git log --format= --name-only "$BASE..origin/main" -- lego/operator/config)" ]
      [ "$(grep -c '^OPERATOR_IMAGE=' env)" = 1 ]
      # A repeat with all digests pinned still publishes rollout values.
      # shellcheck disable=SC2238 # a file named env
      : >env
      bash -e "$tmp/write-back.sh" >output 2>&1
      [ "$(wc -l <attempts)" -eq "$count" ]
      grep -qxF "OPERATOR_IMAGE=$IMAGE@$digest" env
      grep -qxF "DASHBOARD_PINNED_IMAGE=$DASHBOARD_IMAGE@$digest" env
      ;;
    manifest) grep -q 'changed beyond its generated digest' output ;;
    reshape | newer) grep -qx 'SUPERSEDED=true' env ;;
  esac
  if [ "$rc" -ne 0 ]; then [ ! -s env ]; fi
  echo "ok: write-back $mode (push attempts: $count)"
)
write_back_case once 0 2
write_back_case known 0 2
write_back_case locked 0 2
write_back_case manifest 1 1
write_back_case reshape 0 1
write_back_case newer 0 0
write_back_case refused 1 1
write_back_case declined 1 1
write_back_case always 1 5

if [ "$fails" -eq 0 ]; then
  echo "PASS: deploy-superseded.sh"
else
  echo "FAIL: $fails case(s)" >&2
  exit 1
fi
