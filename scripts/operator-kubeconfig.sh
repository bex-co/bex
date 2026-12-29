#!/usr/bin/env bash
# Mint a scoped (non-system:masters) operator kubeconfig: for day-to-day ops, or
# with --exec for an interactive session.
#
# The full admin kubeconfig (CN=kubernetes-admin, O=system:masters) is reserved
# for break-glass only (docs/ADR019-infra-credentials.md). This script generates a
# token-based kubeconfig for one of two ServiceAccounts, both deployed by Argo
# from deploy/gitops/base/operator-daytoday-rbac.yaml:
#
#   default  bex-operator (ClusterRole bex-operator-day-to-day): read + logs +
#            pod/job cleanup. It opens no exec, attach or port-forward. Job
#            CREATION is break-glass since codex-security round-9 #2: `kubectl
#            create job --from=cronjob/...` (backup/rekey runbooks) requires the
#            admin kubeconfig.
#   --exec   bex-operator-exec: exec, attach and port-forward, and nothing else.
#            Its admission policy opens them in workspace namespaces and
#            bex-system, and only a port-forward in monitoring, never in a node
#            agent there. A session anywhere else needs the admin kubeconfig.
#
# Usage:
#   KUBECONFIG=/path/to/admin.kubeconfig scripts/operator-kubeconfig.sh [output-path]
#   KUBECONFIG=/path/to/admin.kubeconfig scripts/operator-kubeconfig.sh --exec [output-path]
#
# output-path defaults to ~/.kube/bex-operator.kubeconfig, and with --exec to
# ~/.kube/bex-operator-exec.kubeconfig.
# Token TTL: 12h by default (codex-security round-6 #5 — the old 1-year token
# made theft of this credential durable for a year). Re-run the script to
# re-mint; override with BEX_OPERATOR_TOKEN_TTL for a longer window when a task
# genuinely needs one (audited, deliberate choice). With --exec it is always 1h.
# After generation, use the new kubeconfig for day-to-day access:
#   export KUBECONFIG=~/.kube/bex-operator.kubeconfig
# and the session one for the command that needs it:
#   kubectl --kubeconfig ~/.kube/bex-operator-exec.kubeconfig -n <ns> exec ...
# For break-glass, revert to the admin kubeconfig fetched by fetch-app-kubeconfig.sh.
#
# Requires: kubectl >=1.24 (pointing at the target cluster via KUBECONFIG or the
# default context). The ServiceAccount must already exist (deployed by Argo).
set -euo pipefail

SA=bex-operator
TTL="${BEX_OPERATOR_TOKEN_TTL:-12h}"
if [ "${1:-}" = --exec ]; then
  SA=bex-operator-exec
  TTL=1h
  shift
fi
if [ $# -gt 1 ] || [[ "${1:-}" == -* ]]; then
  echo "usage: $0 [--exec] [output-path]" >&2
  exit 2
fi
OUT="${1:-$HOME/.kube/$SA.kubeconfig}"
if [ -d "$OUT" ]; then
  echo "error: $OUT is a directory; name the file to write" >&2
  exit 2
fi

# Verify the SA exists — it is deployed by Argo, not created here.
kubectl -n kube-system get serviceaccount "$SA" >/dev/null

# Mint a short-lived ServiceAccount token. Token-based kubeconfigs are
# immediately revocable (delete the SA to invalidate), unlike the client-cert
# admin.conf — and a short TTL bounds theft of this cluster-wide credential to
# hours, not a year.
TOKEN=$(kubectl create token "$SA" -n kube-system --duration="$TTL")

# Extract server URL and cluster CA from the currently active kubeconfig.
SERVER=$(kubectl config view --minify -o jsonpath='{.clusters[0].cluster.server}')
CA_DATA=$(kubectl config view --minify --raw \
  -o jsonpath='{.clusters[0].cluster.certificate-authority-data}')

# The file is private to its owner from its first byte, and takes OUT's place
# only once the smoke test below has passed it.
umask 077
mkdir -p "$(dirname "$OUT")"
TMP=$(mktemp "$OUT.tmp.XXXXXX")
trap 'rm -f -- "$TMP"' EXIT
cat > "$TMP" <<EOF
apiVersion: v1
kind: Config
clusters:
  - name: bex
    cluster:
      server: ${SERVER}
      certificate-authority-data: ${CA_DATA}
contexts:
  - name: ${SA}@bex
    context:
      cluster: bex
      user: ${SA}
current-context: ${SA}@bex
users:
  - name: ${SA}
    user:
      token: ${TOKEN}
EOF

# Smoke-test the credential. One that fails is not left behind, nor is an
# earlier one at OUT, which is the same ServiceAccount's.
refuse() {
  echo "ERROR: $*" >&2
  rm -f "$OUT"
  exit 1
}

# expect yes|no VERB RESOURCE [SUBRESOURCE]: what the credential may do in every
# namespace. can-i that cannot ask (no connection, unknown resource) answers
# neither, which is refused too. A subresource needs --subresource: can-i reads
# pods/exec as a Pod named "exec".
expect() {
  local want="$1" verb="$2" resource="$3" subresource="${4:-}" answer
  answer="$(KUBECONFIG="$TMP" kubectl auth can-i "$verb" "$resource" \
    --subresource="$subresource" --all-namespaces 2>/dev/null)" || true
  [ "${answer%% *}" = "$want" ] \
    || refuse "scoped credential: can it $verb $resource${subresource:+/$subresource}? want $want, got '${answer:-no answer}' — RBAC misconfigured"
}

KUBECONFIG="$TMP" kubectl -n bex-system get pods >/dev/null \
  || refuse "scoped credential cannot list Pods in bex-system"
expect no create deployments
expect no create clusterroles
# codex round-9 #2: a cluster-wide jobs:create is arbitrary pod-template
# authoring (privileged/host-mounted/any node) — neither credential may hold
# it; manual one-shot CronJob triggers are break-glass.
expect no create jobs
# Both verbs open a session: which one RBAC asks for depends on the protocol.
session=no
[ "$SA" = bex-operator-exec ] && session=yes
for subresource in exec attach portforward; do
  for verb in get create; do
    expect "$session" "$verb" pods "$subresource"
  done
done

mv "$TMP" "$OUT"

echo "Scoped operator kubeconfig ($SA, $TTL) -> $OUT"
if [ "$SA" = bex-operator-exec ]; then
  echo "Session: kubectl --kubeconfig $OUT -n <namespace> exec|attach|port-forward ..."
else
  echo "Day-to-day: export KUBECONFIG=$OUT"
  echo "Session (exec, attach, port-forward; 1h): $0 --exec"
fi
echo "Break-glass: export KUBECONFIG=/path/to/admin.kubeconfig  (from fetch-app-kubeconfig.sh)"
