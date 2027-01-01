# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# w5/m384 (ADR088 §3): obs.bex.co signs in through bex's OAuth only; the
# break-glass admin signs in through a port-forward, which skips Traefik.
echo "==> obs.bex.co signs in through OAuth only: no basic auth, the edge refuses the local login form"
if ! yq -e '."grafana.ini"."auth.basic".enabled == false' \
  deploy/gitops/overlays/prod/values/grafana.values.yaml >/dev/null; then
  echo "FAIL: production Grafana must keep HTTP basic auth off (grafana.ini auth.basic.enabled: false)" >&2
  fail=1
fi
# The message is one ini line, where ; and # can start a comment.
if ! yq -e '."grafana.ini".auth.oauth_login_error_message // "" | test("^[^;#`\n]+$")' \
  deploy/gitops/overlays/prod/values/grafana.values.yaml >/dev/null; then
  echo "FAIL: production Grafana's sign-in page must say what to do after a refusal, in one line without ; # or a backquote (grafana.ini auth.oauth_login_error_message)" >&2
  fail=1
fi
obs_edge="$(kubectl kustomize deploy/gitops/charts/obs-sign-in-edge)"
obs_refused="$(yq -N 'select(.kind == "Middleware" and .metadata.name == "grafana-local-login-refused") |
  [.metadata.namespace, (.spec | keys | join(",")), (.spec.ipAllowList | keys | join(",")),
   (.spec.ipAllowList.sourceRange | join(","))] | join("|")' <<<"$obs_edge" | sed '/^$/d')"
[ "$obs_refused" = 'monitoring|ipAllowList|sourceRange|127.0.0.1/32' ] \
  || { echo "FAIL: grafana-local-login-refused is '$obs_refused' (want an ipAllowList of 127.0.0.1/32 alone in monitoring, which no edge client matches)" >&2; fail=1; }
obs_routes="$(yq -N 'select(.kind == "IngressRoute") |
  [.metadata.namespace, (.spec.entryPoints | join(",")), (.spec.tls.secretName // "-"),
   (.spec.routes | length), .spec.routes[0].match,
   (.spec.routes[0].middlewares | map(.name) | join(","))] | join("|")' <<<"$obs_edge" | sed '/^$/d' | sort)"
# Any case, and %2F for a slash, as Kratos's refusals match
# (deploy/gitops/charts/kratos-submit-limits): the refusal holds whatever
# spelling of the form's path Grafana's router takes.
obs_form='Host(`obs.bex.co`) && Method(`POST`) && PathRegexp(`(?i)^(/|%2f)+login(/|%2f)*$`)|grafana-local-login-refused'
want_obs_routes="monitoring|websecure|grafana-public-tls|1|$obs_form
monitoring|web|-|1|$obs_form"
[ "$obs_routes" = "$want_obs_routes" ] \
  || { echo "FAIL: the obs.bex.co login-form routes are '$obs_routes' (want one refusing route on web and on websecure: '$want_obs_routes')" >&2; fail=1; }
obs_source="$(yq -N 'select(.kind == "Application" and .metadata.name == "grafana") |
  .spec.sources[] | select(.path == "deploy/gitops/charts/obs-sign-in-edge") | .targetRevision' "$tmp/prod-apps.yaml")"
[ "$obs_source" = main ] \
  || { echo "FAIL: the production grafana Application must deliver deploy/gitops/charts/obs-sign-in-edge from main (got '$obs_source')" >&2; fail=1; }
