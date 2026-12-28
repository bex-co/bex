#!/usr/bin/env bash
# The edge load balancer targets only the servers that run edge pods, and a
# change of its target never leaves it without one (w37/m1150) — pure
# client-side, no cloud.
#
#   1. hcloud_load_balancer_target.traefik_workers in infra/terraform/main.tf
#      is a private label selector, exactly EDGE_SELECTOR: CAPH's worker labels
#      and bex.co/edge=true, which the node fence writes on the bex-platform
#      servers alone. The broad worker selector reloaded the load balancer at
#      every tenant, build or sandbox server's change, and 300 s later it closed
#      every connection older than that.
#   2. The target is create_before_destroy, and terraform_data
#      .traefik_workers_ready, replaced with it, runs
#      scripts/ops/edge-target-wait.sh between the new target's creation and
#      the old one's removal. Without either, a new selector would delete the
#      only target before adding its successor.
#   3. Every selector literal in .github/workflows/infra.yml (the import, the
#      guard before the plan and the check after the apply) is the same one, so
#      the workflow neither imports nor accepts another.
#
# Called by scripts/gitops-checks/terraform-sole-owner-all-production-edge.sh;
# scripts/edge-target-validate.test.sh drives it against mutated copies via
# TERRAFORM_MAIN / INFRA_WORKFLOW.
set -euo pipefail
cd "$(dirname "$0")/.."

TERRAFORM_MAIN="${TERRAFORM_MAIN:-infra/terraform/main.tf}"
INFRA_WORKFLOW="${INFRA_WORKFLOW:-.github/workflows/infra.yml}"
EDGE_SELECTOR='caph-cluster-bex=owned,machine_type=worker,bex.co/edge=true'

fail=0
bad() {
  echo "FAIL: $*" >&2
  fail=1
}

# block <type> <name>: the top-level resource block, through its closing brace.
block() {
  awk -v head="resource \"$1\" \"$2\" {" '
    $0 == head { found = 1 }
    found { print }
    found && /^}$/ { exit }
  ' "$TERRAFORM_MAIN"
}

target="$(block hcloud_load_balancer_target traefik_workers)"
if [ -z "$target" ]; then
  bad "$TERRAFORM_MAIN has no hcloud_load_balancer_target.traefik_workers"
else
  selector="$(sed -nE 's/^[[:space:]]*label_selector[[:space:]]*=[[:space:]]*"([^"]*)"[[:space:]]*$/\1/p' <<<"$target")"
  case ",$selector," in
    *,bex.co/edge=true,*) ;;
    *) bad "the edge target's selector '$selector' lacks bex.co/edge=true: it would target every worker, and each tenant server's change would cut every edge connection 300 s later" ;;
  esac
  [ "$selector" = "$EDGE_SELECTOR" ] ||
    bad "the edge target's selector is '$selector', want exactly '$EDGE_SELECTOR'"
  grep -Eq '^[[:space:]]*type[[:space:]]*=[[:space:]]*"label_selector"[[:space:]]*$' <<<"$target" ||
    bad "the edge target must be a label_selector target"
  grep -Eq '^[[:space:]]*use_private_ip[[:space:]]*=[[:space:]]*true[[:space:]]*$' <<<"$target" ||
    bad "the edge target must keep use_private_ip = true"
  grep -Eq '^[[:space:]]*create_before_destroy[[:space:]]*=[[:space:]]*true[[:space:]]*$' <<<"$target" ||
    bad "the edge target must be create_before_destroy: a new selector would otherwise remove the only target before adding the next"
fi

ready="$(block terraform_data traefik_workers_ready)"
if [ -z "$ready" ]; then
  bad "$TERRAFORM_MAIN has no terraform_data.traefik_workers_ready to wait for a new edge target before the old one goes"
else
  grep -Eq '^[[:space:]]*triggers_replace[[:space:]]*=[[:space:]]*\[hcloud_load_balancer_target\.traefik_workers\[0\]\.id\][[:space:]]*$' <<<"$ready" ||
    bad "terraform_data.traefik_workers_ready must be replaced with the edge target (triggers_replace on its id)"
  grep -qF 'scripts/ops/edge-target-wait.sh ${hcloud_load_balancer.traefik.id}' <<<"$ready" ||
    bad "terraform_data.traefik_workers_ready must run scripts/ops/edge-target-wait.sh on the edge load balancer"
fi

literals="$(grep -oE "selector='[^']*'" "$INFRA_WORKFLOW" | sed -E "s/^selector='(.*)'$/\1/" || true)"
count="$(grep -c . <<<"$literals" || true)"
[ "$count" -eq 3 ] ||
  bad "$INFRA_WORKFLOW names the edge selector $count times, want 3 (the import, the guard before the plan, the check after the apply)"
while IFS= read -r literal; do
  [ -z "$literal" ] || [ "$literal" = "$EDGE_SELECTOR" ] ||
    bad "$INFRA_WORKFLOW names the edge selector '$literal', want '$EDGE_SELECTOR'"
done <<<"$literals"

[ "$fail" -eq 0 ] || exit 1
echo "ok: the edge targets $EDGE_SELECTOR, and a new target goes in before the old one goes"
