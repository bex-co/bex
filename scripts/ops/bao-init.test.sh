#!/usr/bin/env bash
# The BAO_* keys that bao-init.sh writes to .env are declared in .env.example and
# pushed by gh-secrets.sh (docs/ADR013-secrets.md, w1/m10). What writes them is
# tested in env-file.test.sh, and the script itself in test_bao_init.py.
#
#   bash scripts/ops/bao-init.test.sh   # exits 0 on pass
set -euo pipefail
cd "$(dirname "$0")/../.."

fails=0
assert() { # desc  condition
  if eval "$2"; then echo "    ok: $1"; else echo "FAIL: $1" >&2; fails=$((fails + 1)); fi
}

echo "==> BAO keys declared in .env.example + pushed by gh-secrets.sh (via scripts/production-secrets.txt, w3/m173)"
for k in BAO_UNSEAL_KEY_1 BAO_UNSEAL_KEY_2 BAO_UNSEAL_KEY_3 BAO_ROOT_TOKEN; do
  assert ".env.example declares $k" "grep -q '^$k=' .env.example"
  # gh-secrets.sh pushes every table entry; deploy.yml's unseal step needs it
  # in production-deploy.
  assert "gh-secrets.sh pushes $k into production-deploy" "grep -Eq '^$k [^#]*production-deploy' scripts/production-secrets.txt"
done

if [ "$fails" -eq 0 ]; then
  echo "PASS: bao-init env-template/gh-secrets wiring"
  exit 0
fi
echo "FAIL: $fails assertion(s) failed" >&2
exit 1
