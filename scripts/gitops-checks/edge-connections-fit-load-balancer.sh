#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/edge-connections-fit-load-balancer.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# The edge load balancer's type caps every listener's connections together, and
# neither Terraform nor Prometheus knows the figure. So a change of type, or of
# a plan's connection limit, must move the alerts that ask for a larger type
# with it, and a plan sold with more connections than the type takes needs its
# exception in ADR018 (w6/136). A pooled Postgres URL's 30,000 is no plan's:
# EdgeConnectionsOverHalf watches its use.
echo "==> the edge load balancer takes the largest connection limit on sale, or ADR018 records the exception"
TERRAFORM_MAIN="${TERRAFORM_MAIN:-infra/terraform/main.tf}"
CONNECTION_LIMITS="${CONNECTION_LIMITS:-lego/types/tiers/connlimit/connlimit.go}"
TIERS="${TIERS:-lego/types/tiers/tiers.yaml}"
EXCEPTIONS="${EXCEPTIONS:-docs/ADR018/other-datastores-storage.md}"
runbook=docs/runbooks/edge-load-balancer-size.md

type="$(awk '
  /^resource "hcloud_load_balancer" "traefik" \{/ { found = 1 }
  found && $1 == "load_balancer_type" { gsub(/"/, "", $3); print $3; exit }
' "$TERRAFORM_MAIN")"
# max_connections in Hetzner's GET /v1/load_balancer_types, read 2026-11-17.
case "$type" in
  lb11) takes=10000 ;;
  lb21) takes=20000 ;;
  lb31) takes=40000 ;;
  *)
    echo "FAIL: this check knows no connection limit for the edge's load_balancer_type '$type' in $TERRAFORM_MAIN" >&2
    exit 1
    ;;
esac

# "<family> <plan> <limit>" for every plan of connlimit.go's two ladders.
awk '
  /^var (Valkey|Postgres) = Ladder/ { family = tolower($2) }
  /^\}/ { family = "" }
  family && /^\t"/ { gsub(/[":,]/, ""); print family, $1, $2 }
' "$CONNECTION_LIMITS" >"$check_tmp/limits"
yq '(.valkey.tiers[] | "valkey " + .id + " " + (.paused // false | tostring)),
    (.postgres.tiers[] | "postgres " + .id + " " + (.paused // false | tostring))' "$TIERS" >"$check_tmp/plans"
if ! diff <(cut -d' ' -f1,2 "$check_tmp/limits" | sort) <(cut -d' ' -f1,2 "$check_tmp/plans" | sort) >"$check_tmp/diff"; then
  echo "FAIL: the plans read from $CONNECTION_LIMITS (<) and $TIERS (>) differ:" >&2
  cat "$check_tmp/diff" >&2
  exit 1
fi

# commas N: 20000 as 20,000.
commas() { sed -E -e ':a' -e 's/([0-9])([0-9]{3})(,|$)/\1,\2\3/' -e 'ta' <<<"$1"; }
read -r largest limit < <(awk '
  NR == FNR { if ($3 == "false") sold[$1 " " $2] = 1; next }
  ($1 " " $2) in sold { print $2, $3 }
' "$check_tmp/plans" "$check_tmp/limits" | sort -k2,2nr -k1,1 | sed -n 1p)
want=""
if [ "$limit" -gt "$takes" ]; then
  want="the edge's \`$type\` takes $(commas "$takes") connections and \`$largest\` is sold with $(commas "$limit")"
fi
got="$(grep -oE "the edge's \`[a-z0-9]+\` takes [0-9,]+ connections and \`[a-z0-9_-]+\` is sold with [0-9,]*[0-9]" "$EXCEPTIONS" || true)"
if [ "$got" != "$want" ]; then
  echo "FAIL: the largest plan on sale is $largest, with $(commas "$limit") connections, and the edge's $type takes $(commas "$takes")." >&2
  echo "      $EXCEPTIONS should record '${want:-no exception}', and records '${got:-no exception}'." >&2
  echo "      A larger type needs the user's yes to its price, and so does selling past it: $runbook" >&2
  fail=1
fi

yq 'select(.kind == "ConfigMap" and .metadata.name == "prometheus-alerting-rules") | .data["alerting_rules.yml"]' \
  "$(gitops_render prod-apps)" >"$check_tmp/rules.yml"
# alert_is NAME EXPR WHY: the deployed rule pack's alert NAME has the expression EXPR.
alert_is() {
  local expr
  expr="$(alert="$1" yq '.groups[].rules[] | select(.alert == strenv(alert)) | .expr' "$check_tmp/rules.yml")"
  if [ "$expr" != "$2" ]; then
    echo "FAIL: $1 is '$expr'; $3, it is '$2'" >&2
    fail=1
  fi
}
alert_is EdgeConnectionsOverHalf "bex:edge_open_connections > $((takes / 2))" "at half of $type's limit"
plans="$(awk -v takes="$takes" '$1 == "valkey" && $3 >= takes { print $2 }' "$check_tmp/limits" | paste -sd'|' -)"
alert_is KeyValuePlanCanFillEdge "count by (plan) (bex_keyvalue_info{plan=~\"$plans\",public=\"true\"}) > 0" \
  "for the Key Value plans with at least $type's limit"
