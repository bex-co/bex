#!/usr/bin/env bash
# Self-test for scripts/app-apply.sh against a stub curl, without a network: the
# request it sends, for a Blueprint larger than one command-line argument may be
# (128 KiB on Linux), with neither the token nor the Blueprint in curl's
# arguments.
set -euo pipefail
script="$(cd "$(dirname "$0")" && pwd)/app-apply.sh"

work="$(mktemp -d)"
trap 'rm -rf -- "$work"' EXIT
fails=0
ok() { echo "    ok: $1"; }
bad() {
  echo "FAIL: $1" >&2
  fails=$((fails + 1))
}

mkdir "$work/bin" "$work/tmp" "$work/app"
# The stub notes its arguments, its stdin, and the body file with its mode.
cat > "$work/bin/curl" << 'EOF'
#!/usr/bin/env bash
printf '%s\n' "$@" > "$NOTES/argv"
cat > "$NOTES/stdin"
for arg in "$@"; do
  case "$arg" in
    @*) cp "${arg#@}" "$NOTES/body"; ls -l "${arg#@}" | cut -c1-10 > "$NOTES/mode" ;;
  esac
done
echo '{"ok":true}'
exit "${STUB_EXIT:-0}"
EOF
chmod +x "$work/bin/curl"

token="bearer-fixture-$$-not-a-credential"
# 200 KB, with a marker that must not be seen in the arguments.
{
  printf 'services:\n  - name: web # marker-in-the-file\n'
  head -c 200000 /dev/zero | tr '\0' '#'
  printf '\n'
} > "$work/app/render.yaml"

# apply [NAME=value...]: run the script on the project directory.
apply() {
  rm -f "$work/argv" "$work/stdin" "$work/body" "$work/mode"
  env -u BEX_REPO -u BEX_BRANCH -u BEX_CONFIRM -u DRY_RUN PATH="$work/bin:$PATH" NOTES="$work" TMPDIR="$work/tmp" \
    BEX_API_URL=https://api.example.invalid/ BEX_API_TOKEN="$token" BEX_OWNER_ID=tea-test "$@" \
    bash "$script" "$work/app" > "$work/out" 2>&1
}
body_is() { jq -e --rawfile manifest "$work/app/render.yaml" "$1" "$work/body" > /dev/null; }

echo "app-apply.sh"
if apply BEX_BRANCH=main; then ok "a 200 KB Blueprint is sent"; else bad "a 200 KB Blueprint was not sent: $(head -c 300 "$work/out")"; fi
if grep -qx 'https://api.example.invalid/v1/blueprints/deploy' "$work/argv" \
  && body_is '. == {ownerId: "tea-test", repo: null, branch: "main", confirm: "", bexYaml: $manifest}'; then
  ok "the deploy request carries the whole file"
else
  bad "the deploy request is wrong: $(head -c 300 "$work/body")"
fi
if [ "$(cat "$work/stdin")" = "header = \"Authorization: Bearer $token\"" ] && ! grep -qF -- "$token" "$work/argv"; then
  ok "the token reaches curl on stdin, never in its arguments"
else
  bad "the token did not reach curl on stdin alone"
fi
if grep -q 'marker-in-the-file' "$work/argv"; then bad "the Blueprint is in curl's arguments"; else ok "the Blueprint is not in curl's arguments"; fi
[ "$(cat "$work/mode")" = "-rw-------" ] && ok "the request file is the caller's alone" || bad "the request file's mode was $(cat "$work/mode")"

if apply DRY_RUN=1 && grep -qx 'https://api.example.invalid/v1/blueprints/validate' "$work/argv" \
  && body_is '. == {ownerId: "tea-test", bexYaml: $manifest}'; then
  ok "DRY_RUN=1 validates the same file"
else
  bad "the validate request is wrong: $(head -c 300 "$work/out")"
fi

rc=0
apply STUB_EXIT=22 || rc=$?
[ "$rc" = 22 ] && ok "curl's failure is the script's" || bad "the script exited $rc when curl exited 22"
[ -z "$(ls -A "$work/tmp")" ] && ok "no request file is left behind" || bad "left behind: $(ls -A "$work/tmp")"

if [ "$fails" -ne 0 ]; then
  echo "$fails check(s) failed" >&2
  exit 1
fi
echo "PASS: app-apply.sh sends a large Blueprint from a private file and its token on stdin"
