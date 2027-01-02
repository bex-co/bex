#!/usr/bin/env bash
# Self-test for scripts/build-toolchain-freshness.sh. Fixture trees prove
# fail-closed inventory validation, byte-identical resolve, exact old→new
# drift, and issue open/update/close/noop — without contacting a registry
# or GitHub.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
SCRIPT="$here/build-toolchain-freshness.sh"
root="$(cd "$here/.." && pwd)"
[ -x "$SCRIPT" ] || { echo "FAIL: $SCRIPT not executable" >&2; exit 1; }

fails=0
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

DIGEST_A='sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa'
DIGEST_B='sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb'
DIGEST_C='sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc'

inventory_json() {
  local committed="${1:-$DIGEST_A}"
  cat <<EOF
{
  "schema": "bex.build-toolchain-freshness/v1",
  "images": [
    {
      "id": "cnb-builder",
      "kind": "builder",
      "upstream": "docker.io/example/builder:latest",
      "committed": "example/builder@${committed}",
      "resolved_at": "2026-08-18T00:00:00Z",
      "source": "fixture",
      "files": ["pin.go"]
    }
  ]
}
EOF
}

write_tree() {
  local dir="$1" committed="${2:-$DIGEST_A}"
  mkdir -p "$dir"
  inventory_json "$committed" >"$dir/inv.json"
  printf 'image := "example/builder@%s"\n' "$committed" >"$dir/pin.go"
}

assert() {
  local label="$1" want="$2"
  shift 2
  set +e
  local err
  err="$("$@" 2>&1 >/dev/null)"
  local got=$?
  set -e
  if [ "$got" -ne "$want" ]; then
    echo "FAIL: $label — exit $got, want $want" >&2
    echo "$err" >&2
    fails=$((fails + 1))
    return
  fi
  echo "ok: $label (exit $got)"
}

assert_stdout() {
  local label="$1" needle="$2"
  shift 2
  local out
  out="$("$@")"
  # A here-string, not a pipe: grep -q exits at its first match, and under
  # pipefail the printf it leaves behind can die of SIGPIPE, so a match read
  # as a miss (scripts (test) on 243b61c901).
  if ! grep -qF -- "$needle" <<<"$out"; then
    echo "FAIL: $label — stdout did not contain '$needle'" >&2
    echo "$out" >&2
    fails=$((fails + 1))
    return
  fi
  echo "ok: $label"
}

# GREEN: the committed tree validates.
assert "canonical inventory validates" 0 env -u FRESHNESS_INVENTORY -u FRESHNESS_ROOT -u FRESHNESS_PIN_SITES "$SCRIPT" validate

# Canonical discovery must cover supplied derivatives without a fixture override.
write_tree "$tmp/supplied"
python3 - "$root/scripts/lib/toolchain-freshness.py" "$tmp/supplied" "$DIGEST_C" <<'PYFIXTURE'
import importlib.util, json, sys
from pathlib import Path
sys.dont_write_bytecode = True
spec = importlib.util.spec_from_file_location("freshness_fixture", sys.argv[1])
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)
fixture = Path(sys.argv[2])
for site in module.CANONICAL_PIN_SITES:
    target = fixture / site
    target.parent.mkdir(parents=True, exist_ok=True)
    target.write_text("")
native_site = "lego/operator/internal/build/nativebases.go"
(fixture / native_site).write_text('package build\nvar supplied = "ghcr.io/bex-co/bex-cnb-run@' + sys.argv[3] + '"\n')
inventory = json.loads((fixture / "inv.json").read_text())
inventory["images"].append(dict(inventory["images"][0], id="native-supplier", kind="native-base", upstream="ghcr.io/bex-co/bex-cnb-run:native-fixture", committed="ghcr.io/bex-co/bex-cnb-run@" + sys.argv[3], files=[native_site]))
(fixture / "covered.json").write_text(json.dumps(inventory))
PYFIXTURE
assert "canonical supplied-base digest needs inventory coverage" 1 \
  env -u FRESHNESS_PIN_SITES FRESHNESS_ROOT="$tmp/supplied" FRESHNESS_INVENTORY="$tmp/supplied/inv.json" "$SCRIPT" validate
assert "inventoried canonical supplied-base digest validates" 0 \
  env -u FRESHNESS_PIN_SITES FRESHNESS_ROOT="$tmp/supplied" FRESHNESS_INVENTORY="$tmp/supplied/covered.json" "$SCRIPT" validate

# The single common foundation is an independent upstream input, even while
# the operator's adopted common pin is empty.
printf 'ARG BASE_IMAGE=buildpack-deps:bookworm@%s\n' "$DIGEST_B" >"$tmp/supplied/deploy/native-common/Dockerfile"
assert "canonical common source needs inventory coverage" 1 \
  env -u FRESHNESS_PIN_SITES FRESHNESS_ROOT="$tmp/supplied" FRESHNESS_INVENTORY="$tmp/supplied/covered.json" "$SCRIPT" validate
python3 - "$tmp/supplied" "$DIGEST_B" <<'PYFIXTURE'
import json, sys
from pathlib import Path
fixture = Path(sys.argv[1])
inventory = json.loads((fixture / "covered.json").read_text())
inventory["images"].append(dict(inventory["images"][0], id="native-common-source", kind="native-base", upstream="docker.io/library/buildpack-deps:bookworm", committed="buildpack-deps:bookworm@" + sys.argv[2], files=["deploy/native-common/Dockerfile"]))
(fixture / "common-covered.json").write_text(json.dumps(inventory))
PYFIXTURE
assert "inventoried canonical common source validates" 0 \
  env -u FRESHNESS_PIN_SITES FRESHNESS_ROOT="$tmp/supplied" FRESHNESS_INVENTORY="$tmp/supplied/common-covered.json" "$SCRIPT" validate

# RED: missing coverage of a pin-site digest.
write_tree "$tmp/uncovered"
printf 'extra := "other@%s"\n' "$DIGEST_C" >>"$tmp/uncovered/pin.go"
assert "uncovered pin-site digest fails" 1 \
  env FRESHNESS_ROOT="$tmp/uncovered" FRESHNESS_INVENTORY="$tmp/uncovered/inv.json" \
      FRESHNESS_PIN_SITES="pin.go" "$SCRIPT" validate

# RED: listed file lacks the committed digest.
write_tree "$tmp/mismatch"
printf 'image := "example/builder@%s"\n' "$DIGEST_B" >"$tmp/mismatch/pin.go"
assert "committed digest missing from file fails" 1 \
  env FRESHNESS_ROOT="$tmp/mismatch" FRESHNESS_INVENTORY="$tmp/mismatch/inv.json" \
      FRESHNESS_PIN_SITES="pin.go" "$SCRIPT" validate

# RED: a file that names a copy the workflow does not make.
write_tree "$tmp/copyname"
printf 'image := "ghcr.io/bex-co/bex-cnb-run:example-builder-latest-aaaaaaaaaaaa@%s"\n' "$DIGEST_A" >>"$tmp/copyname/pin.go"
sed -i.bak "s|example/builder@$DIGEST_A|example/builder:latest@$DIGEST_A|" "$tmp/copyname/inv.json"
assert "a file may name bex's copy of the pin" 0 \
  env FRESHNESS_ROOT="$tmp/copyname" FRESHNESS_INVENTORY="$tmp/copyname/inv.json" \
      FRESHNESS_PIN_SITES="pin.go" "$SCRIPT" validate
sed -i.bak 's|builder-latest-|builder-|' "$tmp/copyname/pin.go"
assert "a copy under another name fails" 1 \
  env FRESHNESS_ROOT="$tmp/copyname" FRESHNESS_INVENTORY="$tmp/copyname/inv.json" \
      FRESHNESS_PIN_SITES="pin.go" "$SCRIPT" validate

# RED: malformed metadata.
printf '{"schema":"nope","images":[]}\n' >"$tmp/bad.json"
assert "malformed schema fails" 1 \
  env FRESHNESS_INVENTORY="$tmp/bad.json" FRESHNESS_ROOT="$tmp" FRESHNESS_PIN_SITES="" "$SCRIPT" validate

printf '{"schema":"bex.build-toolchain-freshness/v1","images":[{"id":"cnb-builder","kind":"builder","upstream":"docker.io/example/builder:latest","committed":"example/builder@sha256:dead","resolved_at":"2026-08-18T00:00:00Z","source":"x","files":["pin.go"]}]}\n' >"$tmp/shortdigest.json"
assert "short digest fails" 1 \
  env FRESHNESS_INVENTORY="$tmp/shortdigest.json" FRESHNESS_ROOT="$tmp" FRESHNESS_PIN_SITES="" "$SCRIPT" validate

# GREEN: resolve against a fixture map is byte-identical across runs.
write_tree "$tmp/stable"
printf '{"docker.io/example/builder:latest":"%s"}\n' "$DIGEST_A" >"$tmp/stable/digests.json"
run_resolve() {
  env FRESHNESS_ROOT="$tmp/stable" FRESHNESS_INVENTORY="$tmp/stable/inv.json" \
      FRESHNESS_PIN_SITES="pin.go" FRESHNESS_DIGESTS="$tmp/stable/digests.json" \
      "$SCRIPT" resolve
}
run_resolve >"$tmp/r1.json"
run_resolve >"$tmp/r2.json"
if ! cmp -s "$tmp/r1.json" "$tmp/r2.json"; then
  echo "FAIL: repeated resolve is not byte-identical" >&2
  fails=$((fails + 1))
else
  echo "ok: repeated resolve is byte-identical"
fi
assert_stdout "unchanged resolve reports changed=false" '"changed": false' cat "$tmp/r1.json"

# Drift: exact old → new replacement, worktree untouched.
printf '{"docker.io/example/builder:latest":"%s"}\n' "$DIGEST_B" >"$tmp/stable/digests.json"
env FRESHNESS_ROOT="$tmp/stable" FRESHNESS_INVENTORY="$tmp/stable/inv.json" \
    FRESHNESS_PIN_SITES="pin.go" FRESHNESS_DIGESTS="$tmp/stable/digests.json" \
    "$SCRIPT" resolve >"$tmp/drift.json"
assert_stdout "drift names committed digest" "$DIGEST_A" cat "$tmp/drift.json"
assert_stdout "drift names observed digest" "$DIGEST_B" cat "$tmp/drift.json"
assert_stdout "drift sets changed=true" '"changed": true' cat "$tmp/drift.json"
if ! grep -q "$DIGEST_A" "$tmp/stable/pin.go"; then
  echo "FAIL: resolve mutated the pin file" >&2
  fails=$((fails + 1))
else
  echo "ok: resolve does not edit the worktree"
fi

# ghcr.io upstream (w1/m169 `cnb-run-image`): parse to the ghcr.io registry and
# resolve through its anonymous token + manifest endpoints, not Docker Hub's.
# The HTTP layer is stubbed, so this exercises the real parse/resolve path
# without contacting a registry.
if ghcr_out="$(python3 - "$here/lib/toolchain-freshness.py" <<'PY' 2>&1
import importlib.util, sys
spec = importlib.util.spec_from_file_location("freshness", sys.argv[1])
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)
ref = "ghcr.io/bex-co/bex-cnb-run:latest"
got = m.parse_upstream(ref)
assert got == ("ghcr.io", "bex-co/bex-cnb-run", "latest"), got
calls = []
def fake_json(url, headers=None):
    calls.append(url)
    return {"token": "anon"}
def fake_digest(url, headers):
    calls.append(url)
    assert headers.get("Authorization") == "Bearer anon", headers
    return "sha256:" + "d" * 64
m.http_json, m.http_digest = fake_json, fake_digest
assert m.resolve_upstream(ref) == "sha256:" + "d" * 64
assert calls == [
    "https://ghcr.io/token?service=ghcr.io&scope=repository%3Abex-co%2Fbex-cnb-run%3Apull",
    "https://ghcr.io/v2/bex-co/bex-cnb-run/manifests/latest",
], calls
PY
)"; then
  echo "ok: ghcr.io upstream parses and resolves via ghcr.io token + manifest"
else
  echo "FAIL: ghcr.io upstream parse/resolve — $ghcr_out" >&2
  fails=$((fails + 1))
fi

# npm-package upstream (w8/m73 `native-pnpm`): resolve the dist-tag through
# the npm registry and hash the tarball it names — never an image registry.
if npm_out="$(python3 - "$here/lib/toolchain-freshness.py" <<'PY' 2>&1
import importlib.util, sys
spec = importlib.util.spec_from_file_location("freshness", sys.argv[1])
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)
calls = []
def fake_json(url, headers=None):
    calls.append(url)
    return {"dist": {"tarball": "https://registry.npmjs.org/pnpm/-/pnpm-10.0.0.tgz"}}
def fake_sha256(url):
    calls.append(url)
    return "sha256:" + "e" * 64
def no_image_registry(*args):
    raise AssertionError("npm-package resolved through an image registry")
m.http_json, m.http_sha256, m.http_digest = fake_json, fake_sha256, no_image_registry
assert m.resolve_upstream("registry.npmjs.org/pnpm:latest-10") == "sha256:" + "e" * 64
assert calls == [
    "https://registry.npmjs.org/pnpm/latest-10",
    "https://registry.npmjs.org/pnpm/-/pnpm-10.0.0.tgz",
], calls
PY
)"; then
  echo "ok: npm-package upstream resolves via npm dist-tag + tarball sha256"
else
  echo "FAIL: npm-package upstream resolve — $npm_out" >&2
  fails=$((fails + 1))
fi

# release-asset upstream (w8/m106 `native-hugo-*`): hash the GitHub release
# asset the tag serves — never an image registry.
if asset_out="$(python3 - "$here/lib/toolchain-freshness.py" <<'PY' 2>&1
import importlib.util, sys
spec = importlib.util.spec_from_file_location("freshness", sys.argv[1])
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)
calls = []
def fake_sha256(url):
    calls.append(url)
    return "sha256:" + "f" * 64
def no_image_registry(*args):
    raise AssertionError("release-asset resolved through an image registry")
m.http_sha256, m.http_digest, m.http_json = fake_sha256, no_image_registry, no_image_registry
ref = "github.com/gohugoio/hugo/hugo_extended_0.111.3_linux-amd64.tar.gz:v0.111.3"
assert m.resolve_upstream(ref) == "sha256:" + "f" * 64
assert calls == [
    "https://github.com/gohugoio/hugo/releases/download/v0.111.3/hugo_extended_0.111.3_linux-amd64.tar.gz",
], calls
try:
    m.resolve_upstream("github.com/gohugoio/hugo:v0.111.3")
except RuntimeError:
    pass
else:
    raise AssertionError("an asset-less release-asset ref resolved")
PY
)"; then
  echo "ok: release-asset upstream resolves via the GitHub release download sha256"
else
  echo "FAIL: release-asset upstream resolve — $asset_out" >&2
  fails=$((fails + 1))
fi

body="$(env "$SCRIPT" issue-body "$tmp/drift.json")"
if ! grep -qF "$DIGEST_A" <<<"$body" || ! grep -qF "$DIGEST_B" <<<"$body"; then
  echo "FAIL: issue body omitted exact digests" >&2
  fails=$((fails + 1))
else
  echo "ok: issue body carries exact replacements"
fi
if ! grep -qF 'never edits, commits, or merges' <<<"$body"; then
  echo "FAIL: issue body must say the workflow never applies a pin" >&2
  fails=$((fails + 1))
else
  echo "ok: issue body is a review request"
fi

action() { env EXISTING_ISSUE="${1:-}" "$SCRIPT" issue-action "$2"; }
[ "$(action '' "$tmp/drift.json")" = open ] || { echo "FAIL: new drift should open" >&2; fails=$((fails + 1)); }
[ "$(action '12' "$tmp/drift.json")" = update ] || { echo "FAIL: repeated drift should update" >&2; fails=$((fails + 1)); }
[ "$(action '' "$tmp/r1.json")" = noop ] || { echo "FAIL: no-drift without issue should noop" >&2; fails=$((fails + 1)); }
[ "$(action '12' "$tmp/r1.json")" = close ] || { echo "FAIL: no-drift with issue should close" >&2; fails=$((fails + 1)); }
echo "ok: issue open/update/close/noop decisions"

wf="$root/.github/workflows/build-toolchain-freshness.yml"
if grep -Eq '\$\{\{[[:space:]]*secrets\.|git (commit|push)|gh pr ' "$wf"; then
  echo "FAIL: freshness workflow must not edit the tree or reference production secrets" >&2
  fails=$((fails + 1))
else
  echo "ok: freshness workflow is issue-only and secret-free"
fi
if ! grep -q 'permissions:' "$wf" || ! grep -q 'contents: read' "$wf" || ! grep -q 'issues: write' "$wf"; then
  echo "FAIL: freshness workflow permissions must be contents:read + issues:write" >&2
  fails=$((fails + 1))
else
  echo "ok: freshness workflow permissions are least privilege"
fi

for embedded in toolchain-freshness.json native-images.json; do
  if ! grep -qxF "!operator/internal/build/$embedded" "$root/lego/.dockerignore"; then
    echo "FAIL: image build context must re-include the embedded $embedded" >&2
    fails=$((fails + 1))
  else
    echo "ok: dockerignore admits the embedded $embedded"
  fi
done

# Line staleness (w5/m144): a Go pin one minor behind upstream's newest line is
# drift even when its own tag's digest has not moved; a current line is not.
mkdir -p "$tmp/line"
printf '{"schema":"bex.build-toolchain-freshness/v1","images":[{"id":"cnb-builder","kind":"builder","upstream":"docker.io/example/builder:latest","committed":"example/builder@%s","resolved_at":"2026-10-20T00:00:00Z","source":"x","files":["pin.go"]},{"id":"native-go","kind":"native-base","upstream":"docker.io/library/golang:1.27-bookworm","committed":"golang:1.27-bookworm@%s","resolved_at":"2026-10-20T00:00:00Z","source":"x","files":["pin.go"]}]}\n' "$DIGEST_A" "$DIGEST_B" >"$tmp/line/inv.json"
printf 'a := "example/builder@%s"\nb := "golang:1.27-bookworm@%s"\n' "$DIGEST_A" "$DIGEST_B" >"$tmp/line/pin.go"
printf '{"docker.io/example/builder:latest":"%s","docker.io/library/golang:1.27-bookworm":"%s"}\n' "$DIGEST_A" "$DIGEST_B" >"$tmp/line/digests.json"
line_resolve() {
  printf '{"native-go":"%s"}\n' "$1" >"$tmp/line/lines.json"
  env FRESHNESS_ROOT="$tmp/line" FRESHNESS_INVENTORY="$tmp/line/inv.json" \
      FRESHNESS_PIN_SITES="pin.go" FRESHNESS_DIGESTS="$tmp/line/digests.json" \
      FRESHNESS_LATEST_LINES="$tmp/line/lines.json" "$SCRIPT" resolve
}
line_resolve 1.28 >"$tmp/line/behind.json"
assert_stdout "a Go pin one minor behind is drift" '"newer_line": "1.28"' cat "$tmp/line/behind.json"
assert_stdout "a Go pin one minor behind sets changed=true" '"changed": true' cat "$tmp/line/behind.json"
line_resolve 1.27 >"$tmp/line/current.json"
if grep -q '"changed": true' "$tmp/line/current.json"; then
  echo "FAIL: a current Go line is not drift" >&2
  fails=$((fails + 1))
else
  echo "ok: a current Go line is not drift"
fi
# Lines compare numerically: 1.3 is older than 1.27, not newer.
line_resolve 1.3 >"$tmp/line/older.json"
if grep -q '"changed": true' "$tmp/line/older.json"; then
  echo "FAIL: an upstream line of 1.3 is not newer than a 1.27 pin" >&2
  fails=$((fails + 1))
else
  echo "ok: lines compare numerically, not as strings"
fi
# A feed that answers the wrong shape is a warning, not a failed resolve.
printf '{"native-go":["1.28"]}\n' >"$tmp/line/bad.json"
if env FRESHNESS_ROOT="$tmp/line" FRESHNESS_INVENTORY="$tmp/line/inv.json" \
    FRESHNESS_PIN_SITES="pin.go" FRESHNESS_DIGESTS="$tmp/line/digests.json" \
    FRESHNESS_LATEST_LINES="$tmp/line/bad.json" "$SCRIPT" resolve >/dev/null 2>"$tmp/line/bad.err"; then
  echo "ok: a malformed line feed does not fail the resolve"
else
  echo "FAIL: a malformed line feed failed the resolve: $(cat "$tmp/line/bad.err")" >&2
  fails=$((fails + 1))
fi

# Missing release lines (w8/335): Python 3.15 shipped while the pinned lines
# stopped at 3.14. A released line newer than every pinned one is flagged on
# the newest pinned entry only; an exact-patch pin is no newer line.
mkdir -p "$tmp/release"
python3 - "$tmp/release" "$DIGEST_A" "$DIGEST_B" "$DIGEST_C" <<'PYFIXTURE'
import json, sys
from pathlib import Path
root, a, b, c = Path(sys.argv[1]), *sys.argv[2:]
entries = [("cnb-builder", "builder", "docker.io/example/builder:latest", "example/builder", a),
           ("native-python", "native-base", "docker.io/library/python:3.13-bookworm", "python:3.13-bookworm", b),
           ("native-python-3-14", "native-base", "docker.io/library/python:3.14-bookworm", "python:3.14-bookworm", c),
           ("native-node-26", "native-base", "docker.io/library/node:26-bookworm", "node:26-bookworm", a),
           ("native-node-14-21-2", "native-base", "docker.io/library/node:14.21.2-bullseye", "node:14.21.2-bullseye", b)]
images = [{"id": ident, "kind": kind, "upstream": upstream, "committed": name + "@" + digest,
           "resolved_at": "2026-10-20T00:00:00Z", "source": "x", "files": ["pin.go"]}
          for ident, kind, upstream, name, digest in entries]
(root / "inv.json").write_text(json.dumps({"schema": "bex.build-toolchain-freshness/v1", "images": images}))
(root / "pin.go").write_text("".join(f'"{image["committed"]}"\n' for image in images))
(root / "digests.json").write_text(json.dumps({image["upstream"]: image["committed"].split("@")[1] for image in images}))
PYFIXTURE
release_resolve() {
  printf '{"docker.io/library/python":"%s","docker.io/library/node":"%s"}\n' "$1" "$2" >"$tmp/release/lines.json"
  env FRESHNESS_ROOT="$tmp/release" FRESHNESS_INVENTORY="$tmp/release/inv.json" \
      FRESHNESS_PIN_SITES="pin.go" FRESHNESS_DIGESTS="$tmp/release/digests.json" \
      FRESHNESS_LATEST_LINES="$tmp/release/lines.json" "$SCRIPT" resolve
}
release_resolve 3.15.2 26.13.1 >"$tmp/release/missing.json"
if python3 - "$tmp/release/missing.json" <<'PYCHECK'
import json, sys
report = {image["id"]: image for image in json.load(open(sys.argv[1]))["images"]}
flagged = {ident: image["missing_line"] for ident, image in report.items() if "missing_line" in image}
changed = {ident for ident, image in report.items() if image["changed"]}
sys.exit(0 if flagged == {"native-python-3-14": "3.15"} and changed == {"native-python-3-14"} else 1)
PYCHECK
then
  echo "ok: a released Python line newer than every pinned one is flagged on the newest pin"
else
  echo "FAIL: missing Python 3.15 line not flagged on native-python-3-14 alone: $(cat "$tmp/release/missing.json")" >&2
  fails=$((fails + 1))
fi
assert_stdout "the issue body asks for the missing line" 'released line missing: `3.15`' \
  "$SCRIPT" issue-body "$tmp/release/missing.json"
release_resolve 3.14.10 27.0.0 >"$tmp/release/node.json"
assert_stdout "a released Node major newer than every pinned one is flagged" '"missing_line": "27"' cat "$tmp/release/node.json"
# Lines compare numerically: 3.9 is older than 3.14.
release_resolve 3.9.25 26.13.1 >"$tmp/release/current.json"
if grep -q '"changed": true' "$tmp/release/current.json"; then
  echo "FAIL: no released line is newer than the pinned ones" >&2
  fails=$((fails + 1))
else
  echo "ok: released lines compare numerically, and current ones are not drift"
fi

# A reviewed line's version field must be the patch its image carries
# (w3/m635): resolve reads the patch from the committed image's config and
# reports a line whose field disagrees, in the issue too. Elixir records its
# own as v1.18.6.
mkdir -p "$tmp/version"
write_tree "$tmp/version"
python3 - "$tmp/version" "$DIGEST_B" "$DIGEST_C" <<'PYFIXTURE'
import json, sys
from pathlib import Path
fixture, ruby, elixir = Path(sys.argv[1]), sys.argv[2], sys.argv[3]
native = fixture / "lego/operator/internal/build/native.go"
native.parent.mkdir(parents=True)
native.write_text(
    '\t{line: "3.4", version: "3.4.12", image: "ruby:3.4-bookworm@' + ruby + '"},\n'
    '\t{line: "1.18", version: "1.18.6", otp: "28", image: "elixir:1.18@' + elixir + '", debian: "trixie"},\n')
inventory = json.loads((fixture / "inv.json").read_text())
base = inventory["images"][0]
inventory["images"] += [
    dict(base, id="native-ruby", kind="native-base", upstream="docker.io/library/ruby:3.4-bookworm",
         committed="ruby:3.4-bookworm@" + ruby, files=[str(native.relative_to(fixture))]),
    dict(base, id="native-elixir", kind="native-base", upstream="docker.io/library/elixir:1.18",
         committed="elixir:1.18@" + elixir, files=[str(native.relative_to(fixture))]),
]
(fixture / "inv.json").write_text(json.dumps(inventory))
(fixture / "digests.json").write_text(json.dumps({
    "docker.io/example/builder:latest": base["committed"].split("@")[1],
    "docker.io/library/ruby:3.4-bookworm": ruby, "docker.io/library/elixir:1.18": elixir}))
PYFIXTURE
version_resolve() {
  printf '{"%s":"%s","%s":"v1.18.6"}\n' "$DIGEST_B" "$1" "$DIGEST_C" >"$tmp/version/versions.json"
  echo '{}' >"$tmp/version/lines.json"
  env FRESHNESS_ROOT="$tmp/version" FRESHNESS_INVENTORY="$tmp/version/inv.json" \
      FRESHNESS_PIN_SITES=$'pin.go\nlego/operator/internal/build/native.go' \
      FRESHNESS_DIGESTS="$tmp/version/digests.json" FRESHNESS_IMAGE_VERSIONS="$tmp/version/versions.json" \
      FRESHNESS_LATEST_LINES="$tmp/version/lines.json" "$SCRIPT" resolve
}
version_resolve 3.4.13 >"$tmp/version/stale.json"
if python3 - "$tmp/version/stale.json" <<'PYCHECK'
import json, sys
report = {image["id"]: image for image in json.load(open(sys.argv[1]))["images"]}
assert report["native-ruby"]["changed"] is True, report["native-ruby"]
assert report["native-ruby"]["version_mismatch"] == {"field": "3.4.12", "image": "3.4.13"}, report["native-ruby"]
assert not report["native-elixir"]["changed"] and "version_mismatch" not in report["native-elixir"], report["native-elixir"]
assert not report["cnb-builder"]["changed"], report["cnb-builder"]
PYCHECK
then
  echo "ok: a version field the image does not carry is drift, and v1.18.6 is 1.18.6"
else
  echo "FAIL: a stale version field was not flagged on its line alone: $(cat "$tmp/version/stale.json")" >&2
  fails=$((fails + 1))
fi
assert_stdout "the issue body names the stale version field" 'version field `3.4.12`, but the committed image carries `3.4.13`' \
  "$SCRIPT" issue-body "$tmp/version/stale.json"
version_resolve 3.4.12 >"$tmp/version/current.json"
if grep -q '"changed": true' "$tmp/version/current.json"; then
  echo "FAIL: version fields that match their images are drift: $(cat "$tmp/version/current.json")" >&2
  fails=$((fails + 1))
else
  echo "ok: version fields that match their images are not drift"
fi
# The registry path reads the linux/amd64 config: an Env variable, or Bun's
# label; a repository that records no patch is never read.
if version_out="$(python3 - "$here/lib/toolchain-freshness.py" <<'PY' 2>&1
import importlib.util, os, sys
spec = importlib.util.spec_from_file_location("freshness", sys.argv[1])
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)
for key in ("FRESHNESS_DIGESTS", "FRESHNESS_IMAGE_VERSIONS"):
    os.environ.pop(key, None)
configs = {
    "ruby": {"Env": ["PATH=/usr/local/bin", "RUBY_VERSION=3.4.13"]},
    "bun": {"Env": ["PATH=/usr/local/bin"], "Labels": {"org.opencontainers.image.version": "1.4.5"}},
}
calls = []
def fake_json(url, headers=None):
    calls.append(url)
    if "/token" in url:
        return {"token": "anon"}
    name = "bun" if "oven/bun" in url else "ruby"
    if url.endswith("/manifests/sha256:" + "a" * 64):
        return {"manifests": [
            {"digest": "sha256:arm", "platform": {"os": "linux", "architecture": "arm64"}},
            {"digest": "sha256:amd", "platform": {"os": "linux", "architecture": "amd64"}}]}
    if url.endswith("/manifests/sha256:amd"):
        return {"config": {"digest": "sha256:cfg"}}
    if url.endswith("/blobs/sha256:cfg"):
        return {"config": configs[name]}
    raise AssertionError(url)
m.http_json = m.http_pinned_json = fake_json
digest = "sha256:" + "a" * 64
assert m.image_version("docker.io/library/ruby:3.4-bookworm", digest) == "3.4.13"
assert not any("sha256:arm" in url for url in calls), calls
# Docker Hub's quota is spent only on what its mirror does not have.
assert all(url.startswith("https://mirror.gcr.io/") for url in calls), calls
def no_mirror(url, headers=None):
    if url.startswith("https://mirror.gcr.io/"):
        raise RuntimeError("404")
    return fake_json(url, headers)
m.http_pinned_json = no_mirror
assert m.image_version("docker.io/library/ruby:3.4-bookworm", digest) == "3.4.13"
m.http_pinned_json = fake_json
assert m.image_version("docker.io/oven/bun:1.4", digest) == "1.4.5"
calls.clear()
assert m.image_version("docker.io/library/golang:1.27-bookworm", digest) is None and calls == [], calls
PY
)"; then
  echo "ok: image versions come from the linux/amd64 config's Env or label"
else
  echo "FAIL: image version read — $version_out" >&2
  fails=$((fails + 1))
fi

# native-images writes what the pinned runtime images hold, once bex's copy of
# each can be pulled. It reads only the ones it lacks, drops the ones nothing pins, and --check refuses an entry that is not
# what a registry serves. A body that is not its digest's is refused too.
if native_out="$(python3 - "$here/lib/toolchain-freshness.py" "$tmp/native" <<'PY' 2>&1
import hashlib, importlib.util, json, os, sys
from pathlib import Path
spec = importlib.util.spec_from_file_location("freshness", sys.argv[1])
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)
root = Path(sys.argv[2])
os.environ["FRESHNESS_ROOT"] = str(root)
os.environ.pop("FRESHNESS_INVENTORY", None)
blobs, asked = {}, []
def blob(value):
    body = json.dumps(value).encode()
    digest = "sha256:" + hashlib.sha256(body).hexdigest()
    blobs[digest] = body
    return digest
def image(version):
    config = blob({"config": {"Env": ["NODE_VERSION=" + version]}, "history": [{"created_by": "RUN " + version}, {}]})
    manifest = blob({"config": {"digest": config}})
    return blob({"manifests": [{"digest": manifest, "platform": {"os": "linux", "architecture": "amd64"}}]})
def http_bytes(url, headers=None):
    asked.append(url)
    return blobs[url.rsplit("/", 1)[1]]
m.http_bytes = http_bytes
copied = set()
def missing_copies(images):
    return [image for image in images if image not in copied]
m.missing_copies = missing_copies
old, new = "node:24-bookworm@" + image("24.1.0"), "node:24-bookworm@" + image("24.2.0")
line, exact = "golang:1.27-bookworm@" + image("1.27.5"), "node:24.0.1-bookworm@" + image("24.0.1")
entries = {"other": ("docker.io/oven/tool:1", "oven/tool:1@" + new[-71:]), "line": ("docker.io/library/golang:1.27-bookworm", line),
           "exact": ("docker.io/library/node:24.0.1-bookworm", exact)}
def pin(node):
    pins = entries | {"cnb-builder": ("docker.io/library/node:24-bookworm", node)}
    m.inventory_path(None).parent.mkdir(parents=True, exist_ok=True)
    m.inventory_path(None).write_text(json.dumps({"schema": m.SCHEMA, "images": [
        {"id": ident, "kind": "native-base", "upstream": upstream, "committed": committed, "resolved_at": "2026-08-18T00:00:00Z",
         "source": "fixture", "files": ["lego/x"]} for ident, (upstream, committed) in pins.items()]}))
pin(old)
def refused(what, *args):
    try:
        m.main(["x", "native-images", *args])
    except SystemExit:
        return
    sys.exit("native-images passed " + what)
refused("images no build can pull yet")
assert not m.native_images_path().exists() and not asked, asked
copied |= {old, line, exact}
m.main(["x", "native-images"])
written = json.loads(m.native_images_path().read_text())
assert written[0] == {"image": line, "copy": m.copy_of(line), "env": ["NODE_VERSION=1.27.5"], "history": ["RUN 1.27.5", ""]}, written
assert [entry["image"] for entry in written] == sorted([line, old, exact]), written
m.main(["x", "native-images", "--check"])
asked.clear()
pin(new)
refused("a pin with no entry", "--check")
asked.clear()
copied.add(new)
m.main(["x", "native-images"])
assert len(asked) == 3 and all(url.startswith("https://mirror.gcr.io/v2/library/node/") for url in asked), asked
assert {entry["image"] for entry in json.loads(m.native_images_path().read_text())} == {line, new, exact}
written[0]["history"] = ["RUN something else"]
m.native_images_path().write_text(json.dumps(written))
pin(old)
refused("an entry the registry does not serve", "--check")
blobs[old.split("@")[1]] = b"{}"
m.native_images_path().unlink()
refused("a body that is not its digest's", "--check")
PY
)"; then
  echo "ok: native-images writes, prunes and checks what the runtime images hold"
else
  echo "FAIL: native-images — $native_out" >&2
  fails=$((fails + 1))
fi

# Every Docker Hub image lego/ pins has a copy in bex's package under its own
# digest: --check names a pin without one, and --publish has skopeo make it, from
# the mirror first, and passes only once it can be pulled with no credential.
mkdir -p "$tmp/copies/bin"
cat >"$tmp/copies/bin/skopeo" <<'SH'
#!/bin/sh
echo "$*" >>"$COPIES/skopeo.log"
case "$*" in *mirror.gcr.io/oven/bun*) exit 1 ;; esac
for target; do :; done
[ -e "$COPIES/broken" ] || echo "$target" >>"$COPIES/published"
SH
chmod +x "$tmp/copies/bin/skopeo"
if copies_out="$(COPIES="$tmp/copies" PATH="$tmp/copies/bin:$PATH" python3 - "$here/lib/toolchain-freshness.py" "$tmp/copies" <<'PY' 2>&1
import contextlib, importlib.util, io, json, os, sys
from pathlib import Path
spec = importlib.util.spec_from_file_location("freshness", sys.argv[1])
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)
root = Path(sys.argv[2])
os.environ["FRESHNESS_INVENTORY"] = str(root / "inv.json")
d = lambda c: "sha256:" + c * 64
def pin(ident, kind, name, digest, file="lego/x"):
    return {"id": ident, "kind": kind, "upstream": name.split("@")[0], "committed": name.split("/", 1)[1].removeprefix("library/") + "@" + digest,
            "resolved_at": "2026-08-18T00:00:00Z", "source": "fixture", "files": [file]}
(root / "inv.json").write_text(json.dumps({"schema": m.SCHEMA, "images": [
    pin("cnb-builder", "builder", "docker.io/example/builder:latest", d("a")),
    pin("node", "native-base", "docker.io/library/node:24-bookworm", d("b")),
    pin("bun", "native-base", "docker.io/oven/bun:1.5", d("c")),
    pin("skopeo", "helper", "quay.io/skopeo/stable:v1", d("d")),
    pin("ours", "native-base", "ghcr.io/bex-co/bex-cnb-run:x", d("e")),
    pin("recipe", "native-base", "docker.io/library/buildpack-deps:bookworm", d("f"), "deploy/x")]}))
node, bun = "node:24-bookworm@" + d("b"), "oven/bun:1.5@" + d("c")
copy = {node: "ghcr.io/bex-co/bex-cnb-run:node-24-bookworm-" + "b" * 12, bun: "ghcr.io/bex-co/bex-cnb-run:oven-bun-1.5-" + "c" * 12}
assert {i: m.copy_of(i) for i in copy} == {i: c + "@" + i.split("@")[1] for i, c in copy.items()}, m.copy_of(bun)
m.http_json = lambda url, headers=None: {"token": "anon"}
def http_digest(url, headers):
    assert url.startswith("https://ghcr.io/v2/bex-co/bex-cnb-run/manifests/sha256:") and headers["Authorization"] == "Bearer anon", url
    published = (root / "published").read_text() if (root / "published").exists() else ""
    digest = url.rsplit("/", 1)[1]
    if digest[7:19] not in published:
        raise m.NotFound(url)
    return digest
m.http_digest = http_digest
def refused(*args):
    try:
        m.main(["x", "copies", *args])
    except SystemExit:
        return True
    return False
err = io.StringIO()
with contextlib.redirect_stderr(err):
    assert refused("--check") and not (root / "skopeo.log").exists()
assert f"native-image-copies.yml -f image='{node} {bun}'" in err.getvalue(), err.getvalue()
(root / "broken").touch()
assert refused("--publish", node), "a copy that cannot be pulled passed"
(root / "broken").unlink()
for bad in ("node:24-bookworm", "node@" + d("b"), "--all", "ghcr.io/x:y@sha256:short"):
    assert refused("--publish", bad), bad
(root / "skopeo.log").unlink()
m.main(["x", "copies", "--publish"])
log = sorted((root / "skopeo.log").read_text().splitlines())
want = [f"copy --all --preserve-digests --retry-times 3 --quiet docker://{source}@{image.split('@')[1]} docker://{copy[image]}"
        for source, image in (("mirror.gcr.io/library/node", node), ("mirror.gcr.io/oven/bun", bun), ("docker.io/oven/bun", bun))]
assert log == sorted(want), log
m.main(["x", "copies", "--check"])
m.main(["x", "copies", "--publish"])
assert len((root / "skopeo.log").read_text().splitlines()) == 3, "copied again"
PY
)"; then
  echo "ok: copies checks and publishes bex's own copy of each Docker Hub pin"
else
  echo "FAIL: copies — $copies_out" >&2
  fails=$((fails + 1))
fi

# A build takes its Erlang from bex's image of the release, whatever Debian the
# official Elixir or Erlang image is on (w8-routine/m1007, w8-routine/634):
# missing-erlangs names each release once until it is published, from the source
# whose checksum the Erlang project publishes, and native-images neither writes
# nor passes an entry without it. So no pin can move and have customers' builds
# compile Erlang.
mkdir -p "$tmp/erlangs"
if erlangs_out="$(python3 - "$here/lib/toolchain-freshness.py" "$tmp/erlangs" <<'PY' 2>&1
import contextlib, hashlib, importlib.util, io, json, os, sys
from pathlib import Path
spec = importlib.util.spec_from_file_location("freshness", sys.argv[1])
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)
root = Path(sys.argv[2])
os.environ["FRESHNESS_ROOT"] = str(root)
os.environ.pop("FRESHNESS_INVENTORY", None)
build = root / "lego/operator/internal/build"
build.mkdir(parents=True)
base = "ghcr.io/bex-co/bex-cnb-run@sha256:" + "0" * 64
(build / "nativebases.go").write_text(f'package build\n\nvar nativeCommonBase = "{base}"\n')
documents = {}
def image(name, suite, otp, source):
    steps = [f"# debian.sh --arch 'amd64' out/ '{suite}' '@1797552000'", f'RUN OTP_DOWNLOAD_SHA256="{source}" && make',
             'RUN REBAR_DOWNLOAD_URL="x"', 'RUN REBAR3_DOWNLOAD_URL="x"', 'RUN ELIXIR_DOWNLOAD_URL="x"'][:5 if name.startswith("elixir") else 4]
    document = {"config": {"Env": ["OTP_VERSION=" + otp]}, "history": [{"created_by": step} for step in steps],
                "rootfs": {"diff_ids": ["sha256:" + str(n) * 64 for n in range(len(steps))]},
                "layers": [{"mediaType": "application/vnd.oci.image.layer.v1.tar+gzip", "digest": "sha256:" + str(n) * 64, "size": n}
                           for n in range(len(steps))]}
    digest = "sha256:" + hashlib.sha256((name + json.dumps(document)).encode()).hexdigest()
    documents[digest] = document
    return name + "@" + digest
lines = [image("elixir:1.18", "trixie", "28.5.0.11", "a" * 64), image("elixir:1.19", "trixie", "28.5.0.11", "a" * 64)]
pair = image("erlang:28.3.3.0", "trixie", "28.3.3", "b" * 64)
older, node = image("elixir:1.17", "bookworm", "27.3.4.21", "c" * 64), image("node:26-bookworm", "bookworm", "", "d" * 64)
(root / "documents.json").write_text(json.dumps(documents))
os.environ["FRESHNESS_NATIVE_IMAGES"] = str(root / "documents.json")
def pin(images):
    m.inventory_path(None).write_text(json.dumps({"schema": m.SCHEMA, "images": [
        {"id": "cnb-builder" if i == 0 else f"image-{i}", "kind": "native-base", "upstream": "docker.io/library/" + name.split("@")[0],
         "committed": name, "resolved_at": "2026-08-18T00:00:00Z", "source": "fixture", "files": ["lego/x"]} for i, name in enumerate(images)]}))
published, sums = {}, {"28.5.0.11": "a" * 64, "28.3.3": "b" * 64, "27.3.4.21": "c" * 64}
def resolve_upstream(ref):
    if ref not in published:
        raise m.NotFound(ref)
    return published[ref]
def http_text(url):
    release = url.split("/OTP-")[1].split("/")[0]
    assert url == f"https://github.com/erlang/otp/releases/download/OTP-{release}/SHA256.txt", url
    return f"{'e' * 64}  otp_doc_html_{release}.tar.gz\n{sums[release]}  otp_src_{release}.tar.gz\n"
m.resolve_upstream, m.http_text, m.missing_copies = resolve_upstream, http_text, lambda images: []
def run(*args):
    out, err = io.StringIO(), io.StringIO()
    with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
        try:
            m.main(["x", *args])
        except SystemExit:
            return None, err.getvalue()
    return out.getvalue(), err.getvalue()
def missing(*images):
    out, err = run("missing-erlangs", *images)
    assert out is not None, err
    return json.loads(out)
pin([node] + lines)
tag = "ghcr.io/bex-co/bex-cnb-run:otp-28.5.0.11-bookworm"
assert missing() == [{"release": "28.5.0.11", "source": "a" * 64, "tag": tag, "official": m.copy_of(lines[0]), "base": base}], missing()
assert [row["release"] for row in missing(pair, older)] == ["28.3.3", "27.3.4.21"] and missing(node) == []
out, err = run("native-images")
assert out is None and "native-image-copies.yml -f image=" + lines[0] in err, err
sums["28.5.0.11"] = "f" * 64
assert run("missing-erlangs")[0] is None, "a source the Erlang project does not publish was accepted"
published[tag] = "sha256:" + "1" * 64
assert missing() == [], "compiled again"
assert run("native-images")[0] is not None
entries = {entry["image"]: entry for entry in json.loads(m.native_images_path().read_text())}
assert {name: entry.get("erlang") for name, entry in entries.items()} == {node: None} | dict.fromkeys(lines, tag + "@" + published[tag]), entries
assert run("native-images", "--check")[0] is not None
published.clear()
out, err = run("native-images", "--check")
assert out is None and lines[0] in err, "the weekly check passed a line with no compiled Erlang"
PY
)"; then
  echo "ok: a pinned Elixir or Erlang image has its Erlang compiled for the common base"
else
  echo "FAIL: compiled Erlang releases — $erlangs_out" >&2
  fails=$((fails + 1))
fi

# What a build takes from an official Elixir or Erlang image beside Erlang is an
# image of its own, of those very layers (w8-routine/634): its digest follows from
# the official image, `copies --publish` pushes it once, native-images writes no
# entry before that, and an image whose steps are not the known ones is refused.
mkdir -p "$tmp/tools/bin"
cat >"$tmp/tools/bin/skopeo" <<'SH'
#!/bin/sh
echo "$*" >>"$TOOLS/skopeo.log"
case "$*" in *" oci:"*) ;; *) exit 0 ;; esac
for target; do from="$last" last="$target"; done
cp -R "${from#oci:}" "$TOOLS/pushed"
SH
chmod +x "$tmp/tools/bin/skopeo"
if tools_out="$(TOOLS="$tmp/tools" PATH="$tmp/tools/bin:$PATH" python3 - "$here/lib/toolchain-freshness.py" "$tmp/tools" <<'PY' 2>&1
import contextlib, hashlib, importlib.util, io, json, os, sys
from pathlib import Path
spec = importlib.util.spec_from_file_location("freshness", sys.argv[1])
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)
root = Path(sys.argv[2])
os.environ["FRESHNESS_ROOT"] = str(root)
os.environ.pop("FRESHNESS_INVENTORY", None)
m.native_images_path().parent.mkdir(parents=True)
sha = lambda body: "sha256:" + hashlib.sha256(body).hexdigest()
blobs, documents = {}, {}
def image(name, *steps, kind="application/vnd.oci.image.layer.v1.tar+gzip"):
    layers = []
    for step in steps:
        body = (name + step).encode()
        blobs[sha(body)] = body
        layers.append({"mediaType": kind, "digest": sha(body), "size": len(body), "annotations": {"buildkit/x": "y"}})
    history = [{"created_by": step} for step in steps] + [{"created_by": "ENV LANG=C.UTF-8", "empty_layer": True}]
    document = {"config": {"Env": ["OTP_VERSION=28.3.3"]}, "history": history, "layers": layers,
                "rootfs": {"diff_ids": [sha(step.encode()) for step in steps]}}
    digest = sha(json.dumps([name, document]).encode())
    documents[digest] = document
    return name + "@" + digest
base = ["# debian.sh --arch 'amd64' out/ 'trixie' '@1'", f'RUN OTP_DOWNLOAD_SHA256="{"a" * 64}"']
rebar = ['RUN REBAR_DOWNLOAD_URL="x"', 'RUN REBAR3_DOWNLOAD_URL="x"']
elixir = image("elixir:1.20", *base, *rebar, 'RUN ELIXIR_DOWNLOAD_URL="x"')
erlang = image("erlang:28.3.3.0", *base, *rebar)
hexpm = image("hexpm/elixir:1.18.4-erlang-28.0.2-debian-trixie-20260610", base[0], "COPY /usr/local /usr/local", "COPY /ELIXIR_LOCAL/usr/local /usr/local",
              kind="application/vnd.docker.image.rootfs.diff.tar.gzip")
node = image("node:26-bookworm", base[0])
odd = [image("erlang:28.9.9.0", *base, rebar[0]), image("erlang:28.9.8.0", *base, *rebar, rebar[1]),
       image("erlang:28.9.7.0", *base, *rebar, kind="application/vnd.oci.image.layer.v1.tar+zstd")]
m.image_document = lambda image: documents[image.split("@")[1]]
for ref, count in ((elixir, 3), (erlang, 2), (hexpm, 1)):
    document = documents[ref.split("@")[1]]
    tools = m.tools_image(ref, document)
    manifest, config = json.loads(tools.manifest), json.loads(tools.config)
    want = document["layers"][-count:]
    assert tools.ref == m.copy_of(ref).split("@")[0] + "-tools@" + sha(tools.manifest), tools.ref
    assert manifest["config"]["digest"] == sha(tools.config) and manifest["config"]["size"] == len(tools.config)
    assert [(l["digest"], l["size"]) for l in manifest["layers"]] == [(l["digest"], l["size"]) for l in want], manifest
    assert {l["mediaType"] for l in manifest["layers"]} == {"application/vnd.oci.image.layer.v1.tar+gzip"}, manifest
    assert config["rootfs"]["diff_ids"] == document["rootfs"]["diff_ids"][-count:] and len(config["history"]) == count, config
assert m.tools_image(node, documents[node.split("@")[1]]) is None
for ref in odd:
    try:
        m.tools_image(ref, documents[ref.split("@")[1]])
    except RuntimeError as err:
        assert ref in str(err), err
    else:
        sys.exit(f"{ref} was sliced")
m.registry_headers = lambda registry, repo: {}
m.http_bytes = lambda url, headers=None: blobs[url.removeprefix("https://ghcr.io/v2/bex-co/bex-cnb-run/blobs/")]
m.resolve_upstream = lambda ref: "sha256:" + "1" * 64
pushed = root / "pushed"
served = lambda ref: "-tools@" not in ref or (pushed / "blobs/sha256" / ref.split("@sha256:")[1]).is_file()
m.missing_copies = lambda refs: [ref for ref in refs if not served(ref)]
m.inventory_path(None).write_text(json.dumps({"schema": m.SCHEMA, "images": [
    {"id": ident, "kind": "native-base", "upstream": "docker.io/library/" + ref.split("@")[0], "committed": ref,
     "resolved_at": "2026-08-18T00:00:00Z", "source": "fixture", "files": ["lego/x"]} for ident, ref in (("cnb-builder", node), ("line", elixir))]}))
err = io.StringIO()
try:
    with contextlib.redirect_stderr(err):
        m.main(["x", "native-images"])
    sys.exit("native-images wrote an entry whose tools no build can pull")
except SystemExit as exit:
    assert exit.code == 1 and "native-image-copies.yml -f image=" + elixir in err.getvalue(), (exit, err.getvalue())
out = io.StringIO()
with contextlib.redirect_stdout(out):
    m.main(["x", "copies", "--publish"])
ref = m.tools_image(elixir, documents[elixir.split("@")[1]]).ref
assert ref in out.getvalue().splitlines(), out.getvalue()
log = (root / "skopeo.log").read_text().splitlines()
assert len(log) == 1 and log[0].startswith("copy --preserve-digests ") and log[0].endswith(" docker://" + ref.split("@")[0]), log
held = {path.name: path.read_bytes() for path in (pushed / "blobs/sha256").iterdir()}
assert len(held) == 5 and all("sha256:" + name == sha(body) for name, body in held.items()), held.keys()
assert json.loads((pushed / "index.json").read_text())["manifests"][0]["digest"] == ref.split("@")[1]
m.main(["x", "copies", "--publish"])
assert len((root / "skopeo.log").read_text().splitlines()) == 1, "pushed again"
m.main(["x", "native-images"])
entries = {entry["image"]: entry for entry in json.loads(m.native_images_path().read_text())}
assert entries[elixir]["tools"] == ref and "tools" not in entries[node], entries
PY
)"; then
  echo "ok: an Elixir or Erlang image's tools are an image of its own layers"
else
  echo "FAIL: tools images — $tools_out" >&2
  fails=$((fails + 1))
fi

# One run of the copy workflow takes several images, because its runs wait for
# each other (w8-routine/628): both steps that read its input hand on every
# image as an argument of its own, and none for an empty input. The file is
# named in full, as the bump workflows are below.
if copies_wf_out="$(python3 - "$root/.github/workflows/native-image-copies.yml" "$tmp/copies-wf" <<'PY' 2>&1
import os, re, subprocess, sys, textwrap
from pathlib import Path
job = Path(sys.argv[1]).read_text().split("\n  copy:\n")[1].split("\n  erlang:\n")[0]
steps = [textwrap.dedent(step) for step in re.findall(r"(?m)^ +run: \|\n((?: {10}.*\n)+)", job)]
assert len(steps) == 2 and all("IMAGE: ${{ inputs.image }}" in part for part in job.split("- name: ")[1:]), steps
root = Path(sys.argv[2])
(root / "bin").mkdir(parents=True)
stub = root / "bin/python3"
stub.write_text('#!/bin/sh\nprintf "%s\\n" "$@" >>"$CALLS"\n')
stub.chmod(0o755)
a, b = ("elixir:1.20.%d@sha256:%s" % (n, str(n) * 64) for n in (1, 2))
for given, want in (("", []), (a, [a]), (f"{a} {b}", [a, b])):
    calls = root / "calls"
    calls.write_text("")
    for step in steps:
        subprocess.run(["bash", "-e", "-c", step], check=True, stdout=subprocess.DEVNULL, env={
            "PATH": f"{stub.parent}:{os.environ['PATH']}", "CALLS": str(calls), "IMAGE": given, "GITHUB_OUTPUT": str(root / "output")})
    script = "scripts/lib/toolchain-freshness.py"
    assert calls.read_text().splitlines() == [script, "copies", "--publish", *want, script, "missing-erlangs", *want], (given, calls.read_text())
PY
)"; then
  echo "ok: one run of native-image-copies.yml takes several images"
else
  echo "FAIL: native-image-copies.yml's image input — $copies_wf_out" >&2
  fails=$((fails + 1))
fi

# What moved decides when it is reported (w37/m1151): a new release or a
# missing line at once, a same-release rebuild only once its pin is over 30
# days old, and a tag bex republishes itself only when it is the
# families-qualified one, so a native*.go push alone opens no issue.
mkdir -p "$tmp/movement"
python3 - "$tmp/movement" <<'PYFIXTURE'
import json, sys
from pathlib import Path
root = Path(sys.argv[1])
d = lambda c: "sha256:" + (c * 64)[:64]
native = root / "lego/operator/internal/build/native.go"
native.parent.mkdir(parents=True)
native.write_text(
    '\t{line: "24", version: "24.22.3", image: "node:24-bookworm@' + d("1") + '"},\n'
    '\t{line: "3.4", version: "3.4.13", image: "ruby:3.4-bookworm@' + d("2") + '"},\n'
    '\t{line: "3.3", version: "3.3.14", image: "ruby:3.3-bookworm@' + d("3") + '"},\n'
    '\t{line: "1.18", version: "1.18.6", otp: "28", image: "elixir:1.18@' + d("4") + '", debian: "trixie"},\n'
    '\t{line: "1.20", version: "1.20.5", otp: "29", image: "elixir:1.20@' + d("5") + '", debian: "trixie"},\n')
# id, kind, upstream, committed name, committed, observed, resolved_at
entries = [
    ("cnb-builder", "builder", "docker.io/example/builder:latest", "example/builder", "a", "a", "2026-12-01T00:00:00Z"),
    ("new-release", "native-base", "docker.io/library/node:24-bookworm", "node:24-bookworm", "1", "6", "2026-12-27T00:00:00Z"),
    ("fresh-rebuild", "native-base", "docker.io/library/ruby:3.4-bookworm", "ruby:3.4-bookworm", "2", "7", "2026-12-27T00:00:00Z"),
    ("old-rebuild", "native-base", "docker.io/library/ruby:3.3-bookworm", "ruby:3.3-bookworm", "3", "8", "2026-11-01T00:00:00Z"),
    ("otp-patch", "native-base", "docker.io/library/elixir:1.18", "elixir:1.18", "4", "9", "2026-12-27T00:00:00Z"),
    ("otp-major", "native-base", "docker.io/library/elixir:1.20", "elixir:1.20", "5", "b", "2026-12-27T00:00:00Z"),
    ("pnpm-tag", "npm-package", "registry.npmjs.org/pnpm:latest-10", "pnpm-10.34.9.tgz", "c", "e", "2026-12-27T00:00:00Z"),
    ("own-tag", "native-base", "ghcr.io/bex-co/bex-cnb-run:native-common-bookworm", "ghcr.io/bex-co/bex-cnb-run", "d", "f", "2026-11-01T00:00:00Z"),
    ("families-tag", "native-base", "ghcr.io/bex-co/bex-cnb-run:native-common-bookworm-families", "ghcr.io/bex-co/bex-cnb-run", "0", "a", "2026-12-27T00:00:00Z"),
    ("helper-release", "helper", "docker.io/valkey/valkey:8-alpine", "valkey/valkey", "12", "13", "2026-12-27T00:00:00Z"),
    ("helper-rebuild", "helper", "docker.io/valkey/valkey:7-alpine", "valkey/valkey", "14", "15", "2026-12-27T00:00:00Z"),
]
images = [{"id": i, "kind": k, "upstream": u, "committed": n + "@" + d(c), "resolved_at": r, "source": "x",
           "files": [str(native.relative_to(root)) if k == "native-base" and not u.startswith("ghcr") else "pin.go"]}
          for i, k, u, n, c, o, r in entries]
(root / "inv.json").write_text(json.dumps({"schema": "bex.build-toolchain-freshness/v1", "images": images}))
(root / "pin.go").write_text("".join(f'"{image["committed"]}"\n' for image in images))
(root / "digests.json").write_text(json.dumps({u: d(o) for i, k, u, n, c, o, r in entries}))
(root / "versions.json").write_text(json.dumps({
    d("1"): "24.22.3", d("6"): "24.24.0", d("2"): "3.4.13", d("7"): "3.4.13", d("3"): "3.3.14", d("8"): "3.3.14",
    d("4"): {"version": "v1.18.6", "otp": "28.5.0.9"}, d("9"): {"version": "v1.18.6", "otp": "28.5.0.11"},
    d("5"): {"version": "v1.20.5", "otp": "29.1.3"}, d("b"): {"version": "v1.20.5", "otp": "30.0.1"},
    d("12"): "8.1.9", d("13"): "8.1.13", d("14"): "7.2.17", d("15"): "7.2.17"}))
PYFIXTURE
movement_resolve() {
  printf '%s\n' "$1" >"$tmp/movement/lines.json"
  env FRESHNESS_ROOT="$tmp/movement" FRESHNESS_INVENTORY="$tmp/movement/inv.json" \
      FRESHNESS_PIN_SITES=$'pin.go\nlego/operator/internal/build/native.go' \
      FRESHNESS_DIGESTS="$tmp/movement/digests.json" FRESHNESS_IMAGE_VERSIONS="$tmp/movement/versions.json" \
      FRESHNESS_LATEST_LINES="$tmp/movement/lines.json" FRESHNESS_NOW=2026-12-28T00:00:00Z "$SCRIPT" resolve
}
movement_resolve '{"docker.io/library/ruby":"3.4.8","docker.io/library/elixir":"1.20.5"}' >"$tmp/movement/report.json"
if python3 - "$tmp/movement/report.json" <<'PYCHECK'
import json, sys
report = {image["id"]: image for image in json.load(open(sys.argv[1]))["images"]}
want = {"cnb-builder": (None, False), "new-release": ("release", True), "fresh-rebuild": ("rebuild", False),
        "old-rebuild": ("rebuild", True), "otp-patch": ("rebuild", False), "otp-major": ("release", True),
        "pnpm-tag": ("release", True), "own-tag": ("own", False), "families-tag": ("release", True),
        "helper-release": ("release", True), "helper-rebuild": ("rebuild", False)}
got = {ident: (image.get("movement"), image["changed"]) for ident, image in report.items()}
sys.exit(0 if got == want else f"got {got}")
PYCHECK
then
  echo "ok: a new release, a Key Value image's included, an OTP major and a families image report at once, a rebuild after 30 days, bex's own tag never"
else
  echo "FAIL: movement classes: $(cat "$tmp/movement/report.json")" >&2
  fails=$((fails + 1))
fi
assert_stdout "the issue says an old rebuild is the same release" \
  'the same release rebuilt upstream; the pin is over 30 days old' "$SCRIPT" issue-body "$tmp/movement/report.json"
# Every digest in this report moved, and none of them is for a person yet: it
# opens no issue and closes an open one.
python3 - "$tmp/movement/report.json" >"$tmp/movement/quiet.json" <<'PYQUIET'
import json, sys
report = json.load(open(sys.argv[1]))
report["images"] = [image for image in report["images"] if image["id"] in ("fresh-rebuild", "otp-patch", "own-tag", "helper-rebuild")]
assert len(report["images"]) == 4 and all(image["observed"] != image["committed"] for image in report["images"])
print(json.dumps(report))
PYQUIET
quiet="$(action '' "$tmp/movement/quiet.json") $(action 12 "$tmp/movement/quiet.json")"
if [ "$quiet" = "noop close" ]; then
  echo "ok: rebuilds alone open no issue and close an open one"
else
  echo "FAIL: rebuilds alone should noop without an issue and close one, got: $quiet" >&2
  fails=$((fails + 1))
fi
# Ruby 4.1 shipped while the lines stopped at 4.0 (w37/m1151): a released
# Ruby or Elixir line newer than every pinned one is a missing line.
movement_resolve '{"docker.io/library/ruby":"4.1.0","docker.io/library/elixir":"1.21.0"}' >"$tmp/movement/missing.json"
if python3 - "$tmp/movement/missing.json" <<'PYCHECK'
import json, sys
report = {image["id"]: image for image in json.load(open(sys.argv[1]))["images"]}
flagged = {ident: image["missing_line"] for ident, image in report.items() if "missing_line" in image}
sys.exit(0 if flagged == {"fresh-rebuild": "4.1", "otp-major": "1.21"} and report["fresh-rebuild"]["changed"] else f"got {flagged}")
PYCHECK
then
  echo "ok: a released Ruby or Elixir line newer than every pinned one is flagged"
else
  echo "FAIL: missing Ruby 4.1 or Elixir 1.21 line not flagged: $(cat "$tmp/movement/missing.json")" >&2
  fails=$((fails + 1))
fi
# Each feed's final releases only: Node's alphas, Ruby's previews and
# Elixir's release candidates and branch builds are no released line.
if feed_out="$(python3 - "$here/lib/toolchain-freshness.py" <<'PY' 2>&1
import importlib.util, os, sys
spec = importlib.util.spec_from_file_location("freshness", sys.argv[1])
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)
os.environ.pop("FRESHNESS_LATEST_LINES", None)
feeds = {
    "nodejs.org": '[{"version":"v27.0.0-alpha.0.5.0"},{"version":"v26.15.1"},{"version":"v24.24.0"}]',
    "python.org": '[{"name":"Python 3.16.0a3"},{"name": "Python 3.15.3"},{"name":"Python 3.9.25"}]',
    "ruby-lang.org": "ruby-4.2.0-preview1\thttps://x\nruby-4.1.0\thttps://x\nruby-3.4.13\thttps://x\n",
    "hex.pm": "main abc 2026-12-28T00:00:00Z sum\nv1.21-otp-29 abc d s\nv1.21.0-rc.0 abc d s\nv1.20.5 abc d s\nv1.9.4 abc d s\n",
}
m.http_text = lambda url, headers=None: next(body for host, body in feeds.items() if host in url)
got = {repo.rsplit("/", 1)[1]: m.newest_release_line(repo) for repo in m.RELEASE_LINE_SOURCES}
assert got == {"python": (3, 15), "node": (26,), "ruby": (4, 1), "elixir": (1, 20)}, got
PY
)"; then
  echo "ok: each release feed yields its newest final line"
else
  echo "FAIL: release feeds — $feed_out" >&2
  fails=$((fails + 1))
fi

# The native Go line moves itself (w4/719): go-release plans a bump once
# go.dev's newest stable release is newer than the pinned image's Go and the
# official golang:<line>-bookworm index carries it on both platforms;
# go-apply rewrites native.go's Go entry, the inventory and what
# native-images.json says the image holds, nothing else.
DIGEST_D='sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd'
# line_fixture <go|rust> <pinned release>: a tree whose inventory pins the line
# at $DIGEST_B beside a builder entry with non-ASCII text, as the real
# inventory has, and whose native.go is the real one with the line's entry
# pointed at that pin, so a change to the entry's shape fails here before it
# fails a scheduled bump.
line_fixture() {
  mkdir -p "$tmp/$1"
  python3 - "$root/scripts/lib/toolchain-freshness.py" "$tmp/$1" "$root/lego/operator/internal/build/native.go" "$DIGEST_A" "$DIGEST_B" "$1" "$2" <<'PYFIXTURE'
import importlib.util, json, sys
from pathlib import Path
sys.dont_write_bytecode = True
spec = importlib.util.spec_from_file_location("freshness_fixture", sys.argv[1])
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)
root, real, a, b, cmd, pinned = Path(sys.argv[2]), Path(sys.argv[3]), *sys.argv[4:]
line = module.MOVING_LINES[cmd]
release = line.parse(pinned)
image = line.tag(release) + "@" + b
inv = {"schema": "bex.build-toolchain-freshness/v1", "images": [
    {"id": "cnb-builder", "kind": "builder", "upstream": "docker.io/example/builder:latest",
     "committed": "example/builder@" + a, "resolved_at": "2026-10-20T00:00:00Z", "source": "x — reviewed…", "files": ["pin.go"]},
    {"id": line.ident, "kind": "native-base", "upstream": "docker.io/library/" + line.tag(release),
     "committed": image, "resolved_at": "2026-10-20T00:00:00Z", "source": "x", "files": ["native.go"]}]}
(root / "inv.json").write_text(json.dumps(inv, indent=2, ensure_ascii=False) + "\n")
(root / "pin.go").write_text(f'a := "example/builder@{a}"\n')
values = (*line.values(release), image, "")
text, count = line.entry_re.subn(lambda m: "".join(t + v for t, v in zip(m.groups(), values, strict=True)), real.read_text())
if count != 1:
    sys.exit(f"FAIL: native.go's {line.label} entry is not in its entry_re shape, so {cmd}-apply could not bump it")
(root / "native.go").write_text(text)
held = [{"image": name + "@" + digest, "copy": module.copy_of(name + "@" + digest), "env": ["RELEASE=" + digest[-1]], "history": ["RUN " + digest[-1]]}
        for name, digest in sorted({"node:24-bookworm": a, line.tag(release): b}.items())]
(root / "native-images.json").write_text(json.dumps(held, indent=2) + "\n")
(root / "held.json").write_text(json.dumps({digest: {"config": {"Env": ["RELEASE=" + digest[-1]]}, "history": [{"created_by": "RUN " + digest[-1]}]}
                                            for digest in ("sha256:" + c * 64 for c in "cd")}))
PYFIXTURE
  cp "$tmp/$1/native-images.json" "$tmp/$1/native-images.json.orig"
  cp "$tmp/$1/native.go" "$tmp/$1/native.go.orig"
  cp "$tmp/$1/inv.json" "$tmp/$1/inv.json.orig"
}
line_env() {
  local line="$1"
  shift
  env FRESHNESS_ROOT="$tmp/$line" FRESHNESS_INVENTORY="$tmp/$line/inv.json" FRESHNESS_PIN_SITES="pin.go" \
      FRESHNESS_DIGESTS="$tmp/$line/digests.json" FRESHNESS_PLATFORM_VERSIONS="$tmp/$line/versions.json" \
      FRESHNESS_LATEST_LINES="$tmp/$line/latest.json" FRESHNESS_NOW="2026-11-23T12:00:00Z" \
      FRESHNESS_NATIVE_IMAGES="$tmp/$line/held.json" "$@"
}
# line_plan <go|rust> <the feed's newest release>
line_plan() {
  printf '{"native-%s":"%s"}\n' "$1" "$2" >"$tmp/$1/latest.json"
  line_env "$1" "$SCRIPT" "$1-release"
}
plan_field() { python3 -c 'import json,sys; print(json.load(open(sys.argv[1])).get(sys.argv[2], ""))' "$@"; }
check_plan() {
  local line="$1" label="$2" latest="$3" action="$4" image="${5:-}"
  line_plan "$line" "$latest" >"$tmp/$line/plan.json" 2>"$tmp/$line/plan.err" || { echo "FAIL: $label — $line-release failed: $(cat "$tmp/$line/plan.err")" >&2; fails=$((fails + 1)); return; }
  local got_action got_image
  got_action="$(plan_field "$tmp/$line/plan.json" action)"
  got_image="$(plan_field "$tmp/$line/plan.json" image)"
  if [ "$got_action" != "$action" ] || [ "$got_image" != "$image" ]; then
    echo "FAIL: $label — action $got_action image '$got_image', want $action '$image'" >&2
    fails=$((fails + 1))
  else
    echo "ok: $label"
  fi
}
line_fixture go 1.27.4
printf '{"docker.io/library/golang:1.27-bookworm":"%s","docker.io/library/golang:1.28-bookworm":"%s"}\n' "$DIGEST_C" "$DIGEST_D" >"$tmp/go/digests.json"
printf '{"%s":"1.27.4","%s":"1.27.5","%s":"1.28.0"}\n' "$DIGEST_B" "$DIGEST_C" "$DIGEST_D" >"$tmp/go/versions.json"
check_plan go "the pinned image's Go is go.dev's newest: current" go1.27.4 current
check_plan go "an older feed release is no bump" go1.26.11 current
check_plan go "a new patch is a bump within the line" go1.27.5 bump "golang:1.27-bookworm@$DIGEST_C"
check_plan go "a new minor moves to its line" go1.28.0 bump "golang:1.28-bookworm@$DIGEST_D"
# Go's name for x.y.0 before 1.21 was "go1.y"; 1.28 is 1.28.0.
check_plan go "a release named without its patch is .0" go1.28 bump "golang:1.28-bookworm@$DIGEST_D"
check_plan go "a release with no official image yet waits" go1.29.0 wait
printf '{"%s":"1.27.4","%s":{"linux/amd64":"1.27.5","linux/arm64":"1.27.4"}}\n' "$DIGEST_B" "$DIGEST_C" >"$tmp/go/versions.json"
check_plan go "an image one platform has not caught up on waits" go1.27.5 wait
printf '{"%s":"1.27.4","%s":"1.27.5","%s":"1.28.0"}\n' "$DIGEST_B" "$DIGEST_C" "$DIGEST_D" >"$tmp/go/versions.json"
assert "a release name go.dev would never publish fails the plan" 1 line_plan go go1.28rc1

line_plan go go1.28.0 >"$tmp/go/bump.json"
assert "go-apply rewrites the pin to a bump plan" 0 line_env go "$SCRIPT" go-apply "$tmp/go/bump.json"
python3 - "$tmp/go" "$DIGEST_B" "$DIGEST_D" <<'PYCHECK' && echo "ok: go-apply moves the line, its default, the digest and the inventory entry, nothing else" || fails=$((fails + 1))
import difflib, json, sys
from pathlib import Path
root, b, d = Path(sys.argv[1]), *sys.argv[2:]
before, after = (root / "native.go.orig").read_text(), (root / "native.go").read_text()
changed = [l for l in difflib.unified_diff(before.splitlines(), after.splitlines(), lineterm="", n=0)
           if l[:1] in "+-" and l[:3] not in ("+++", "---")]
want = ['-\t"go": {label: "Go", defaultLine: "1.27", lines: []nativeLine{',
        f'-\t\t{{line: "1.27", image: "golang:1.27-bookworm@{b}"}},',
        '+\t"go": {label: "Go", defaultLine: "1.28", lines: []nativeLine{',
        f'+\t\t{{line: "1.28", image: "golang:1.28-bookworm@{d}"}},']
if changed != want:
    sys.exit(f"FAIL: native.go diff {changed!r}")
old = json.loads((root / "inv.json.orig").read_text())["images"]
new = json.loads((root / "inv.json").read_text())["images"]
if old[0] != new[0]:
    sys.exit("FAIL: go-apply touched another inventory entry")
go = new[1]
want = {"upstream": "docker.io/library/golang:1.28-bookworm", "committed": "golang:1.28-bookworm@" + d,
        "resolved_at": "2026-11-23T12:00:00Z"}
held = {entry["image"]: entry for entry in json.loads((root / "native-images.json").read_text())}
kept = {entry["image"]: entry for entry in json.loads((root / "native-images.json.orig").read_text())}
kept.pop(old[1]["committed"])
moved = want["committed"]
copy = "ghcr.io/bex-co/bex-cnb-run:" + moved.split("@")[0].replace(":", "-") + "-" + "d" * 12 + "@" + moved.split("@")[1]
if held != kept | {moved: {"image": moved, "copy": copy, "env": ["RELEASE=d"], "history": ["RUN d"]}}:
    sys.exit(f"FAIL: native-images.json {held!r}")
if any(go[k] != v for k, v in want.items()) or "Go 1.28.0 (was 1.27.4)" not in go["source"]:
    sys.exit(f"FAIL: native-go entry {go!r}")
inv_changed = [l for l in difflib.unified_diff((root / "inv.json.orig").read_text().splitlines(),
                                               (root / "inv.json").read_text().splitlines(), lineterm="", n=0)
               if l[:1] in "+-" and l[:3] not in ("+++", "---")]
if list(go) != list(old[1]) or len(inv_changed) != 8 or not all('"' + k + '"' in l for l, k in zip(
        inv_changed, ("upstream", "committed", "resolved_at", "source") * 2)):
    sys.exit(f"FAIL: the inventory lost its committed layout: {inv_changed!r}")
PYCHECK
assert "the bumped tree validates" 0 line_env go "$SCRIPT" validate
check_plan go "after the bump the pin is current" go1.28.0 current
cp "$tmp/go/native.go" "$tmp/go/native.go.bumped"
assert_stdout "the same plan again is a no-op" "noop: native Go already pins" line_env go "$SCRIPT" go-apply "$tmp/go/bump.json"
assert_stdout "a plan made before main moved is a no-op" "noop: native Go moved" \
  line_env go "$SCRIPT" go-apply <(sed "s/1.28-bookworm@$DIGEST_D/1.28-bookworm@$DIGEST_C/" "$tmp/go/bump.json")
cmp -s "$tmp/go/native.go" "$tmp/go/native.go.bumped" && echo "ok: a no-op leaves native.go alone" \
  || { echo "FAIL: a no-op go-apply rewrote native.go" >&2; fails=$((fails + 1)); }
for file in native.go inv.json native-images.json; do cp "$tmp/go/$file.orig" "$tmp/go/$file"; done
printf '{}\n' >"$tmp/go/nothing.json"
assert "go-apply refuses an image it cannot read" 1 line_env go env FRESHNESS_NATIVE_IMAGES="$tmp/go/nothing.json" "$SCRIPT" go-apply "$tmp/go/bump.json"
line_plan go go1.27.4 >"$tmp/go/current.json"
assert "go-apply refuses a plan that is not a bump" 1 line_env go "$SCRIPT" go-apply "$tmp/go/current.json"
sed 's/"golang:1.28-bookworm@/"golang:1.28-alpine@/' "$tmp/go/bump.json" >"$tmp/go/alpine.json"
assert "go-apply refuses an image that is not the line's bookworm tag" 1 line_env go "$SCRIPT" go-apply "$tmp/go/alpine.json"
sed 's/"latest": "1.28.0"/"latest": "1.29.0"/' "$tmp/go/bump.json" >"$tmp/go/offline.json"
assert "go-apply refuses a release its image is not tagged with" 1 line_env go "$SCRIPT" go-apply "$tmp/go/offline.json"
cmp -s "$tmp/go/native.go" "$tmp/go/native.go.orig" && echo "ok: a refused plan leaves native.go alone" \
  || { echo "FAIL: a refused go-apply rewrote native.go" >&2; fails=$((fails + 1)); }

# Native Rust moves itself the same way (w3/m638): rust-release reads the
# stable channel's release and plans a bump once the official rust:1-bookworm
# index carries it on both platforms; rust-apply rewrites only the Rust line's
# version and digest. The line stays "1" and the tag rust:1-bookworm.
line_fixture rust 1.100.0
printf '{"docker.io/library/rust:1-bookworm":"%s"}\n' "$DIGEST_C" >"$tmp/rust/digests.json"
# rust_versions <rust:1-bookworm's versions as JSON>: the pin carries 1.100.0.
rust_versions() { printf '{"%s":"1.100.0","%s":%s}\n' "$DIGEST_B" "$DIGEST_C" "$1" >"$tmp/rust/versions.json"; }
rust_versions '"1.100.0"'
check_plan rust "the pinned image's Rust is the stable channel's: current" 1.100.0 current
check_plan rust "an older channel release is no bump" 1.99.2 current
check_plan rust "a release rust:1-bookworm does not carry yet waits" 1.100.1 wait
rust_versions '{"linux/amd64":"1.100.1","linux/arm64":"1.100.0"}'
check_plan rust "an image one platform has not caught up on waits" 1.100.1 wait
rust_versions '{"linux/amd64":"1.100.1"}'
check_plan rust "an image missing a platform waits" 1.100.1 wait
rust_versions '"1.100.1"'
check_plan rust "a new patch on both platforms is a bump" 1.100.1 bump "rust:1-bookworm@$DIGEST_C"
rust_versions '"1.101.0"'
check_plan rust "a new minor on both platforms is a bump on the same tag" 1.101.0 bump "rust:1-bookworm@$DIGEST_C"
printf '{"docker.io/library/golang:1.28-bookworm":"%s"}\n' "$DIGEST_C" >"$tmp/rust/digests.json"
check_plan rust "a tag the registry does not answer waits" 1.101.0 wait
printf '{"docker.io/library/rust:1-bookworm":"%s"}\n' "$DIGEST_C" >"$tmp/rust/digests.json"
assert "a beta the stable channel would never name fails the plan" 1 line_plan rust 1.101.0-beta.1
assert "a Rust 2, which rust:1-bookworm cannot carry, fails the plan for review" 1 line_plan rust 2.0.0
# The live feed's shape: [pkg.rust] version "<release> (<commit> <date>)".
if channel_out="$(python3 - "$here/lib/toolchain-freshness.py" <<'PY' 2>&1
import importlib.util, sys
sys.dont_write_bytecode = True
spec = importlib.util.spec_from_file_location("freshness_channel", sys.argv[1])
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)
manifest = 'manifest-version = "2"\ndate = "2026-12-24"\n[pkg.cargo]\nversion = "0.102.0 (aaaaaaa 2026-12-01)"\n[pkg.rust]\nversion = "1.101.0 (bbbbbbbbb 2026-12-20)"\n'
m.http_text = lambda url, headers=None: manifest if url == m.RUST_CHANNEL else sys.exit(f"fetched {url}")
assert m.latest_rust_release() == (1, 101, 0), m.latest_rust_release()
m.http_text = lambda url, headers=None: '[pkg.cargo]\nversion = "0.102.0"\n'
try:
    m.latest_rust_release()
    sys.exit("a manifest with no [pkg.rust] version gave a release")
except RuntimeError:
    pass
PY
)"; then
  echo "ok: the stable channel's [pkg.rust] version is the newest release"
else
  echo "FAIL: stable channel read — $channel_out" >&2
  fails=$((fails + 1))
fi

rust_versions '"1.101.0"'
line_plan rust 1.101.0 >"$tmp/rust/bump.json"
assert "rust-apply rewrites the pin to a bump plan" 0 line_env rust "$SCRIPT" rust-apply "$tmp/rust/bump.json"
python3 - "$tmp/rust" "$DIGEST_B" "$DIGEST_C" <<'PYCHECK' && echo "ok: rust-apply moves the version and the digest and the inventory entry, nothing else" || fails=$((fails + 1))
import difflib, json, sys
from pathlib import Path
root, b, c = Path(sys.argv[1]), *sys.argv[2:]
before, after = (root / "native.go.orig").read_text(), (root / "native.go").read_text()
changed = [l for l in difflib.unified_diff(before.splitlines(), after.splitlines(), lineterm="", n=0)
           if l[:1] in "+-" and l[:3] not in ("+++", "---")]
want = [f'-\t\t{{line: "1", version: "1.100.0", image: "rust:1-bookworm@{b}"}},',
        f'+\t\t{{line: "1", version: "1.101.0", image: "rust:1-bookworm@{c}"}},']
if changed != want:
    sys.exit(f"FAIL: native.go diff {changed!r}")
old = json.loads((root / "inv.json.orig").read_text())["images"]
new = json.loads((root / "inv.json").read_text())["images"]
if old[0] != new[0]:
    sys.exit("FAIL: rust-apply touched another inventory entry")
rust = new[1]
want = {"upstream": "docker.io/library/rust:1-bookworm", "committed": "rust:1-bookworm@" + c,
        "resolved_at": "2026-11-23T12:00:00Z"}
held = {entry["image"]: entry for entry in json.loads((root / "native-images.json").read_text())}
kept = {entry["image"]: entry for entry in json.loads((root / "native-images.json.orig").read_text())}
kept.pop(old[1]["committed"])
moved = want["committed"]
copy = "ghcr.io/bex-co/bex-cnb-run:" + moved.split("@")[0].replace(":", "-") + "-" + "c" * 12 + "@" + moved.split("@")[1]
if held != kept | {moved: {"image": moved, "copy": copy, "env": ["RELEASE=c"], "history": ["RUN c"]}}:
    sys.exit(f"FAIL: native-images.json {held!r}")
if any(rust[k] != v for k, v in want.items()) or "Rust 1.101.0 (was 1.100.0)" not in rust["source"] \
        or "RUST_VERSION=1.101.0" not in rust["source"] or "rust-line-bump.yml" not in rust["source"]:
    sys.exit(f"FAIL: native-rust entry {rust!r}")
inv_changed = [l for l in difflib.unified_diff((root / "inv.json.orig").read_text().splitlines(),
                                               (root / "inv.json").read_text().splitlines(), lineterm="", n=0)
               if l[:1] in "+-" and l[:3] not in ("+++", "---")]
if list(rust) != list(old[1]) or len(inv_changed) != 6 or not all('"' + k + '"' in l for l, k in zip(
        inv_changed, ("committed", "resolved_at", "source") * 2)):
    sys.exit(f"FAIL: the inventory lost its committed layout: {inv_changed!r}")
PYCHECK
assert "the bumped tree validates" 0 line_env rust "$SCRIPT" validate
check_plan rust "after the bump the pin is current" 1.101.0 current
cp "$tmp/rust/native.go" "$tmp/rust/native.go.bumped"
assert_stdout "the same Rust plan again is a no-op" "noop: native Rust already pins" line_env rust "$SCRIPT" rust-apply "$tmp/rust/bump.json"
assert_stdout "a Rust plan made before main moved is a no-op" "noop: native Rust moved" \
  line_env rust "$SCRIPT" rust-apply <(sed "s/rust:1-bookworm@$DIGEST_C/rust:1-bookworm@$DIGEST_D/" "$tmp/rust/bump.json")
cmp -s "$tmp/rust/native.go" "$tmp/rust/native.go.bumped" && echo "ok: a Rust no-op leaves native.go alone" \
  || { echo "FAIL: a no-op rust-apply rewrote native.go" >&2; fails=$((fails + 1)); }
for file in native.go inv.json native-images.json; do cp "$tmp/rust/$file.orig" "$tmp/rust/$file"; done
line_plan rust 1.100.0 >"$tmp/rust/current.json"
assert "rust-apply refuses a plan that is not a bump" 1 line_env rust "$SCRIPT" rust-apply "$tmp/rust/current.json"
assert "rust-apply refuses a Go plan" 1 line_env rust "$SCRIPT" rust-apply "$tmp/go/bump.json"
sed 's/"rust:1-bookworm@/"rust:1-alpine@/' "$tmp/rust/bump.json" >"$tmp/rust/alpine.json"
assert "rust-apply refuses an image that is not rust:1-bookworm" 1 line_env rust "$SCRIPT" rust-apply "$tmp/rust/alpine.json"
sed 's/"latest": "1.101.0"/"latest": "1.101"/' "$tmp/rust/bump.json" >"$tmp/rust/partial.json"
assert "rust-apply refuses a release that is not major.minor.patch" 1 line_env rust "$SCRIPT" rust-apply "$tmp/rust/partial.json"
# A native.go whose Rust entry grew a second line is not the shape it rewrites.
python3 - "$tmp/rust/native.go" <<'PYEDIT'
import re, sys
from pathlib import Path
p = Path(sys.argv[1])
text = p.read_text()
p.write_text(re.sub(r'(\t\t\{line: "1", version: [^\n]*\n)', r'\1\1', text, count=1))
PYEDIT
cp "$tmp/rust/native.go" "$tmp/rust/native.go.twolines"
assert "rust-apply refuses a Rust entry that is not one line" 1 line_env rust "$SCRIPT" rust-apply "$tmp/rust/bump.json"
cmp -s "$tmp/rust/native.go" "$tmp/rust/native.go.twolines" && cmp -s "$tmp/rust/inv.json" "$tmp/rust/inv.json.orig" \
  && echo "ok: a refused Rust plan leaves native.go and the inventory alone" \
  || { echo "FAIL: a refused rust-apply rewrote the tree" >&2; fails=$((fails + 1)); }
cp "$tmp/rust/native.go.orig" "$tmp/rust/native.go"

# The weekly issue says which pins move themselves.
printf '{"schema":"bex.build-toolchain-freshness/v1","images":[{"id":"native-rust","kind":"native-base","upstream":"docker.io/library/rust:1-bookworm","committed":"%s","observed":"%s","changed":true,"files":["native.go"]}]}\n' "$DIGEST_B" "$DIGEST_C" >"$tmp/rust/report.json"
assert_stdout "the issue says rust-line-bump.yml moves the Rust pin" \
  "rust-line-bump.yml\` moves this pin by itself once the official image carries a new Rust release" \
  "$SCRIPT" issue-body "$tmp/rust/report.json"

# Each bump workflow is the one writer for its line: main-only, no secret,
# contents:write on the commit job alone, which runs no test and pushes only
# after both smoke builds and the test job pass and bex's copy of the image is
# there. Both files are named in full:
# a push that changes one runs this test (run_tests.py's BY_READS).
for bump_wf in "$root/.github/workflows/go-line-bump.yml" "$root/.github/workflows/rust-line-bump.yml"; do
line="$(basename "$bump_wf" -line-bump.yml)"
python3 - "$bump_wf" "$line" <<'PYCHECK' && echo "ok: $line-line-bump.yml writes only after its smoke builds and checks" || fails=$((fails + 1))
import re, sys
text, line = open(sys.argv[1]).read(), sys.argv[2]
problems = []
if "secrets." in text:
    problems.append("references a secret")
if re.search(r"(?m)^permissions:\n  contents: read\n\n", text) is None:
    problems.append("workflow permissions must be contents: read")
jobs = re.split(r"(?m)^  (?=[a-z0-9-]+:\n)", text.split("\njobs:\n", 1)[1])[1:]
writers = [job.split(":", 1)[0] for job in jobs if "contents: write" in job]
if writers != ["bump"]:
    problems.append(f"contents: write on {writers}, want the bump job alone")
for job in jobs:
    name = job.split(":", 1)[0]
    if "github.ref == 'refs/heads/main'" not in job and name in ("plan", "copy", "bump"):
        problems.append(f"{name} is not main-only")
bump = next((job for job in jobs if job.startswith("bump:")), "")
copy = next((job for job in jobs if job.startswith("copy:")), "")
if "needs: [plan, smoke-arm64, smoke-amd64, test]" not in copy or "needs: [plan, test, copy]" not in bump:
    problems.append("copy must need plan, both smoke builds and the test job, and bump must need copy")
if 'toolchain-freshness.py copies --publish "$IMAGE"' not in copy or "IMAGE: ${{ needs.plan.outputs.image }}" not in copy:
    problems.append("copy must publish bex's copy of the image the plan pins")
if [job.split(":", 1)[0] for job in jobs if "packages: write" in job] != ["copy"]:
    problems.append("only copy may write packages")
order = [bump.find(s) for s in (f"{line}-apply", '!= "$TESTED"', "bash scripts/ops/push-main.sh")]
if -1 in order or order != sorted(order):
    problems.append("bump must apply, compare with what the test job tested, then push")
test = next((job for job in jobs if job.startswith("test:")), "")
order = [test.find(s) for s in (f"{line}-apply", "toolchain-freshness.py validate", "image-pin-validate.sh", "go test ./internal/build/")]
if -1 in order or order != sorted(order):
    problems.append("test must apply, validate, then run the pin guard and the build tests")
if "persist-credentials: false" not in test:
    problems.append("test must keep no token in its checkout")
build = "lego/operator/internal/build/"
if f'"{build}native-images.json {build}native.go {build}toolchain-freshness.json "' not in bump or "LC_ALL=C sort" not in bump:
    problems.append("bump must refuse a diff beyond native.go, native-images.json and the inventory")
plan = next((job for job in jobs if job.startswith("plan:")), "")
if f"toolchain-freshness.py {line}-release" not in plan:
    problems.append(f"plan must run {line}-release")
for name, runner in (("smoke-arm64", "ubuntu-24.04-arm"), ("smoke-amd64", "ubuntu-latest")):
    job = next((job for job in jobs if job.startswith(name + ":")), "")
    if f"runs-on: {runner}" not in job or f"scripts/{line}-line-smoke.sh" not in job:
        problems.append(f"{name} must run {line}-line-smoke.sh on {runner}")
if f"group: {line}-line-bump" not in text:
    problems.append(f"concurrency group must be {line}-line-bump")
if problems:
    sys.exit(f"FAIL: {line}-line-bump.yml: " + "; ".join(problems))
PYCHECK

# The test and bump jobs' own apply steps, each run in a checkout of one commit:
# bump goes on with the change that was tested, and with no other.
line_env "$line" python3 - "$bump_wf" "$line" "$tmp/$line" "$root" <<'PYSTEPS' && echo "ok: $line-line-bump.yml pushes only the change it tested" || fails=$((fails + 1))
import os, re, shutil, subprocess, sys, textwrap
from pathlib import Path
text, line, fixture, root = Path(sys.argv[1]).read_text(), sys.argv[2], Path(sys.argv[3]), Path(sys.argv[4])
repo, runner = fixture / "repo", fixture / "runner"
(repo / "scripts/lib").mkdir(parents=True)
runner.mkdir()
for name in ("native.go", "inv.json", "native-images.json"):
    shutil.copy(fixture / f"{name}.orig", repo / name)
shutil.copy(fixture / "pin.go", repo)
shutil.copy(root / "scripts/lib/toolchain-freshness.py", repo / "scripts/lib")
env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}
env |= {"FRESHNESS_ROOT": str(repo), "FRESHNESS_INVENTORY": str(repo / "inv.json"), "RUNNER_TEMP": str(runner),
        "GITHUB_OUTPUT": str(runner / "output"), "PYTHONDONTWRITEBYTECODE": "1", "PLAN": (fixture / "bump.json").read_text()}
def git(*args):
    subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@example.com", *args], cwd=repo, env=env, check=True)
git("init", "-q")
git("add", ".")
git("commit", "-q", "-m", "x")
def apply(job, now, tested=""):
    step = re.search(rf"(?ms)^  {job}:\n.*?^      - name: Rewrite the native .*?^        run: \|\n(.*?)(?=^      - |^  \S|\Z)", text)
    git("checkout", "-q", "--", ".")
    return subprocess.run(["bash", "-e", "-c", textwrap.dedent(step[1])], cwd=repo, capture_output=True, text=True,
                          env=env | {"FRESHNESS_NOW": now, "TESTED": tested})
ran = apply("test", "2026-12-30T00:00:00Z")
output = (runner / "output").read_text()
assert ran.returncode == 0 and re.fullmatch(r"diff=[0-9a-f]{64}\n", output), f"test: {ran}, output {output!r}"
tested = output.strip().removeprefix("diff=")
same = apply("bump", "2026-12-30T00:00:00Z", tested)
assert same.returncode == 0, f"bump refused the tested change: {same}"
for now, hashed in (("2026-12-30T00:00:01Z", tested), ("2026-12-30T00:00:00Z", "")):
    other = apply("bump", now, hashed)
    assert other.returncode == 1 and "::error::" in other.stdout, f"bump took an untested change: {other}"
PYSTEPS
done

if [ "$fails" -ne 0 ]; then
  echo "FAIL: $fails build-toolchain freshness checks" >&2
  exit 1
fi
echo "PASS: build-toolchain-freshness.sh"
