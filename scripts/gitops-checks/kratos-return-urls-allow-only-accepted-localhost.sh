# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# w21/m410/t004: production Kratos's allowed_return_urls keeps one plain-http
# entry, http://localhost:5173, for the documented "Local dev against prod"
# workflow (the dashboard README). The user accepted it on 2026-12-25: the
# session cookie belongs to the dashboard's host, and the exchange endpoint of Kratos's
# native flows is closed at the edge (scripts/kratos-submit-limits-validate.sh
# holds it so). Every other entry is https. Removing the localhost entry is a
# decision, not a cleanup: change this check with it.
echo "==> Kratos return URLs: https, plus only the accepted localhost (w21/m410/t004)"
kratos_return_urls="$(yq -N '.kratos.config.selfservice.allowed_return_urls[]' \
  deploy/gitops/base/values/kratos.values.yaml)"
if ! grep -qx 'http://localhost:5173' <<<"$kratos_return_urls"; then
  echo "FAIL: production Kratos allowed_return_urls lost http://localhost:5173, which \"Local dev against prod\" needs; if that is the decision, update this check and the dashboard README" >&2
  fail=1
fi
if grep -v -x -e 'http://localhost:5173' -e 'https://[^/]*' <<<"$kratos_return_urls" | grep -q .; then
  echo "FAIL: production Kratos allowed_return_urls lists a return URL other than https origins and the accepted http://localhost:5173:" >&2
  grep -v -x -e 'http://localhost:5173' -e 'https://[^/]*' <<<"$kratos_return_urls" >&2
  fail=1
fi
if yq -e '.kratos.config.selfservice.allowed_return_urls' \
  deploy/gitops/overlays/prod/values/kratos.values.yaml >/dev/null 2>&1; then
  echo "FAIL: the prod overlay overrides allowed_return_urls; this check reads the base list as production's" >&2
  fail=1
fi
