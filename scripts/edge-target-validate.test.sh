#!/usr/bin/env bash
# Self-test for scripts/edge-target-validate.sh (w37/m1150/t005). It passes on
# the real main.tf and infra.yml, and fails, naming the fault, on a copy changed
# one fact at a time: the selector broadened back to every worker or otherwise
# changed, create_before_destroy or the wait between the two targets taken
# away, and a workflow selector literal that disagrees or is gone.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "$here/.." && pwd)"
SCRIPT="$here/edge-target-validate.sh"

fails=0
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

run() {
  TERRAFORM_MAIN="$1/main.tf" INFRA_WORKFLOW="$1/infra.yml" bash "$SCRIPT" 2>&1
}

out="$(TERRAFORM_MAIN="$root/infra/terraform/main.tf" INFRA_WORKFLOW="$root/.github/workflows/infra.yml" bash "$SCRIPT" 2>&1)" || {
  echo "FAIL [real files]: $out" >&2
  exit 1
}
echo "ok [real files]"

# refuses <label> <file: main.tf|infra.yml> <sed edit> <message>
refuses() {
  local label="$1" file="$2" edit="$3" message="$4" dir="$tmp/$1"
  mkdir -p "$dir"
  cp "$root/infra/terraform/main.tf" "$dir/main.tf"
  cp "$root/.github/workflows/infra.yml" "$dir/infra.yml"
  cp "$dir/$file" "$dir/$file.orig"
  sed -i -E "$edit" "$dir/$file"
  if cmp -s "$dir/$file" "$dir/$file.orig"; then
    echo "FAIL [$label]: the edit changed nothing: $edit" >&2
    fails=$((fails + 1))
    return
  fi
  local got=0
  out="$(run "$dir")" || got=$?
  if [ "$got" -eq 0 ]; then
    echo "FAIL [$label]: passed with: $edit" >&2
    fails=$((fails + 1))
  elif [[ "$out" != *"$message"* ]]; then
    echo "FAIL [$label]: did not say '$message': $out" >&2
    fails=$((fails + 1))
  else
    echo "ok [$label]"
  fi
}

refuses broadened main.tf \
  's#label_selector   = "caph-cluster-bex=owned,machine_type=worker,bex.co/edge=true"#label_selector   = "caph-cluster-bex=owned,machine_type=worker"#' \
  "lacks bex.co/edge=true"
refuses broadened-to-cluster main.tf \
  's#label_selector   = "caph-cluster-bex=owned,machine_type=worker,bex.co/edge=true"#label_selector   = "caph-cluster-bex"#' \
  "lacks bex.co/edge=true"
refuses edge-label-false main.tf \
  's#bex.co/edge=true"#bex.co/edge=false"#' \
  "lacks bex.co/edge=true"
refuses another-pool main.tf \
  's#bex.co/edge=true"#bex.co/edge=true,nodepool=bex-tenant-0"#' \
  "want exactly 'caph-cluster-bex=owned,machine_type=worker,bex.co/edge=true'"
refuses public-ip main.tf \
  '/^resource "hcloud_load_balancer_target" "traefik_workers"/,/^}/s#use_private_ip   = true#use_private_ip   = false#' \
  "use_private_ip = true"
refuses no-create-before-destroy main.tf \
  '/^resource "hcloud_load_balancer_target" "traefik_workers"/,/^}/s#create_before_destroy = true#create_before_destroy = false#' \
  "must be create_before_destroy"
refuses no-wait main.tf \
  's#^resource "terraform_data" "traefik_workers_ready" \{#resource "terraform_data" "renamed" {#' \
  "no terraform_data.traefik_workers_ready"
refuses wait-not-replaced main.tf \
  's#triggers_replace = \[hcloud_load_balancer_target.traefik_workers\[0\].id\]#triggers_replace = []#' \
  "triggers_replace on its id"
refuses wait-runs-nothing main.tf \
  's#scripts/ops/edge-target-wait.sh#scripts/ops/true.sh#' \
  "must run scripts/ops/edge-target-wait.sh"
refuses workflow-broadened infra.yml \
  "0,/selector='caph-cluster-bex=owned,machine_type=worker,bex.co\/edge=true'/s//selector='caph-cluster-bex=owned,machine_type=worker'/" \
  "names the edge selector 'caph-cluster-bex=owned,machine_type=worker'"
refuses workflow-literal-gone infra.yml \
  "0,/selector='caph-cluster-bex=owned,machine_type=worker,bex.co\/edge=true'/s//selector=\"\${EDGE}\"/" \
  "names the edge selector 2 times, want 3"

if [ "$fails" -ne 0 ]; then
  echo "$fails failure(s)" >&2
  exit 1
fi
echo "PASS: edge-target-validate.sh"
