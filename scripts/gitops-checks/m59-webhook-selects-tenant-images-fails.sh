# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

echo "==> m59 webhook selects tenant images and fails closed"
WEBHOOK="lego/operator/config/webhook/manifests.yaml"
webhook_shape="$(yq -N 'select(.kind == "ValidatingWebhookConfiguration") | .webhooks[] | select(.name == "vpod.kb.io") | [.failurePolicy, .objectSelector.matchLabels."app.bex.co/verify-image", (.namespaceSelector // "none")] | join(":")' "$WEBHOOK" | tr -d '\n')"
if [ "$webhook_shape" != "Fail:enabled:none" ]; then
  echo "FAIL: tenant-image webhook shape is '$webhook_shape', want Fail:enabled:none" >&2
  fail=1
fi
manager_rollout="$(yq -N 'select(.kind == "Deployment") | [.spec.strategy.type, .spec.strategy.rollingUpdate.maxUnavailable, .spec.strategy.rollingUpdate.maxSurge] | join(":")' lego/operator/config/manager/manager.yaml | tr -d '\n')"
if [ "$manager_rollout" != "RollingUpdate:0:1" ]; then
  echo "FAIL: webhook manager rollout must preserve one Ready endpoint; got '$manager_rollout'" >&2
  fail=1
fi
