#!/usr/bin/env bash
# Unit tests for lib/image-digest-exists.sh's token request. Network-free: a
# stub curl on PATH is the registry and its token service, and hands any other
# address to the real curl, whose exit status it records.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
script="$repo_root/scripts/lib/image-digest-exists.sh"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

mkdir "$work/bin"
printf '{"token":"local"}\n' >"$work/token.json"
cat >"$work/bin/curl" <<EOF
#!/usr/bin/env bash
case "\${*: -1}" in
  https://registry.example.test/v2/app/manifests/*)
    printf '%s\n' "\$*" >>"$work/registry"
    case "\$*" in
      *"-D -"*) printf 'HTTP/2 401 \r\nwww-authenticate: Bearer realm="%s",service="registry"\r\n\r\n' "\$REALM" ;;
      *"Authorization: Bearer pull"*) printf 200 ;;
      *) printf 403 ;;
    esac ;;
  "https://auth.example.test/token?scope=repository:app:pull&service=registry") printf '{"token":"pull"}\n' ;;
  *)
    rc=0
    "$(command -v curl)" "\$@" || rc=\$?
    echo "\$rc" >"$work/real-curl-exit"
    exit "\$rc" ;;
esac
EOF
chmod +x "$work/bin/curl"

failures=0
fail() {
  echo "FAIL: $1" >&2
  cat "$work/log" >&2
  failures=$((failures + 1))
}
run() { # run <realm>: the check against a registry that names this token address
  rm -f "$work/registry" "$work/real-curl-exit"
  REALM="$1" PATH="$work/bin:$PATH" bash "$script" \
    "registry.example.test/app@sha256:$(printf 'a%.0s' {1..64})" >"$work/log" 2>&1
}

if run https://auth.example.test/token; then
  echo "ok: a token from an https address is used"
else
  fail "a token from an https address was not used"
fi

# curl exits 1 for a protocol it was told not to use, before it opens anything.
for realm in "file://$work/token.json" http://127.0.0.1:1/token; do
  if run "$realm"; then
    fail "a token address of ${realm%%:*}: passed the check"
  elif grep -q "Authorization" "$work/registry"; then
    fail "a token from a ${realm%%:*}: address reached the registry"
  elif [ "$(cat "$work/real-curl-exit")" != 1 ]; then
    fail "a ${realm%%:*}: token address was opened"
  else
    echo "ok: a ${realm%%:*}: token address is refused, and the registry gets no token"
  fi
done

if [ "$failures" -gt 0 ]; then
  echo "$failures image-digest-exists test(s) failed" >&2
  exit 1
fi
echo "all image-digest-exists tests passed"
