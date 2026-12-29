#!/usr/bin/env bash
# stripe-webhook-drift.sh against a stub Stripe: a matching endpoint passes, one
# that lost an event is drift, and the key reaches curl on stdin, never in its
# arguments.
set -euo pipefail
cd "$(dirname "$0")/.."

work="$(mktemp -d)"
trap 'rm -rf -- "$work"' EXIT
mkdir "$work/bin"
KEY=fixture-stripe-key
cat > "$work/bin/go" << 'EOF_GO'
#!/usr/bin/env bash
case "$*" in
  *" events") printf 'customer.updated\ninvoice.paid\n' ;;
  *" version") echo 2026-01-01.fixture ;;
esac
EOF_GO
cat > "$work/bin/curl" << 'EOF_CURL'
#!/usr/bin/env bash
printf '%s\n' "$@" > "$WORK/argv"
cat > "$WORK/stdin"
printf '{"data":[{"url":"https://api.bex.co/v1/webhooks/stripe","status":"enabled","api_version":"2026-01-01.fixture","enabled_events":%s}]}' "$EVENTS"
EOF_CURL
chmod +x "$work/bin/go" "$work/bin/curl"

failures=0
pass() { echo "PASS  $1"; }
fail() { echo "FAIL  $1" >&2; failures=$((failures + 1)); }
run() {
  status=0
  PATH="$work/bin:$PATH" WORK="$work" EVENTS="$1" BEX_STRIPE_SECRET_KEY="$KEY" \
    bash scripts/stripe-webhook-drift.sh > "$work/out" 2>&1 || status=$?
}

run '["invoice.paid","customer.updated"]'
[ "$status" = 0 ] && pass "a matching endpoint passes" || fail "a matching endpoint exited $status: $(cat "$work/out")"
grep -qF "Bearer $KEY" "$work/stdin" && pass "the key reaches curl on stdin" || fail "curl's stdin holds no key"
if grep -qF "$KEY" "$work/argv" "$work/out"; then fail "the key is in curl's arguments or the output"; else pass "the key is in neither curl's arguments nor the output"; fi

run '["invoice.paid"]'
[ "$status" = 1 ] && grep -q '^  - customer.updated$' "$work/out" && pass "a lost event is drift" || fail "a lost event exited $status: $(cat "$work/out")"

[ "$failures" -eq 0 ] || { echo "$failures check(s) failed" >&2; exit 1; }
echo "stripe-webhook-drift: all passed"
