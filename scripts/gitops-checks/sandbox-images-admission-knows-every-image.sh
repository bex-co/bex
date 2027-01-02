#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/sandbox-images-admission-knows-every-image.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# bex-sandbox-images (deploy/gitops/overlays/prod) names the repositories a
# sandbox's images come from. Once it denies, no sandbox starts from an image
# that moved without it, and none resumes from a registry it does not name. The
# policy itself runs in a real API server in
# lego/operator/internal/controller/sandbox_image_admission_test.go.
echo "==> bex-sandbox-images knows the base, agent and execd images and the sandbox registry"
apps="$(gitops_render prod-apps)"

binding='select(.kind == "ValidatingAdmissionPolicyBinding" and .metadata.name == "bex-sandbox-images")'
actions="$(yq -N "$binding | .spec.policyName + \" \" + (.spec.validationActions | join(\",\"))" "$apps")"
if [ "$actions" != "bex-sandbox-images Warn,Audit" ]; then
  echo "FAIL: production must bind bex-sandbox-images with Warn,Audit, not '$actions'" >&2
  fail=1
fi

# pattern NAME: the regular expression of the policy's variable NAME, for a Pod
# in the namespace tea-x-sandbox.
pattern() {
  yq -N "select(.kind == \"ValidatingAdmissionPolicy\" and .metadata.name == \"bex-sandbox-images\") |
    .spec.variables[] | select(.name == \"$1\") | .expression" "$apps" |
    sed -nE "s/' \+ request\.namespace \+ '/tea-x-sandbox/; s/^'(\^[^']+\\$)'$/\1/p"
}
# knows PATTERN WHAT IMAGE: fail unless the policy's PATTERN takes IMAGE.
knows() {
  local expression
  expression="$(pattern "$1")"
  if [ -z "$expression" ] || ! [[ $3 =~ $expression ]]; then
    echo "FAIL: $2 is '$3', which $1 in deploy/gitops/overlays/prod/sandbox-image-admission.yaml ('$expression') does not take" >&2
    fail=1
  fi
}

# api_env NAME: the value production sets bex-api's NAME to, or nothing.
api_env() {
  yq -N "select(.kind == \"Deployment\" and .metadata.name == \"bex-api\") | .spec.template.spec.containers[] |
    select(.name == \"api\") | .env[] | select(.name == \"$1\") | .value" "$(gitops_render bex-operator-prod)"
}
base="$(api_env BEX_SANDBOX_IMAGE)"
knows platformImages "the base image" \
  "${base:-$(sed -nE 's/.*p\.str\("BEX_SANDBOX_IMAGE", "([^"]+)"\).*/\1/p' lego/backend/cmd/api/config.go)}"
knows platformImages "the agent image" "$(yq -N 'select(.kind == "Application" and .metadata.name == "bex-operator") |
  .spec.source.kustomize.images[] | select(test("^agent-image=")) | sub("^agent-image="; "")' "$apps")"
knows platformImages "the execd image" "$(sed -nE 's/^execd_image = "([^"]+)"$/\1/p' deploy/opensandbox/sandbox-cluster.toml)"

# bex-api keeps imported and built images and snapshots, the controller the disks
# of suspended sandboxes.
registry="$(api_env BEX_SANDBOX_SNAPSHOT_REGISTRY_URL)"
knows workspaceImages "an imported image" "${registry#http*://}/snapshots/tea-x-sandbox/images/sbb-x@sha256:$(printf '%064d' 0)"
knows workspaceImages "a suspended disk" \
  "$(yq .controller.snapshot.registry deploy/gitops/overlays/prod/values/opensandbox-controller.values.yaml)/tea-x-sandbox/sbx-sandbox:snap-gen1"
