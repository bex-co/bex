# shellcheck shell=bash
# A throwaway Kratos for the auth e2es, on production's version, identity
# schema, methods, hooks and assurance levels: scripts/auth-mail-e2e.sh, scripts/auth-mfa-e2e.sh,
# scripts/auth-submit-paths-e2e.sh, and scripts/auth-oidc-e2e.sh, which writes
# its own config and takes the image.
# Source it from the repository root; it needs docker, curl and yq (mikefarah v4).
#
#   kratos_e2e_start NAME   Mailpit and Kratos in containers NAME-mailpit and
#                           NAME-kratos, answering on the URLs below
#
# The caller's EXIT trap calls kratos_e2e_stop. In-memory, so nothing is kept.
#
# Production's web hooks call bex-api. Here they call the host's
# KRATOS_HOOK_PORT, where the caller may answer; Kratos fails a flow whose hook
# nobody answers. E2E_HOST_GATEWAY is the host's address, as in auth-oidc-e2e.sh.

# Pulls ask no credential store: on a Mac that opens a password dialog.
# shellcheck source=scripts/lib/helm-isolated.sh
. scripts/lib/helm-isolated.sh
isolate_docker

KRATOS_IMAGE=oryd/kratos:v26.2.0@sha256:2a13bb8d362c7a7ae33bd7c0f5168aee46921f15c916a06346db91c06dc76643
MAILPIT_IMAGE=axllent/mailpit:v1.21.8@sha256:81370195cd4a0eab9604d17c2617a7525b0486f9365555253b6c5376c6350f1a # the local overlay's
KRATOS_PUB=http://localhost:4433
KRATOS_ADM=http://localhost:4434
MAILPIT_API=http://localhost:8025
KRATOS_HOOK_PORT=4498

# auth-mail-e2e.sh once stayed on v1.3.1 while production ran v26: a new chart
# stops here until the image follows it.
grep -q '^kratos|0\.62\.1|' deploy/helm-artifacts.lock || {
  echo "error: production's Kratos chart moved from 0.62.1; set KRATOS_IMAGE in scripts/lib/kratos-e2e.sh to the new chart's appVersion, then update this line" >&2
  exit 1
}

wait_http() { # url [attempts]
  for _ in $(seq 1 "${2:-45}"); do
    curl -sf -o /dev/null "$1" && return 0
    sleep 1
  done
  echo "error: $1 never became ready" >&2
  return 1
}

pull_images() { # image...
  local image attempt
  for image in "$@"; do
    for attempt in 1 2 3 4; do
      docker pull -q "$image" >/dev/null && break
      [ "$attempt" -lt 4 ] || return 1
      sleep $((attempt * 10))
    done
  done
}

# stub_host: the one address a stub on the host listens on, so that Kratos reaches
# it as host.docker.internal and nothing outside this machine does. Docker
# Desktop leads that name to the Mac's loopback; a Linux engine, to its bridge.
stub_host() {
  if [ -n "${E2E_HOST_GATEWAY:-}" ]; then
    echo "$E2E_HOST_GATEWAY"
  elif [ "$(uname -s)" = Darwin ]; then
    echo 127.0.0.1
  else
    docker network inspect bridge -f '{{(index .IPAM.Config 0).Gateway}}'
  fi
}

# production PATH: a value of production's Kratos config, as one line of JSON.
production() {
  yq -e -o=json -I=0 ".kratos.config.$1" deploy/gitops/base/values/kratos.values.yaml |
    sed "s#http://bex-api\.bex-system\.svc\.cluster\.local:8091#http://host.docker.internal:$KRATOS_HOOK_PORT#g"
}

kratos_e2e_stop() {
  [ -n "${kratos_e2e_name:-}" ] || return 0
  docker rm -f "$kratos_e2e_name-kratos" "$kratos_e2e_name-mailpit" >/dev/null 2>&1 || true
  rm -rf "$kratos_e2e_dir"
}

kratos_e2e_start() {
  kratos_e2e_name=$1
  kratos_e2e_dir="$(mktemp -d)"
  chmod 755 "$kratos_e2e_dir" # Kratos reads its mounted config as its own user
  local methods whoami settings_aal login_after registration_after recovery_after
  methods="$(production selfservice.methods)"
  whoami="$(production session.whoami)"
  settings_aal="$(production selfservice.flows.settings.required_aal)"
  # Read, never copied: a copy of the registration hooks once lacked one.
  login_after="$(production selfservice.flows.login.after)"
  registration_after="$(production selfservice.flows.registration.after)"
  recovery_after="$(production selfservice.flows.recovery.after)"

  yq -e '.kratos.identitySchemas["identity.schema.json"]' deploy/gitops/base/values/kratos.values.yaml \
    >"$kratos_e2e_dir/identity.schema.json"
  # connection_uri points at Mailpit over the shared netns; disable_starttls is
  # the plaintext-relay switch (production's SendGrid URI is smtps://).
  cat >"$kratos_e2e_dir/kratos.yaml" <<YAML
dsn: memory
serve:
  public:
    base_url: $KRATOS_PUB/
  admin:
    base_url: $KRATOS_ADM/
session:
  whoami: $whoami
courier:
  smtp:
    connection_uri: smtp://localhost:1025/?disable_starttls=true
    from_address: no-reply@bex.co
    from_name: bex
selfservice:
  default_browser_return_url: $KRATOS_PUB/
  allowed_return_urls: [$KRATOS_PUB]
  methods: $methods
  flows:
    login:
      ui_url: $KRATOS_PUB/login-stub
      after: $login_after
    registration:
      enabled: true
      ui_url: $KRATOS_PUB/registration-stub
      after: $registration_after
    recovery:
      enabled: true
      use: code
      ui_url: $KRATOS_PUB/recovery-stub
      after: $recovery_after
    verification:
      enabled: true
      use: code
      ui_url: $KRATOS_PUB/verification-stub
    settings:
      ui_url: $KRATOS_PUB/settings-stub
      required_aal: $settings_aal
    error:
      ui_url: $KRATOS_PUB/error-stub
identity:
  default_schema_id: default
  schemas: [{ id: default, url: file:///etc/config/kratos/identity.schema.json }]
secrets:
  cookie: [e2e-only-cookie-secret-32-chars-xx]
  cipher: [e2e-only-cipher-secret-32-chars!]
YAML

  pull_images "$KRATOS_IMAGE" "$MAILPIT_IMAGE"
  docker rm -f "$1-kratos" "$1-mailpit" >/dev/null 2>&1 || true
  # Mailpit owns the shared netns and publishes its HTTP API and Kratos's ports,
  # so localhost:1025 is Mailpit from the host and from Kratos's courier alike.
  # MP_SMTP_AUTH_ACCEPT_ANY takes the courier with or without credentials.
  docker run -d --name "$1-mailpit" \
    -p 127.0.0.1:8025:8025 -p 127.0.0.1:4433:4433 -p 127.0.0.1:4434:4434 \
    --add-host "host.docker.internal:${E2E_HOST_GATEWAY:-host-gateway}" \
    -e MP_SMTP_AUTH_ACCEPT_ANY=1 -e MP_SMTP_AUTH_ALLOW_INSECURE=1 \
    "$MAILPIT_IMAGE" >/dev/null
  wait_http "$MAILPIT_API/readyz"
  # --watch-courier runs the courier's dispatch loop in-process.
  docker run -d --name "$1-kratos" --network "container:$1-mailpit" \
    -v "$kratos_e2e_dir:/etc/config/kratos" \
    "$KRATOS_IMAGE" serve --dev --watch-courier -c /etc/config/kratos/kratos.yaml >/dev/null
  wait_http "$KRATOS_PUB/health/ready" || { docker logs --tail 20 "$1-kratos" >&2; return 1; }
}
