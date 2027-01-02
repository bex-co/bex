#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/node-pool-labels-know-every-pool.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# bex-kubelet-pool-labels (deploy/gitops/overlays/prod) lets a kubelet register
# its Node with the labels its poolLabels variable lists for the Node's name. A
# pool that is missing there, or whose bootstrap template sets another label,
# gets no node once the policy denies. The policy itself runs in a real API
# server in lego/operator/internal/controller/node_pool_label_admission_test.go.
echo "==> bex-kubelet-pool-labels knows the labels every pool's nodes register with"
apps="$(gitops_render prod-apps)"

binding='select(.kind == "ValidatingAdmissionPolicyBinding" and .metadata.name == "bex-kubelet-pool-labels")'
actions="$(yq -N "$binding | .spec.policyName + \" \" + (.spec.validationActions | join(\",\"))" "$apps")"
if [ "$actions" != "bex-kubelet-pool-labels Audit" ]; then
  echo "FAIL: production must bind bex-kubelet-pool-labels with Audit, not '$actions'" >&2
  fail=1
fi

# expression NAME: the policy's variable NAME.
expression() {
  yq -N "select(.kind == \"ValidatingAdmissionPolicy\" and .metadata.name == \"bex-kubelet-pool-labels\") |
    .spec.variables[] | select(.name == \"$1\") | .expression" "$apps"
}
pools="$(expression poolLabels)"
line="object\.metadata\.name\.startsWith\('([^']+)'\) \? (\{[^}]*\}) : "
domains="$(expression placement | sed -nE "s/.*k\.matches\('([^']+)'\).*/\1/p")"
if [ "$(sed -E "s/$line//g" <<<"$pools")" != "{}" ] || [ -z "$domains" ]; then
  echo "FAIL: this check cannot read the policy's poolLabels ('$pools') or the labels its placement variable matches ('$domains')" >&2
  fail=1
  exit
fi
known="$({ grep -oE "$line" <<<"$pools" || true; } | sed -E "s/$line/{'name': '\1', 'labels': \2}/" | tr "'" '"' | jq -cs .)"

# kubeletExtraArgs is a map in cluster.yaml and a list in sandbox-pool.yaml.
# Cluster API names a node after its MachineDeployment.
unknown="$(yq -o=json -I=0 'select(.kind == "MachineDeployment" or .kind == "KubeadmConfigTemplate")' \
  infra/clusterapi/overlays/hetzner-caph/*.yaml | jq -rs --argjson known "$known" --arg domains "$domains" '
    (map(select(.kind == "KubeadmConfigTemplate")
      | {key: .metadata.name, value: (.spec.template.spec.joinConfiguration.nodeRegistration.kubeletExtraArgs
          | if type == "array" then from_entries else . end | .["node-labels"] // "")}) | from_entries) as $templates
    | map(select(.kind == "MachineDeployment"))
    | if . == [] then "FAIL: no MachineDeployment was found" else .[] end
    | if type == "string" then . else
        .metadata.name as $pool | .spec.template.spec.bootstrap.configRef.name as $template
        | (first($known[] | select(.name as $name | "\($pool)-abcde-fghij" | startswith($name)) | .labels) // {}) as $labels
        | if $templates[$template] == null then "FAIL: MachineDeployment \($pool): no KubeadmConfigTemplate is named \($template)" else
            $templates[$template] | split(",")[] | select(test($domains)) | . as $label
            | select(($labels | to_entries | map("\(.key)=\(.value)") | index($label)) == null)
            | "FAIL: MachineDeployment \($pool) (nodes like \($pool)-abcde-fghij) registers \($label), which poolLabels in deploy/gitops/overlays/prod/node-pool-label-admission.yaml does not list for that name"
          end
      end')"
if [ -n "$unknown" ]; then
  echo "$unknown" >&2
  fail=1
fi
