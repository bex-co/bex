#!/usr/bin/env bash
# Self-test for scripts/ops/lib/release-values.sh: it reads every value of each
# file a workflow reads, and a line that is not one plain value stops a step
# without running.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=release-values.sh
. "$here/release-values.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
fails=0
problem() {
  echo "FAIL: $*" >&2
  fails=$((fails + 1))
}

root="$here/../../.."
for file in "$root"/deploy/*/UPSTREAM "$root/infra/packer/release.conf"; do
  keys="$(sed -nE 's/^([A-Z0-9_]+)=.*/\1/p' "$file")"
  [ -n "$keys" ] || problem "$file holds no value"
  for key in $keys; do
    want="$(sed -n "s/^$key=//p" "$file")"
    got="$(read_values "$file" "$key" && printf %s "${!key}")" || problem "$key of $file is refused"
    [ "$got" = "$want" ] || problem "$key of $file reads '$got', want '$want'"
  done
done

printf 'DIGEST=sha256:%064d\nTAG=18.6-postgres-x\nEXTENSIONS=pg_trgm,uuid-ossp\n' 0 >"$tmp/recipe.env"
read_values "$tmp/recipe.env" TAG EXTENSIONS
[ "$TAG $EXTENSIONS ${DIGEST-unset}" = "18.6-postgres-x pg_trgm,uuid-ossp unset" ] \
  || problem "it sets '$TAG $EXTENSIONS ${DIGEST-unset}'"

# As a workflow step runs it: nothing after a refusal, and nothing of the file.
cd "$tmp"
while IFS= read -r line; do
  printf 'A=1\n%b\nB=2\n' "$line" >values
  if bash -e -c "$(declare -f read_values); read_values values A KEY B; touch after" 2>/dev/null; then
    problem "it accepts '$line'"
  fi
  [ ! -e after ] && [ ! -e ran ] || problem "'$line' did not stop the step, or ran"
  rm -f after ran
done <<'LINES'
KEY=
OTHER=1
KEY=1; touch ran
KEY=1 touch ran
KEY=$(touch ran)
KEY=`touch ran`
KEY=1&touch ran
KEY=1|touch ran
KEY=1>ran
KEY="1"
KEY='1'
KEY=$HOME
KEY=~
KEY=*
KEY=1\\2
KEY=1\r
KEY=1\nKEY=2
 KEY=1
export KEY=1
LINES

[ "$fails" -eq 0 ] || { echo "release-values self-test: $fails failure(s)" >&2; exit 1; }
echo "release-values self-test: every value file reads whole, and no other line is a value"
