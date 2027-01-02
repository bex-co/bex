#!/usr/bin/env bash
# Self-test for scripts/ops/lib/env-file.sh (w3/m173 t006, ADR079 finding 1): a
# group- or world-readable .env must be refused with the fix named, a 0600 file
# and a missing file must pass, a change that fails must leave the file as it was,
# and no script may source .env unguarded or write it in place.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=lib/env-file.sh
. "$here/lib/env-file.sh"
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
fails=0

check() { # <label> <mode-or-missing> <want-rc> [link]; with link, .env is a link to a file of that mode
  local label="$1" mode="$2" want="$3" f file got err
  f="$(mktemp -d "$tmp/XXXXXX")/env"; file="$f"
  if [ "${4:-}" = link ]; then file="$f.target"; ln -s "$file" "$f"; fi
  if [ "$mode" != missing ]; then printf 'X=1\n' >"$file"; chmod "$mode" "$file"; fi
  set +e; err="$(bex_env_file_guard "$f" 2>&1)"; got=$?; set -e
  if [ "$got" -ne "$want" ]; then echo "FAIL: $label — rc $got, want $want" >&2; fails=$((fails + 1)); return; fi
  if [ "$want" -ne 0 ] && ! grep -qF "chmod 600 $f" <<<"$err"; then
    echo "FAIL: $label — refusal did not name the fix" >&2; fails=$((fails + 1)); return
  fi
  echo "ok: $label"
}
check "0600 passes" 600 0
check "0400 passes" 400 0
check "missing file passes" missing 0
check "0644 (world-readable) refused" 644 1
check "0640 (group-readable) refused" 640 1
check "0604 (other-readable only) refused" 604 1
check "0660 (group-writable) refused" 660 1
check "a link to a 0600 file passes" 600 0 link
check "a link to a 0644 file refused" 644 1 link
# The same through the guard's macOS call, where GNU stat can stand in for BSD's.
if stat -c '%a' / >/dev/null 2>&1; then
  stat() { # as BSD's: no -c, and a link's own mode without -L
    case "$*" in
      "-L -f %Lp "*) command stat -L -c '%a' "$4" ;;
      "-f %Lp "*) command stat -c '%a' "$3" ;;
      *) return 1 ;;
    esac
  }
  check "BSD stat: a link to a 0600 file passes" 600 0 link
  check "BSD stat: a link to a 0644 file refused" 644 1 link
  unset -f stat
fi

# bex_load_env refuses before sourcing and exports what it loads.
f="$tmp/load.env"; printf 'BEX_LOAD_PROBE=loaded\n' >"$f"; chmod 644 "$f"
if (bex_load_env "$f" 2>/dev/null); then echo "FAIL: bex_load_env loaded a 0644 file" >&2; fails=$((fails + 1)); else echo "ok: bex_load_env refuses a 0644 file"; fi
chmod 600 "$f"
got="$(bex_load_env "$f" && bash -c 'printf %s "${BEX_LOAD_PROBE:-}"')"
if [ "$got" = loaded ]; then echo "ok: bex_load_env exports loaded assignments"; else echo "FAIL: bex_load_env did not export (got '$got')" >&2; fails=$((fails + 1)); fi

# bex_load_config, in a checkout of its own: the environment and .env win, then
# this machine's file, then the committed one; lines are data, never run.
conf="$tmp/checkout"
mkdir -p "$conf/scripts/ops/lib" "$conf/infra"
cp "$here/lib/env-file.sh" "$conf/scripts/ops/lib/"
printf '%s\n' '# a comment' '' 'A_SET=committed' 'B_SET=committed' 'C_SET=committed' 'D_SET=committed' \
  'KEY_FILE=~/.ssh/a key' "RAW=\$(touch $tmp/ran) \`touch $tmp/ran\`; x=1" '#UNSET=' >"$conf/infra/ops.conf"
printf 'B_SET=local\nC_SET=local\nD_SET=local' >"$conf/infra/ops.local.conf" # no newline at its end
printf 'C_SET=dotenv\nA_SET=\n' >"$conf/.env"
chmod 600 "$conf/.env"
cat >"$conf/show.sh" <<'EOS'
printf %s "$A_SET|$B_SET|$C_SET|$D_SET|$KEY_FILE|$RAW|${UNSET-unset}"
EOS
want="committed|local|dotenv|caller|$HOME/.ssh/a key|\$(touch $tmp/ran) \`touch $tmp/ran\`; x=1|unset"
for shell in bash zsh; do
  command -v "$shell" >/dev/null || continue
  got="$(cd "$conf" && env -u A_SET D_SET=caller "$shell" -euc '. scripts/ops/lib/env-file.sh && bex_load_env ./.env && sh show.sh')" || true
  if [ "$got" = "$want" ] && [ ! -e "$tmp/ran" ]; then echo "ok: settings load in order, as data ($shell)"; else
    echo "FAIL: $shell loaded '$got', want '$want'" >&2; fails=$((fails + 1)); fi
done
got="$(cd "$conf" && bash -euc '. scripts/ops/lib/env-file.sh && bex_load_env ./missing.env && printf %s "$C_SET"')" || true
if [ "$got" = local ]; then echo "ok: settings load without a .env"; else
  echo "FAIL: without a .env, C_SET is '$got', want 'local'" >&2; fails=$((fails + 1)); fi
printf 'GOOD=1\nhunter2 is no setting\n' >"$conf/infra/ops.conf"
if err="$(cd "$conf" && bash -c '. scripts/ops/lib/env-file.sh && bex_load_config' 2>&1)"; then
  echo "FAIL: a line that is no setting passed" >&2; fails=$((fails + 1))
elif grep -q 'ops.conf line 2 is not NAME=value' <<<"$err" && ! grep -q hunter2 <<<"$err"; then
  echo "ok: a line that is no setting is refused by its number"
else echo "FAIL: the refusal does not name the line, or prints it: $err" >&2; fails=$((fails + 1)); fi
# The committed file loads, and has no quotes or variables, which would be kept as written.
if (bex_load_config) && ! grep -nE "^[^#].*[\"'\$\`]" "$here/../../infra/ops.conf"; then echo "ok: infra/ops.conf loads"; else
  echo "FAIL: infra/ops.conf does not load, or has the line above" >&2; fails=$((fails + 1)); fi

# bex_set_env, which writes the only copy of some keys.
mode_of() { stat -c '%a' "$1" 2>/dev/null || stat -f '%Lp' "$1"; }
expect() { # <label> <got> <want>
  if [ "$2" = "$3" ]; then echo "ok: $1"; else
    printf 'FAIL: %s\n--- got\n%s\n--- want\n%s\n' "$1" "$2" "$3" >&2; fails=$((fails + 1)); fi
}
for shell in bash zsh; do
  command -v "$shell" >/dev/null || continue
  dir="$(mktemp -d "$tmp/XXXXXX")"
  printf '# A_KEY=comment\nA_KEY_ID=longer\nA_KEY=old\nLAST=no newline' >"$dir/.env"
  chmod 644 "$dir/.env"
  out="$("$shell" -euc '. "$1"; umask 022
    bex_set_env "$2/.env" "A_KEY=a=b/c+d\n \$x" B_KEY=b C_KEY=; bex_set_env "$2/.env" B_KEY=new; bex_set_env "$2/.env"
    bex_set_env "$2/fresh" D_KEY=d; bex_set_env "$2/empty"' _ "$here/lib/env-file.sh" "$dir" 2>&1)" || out="$out (exit $?)"
  expect "bex_set_env replaces or appends a name, changes no other line and prints nothing ($shell)" "$out$(cat "$dir/.env")" \
    "$(printf '%s\n' '# A_KEY=comment' A_KEY_ID=longer 'A_KEY=a=b/c+d\n $x' 'LAST=no newline' B_KEY=new C_KEY=)"
  expect "bex_set_env leaves every file it writes 0600 under umask 022, and no copy ($shell)" \
    "$(mode_of "$dir/.env") $(mode_of "$dir/fresh") $(mode_of "$dir/empty") $(cat "$dir/fresh") $(LC_ALL=C ls -A "$dir" | paste -sd ' ' -)" \
    "600 600 600 D_KEY=d .env empty fresh"
done

dir="$(mktemp -d "$tmp/XXXXXX")"
mkdir "$dir/bin" "$dir/kept"
printf '#!/usr/bin/env bash\nprintf "%%s\\n" "$@" >>%q\nexec %q "$@"\n' "$dir/argv" "$(command -v python3)" >"$dir/bin/python3"
chmod +x "$dir/bin/python3"
(PATH="$dir/bin:$PATH"; bex_set_env "$dir/kept/.env" A_KEY=argv-check)
if [ -s "$dir/argv" ] && ! grep -q argv-check "$dir/argv"; then echo "ok: bex_set_env puts no value in a command's arguments"; else
  echo "FAIL: bex_set_env put a value in a command's arguments, or ran no python3" >&2; fails=$((fails + 1)); fi

# A limit on the size of a file stands in for a full disk: the write fails midway.
{ printf 'A_KEY=old\n'; for i in {1..400}; do echo "# line $i of a long file"; done; } >"$dir/kept/.env"
cp "$dir/kept/.env" "$dir/before"
for args in A_KEY=new Z_KEY=new ""; do
  rc=0
  err="$(ulimit -f 1; bex_set_env "$dir/kept/.env" ${args:+"$args"} 2>&1)" || rc=$?
  if [ "$rc" -ne 0 ] && cmp -s "$dir/kept/.env" "$dir/before" && [ "$(ls -A "$dir/kept")" = .env ] &&
     grep -qF "cannot write $dir/kept/.env, which stays as it was" <<<"$err"; then
    echo "ok: a write that fails midway leaves the file byte for byte as it was (${args:-no name})"
  else
    echo "FAIL: a write that fails midway (${args:-no name}, exit $rc): $err" >&2; fails=$((fails + 1))
  fi
done

ln -s kept/.env "$dir/.env"
ln -s ../.env "$dir/kept/again"
bex_set_env "$dir/kept/again" A_KEY=linked
expect "a linked file stays a link, and the file it points to changes" \
  "$(readlink "$dir/kept/again") $(readlink "$dir/.env") $(head -1 "$dir/kept/.env") $(mode_of "$dir/kept/.env")" "../.env kept/.env A_KEY=linked 600"
ln -s kept/later "$dir/dangling"
bex_set_env "$dir/dangling" A_KEY=first
expect "a link to a missing file makes that file" "$(readlink "$dir/dangling") $(cat "$dir/kept/later")" "kept/later A_KEY=first"
ln -s loop "$dir/loop"
for path in /dev/null "$dir/kept" "$dir/loop" "$dir/missing/.env"; do
  if err="$(bex_set_env "$path" A_KEY=refused 2>&1)" || ! grep -q '^ERROR: ' <<<"$err" || grep -q refused <<<"$err"; then
    echo "FAIL: bex_set_env ${path#"$dir/"} was not refused: $err" >&2; fails=$((fails + 1))
  else echo "ok: bex_set_env refuses ${path#"$dir/"}"; fi
done

# Two scripts that mint a key record it in the file they read, here a link.
# disk-snapshot-secret.test.sh, backup-s3-credentials.test.sh and
# test_bao_init.py run the others. Wasabi is a stub.
mint="$tmp/mint"
mkdir -p "$mint/scripts/ops" "$mint/infra" "$mint/bin"
cp -R "$here/lib" "$mint/scripts/ops/"
cp -R "$here/../lib" "$mint/scripts/"
cp -R "$here/../../infra/wasabi" "$mint/infra/"
cat >"$mint/bin/docker" <<'EOF'
#!/usr/bin/env bash
case "$*" in
  *" create-access-key --user-name "*) printf '{"AccessKey":{"AccessKeyId":"id-of-%s","SecretAccessKey":"stub-value"}}' "${!#}" ;;
  *" put-bucket-logging "*) printf '%s' "${!#}" >"$STUB_LOGGING" ;;
  *" get-bucket-logging "*) cat "$STUB_LOGGING" ;;
  *) echo '{"PolicyNames":[],"AttachedPolicies":[],"Groups":[],"AccessKeyMetadata":[]}' ;;
esac
EOF
chmod +x "$mint/bin/docker"
records() { # <script> <the lines it adds, in order>
  local script="$1" want="$2" out
  cp "$here/../$script.sh" "$mint/scripts/"
  (umask 077; echo KEPT=1 >"$mint/$script.env")
  ln -s "$mint/$script.env" "$mint/$script.link"
  out="$(env -i PATH="$mint/bin:$PATH" HOME="$mint" STUB_LOGGING="$mint/logging" BEX_ENV_FILE="$mint/$script.link" \
    WASABI_ROOT_ACCESS_KEY=root WASABI_ROOT_SECRET_KEY=root-value TF_STATE_ENDPOINT=https://s3.example.test TF_STATE_REGION=r \
    bash "$mint/scripts/$script.sh" provision 2>&1)" || out="$out (exit $?)"
  expect "$script provision records what it mints, in the file it read" \
    "$(readlink "$mint/$script.link") $(sed -E 's/=[0-9a-f]{64}$/=minted/' "$mint/$script.env" | paste -sd ' ' -) $(grep -E 'stub-value|\(exit' <<<"$out")" \
    "$mint/$script.env KEPT=1 $want "
}
records agent-attachments-s3-credentials \
  "BEX_AGENT_ATTACHMENTS_S3_ACCESS_KEY=id-of-bex-agent-attachments BEX_AGENT_ATTACHMENTS_S3_SECRET_KEY=stub-value"
records object-storage-s3-credentials \
  "BEX_OBJECT_STORAGE_ACCESS_KEY=id-of-bex-object-storage BEX_OBJECT_STORAGE_SECRET_KEY=stub-value BEX_OBJECT_STORAGE_READ_ACCESS_KEY=id-of-bex-object-storage-read BEX_OBJECT_STORAGE_READ_SECRET_KEY=stub-value BEX_OBJECT_STORAGE_GATEWAY_TOKEN=minted"

# No script loads .env except through bex_load_env.
#
# direct_loads FILE...: "<file> <argument>" for each `.` or `source` that starts
# a command and is given a variable or a name with .env in it. A path that ends
# in a fixed name (. "$here/lib/port-forward.sh") is a library.
direct_loads() {
  python3 - "$@" <<'PY'
import re, sys
load = re.compile(r"""(?:^|[;&|(){!'"`]|\b(?:then|do|else|if|while|until|command|builtin)\s)\s*(?:\.|source)\s+
                      ((?:<\([^)]*\)|"[^"]*"|'[^']*'|[^\s"';&|()<>])+)""", re.VERBOSE)
for path in sys.argv[1:]:
    for line in open(path, encoding="utf-8"):
        if line.lstrip().startswith("#"):
            continue
        for word in load.findall(line):
            if ".env" in word or re.search(r"\$[\w{@*]", word.rsplit("/", 1)[-1]):
                print(path, word)
PY
}

# The check sees each spelling of a load, and passes a library.
cat >"$tmp/loads.sh" <<'EOF'
. "./$f"
  source ./.env
set -a; . .env; set +a
[ -f "$x" ] && . "$repo_root/.env"
if . "${file}"; then . '.env'; fi
bash -c 'set -a; . "$1"' _ .env
. scripts/ops/lib/env-file.sh && source "$ENVDIR/ports.env"
source <(grep QA_ .env)
EOF
cat >"$tmp/libraries.sh" <<'EOF'
# . "./$f" in a comment
. "$here/lib/env-file.sh" && bex_load_env ./.env
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib/curl-auth.sh"
jq '. + $payload | if . == $x then . else . end' "$f.env"
EOF
cat >"$tmp/want" <<'EOF'
loads.sh "./$f"
loads.sh ./.env
loads.sh .env
loads.sh "$repo_root/.env"
loads.sh "${file}"
loads.sh '.env'
loads.sh "$1"
loads.sh "$ENVDIR/ports.env"
loads.sh <(grep QA_ .env)
EOF
if (cd "$tmp" && direct_loads loads.sh libraries.sh | diff want - >&2); then echo "ok: the check sees each spelling of a direct load"; else
  echo "FAIL: the check misses a direct load, or takes a library for one (above)" >&2; fails=$((fails + 1)); fi

# Reviewed: an env file of a local harness or of the run itself, or a snippet
# that a test runs. None is .env.
reviewed=(
  'scripts/cli-compat.sh "$CLI_KEY_ENV"'
  'scripts/dev-env.sh "$AGENTDIR/github-app.env"'
  'scripts/dev-env.sh "$ENVDIR/override.env"'
  'scripts/dev-env.test.sh "$envs/$n"'
  'scripts/gitops-checks.test.sh "$2"'
  'scripts/gitops-checks.test.sh "$check"'
  'scripts/ops/lib/port-forward.test.sh "$1"'
  'scripts/ops/lib/verify-drop-record.test.sh "$1"'
  'scripts/s3-contract.sh "$state/server.env"'
  'scripts/ssh-verify.sh "$tmp/agent.env"'
  'scripts/verify-bootstrap-secret.test.sh "$1"'
)
cd "$here/../.."
scripts=()
while IFS= read -r f; do
  case "$f" in scripts/ops/lib/env-file.sh | scripts/ops/env-file.test.sh) continue ;; esac
  [ ! -f "$f" ] || scripts+=("$f")
done < <(git ls-files 'scripts/*.sh' scripts/githooks)
direct_loads "${scripts[@]}" | LC_ALL=C sort -u >"$tmp/direct"
if printf '%s\n' "${reviewed[@]}" | diff - "$tmp/direct" >"$tmp/diff"; then echo "ok: every .env load goes through bex_load_env"; else
  echo "FAIL: the files that scripts source directly differ from the reviewed list above:" >&2
  sed -n 's/^> /  new, use bex_load_env from scripts\/ops\/lib\/env-file.sh for .env: /p; s/^< /  gone, drop it from the list: /p' "$tmp/diff" >&2
  fails=$((fails + 1)); fi

# No script writes .env, or a file that stands in for it, except through
# bex_set_env: a write in place loses what it held when the disk is full.
in_place='(>|\btee( -a)?|\btouch|\bopen\() *["'\'']?(\./)?(\.env\b|\$\{?(ENV|READER)_FILE)'
printf '%s\n' 'echo A=1 >>.env' ': >"$ENV_FILE"' 'open(".env", "w")' 'touch "./.env"' '} >>"$READER_FILE"' 'printf x | tee -a "${ENV_FILE}"' >"$tmp/writes.sh"
printf '%s\n' 'bex_set_env "$ENV_FILE" A=1' 'cat .env >copy' '} >"$env_file"' 'cp a "$dir/.env"' >"$tmp/reads.sh"
if [ "$(grep -cE "$in_place" "$tmp/writes.sh")" = 6 ] && ! grep -E "$in_place" "$tmp/reads.sh" >&2; then echo "ok: the check sees each way to write in place"; else
  echo "FAIL: the check misses a write in place, or takes something else for one" >&2; fails=$((fails + 1)); fi
if found="$(grep -nE "$in_place" "${scripts[@]}" | grep -vE '^[^:]*:[0-9]+: *(#|echo )')"; then
  printf 'FAIL: .env is written in place; use bex_set_env from scripts/ops/lib/env-file.sh:\n%s\n' "$found" >&2; fails=$((fails + 1))
else echo "ok: every .env write goes through bex_set_env"; fi

[ "$fails" -eq 0 ] && echo "PASS: env-file.sh" || { echo "FAIL: $fails case(s)" >&2; exit 1; }
