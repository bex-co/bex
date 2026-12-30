# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# w6/m470: each SNI proxy DaemonSet takes its own operator pin, which
# deploy.yml holds while the proxy's binary is unchanged, and so does the
# static server's Deployment (w37/m1136), the control-plane hand-off agent's
# DaemonSet (ADR134 D3) and the shared-filesystems agent in the sfs-store
# StatefulSet (ADR104). Render config/prod under six distinct digests, applied
# above it as Argo applies bex.yaml's `kustomize.images`, and check each lands
# on its own workloads. A placeholder reverted to controller:latest, or a
# config/default entry that renames one before the outer edit can match it,
# would make the workload follow controller= again: every operator deploy would
# roll it, and the deploy's wait for a held proxy digest would time out.
echo "==> each SNI proxy DaemonSet, the static server, the hand-off agent and the shared-filesystems agent take their own operator pin (w6/m470, w37/m1136, ADR134, ADR104)"
operator_pins="$(yq -N 'select(.kind == "Application" and .metadata.name == "bex-operator") | .spec.source.kustomize.images[] | sub("=.*"; "")' deploy/gitops/base/bex.yaml | paste -sd, -)"
if [ "$operator_pins" != controller,kv-sni-proxy,pg-sni-proxy,static-server,apiserver-handoff,sfs-agent,agent-image ]; then
  echo "FAIL: deploy/gitops/base/bex.yaml pins '$operator_pins', want controller,kv-sni-proxy,pg-sni-proxy,static-server,apiserver-handoff,sfs-agent,agent-image" >&2
  fail=1
fi
mkdir -p "$tmp/sni-pins/overlay"
cp -R lego/operator/config "$tmp/sni-pins/config"
cat >"$tmp/sni-pins/overlay/kustomization.yaml" <<EOF
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
resources:
  - ../config/prod
images:
  - name: controller
    newName: ghcr.io/bex-co/bex-operator
    digest: sha256:$(printf 'a%.0s' {1..64})
  - name: kv-sni-proxy
    newName: ghcr.io/bex-co/bex-operator
    digest: sha256:$(printf 'b%.0s' {1..64})
  - name: pg-sni-proxy
    newName: ghcr.io/bex-co/bex-operator
    digest: sha256:$(printf 'c%.0s' {1..64})
  - name: static-server
    newName: ghcr.io/bex-co/bex-operator
    digest: sha256:$(printf 'd%.0s' {1..64})
  - name: apiserver-handoff
    newName: ghcr.io/bex-co/bex-operator
    digest: sha256:$(printf 'e%.0s' {1..64})
  - name: sfs-agent
    newName: ghcr.io/bex-co/bex-operator
    digest: sha256:$(printf 'f%.0s' {1..64})
EOF
sni_pin_images="$(kubectl kustomize "$tmp/sni-pins/overlay" | yq -N '
  select(.kind == "Deployment" or .kind == "DaemonSet" or .kind == "StatefulSet") |
  .metadata.name + "=" + ([((.spec.template.spec.initContainers // []) + .spec.template.spec.containers)[] |
    .image | select(test("^ghcr.io/bex-co/bex-operator@sha256:")) |
    sub("^ghcr.io/bex-co/bex-operator@sha256:(....).*$"; "${1}")] | join(";"))' |
  grep -E 'bbbb|cccc|dddd|eeee|ffff' | sort | paste -sd, -)"
want_pin_images=bex-apiserver-handoff=eeee,bex-kv-sni-proxy=bbbb,bex-pg-sni-proxy=cccc,bex-static-server=dddd,sfs-store=ffff
if [ "$sni_pin_images" != "$want_pin_images" ]; then
  echo "FAIL: the held pins reach '$sni_pin_images', want exactly $want_pin_images (w6/m470, w37/m1136, ADR134, ADR104)" >&2
  fail=1
fi
