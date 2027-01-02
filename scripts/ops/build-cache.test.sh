#!/usr/bin/env bash
# build-cache.test.sh: a production image build starts only from a layer cache
# that deploy.yml's own run on main signed, and nothing about a cache fails a
# deploy. docker, cosign, timeout and sleep are stubs; the workflow is read as
# it is.
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
fail() { echo "FAIL: $*" >&2; [ ! -s "$tmp/err" ] || sed 's/^/  | /' "$tmp/err" >&2; exit 1; }
ok() { echo "ok   $*"; }

digest() { printf 'sha256:%064d' "$1"; }
MAIN="https://github.com/example/repo/.github/workflows/deploy.yml@refs/heads/main"
ISSUER=https://token.actions.githubusercontent.com
APP=ghcr.io/example/app
WEB=ghcr.io/example/web

mkdir "$tmp/bin"
# timeout LIMIT CMD…: logs the limit it was given, then runs the command.
cat >"$tmp/bin/timeout" <<'STUB'
#!/usr/bin/env bash
echo "timeout $1 $2" >>"$CALLS"
shift
exec "$@"
STUB
cat >"$tmp/bin/sleep" <<'STUB'
#!/usr/bin/env bash
echo "sleep $*" >>"$CALLS"
STUB
# docker: TAGS has one "<image>:<tag> <digest>" line per published cache.
cat >"$tmp/bin/docker" <<'STUB'
#!/usr/bin/env bash
echo "docker $*" >>"$CALLS"
[ "$1 $2 $3 $5 $6" = "buildx imagetools inspect --format {{json .Manifest}}" ] || exit 99
found=$(awk -v ref="$4" '$1 == ref { print $2 }' <<<"$TAGS")
[ -n "$found" ] || { echo "ERROR: $4: not found" >&2; exit 1; }
[ "$found" != garbage ] || { echo "<html>bad gateway</html>"; exit 0; }
printf '{"mediaType":"application/vnd.oci.image.manifest.v1+json","digest":"%s","size":1}\n' "$found"
STUB
# cosign: SIGNED has one "<image>@<digest> <identity>" line per signature. A
# `sign` fails its first FAIL_SIGN attempts for each reference.
cat >"$tmp/bin/cosign" <<'STUB'
#!/usr/bin/env bash
echo "cosign $*" >>"$CALLS"
case "$1" in
  verify)
    [ "$2 $4 $5" = "--certificate-identity --certificate-oidc-issuer $ISSUER" ] || exit 99
    echo "a report on stdout"
    grep -qxF "$6 $3" <<<"$SIGNED"
    ;;
  sign) [ "$(grep -cF "cosign $*" "$CALLS")" -gt "${FAIL_SIGN:-0}" ] ;;
  *) exit 99 ;;
esac
STUB
chmod +x "$tmp/bin"/*
export CALLS="$tmp/calls" ISSUER

# run [ENV=VALUE…] -- ARGS…: sets $out (the step outputs, sorted) and $rc.
run() {
  local env=()
  while [ "$1" != -- ]; do env+=("$1"); shift; done
  shift
  : >"$CALLS"
  rc=0
  out=$(env PATH="$tmp/bin:$PATH" ${env[@]+"${env[@]}"} bash "$root/scripts/ops/build-cache.sh" "$@" 2>"$tmp/err") || rc=$?
  out=$(sort <<<"$out")
}
import() { run "$@" -- import "$MAIN" app="$APP:buildcache" web="$WEB:web-buildcache"; }

# ── import ──────────────────────────────────────────────────────────────────
TAGS="$APP:buildcache $(digest 1)"$'\n'"$WEB:web-buildcache $(digest 2)"
export TAGS
app="app=type=registry,ref=$APP@$(digest 1)"
web="web=type=registry,ref=$WEB@$(digest 2)"

import SIGNED="$APP@$(digest 1) $MAIN"$'\n'"$WEB@$(digest 2) $MAIN"
[ "$rc" = 0 ] && [ "$out" = "$app"$'\n'"$web" ] || fail "signed caches are not passed by digest (exit $rc): $out"
ok "a cache this workflow signed on main is used, by digest"
[ "$(grep -c '^timeout ' "$CALLS")" = "$(grep -cE '^(docker|cosign) ' "$CALLS")" ] || fail "a registry or cosign call has no time limit"
ok "every registry and cosign call has a time limit"

good="$WEB@$(digest 2) $MAIN"
# cold WHAT [ENV=VALUE…]: app builds without a cache and says so; web, whose
# cache is good, keeps it.
cold() {
  local what="$1"
  shift
  import SIGNED="$good" "$@"
  [ "$rc" = 0 ] || fail "$what fails the step (exit $rc)"
  [ "$out" = "app="$'\n'"$web" ] || fail "$what: $out"
  grep -q "^::warning::app: .*this build starts without one" "$tmp/err" || fail "$what: the log does not say so"
  ok "$what means a build without a cache"
}
cold "an unsigned cache"
for other in \
  "https://github.com/example/repo/.github/workflows/deploy.yml@refs/heads/other" \
  "https://github.com/example/repo/.github/workflows/other.yml@refs/heads/main" \
  "https://github.com/another/repo/.github/workflows/deploy.yml@refs/heads/main"; do
  cold "a cache signed by ${other#https://github.com/}" SIGNED="$good"$'\n'"$APP@$(digest 1) $other"
done
cold "a tag that left the signed digest" SIGNED="$good"$'\n'"$APP@$(digest 3) $MAIN"
cold "a cache nobody published" TAGS="$WEB:web-buildcache $(digest 2)"
! grep -qF "cosign verify --certificate-identity $MAIN --certificate-oidc-issuer $ISSUER $APP@" "$CALLS" || fail "verified a cache that does not exist"
cold "an unusable registry answer" TAGS="$APP:buildcache garbage"$'\n'"$WEB:web-buildcache $(digest 2)"
cold "a malformed digest" TAGS="$APP:buildcache sha256:abc"$'\n'"$WEB:web-buildcache $(digest 2)"

# Neither tool answers at all: every cache is dropped, and the step passes.
for tool in docker cosign; do
  mv "$tmp/bin/$tool" "$tmp/$tool"
  printf '#!/usr/bin/env bash\nexit 124\n' >"$tmp/bin/$tool"
  chmod +x "$tmp/bin/$tool"
  import SIGNED="$good"
  [ "$rc" = 0 ] && [ "$out" = "app="$'\n'"web=" ] || fail "an outage of $tool (exit $rc): $out"
  mv "$tmp/$tool" "$tmp/bin/$tool"
  ok "when $tool does not answer, every build goes without a cache"
done

# ── sign ────────────────────────────────────────────────────────────────────
# What buildx writes: the cache's descriptor is JSON inside a JSON string.
metadata() { printf '{"buildx.build.ref":"b/b0/x","cache.manifest":"{\\"mediaType\\":\\"m\\",\\"digest\\":\\"%s\\",\\"size\\":1}","containerimage.digest":"%s"}' "$1" "$(digest 9)"; }
signed() { grep -F "cosign sign " "$CALLS" | awk '{ print $NF }' | sort; }

run -- sign "$APP" "$(metadata "$(digest 4)")" "$WEB" "$(metadata "$(digest 5)")"
[ "$rc" = 0 ] && [ "$(signed)" = "$APP@$(digest 4)"$'\n'"$WEB@$(digest 5)" ] || fail "signed (exit $rc): $(signed)"
! grep -q '^docker ' "$CALLS" || fail "the signing looked a tag up instead of using the build's own digest"
ok "signs the digest each build reports, not what a tag names"
[ "$(grep -c "^timeout " "$CALLS")" = 2 ] || fail "a signing call has no time limit"
grep -qF "cosign sign --yes --oidc-provider=github-actions " "$CALLS" || fail "the signing can wait for a browser"
ok "a signing call is bounded and never interactive"

for none in '' '{}' '{"containerimage.digest":"x"}' '{"cache.manifest":"{}"}' 'not json'; do
  run -- sign "$APP" "$none" "$WEB" "$(metadata "$(digest 5)")"
  [ "$rc" = 0 ] && [ "$(signed)" = "$WEB@$(digest 5)" ] || fail "metadata '$none' (exit $rc): $(signed)"
  grep -q "^::warning::a build of $APP exported no layer cache" "$tmp/err" || fail "metadata '$none': no warning"
done
ok "a build that exported no cache is skipped with a warning"

run FAIL_SIGN=1 -- sign "$APP" "$(metadata "$(digest 4)")"
[ "$rc" = 0 ] && [ "$(signed | wc -l)" -eq 2 ] && ! grep -q '^::warning::' "$tmp/err" || fail "one failed attempt (exit $rc)"
ok "a brief signing error is tried again"
run FAIL_SIGN=9 -- sign "$APP" "$(metadata "$(digest 4)")"
[ "$rc" = 0 ] && [ "$(signed | wc -l)" -eq 2 ] && grep -q '^::warning::.*could not be signed' "$tmp/err" || fail "a lasting error (exit $rc)"
ok "a cache that cannot be signed is a warning, not a failure"

# ── a wrong call ────────────────────────────────────────────────────────────
run -- ; [ "$rc" = 2 ] || fail "no mode: exit $rc"
[ "$(grep -c '^usage: build-cache.sh ' "$tmp/err")" = 2 ] || fail "the usage text"
run -- import "$MAIN"; [ "$rc" = 2 ] || fail "import without a cache: exit $rc"
run -- import "$MAIN" app="$APP"; [ "$rc" = 2 ] || fail "import without a tag: exit $rc"
run -- sign "$APP"; [ "$rc" = 2 ] || fail "sign without metadata: exit $rc"
[ ! -s "$CALLS" ] || fail "a wrong call reached the registry"
ok "a wrong call is refused"

# ── the deploy uses it ──────────────────────────────────────────────────────
python3 - "$root/.github/workflows/deploy.yml" <<'PY' || exit 1
import re, sys
import yaml

workflow = yaml.safe_load(open(sys.argv[1]))
env = workflow["env"]
steps = workflow["jobs"]["build"]["steps"]


def need(held, message):
    if not held:
        sys.exit(f"FAIL: deploy.yml: {message}")


def at(found, what):
    hits = [i for i, step in enumerate(steps) if found(step)]
    need(len(hits) == 1, f"expected one step that {what}, found {len(hits)}")
    return hits[0]


def expand(text):
    text = re.sub(r"\$\{\{ env\.(\w+) \}\}", lambda m: env[m[1]], text)
    return re.sub(r"\$(\w+)", lambda m: env.get(m[1], m[0]), text)


importing = at(lambda s: "build-cache.sh import" in s.get("run", ""), "checks the layer caches")
signing = at(lambda s: "build-cache.sh sign" in s.get("run", ""), "signs the layer caches")
cosign = at(lambda s: s.get("uses", "").startswith("sigstore/cosign-installer@"), "installs cosign")
need(cosign < importing, "cosign is installed after the cache check")
for index in (importing, signing):
    step = steps[index]
    need(step.get("continue-on-error") is True, f"'{step['name']}' can fail the deploy")
    need(step.get("timeout-minutes", 99) <= 10, f"'{step['name']}' can hold the deploy")
need(
    steps[importing]["env"]["SIGNER"]
    == "https://github.com/${{ github.repository }}/.github/workflows/deploy.yml@refs/heads/main",
    "the trusted signer is not this workflow on main",
)
need('import "$SIGNER"' in steps[importing]["run"], "the cache check names another signer")

imported = dict(re.findall(r'(\w+)="([^"]+)"', expand(steps[importing]["run"])))
signed = set()
for image, name in re.findall(r'"(ghcr[^"]+)" "\$(\w+)"', expand(steps[signing]["run"])):
    source = re.fullmatch(r"\$\{\{ steps\.(\w+)\.outputs\.metadata \}\}", steps[signing]["env"][name])
    need(source, f"{name} is not a build's metadata")
    signed.add((source[1], image))

cached = set()
for job in workflow["jobs"].values():
    for index, step in enumerate(job.get("steps", [])):
        inputs = step.get("with") or {}
        need("cache-from" in inputs or "cache-to" not in inputs, f"{step.get('id')} exports a cache it never uses")
        if "cache-from" not in inputs:
            continue
        name = re.fullmatch(r"\$\{\{ steps\.layer_caches\.outputs\.(\w+) \}\}", inputs["cache-from"])
        need(name, f"{step.get('id')} starts from a cache nothing checked: {inputs['cache-from']}")
        need(job["steps"] is steps and importing < index < signing, f"{step['id']} is not between the check and the signing")
        target = re.match(r"type=registry,ref=([^,]+),", expand(inputs["cache-to"]))
        need(target and imported.get(name[1]) == target[1], f"{step['id']} does not start from the cache it exports")
        need("ignore-error=true" in inputs["cache-to"], f"{step['id']}'s cache export can fail the deploy")
        cached.add((step["id"], target[1].rsplit(":", 1)[0]))
need(steps[importing].get("id") == "layer_caches", "the cache check's outputs have another name")
need(cached and len(cached) == len(imported), f"{len(imported)} caches checked, {len(cached)} used")
need(cached == signed, f"caches exported but not signed, or the reverse: {sorted(cached ^ signed)}")
PY
ok "deploy.yml builds only from checked caches, signs each one it exports, and survives both steps failing"
echo "all build-cache tests passed"
