#!/usr/bin/env bash
# ship-gates.bash32.test.sh — a step that fails fails the ship gate, whichever
# suite it is in, under bash 3.2, which macOS ships, as under bash 5. set -e of
# 3.2 goes on after a ( ) that failed, so a gate on a Mac passed a push whose
# dashboard or mobile tests had failed.
#
# Both run in a container, which gets its bash 3.2 from an image of its own.
# Without Docker, or the images, it is skipped; CI has both and fails instead.
#
#   bash scripts/ship-gates.bash32.test.sh   # needs Docker
set -euo pipefail
cd "$(dirname "$0")/.."
# The steps below are today's: one added as a plain (cd DIR && COMMAND) would
# pass over its failure on a Mac, and no case here would run it.
if grep -nE '^ *\(cd .*\)( *>.*)?$' scripts/ship-gates.sh; then
  echo "FAIL: bash 3.2 goes on after the lines above failed; run them through run_in_dir" >&2
  exit 1
fi
# shellcheck source=scripts/lib/helm-isolated.sh
. scripts/lib/helm-isolated.sh
# shellcheck source=scripts/lib/docker-pull.sh
. scripts/lib/docker-pull.sh
isolate_docker
if [ "${1:-}" != --in-container ]; then
  skipped() {
    echo "ship-gates.bash32.test: SKIPPED, $1" >&2
    [ "${GITHUB_ACTIONS:-}" != true ] || exit 1
    exit 0
  }
  docker version >/dev/null 2>&1 || skipped "Docker does not answer here"
  # As ship-gates.stop.test.sh: bash 5 and the tools the gate needs.
  image=$(grep -m1 -oE 'golang:[0-9.]+-bookworm@sha256:[0-9a-f]{64}' deploy/traefik/Dockerfile)
  old_image=bash:3.2.57@sha256:cf0cad9724a4ef6abc3a94e83bb3b7622770ed3063f4a4827339c0ab62d2b643
  { ensure_image "$image" && ensure_image "$old_image"; } || skipped "an image could not be pulled"
  box="bex-ship-gates-bash32-test-$$"
  trap 'docker rm -f "$box" >/dev/null 2>&1 || true' EXIT
  trap 'exit 143' TERM
  trap 'exit 130' INT
  # Two archives in one stream: bash 3.2 with the C library and loader it is
  # linked to, and the scripts.
  {
    # shellcheck disable=SC2016 # expanded there
    docker run --rm --network none --entrypoint sh "$old_image" -c '
      mkdir /tmp/bash32 && cp -L /lib/ld-musl-*.so.1 /tmp/bash32/loader &&
        cp -L "$(command -v bash)" /usr/lib/libncursesw.so.6 /tmp/bash32/ && tar -cf - -C /tmp bash32'
    COPYFILE_DISABLE=1 tar -cf - scripts .github .env.example .prettierignore lego/operator/hack
  } | docker run -i --rm --init --name "$box" --network none --pids-limit 512 --memory 2g --user 65123:65123 \
    --cap-drop ALL --security-opt no-new-privileges -e HOME=/tmp/home --entrypoint bash "$image" -c '
      mkdir -p /tmp/home /tmp/src && cd /tmp/src && tar -ixf - &&
        exec bash scripts/ship-gates.bash32.test.sh --in-container'
  exit
fi
# shellcheck source=scripts/lib/ship-gates-fixture.sh
. scripts/lib/ship-gates-fixture.sh

# A step fails when $tmp/fails names it: a call of yarn, go or make by its
# directory, the tool and its arguments, or the first of them alone, and any
# other step by a word of its own.
cat >"$tmp/call" <<STUB
#!/bin/sh
call="\${PWD##*/} \${0##*/}"
! grep -qxF -e "\$call \$*" -e "\$call \$1" "$tmp/fails" || exit 1
exec "\$0.real" "\$@"
STUB
chmod +x "$tmp/call"
for tool in yarn opstub/go opstub/make; do
  mv "$tmp/$tool" "$tmp/$tool.real"
  cp "$tmp/call" "$tmp/$tool"
done
# The words are files in $tmp too, as the fixture's own failures are.
: >"$tmp/fails"
step_files() { awk -v dir="$tmp" 'NF == 1 { print dir "/" $1 }' "$tmp/fails"; }
fail_steps() { # reads <suite>|<step>, a line each; the steps that failed until now pass again
  step_files | xargs -r rm -f
  cut -d'|' -f2 >"$tmp/fails"
  step_files | xargs -r touch
}
cat >"$repo/.github/scripts/test_native_oci_stub.py" <<PY
import unittest
class Native(unittest.TestCase):
    def test_native(self):
        self.assertNotIn("native-test", open("$tmp/fails").read().split())
PY
echo "! grep -qxF \"deps \$1\" \"$tmp/fails\"" >>"$repo/scripts/backend-test-deps.sh"
# Gates 32 and 34 are programs of their own: only their exit status counts here.
for gate in scripts gitops; do
  printf 'import sys\nsys.exit("%s-gate" in open("%s").read().split())\n' "$gate" "$tmp/fails" >"$repo/scripts/${gate}_gate.py"
done
{ printf 'on:\n  push:\n    paths:\n      - "deploy/**"\n'; cat "$repo/.github/workflows/gitops.yml"; } >"$tmp/gitops.yml"
mv "$tmp/gitops.yml" "$repo/.github/workflows/gitops.yml"
# The image has no jq, which the driver's tests ask for the agents to install.
printf '#!/bin/sh\necho @stub/claude@1.0.0\n' >"$tmp/driverstub/jq"
chmod +x "$tmp/driverstub/jq"
mkdir -p "$repo/mobile/src/generated-graphql" "$repo/scripts/gate32"
echo '// types' >"$repo/mobile/src/generated-graphql/index.ts"
commit "the suites' tools"

# <suite>|<a step of it that fails>, for a push that starts every suite. A run
# fails one step of each suite: the first ones, then the second ones, and so on.
every_step="\
analytics|docker-run-fails
analytics|analytics-fails
cli|validate-fails
cli|cli go test
native|native-test
backend|backend go list
backend|types go test
backend|backend go test -count=1 -timeout 60m example/leaf example/unit
backend|backend go test -count=1 -timeout 60m -p 4 -exec /stub/testdb example/db
backend|deps up
backend|deps env
dashboard|dashboard yarn install
dashboard|dashboard yarn lint
dashboard|dashboard yarn vitest list --filesOnly
dashboard|dashboard yarn vitest run src/step.ts
dashboard|dashboard yarn build
dashboard|dashboard yarn test:built-server
mobile|mobile yarn install
mobile|mobile yarn codegen
mobile|mobile-types-stale
mobile|mobile yarn test
operator|operator make -s
operator|op-packages-fail
operator|op-spec-fails
go_lint|lint-finds
go_lint|dead-finds
scripts|scripts-gate
gitops|gitops-gate
edge|edge-fails
driver|npm-fails
driver|driver-fails"
every_push() {
  printf '// Licensed under the Apache License, Version 2.0.\n\npackage cli\n' >"$repo/lego/cli/step.go"
  echo '// step' | tee -a "$repo/lego/backend/internal/leaf/leaf.go" "$repo/lego/operator/internal/leaf/leaf.go" >/dev/null
  echo '# step' | tee -a "$repo/.github/scripts/native-common-qualify.py" "$repo/deploy/gitops/base/values/traefik.values.yaml" >/dev/null
  echo 'SELECT 1;' >"$repo/scripts/cli-analytics.sql"
  echo step | tee "$repo/lego/types/step.txt" "$repo/scripts/gate32/step.txt" "$repo/lego/agent-image/driver/step.js" >/dev/null
  echo 'export {}' | tee "$repo/dashboard/src/step.ts" >"$repo/mobile/step.ts"
  commit "every suite"
}

run() { BEX_SHIP_GATES_NO_CACHE=1 PATH="$tmp/driverstub:$tmp/nosleep:$PATH" cli_gate HEAD~1; }
failed_suites() { sed -n 's/^ship-gates: failed suites: //p' "$tmp/err" | sed 's/ (exit [0-9]*)//g; s/, /\n/g' | sort; }
temporary() { find /tmp -mindepth 1 -maxdepth 1 | sort; }
check_steps() { # <steps, as above>
  local steps=$1 round=0 failing left
  fail_steps </dev/null
  left=$(temporary)
  run || fail "$shell: a push whose steps all pass failed the gate: $(cat "$tmp/err")"
  [ "$(temporary)" = "$left" ] || fail "$shell: a gate that passed left something in /tmp: $(ls -lA /tmp)"
  while :; do
    round=$((round + 1))
    failing=$(awk -F'|' -v round="$round" '++seen[$1] == round' <<<"$steps")
    [ -n "$failing" ] || break
    fail_steps <<<"$failing"
    if run; then fail "$shell: the gate passed though each of these steps failed:"$'\n'"$failing"; fi
    [ "$(failed_suites)" = "$(cut -d'|' -f1 <<<"$failing" | sort)" ] \
      || fail "$shell: these steps failed:"$'\n'"$failing"$'\n'"but the gate names other suites: $(tail -n 1 "$tmp/err")"
  done
  fail_steps </dev/null
}

other_steps="\
cli|backend go test
dashboard|dashboard yarn test
mobile|mobile yarn test:unit"
other_push() { # the same three suites, by the steps a push of all of them does not run
  echo '// other' >>"$repo/lego/cli/step.go"
  echo '{ }' >"$repo/dashboard/package.json"
  mkdir -p "$repo/dashboard/src/features/auth/locales"
  echo 'export {}' >"$repo/dashboard/src/features/auth/locales/step.ts" # the mobile app's tests read these
  commit "other steps"
}
stale_push() { # a type whose CRD was not generated (gate 33)
  echo Stale >>"$repo/lego/types/kinds.txt"
  commit "a stale CRD"
}

every_push
# First on every gate's PATH here.
printf '#!/bin/sh\nexec "%s/loader" --library-path "%s" --argv0 bash "%s/bash" "$@"\n' "$PWD/bash32" "$PWD/bash32" "$PWD/bash32" >"$tmp/bash"
chmod +x "$tmp/bash"
for shell in "bash 3.2" "bash 5"; do
  version=$(PATH="$tmp:$PATH" bash -c 'echo "bash $BASH_VERSION"')
  case "$version" in "$shell"*) ;; *) fail "the gate would run under $version, not $shell" ;; esac
  check_steps "$every_step"
  other_push
  check_steps "$other_steps"
  stale_push
  if run; then fail "$shell: a stale CRD passed the gate"; fi
  grep -q "committed codegen is stale" "$tmp/err" || fail "$shell: a stale CRD was not refused as one: $(cat "$tmp/err")"
  git -C "$repo" reset -q --hard HEAD~2
  rm -f "$tmp/bash" # from here on the container's own
done
echo "ship-gates.bash32.test: ok"
