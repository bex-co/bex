#!/usr/bin/env bash
# Self-test for scripts/seal-secret.sh, against a fake kubeseal that records
# its arguments and the Secret it reads on stdin: no value reaches a child's
# command line, --env reads the environment, and no error echoes a value.
set -euo pipefail
cd "$(dirname "$0")/.."
seal="$PWD/scripts/seal-secret.sh"

work="$(mktemp -d)"
trap 'rm -rf -- "$work"' EXIT
fails=0
ok() { echo "    ok: $1"; }
bad() {
  echo "FAIL: $1" >&2
  fails=$((fails + 1))
}

mkdir -p "$work/bin"
cat >"$work/bin/kubeseal" <<EOF
#!/usr/bin/env bash
printf '%s\n' "\$@" >"$work/kubeseal.args"
cat >"$work/kubeseal.stdin"
echo sealed-output
EOF
# Nothing here may build the Secret with kubectl, whose argv ps shows.
printf '#!/usr/bin/env bash\necho "kubectl ran: $*" >&2\nexit 9\n' >"$work/bin/kubectl"
chmod +x "$work/bin/kubeseal" "$work/bin/kubectl"

planted='pl4nted-s3cret-value'
b64() { printf '%s' "$1" | base64 | tr -d '\n'; }
run() { PATH="$work/bin:$PATH" bash "$seal" "$@" >"$work/out" 2>"$work/err"; }
leaked() { grep -rqF -- "$planted" "$work/out" "$work/err" "$work/kubeseal.args" 2>/dev/null; }

echo "seal-secret.sh"
rm -f "$work/kubeseal.args" "$work/kubeseal.stdin"
if PLANTED_TOKEN="$planted" run default hetzner --env hcloud=PLANTED_TOKEN region=fsn1; then
  grep -qx 'sealed-output' "$work/out" && ok "kubeseal's output is the script's output" || bad "output: $(cat "$work/out")"
  grep -qx "  hcloud: $(b64 "$planted")" "$work/kubeseal.stdin" && ok "--env reads the value from the environment" ||
    bad "the Secret kubeseal read lacks the --env value: $(cat "$work/kubeseal.stdin")"
  grep -qx "  region: $(b64 fsn1)" "$work/kubeseal.stdin" && ok "KEY=VALUE still works for a value that is no secret" ||
    bad "the Secret lacks region"
  grep -qx '  namespace: default' "$work/kubeseal.stdin" && grep -qx '  name: hetzner' "$work/kubeseal.stdin" &&
    grep -qx 'type: Opaque' "$work/kubeseal.stdin" && ok "the Secret names its namespace, name and type" ||
    bad "the Secret header is wrong: $(cat "$work/kubeseal.stdin")"
  leaked && bad "the value reached kubeseal's argv or the script's output" || ok "no value on kubeseal's command line or in the output"
else
  bad "a valid --env run failed: $(cat "$work/err")"
fi

# refused <description> <args...>: exit 1, kubeseal never runs, and nothing
# planted reaches the output.
refused() {
  local description="$1"
  shift
  rm -f "$work/kubeseal.args"
  if PLANTED_TOKEN="$planted" run "$@"; then
    bad "$description: not refused"
  elif [ -e "$work/kubeseal.args" ]; then
    bad "$description: kubeseal ran"
  elif leaked; then
    bad "$description: the error echoed the value"
  else
    ok "$description"
  fi
}
refused "a value given where --env wants a variable name" default hetzner --env "hcloud=$planted"
refused "an unset --env variable" default hetzner --env hcloud=NO_SUCH_VARIABLE_SET
refused "an argument with no '=' (a value typed in the wrong place)" default hetzner "$planted"
refused "a key that is no Secret key" default hetzner "bad/key=$planted"
refused "a key given twice" default hetzner --env hcloud=PLANTED_TOKEN "hcloud=$planted"
refused "--env with nothing after it" default hetzner --env
refused "no key at all" default hetzner

printf 'apiVersion: v1\nkind: Secret\n' >"$work/secret.yaml"
rm -f "$work/kubeseal.stdin"
if run -f "$work/secret.yaml" && cmp -s "$work/secret.yaml" "$work/kubeseal.stdin"; then
  ok "-f hands the manifest to kubeseal unchanged"
else
  bad "-f did not seal the manifest: $(cat "$work/err")"
fi

if [ "$fails" -ne 0 ]; then
  echo "$fails check(s) failed" >&2
  exit 1
fi
echo "PASS: seal-secret.sh seals from the environment and puts no value on a command line"
