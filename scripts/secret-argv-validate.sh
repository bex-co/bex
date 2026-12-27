#!/usr/bin/env bash
# Production credentials never ride on a command line (w3/m472).
#
# `curl -H "Authorization: Bearer $HCLOUD_TOKEN"` puts the token in curl's argv,
# which every local user can read with `ps` (and /proc/<pid>/cmdline, and
# process accounting) while the request runs. The w3/m302 worker saw
# HCLOUD_TOKEN, which controls the whole Hetzner project, that way.
# scripts/ops/lib/curl-auth.sh hands it to curl on stdin instead:
# `bex_curl_bearer NAME <curl args>` for a bearer, and
# `bex_hydra_token_request NAME <client-id> <token-url>` for an OAuth2 client
# secret in a token request's body.
#
# This gate fails when a tracked shell script passes a production-class name
# as the argument of a header or user flag (-H/--header, -u/--user,
# --proxy-user, --oauth2-bearer) or of a request body flag (-d/--data,
# --data-raw, --data-binary, --data-urlencode, -F/--form, --form-string), in a
# curl call or an argument array built for one, and names each hit as
# file:line. The names are scripts/production-secrets.txt's, plus two that are
# checked whether or not they are listed: HCLOUD_TOKEN, and
# CLOUDFLARE_API_TOKEN, an operator-minted production token (bex.co DNS edit,
# scripts/ssh-dns-cloudflare.sh) that is never a GitHub secret, so the table
# can never list it.
#
# Scope:
#   * every tracked *.sh. Comment lines are skipped, and so is the helper,
#     the one sanctioned place that builds the header and the token request.
#   * a bearer minted from a listed client secret counts as listed: in each
#     file, a variable assigned from $(bex_hydra_token_request <listed name> ...
#     is checked like the name itself.
#   * a body read from stdin passes (`-d @- <<< "...$NAME"`): the whitespace
#     after `@-` ends the flag's argument before the expansion.
#   * .github/workflows are not scanned. They run on ephemeral GitHub-hosted
#     runners, one job per VM, where any process that can read argv already
#     runs as the job's user with the secret in its environment, so argv adds
#     no exposure. (Moving infra.yml's calls would also start a production
#     Terraform apply.)
#   * the check is lexical. A secret first copied into another variable
#     (auth="Authorization: Bearer $HCLOUD_TOKEN"; curl -H "$auth"), or passed
#     to a function by value, is not seen: call the helpers instead.
#   * user and local-stack tokens (RENDER_API_KEY, BEX_API_TOKEN, CP_TOKEN, ...)
#     are not production-class names and stay out of scope (w3/m472 t003).
#
# It also fails on any `--from-literal` outside a ConfigMap: `kubectl create
# secret ... --from-literal=KEY=VALUE` puts the value in kubectl's argv, and
# every value of a Secret is a secret, whatever its name (the disk-snapshot age
# key went that way, 2026-12-22). Pass it as --from-file or --from-env-file
# (mode 600), or as secret_manifest ... | kubectl apply -f -
# (scripts/ops/lib/secret-install.sh). A ConfigMap on the same line passes, and
# so do the two local-cluster harnesses, scripts/dev-env.sh and
# scripts/mock-cluster.sh, whose Secrets hold random development values.
#
# And it fails when a kubectl exec command line expands a secret: a
# production-class name, or a variable its file assigns from one
# (secret="${BEX_BOOTSTRAP_CLIENT_SECRET:-}"), passed to kubectl exec directly
# or through a function the file defines around kubectl. kubectl carries its
# arguments in its own argv and in the exec request's URL. Hand the value to
# the command on stdin (kubectl exec -i ... <<< "$value"), or send it to the
# service's API in a body curl reads on stdin. An expansion in single quotes or
# escaped (\$NAME) is the pod's own, and one after a pipe or redirection is
# not an argument: both pass. Lines continued with a backslash are read as one.
#
# Usage: bash scripts/secret-argv-validate.sh [<tree-ish>]
#   no argument  the working tree's tracked files (CI, local runs)
#   <tree-ish>   that commit's files; scripts/ship-gates.sh passes HEAD, so a
#                teammate's uncommitted edit never decides a push
# SECRET_ARGV_ROOT overrides the repository, so the self-test
# (scripts/secret-argv-validate.test.sh) can run against throwaway fixtures.
set -euo pipefail
cd "${SECRET_ARGV_ROOT:-$(dirname "$0")/..}"
rev="${1:-}"

list=scripts/production-secrets.txt
helper=scripts/ops/lib/curl-auth.sh
if [ -n "$rev" ]; then
  table="$(git show "$rev:$list")" || {
    echo "error: cannot read $list at $rev" >&2
    exit 2
  }
else
  table="$(cat "$list")" || {
    echo "error: cannot read $list" >&2
    exit 2
  }
fi
names="$( { sed 's/#.*//' <<< "$table" | awk 'NF { print $1 }'; echo HCLOUD_TOKEN; echo CLOUDFLARE_API_TOKEN; } | sort -u | paste -sd'|' -)"
if [[ ! "$names" =~ ^[A-Za-z_][A-Za-z0-9_|]*$ ]]; then
  echo "error: $list holds a name that is not a shell variable name" >&2
  exit 2
fi

flag='(-[A-Za-z]*[HudF]|--header|--user|--proxy-user|--oauth2-bearer|--data|--data-raw|--data-binary|--data-urlencode|--form|--form-string)'
# The flag's argument up to the expansion: unquoted characters and whole
# "quoted" words, then optionally a quote it is still inside.
arg="([^[:space:]'\"]|\"[^\"]*\")*(\"[^\"]*)?"
# argv_re <name|name...>: one of the flags with an argument that expands a name.
argv_re() { printf '%s' "(^|[[:space:](])$flag([[:space:]]+|=)?$arg\\\$\\{?($1)([^A-Za-z0-9_]|\$)"; }
# VAR="$(bex_hydra_token_request NAME ..." or VAR="$({ bex_hydra_token_request NAME ...",
# NAME listed; group 2 is VAR.
mint_re="(^|[^A-Za-z0-9_])([A-Za-z_][A-Za-z0-9_]*)=\"?\\\$\\([[:space:]]*(\\{[[:space:]]*)?bex_hydra_token_request[[:space:]]+\"?($names)([^A-Za-z0-9_]|\$)"

# grep_sh <ERE> <pathspec...>: the matching lines as file:line:text, without
# the tree-ish prefix git grep adds or comment lines. A git grep failure is an
# error (exit 2), not a pass.
grep_sh() {
  local pattern="$1" out status=0
  shift
  out="$(git grep -nIE -e "$pattern" ${rev:+"$rev"} -- "$@")" || status=$?
  case "$status" in
    0) ;;
    1) return 0 ;;
    *)
      echo "error: git grep failed (exit $status); is $PWD a git checkout?" >&2
      exit 2
      ;;
  esac
  awk -v p="${rev:+$rev:}" '
    p != "" && index($0, p) == 1 { $0 = substr($0, length(p) + 1) }
    { text = $0; sub(/^[^:]*:[0-9]+:/, "", text); if (text ~ /^[[:space:]]*#/) next; print }
  ' <<< "$out"
}

hits="$(grep_sh "$(argv_re "$names")" '*.sh' ":(exclude)$helper")"

# Bearers minted from a listed client secret, as file<TAB>VAR, then each file
# checked for its own minted names.
minted="$(grep_sh "$mint_re" '*.sh' ":(exclude)$helper" | while IFS= read -r hit; do
  text="${hit#*:}"
  text="${text#*:}"
  if [[ "$text" =~ $mint_re ]]; then
    printf '%s\t%s\n' "${hit%%:*}" "${BASH_REMATCH[2]}"
  fi
done)"
if [ -n "$minted" ]; then
  # The awk below tests `in` before it assigns v[$1]: mawk, Ubuntu's default
  # awk, creates the element on an assignment's left first, so the one-line
  # `v[$1] = ($1 in v) ? ...` yields "|token", whose empty alternative matches
  # every `$(`.
  while IFS=$'\t' read -r file vars; do
    hits+=$'\n'"$(grep_sh "$(argv_re "$vars")" ":(literal)$file")"
  done < <(awk -F '\t' '{ if ($1 in v) v[$1] = v[$1] "|" $2; else v[$1] = $2 } END { for (f in v) print f "\t" v[f] }' <<< "$minted")
fi
hits="$(awk 'NF && !seen[$0]++' <<< "$hits")"
# The flag with its argument, joined by = or a space; this file's own mentions have neither.
literal="$(grep_sh '--from-literal(=|[[:space:]]+["$A-Za-z0-9_])' '*.sh' \
  ':(exclude)scripts/dev-env.sh' ':(exclude)scripts/mock-cluster.sh' |
  awk '{ text = $0; sub(/^[^:]*:[0-9]+:/, "", text); if (text !~ /configmap/) print }')"

# kubectl exec: each file that names kubectl and an exec word is read whole,
# continued lines joined, and its secrets (the listed names and the variables
# it assigns from them) and its functions around kubectl are followed to a
# fixed point.
read -r -d '' exec_prog << 'AWK' || true
function ident(s, i,    j) {
  j = i
  while (j <= length(s) && substr(s, j, 1) ~ /^[A-Za-z0-9_]$/) j++
  return substr(s, i, j - i)
}
# scan(s, i, word): walk s from i to the end of the command (word=0) or of the
# word (word=1) there, past quotes and $( ) or ( ) nesting. Sets HIT to the
# first secret it expands outside single quotes ("" for none) and WORDS to its
# top-level words.
function scan(s, i, word,    n, c, nc, st, sp, stk, id, w) {
  n = length(s); st = "n"; sp = 0; HIT = ""; WORDS = ""; w = ""
  while (i <= n) {
    c = substr(s, i, 1)
    if (st == "s") { if (c == "\047") st = "n"; i++; continue }
    if (c == "\\") { i += 2; continue }
    if (st == "n" && sp == 0) {
      if (c ~ /[ \t]/) { WORDS = WORDS " " w; w = ""; if (word) break; i++; continue }
      if (c ~ /[|;&<>]/ || c == ")") break
      if (c == "#" && (i == 1 || substr(s, i - 1, 1) ~ /[ \t]/)) break
      w = w c
    }
    if (c == "\"") { st = (st == "d") ? "n" : "d"; i++; continue }
    if (c == "\047" && st == "n") { st = "s"; i++; continue }
    if (c == "(" && st == "n") { stk[++sp] = st; i++; continue }
    if (c == ")" && st == "n" && sp > 0) { st = stk[sp--]; i++; continue }
    if (c == "$") {
      nc = substr(s, i + 1, 1)
      if (nc == "(") { stk[++sp] = st; st = "n"; i += 2; continue }
      if (nc == "\047" && st == "n") { st = "s"; i += 2; continue }
      id = (nc == "{") ? ident(s, i + 2) : ident(s, i + 1)
      if (HIT == "" && (id in secret)) HIT = id
    }
    i++
  }
  WORDS = WORDS " " w " "
}
# wordat(s, name, from): 1, with POS set, when name stands as a word at or
# after index from; 0 when it does not.
function wordat(s, name, from,    t, k, b, a) {
  t = substr(s, from)
  while ((k = index(t, name)) > 0) {
    b = (from + k - 2 >= 1) ? substr(s, from + k - 2, 1) : ""
    a = substr(s, from + k - 1 + length(name), 1)
    if (b !~ /[A-Za-z0-9_.\/-]/ && (a == "" || a ~ /[ \t]/)) { POS = from + k - 1; return 1 }
    from += k; t = substr(s, from)
  }
  return 0
}
# kexec(s, mode): 1 when s runs kubectl, or a function around it, at all
# (mode 0), with an exec word (1), or with an exec word and a secret in its
# arguments (2).
function kexec(s, mode,    nm, from) {
  for (nm in kube) {
    from = 1
    while (wordat(s, nm, from)) {
      scan(s, POS, 0)
      if (mode == 0 || ((kube[nm] == 2 || index(WORDS, " exec ")) && (mode == 1 || HIT != ""))) return 1
      from = POS + 1
    }
  }
  return 0
}
{ raw[NR] = $0 }
END {
  n = 0
  for (r = 1; r <= NR; r++) {
    l = raw[r]
    if (l ~ /^[ \t]*#/) continue
    start = r
    while (l ~ /\\$/ && r < NR) l = substr(l, 1, length(l) - 1) " " raw[++r]
    n++; text[n] = l; at[n] = start
  }
  split(names, listed, "|"); for (k in listed) secret[listed[k]] = 1
  do {
    grew = 0
    for (k = 1; k <= n; k++) {
      s = text[k]; from = 1
      while (match(substr(s, from), /(^|[ \t;&|(!])[A-Za-z_][A-Za-z0-9_]*\+?=/)) {
        m = substr(s, from + RSTART - 1, RLENGTH); eq = from + RSTART - 1 + RLENGTH
        sub(/^[ \t;&|(!]/, "", m); sub(/\+?=$/, "", m)
        scan(s, eq, 1)
        if (HIT != "" && !(m in secret)) { secret[m] = 1; grew = 1 }
        from = eq
      }
    }
  } while (grew)
  # Functions: a one-line f() { ...; }, or a body up to the line that closes
  # it at the indentation of its definition.
  for (k = 1; k <= n; k++) {
    s = text[k]
    if (!match(s, /^[ \t]*(function[ \t]+)?[A-Za-z_][A-Za-z0-9_:-]*[ \t]*(\(\))?[ \t]*\{/)) continue
    hd = substr(s, 1, RLENGTH); ind = s; sub(/[^ \t].*/, "", ind)
    if (hd !~ /\(\)/ && hd !~ /function/) continue
    fn = hd; sub(/^[ \t]*(function[ \t]+)?/, "", fn); sub(/[ \t]*(\(\))?[ \t]*\{$/, "", fn)
    body = substr(s, RLENGTH + 1)
    if (body !~ /\}[ \t;]*$/ || body ~ /^[ \t]*$/)
      for (j = k + 1; j <= n && text[j] !~ ("^" ind "\\}"); j++) body = body "; " text[j]
    fbody[fn] = body
  }
  # kube[name]: 1 runs kubectl, 2 runs kubectl exec. `in` before reading
  # kube[fn]: reading an element creates it, in every awk.
  kube["kubectl"] = 1
  do {
    grew = 0
    for (fn in fbody) {
      if ((fn in kube) && kube[fn] == 2) continue
      if (kexec(fbody[fn], 1)) { kube[fn] = 2; grew = 1 }
      else if (!(fn in kube) && kexec(fbody[fn], 0)) { kube[fn] = 1; grew = 1 }
    }
  } while (grew)
  for (k = 1; k <= n; k++) if (kexec(text[k], 2)) print file ":" at[k] ":" raw[at[k]]
}
AWK
exec_status=0
exec_files="$(git grep -lIE --all-match -e 'kubectl' -e '[[:space:]]exec([[:space:]]|$)' ${rev:+"$rev"} -- '*.sh')" || exec_status=$?
if [ "$exec_status" -gt 1 ]; then
  echo "error: git grep failed (exit $exec_status); is $PWD a git checkout?" >&2
  exit 2
fi
exec_hits=""
while IFS= read -r file; do
  [ -n "$file" ] || continue
  if [ -n "$rev" ]; then
    file="${file#"$rev:"}"
    content="$(git show "$rev:$file")"
  else
    content="$(cat -- "$file")"
  fi
  # Bytes, not characters: the program walks a line with substr, and macOS's awk
  # dies matching a piece that splits a UTF-8 character.
  exec_hits+="$(LC_ALL=C awk -v names="$names" -v file="$file" "$exec_prog" <<< "$content")"$'\n'
done <<< "$exec_files"
exec_hits="$(awk 'NF' <<< "$exec_hits")"

[ -n "$hits" ] || [ -n "$literal" ] || [ -n "$exec_hits" ] || exit 0

if [ -n "$exec_hits" ]; then
  echo "FAIL: a secret is expanded into a kubectl exec command line, where ps shows it to every local user:" >&2
  printf '%s\n' "$exec_hits" | cut -c1-200 | sed 's/^/  /' >&2
  cat >&2 << 'EOF'

Hand it to the command on stdin instead:
  kubectl exec -i <pod> -- sh -c 'read -r value; ...' <<< "$value"
or send it to the service's API in a body curl reads on stdin (-d @-).
The secrets checked are scripts/production-secrets.txt's names, HCLOUD_TOKEN,
CLOUDFLARE_API_TOKEN, and in each file a variable assigned from one of them.
EOF
  [ -n "$hits" ] || [ -n "$literal" ] || exit 1
  echo >&2
fi

if [ -n "$literal" ]; then
  echo "FAIL: a Secret value is passed to kubectl as --from-literal, where ps shows it to every local user:" >&2
  printf '%s\n' "$literal" | cut -c1-200 | sed 's/^/  /' >&2
  cat >&2 << 'EOF'

Pass it as a file instead: --from-file=KEY=<a file in a 0700 directory>, or
--from-env-file=<a mode-600 file>, or build the manifest with
  source scripts/ops/lib/secret-install.sh
  secret_manifest <namespace> <name> Opaque KEY "$value" | kubectl apply -f -
EOF
  [ -n "$hits" ] || exit 1
  echo >&2
fi

echo "FAIL: a production credential is passed on a command line, where ps shows it to every local user:" >&2
printf '%s\n' "$hits" | cut -c1-200 | sed 's/^/  /' >&2
cat >&2 << 'EOF'

Pass it to curl on stdin instead (w3/m472):
  source scripts/ops/lib/curl-auth.sh
  bex_curl_bearer HCLOUD_TOKEN <curl args...>
  bex_hydra_token_request BEX_BOOTSTRAP_CLIENT_SECRET <client-id> <token-url>
  curl ... -d @- <<< "<a body that expands the name>"
The names checked are scripts/production-secrets.txt's, plus HCLOUD_TOKEN and
CLOUDFLARE_API_TOKEN, and in each file a variable assigned from
$(bex_hydra_token_request <listed name> ...).
EOF
exit 1
