#!/usr/bin/env bash
# Production credentials never ride on a command line (w3/m472).
#
# `curl -H "Authorization: Bearer $HCLOUD_TOKEN"` puts the token in curl's argv,
# which every local user can read with `ps` (and /proc/<pid>/cmdline, and
# process accounting) while the request runs. The w3/m302 worker saw
# HCLOUD_TOKEN, which controls the whole Hetzner project, that way.
# This gate fails when a tracked shell script, or a shell block of a tracked
# document, passes a production secret as an argument, and names each hit as
# file:line.
#
# What is a secret, in each file on its own:
#   * the names in scripts/production-secrets.txt, less those whose ending says
#     they are not secret (a client id, a public key, a bucket ...), and the
#     operator-held names below, which are never GitHub secrets, so that table
#     cannot list them.
#   * a value the script mints or reads: an S3 SecretAccessKey, an OpenBao
#     client_token, root_token or unseal key, a kubectl `create token`, a bearer
#     from bex_hydra_token_request, a private key under a node's
#     /etc/kubernetes/pki.
#   * whatever carries one of these on: a variable assigned from it (NAME= or
#     NAME+=), a `for` variable that walks it, a function's parameter that is
#     given it, and a file `create token` was redirected to, where $(cat ...)
#     reads it back.
#
# Where it may not go:
#   * a header, user or request body flag (-H/--header, -u/--user,
#     --proxy-user, --oauth2-bearer, -d/--data/--data-raw/--data-binary/
#     --data-urlencode, -F/--form/--form-string), in a curl call or an argument
#     array built for one.
#   * any argument of jq, psql, awk or env.
#   * any argument of a kubectl exec, run directly or through a function around
#     kubectl. kubectl also carries it in the request's URL.
#
# What passes, because it is not an argument: an expansion after a pipe or a
# redirection (`-d @- <<< "...$NAME"`), an assignment ahead of the command
# (PGPASSWORD="$password" psql ...), one in single quotes or escaped (\$NAME, the
# pod's own variable), and ${NAME:+text}, which is never the value. Lines
# continued with a backslash are read as one, and comment lines are skipped. So
# are two files: scripts/ops/lib/curl-auth.sh, the one sanctioned place that
# builds a header, and this one, which spells out the forms it refuses.
#
# Scope:
#   * a document (*.md) is read as its fenced blocks marked sh, bash, shell or
#     zsh, or not marked at all, because an operator runs them like a script's
#     lines. They count as one script, since a later step uses what an earlier
#     one set. A block marked as anything else (text, yaml ...) is not read, nor
#     is the board (.pm), which records commands that were run.
#   * .github/workflows are not scanned. They run on ephemeral GitHub-hosted
#     runners, one job per VM, where any process that can read argv already
#     runs as the job's user with the secret in its environment, so argv adds
#     no exposure. (Moving infra.yml's calls would also start a production
#     Terraform apply.)
#   * user and local-stack tokens (RENDER_API_KEY, CP_TOKEN, ...) are not
#     production-class names and stay out of scope (w3/m472 t003). BEX_API_TOKEN
#     is in scope: the verifiers that read it run against production.
#   * the check is lexical. It does not follow a function defined in another
#     file, a secret read from any other file, or a Python script, and it reads a
#     string, an array or a $( ) that goes on over a line end one line at a time.
#
# It also fails on any `--from-literal`, whatever its argument looks like, outside
# a ConfigMap: `kubectl create secret ... --from-literal=KEY=VALUE` puts the value
# in kubectl's argv, and every value of a Secret is a secret, whatever its name
# (the disk-snapshot age key went that way, 2026-12-22). Pass it as --from-file or
# --from-env-file (mode 600), or as secret_manifest ... | kubectl apply -f -
# (scripts/ops/lib/secret-install.sh). Only the flags of a `create configmap` or
# `create cm` command pass, and the two local-cluster harnesses,
# scripts/dev-env.sh and scripts/mock-cluster.sh, whose Secrets hold random
# development values.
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
self=scripts/secret-argv-validate.sh
# Live secrets that an operator or a production run holds, checked whether or not
# the table lists them.
operator_held=(
  HCLOUD_TOKEN CLOUDFLARE_API_TOKEN BEX_API_TOKEN
  BEX_STRIPE_SECRET_KEY BEX_STRIPE_WEBHOOK_SECRET
  BEX_CP_DB_URI BEX_CP_ADMIN_URI BEX_CP_TOKEN
  BAO_TOKEN WASABI_ROOT_SECRET_KEY BEX_REGISTRY_BUILDER_PASSWORD
  BEX_GITHUB_TOKEN BEX_WS_A_OWNER_CLIENT_SECRET
)
not_secret='_(CLIENT_ID|KEY_ID|ISSUER_ID|PUBLIC_KEY|KNOWN_HOSTS|BUCKET|ENDPOINT|REGION)$'
minted='SecretAccessKey|client_token|root_token|keys_base64|unseal_keys_b64|[[:space:]]create token |/etc/kubernetes/pki/[A-Za-z0-9_/-]+[.]key'
# The flag, quoted or not, with its argument after an = or as the next word, which
# may be on the next line.
literal="--from-literal(=|[\"']?([[:space:]]|\$))"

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
listed="$(awk -v not_secret="$not_secret" '{ sub(/#.*/, "") } NF && $1 !~ not_secret { print $1 }' <<< "$table")"
[ -n "$listed" ] || {
  echo "error: $list names no secret" >&2
  exit 2
}
names="$(printf '%s\n' "$listed" "${operator_held[@]}" | paste -sd'|' -)"
if [[ ! "$names" =~ ^[A-Za-z_][A-Za-z0-9_|]*$ ]]; then
  echo "error: $list holds a name that is not a shell variable name" >&2
  exit 2
fi

# The scanner reads each file whole and prints a hit as <sink>:<file>:<line>:<text>,
# with the sink "literal" for a --from-literal.
# It walks a line byte by byte with substr, and macOS's awk dies matching a piece
# that splits a UTF-8 character, so it runs under LC_ALL=C.
read -r -d '' scanner << 'AWK' || true
function ident(s, i,    j) {
  j = i
  while (j <= length(s) && substr(s, j, 1) ~ /^[A-Za-z0-9_]$/) j++
  return substr(s, i, j - i)
}
# shifts(t): how many positional parameters the `shift`s in t drop.
function shifts(t,    k, m) {
  k = 0
  while (match(t, /(^|[ \t;&{])shift([ \t]+[0-9]+)?([ \t;&]|$)/)) {
    m = substr(t, RSTART, RLENGTH); gsub(/[^0-9]/, "", m)
    k += (m == "") ? 1 : m; t = substr(t, RSTART + RLENGTH)
  }
  return k
}
# holds(s, i, id): whether $id, expanded at i of s, the text of line L, is a
# secret: a name, or a parameter of the function line L is in.
function holds(s, i, id,    k) {
  if (id in secret) return 1
  if (fn[L] == "" || id !~ /^(@|[1-9][0-9]*)$/) return 0
  k = dropped[L] + shifts(substr(s, 1, i))
  if (id != "@") return ((fn[L], id + k) in param)
  for (k++; k <= 20; k++) if ((fn[L], k) in param) return 1
  return 0
}
# scan(s, i, word): walk s from i to the end of the command (word=0) or of the
# word (word=1) there, past quotes, redirections and $( ) or ( ) nesting. Sets
# HIT to where it first expands a secret outside single quotes, or mints one in a
# $( ) (0 for nowhere), WORDS to its top-level words, and STOP to where it
# stopped.
function scan(s, i, word,    n, c, nc, st, sp, stk, at, id, w, j, h, ws) {
  n = length(s); st = "n"; sp = 0; HIT = 0; WORDS = ""; w = ""
  while (i <= n) {
    c = substr(s, i, 1)
    if (st == "s") { if (c == "\047") st = "n"; i++; continue }
    if (c == "\\") { i += 2; continue }
    if (st == "n" && sp == 0) {
      if (c ~ /[ \t]/) { WORDS = WORDS " " w; w = ""; if (word) break; i++; continue }
      if (c ~ /[<>]/ && !word) {
        # What a redirection names is not an argument; what follows it is.
        while (substr(s, i, 1) ~ /[<>& \t]/) i++
        h = HIT; ws = WORDS; scan(s, i, 1); HIT = h; WORDS = ws; i = (STOP > i) ? STOP : i + 1
        continue
      }
      if (c ~ /[|;&<>]/ || c == ")") break
      if (c == "#" && (i == 1 || substr(s, i - 1, 1) ~ /[ \t]/)) break
      w = w c
    }
    if (c == "\"") { st = (st == "d") ? "n" : "d"; i++; continue }
    if (c == "\047" && st == "n") { st = "s"; i++; continue }
    if (c == "(" && st == "n") { stk[++sp] = st; at[sp] = 0; i++; continue }
    if (c == ")" && st == "n" && sp > 0) { if (!HIT && at[sp] && mints(substr(s, at[sp], i - at[sp]))) HIT = at[sp]; st = stk[sp--]; i++; continue }
    if (c == "$") {
      nc = substr(s, i + 1, 1)
      if (nc == "(") { stk[++sp] = st; at[sp] = i; st = "n"; i += 2; continue }
      if (nc == "\047" && st == "n") { st = "s"; i += 2; continue }
      j = (nc == "{") ? i + 2 : i + 1
      id = (substr(s, j, 1) ~ /[@*]/) ? "@" : ident(s, j)
      if (nc ~ /[0-9]/) id = nc
      # ${NAME:+text} is the text, never the value.
      if (!HIT && id != "" && !(nc == "{" && substr(s, j + length(id)) ~ /^:?\+/) && holds(s, i, id)) HIT = i
    }
    i++
  }
  for (; sp > 0; sp--) if (!HIT && at[sp] && mints(substr(s, at[sp]))) HIT = at[sp]
  WORDS = WORDS " " w " "; STOP = i
}
# mints(t): whether t, a $( ... without its end, prints a secret the script mints
# or reads: one of `minted`, a bearer for a listed client secret, or a file a
# token was written to.
function mints(t) {
  if (t ~ minted) return 1
  if (match(t, /bex_hydra_token_request[ \t]+"?/) && (ident(t, RSTART + RLENGTH) in secret)) return 1
  return match(t, /^\$\([ \t]*(cat[ \t]|<)[ \t]*/) && (target(substr(t, RLENGTH + 1)) in held)
}
# target(t): the file name t starts with, without quotes and braces.
function target(t) {
  match(t, /^[^ \t;|&)]*/); t = substr(t, 1, RLENGTH); gsub(/["{}]/, "", t)
  return t
}
# podless(s): s with what stands in single quotes blanked: in a kubectl exec it is
# the pod's own command line.
function podless(s,    i, c, st, t) {
  st = "n"
  for (i = 1; i <= length(s); i++) {
    c = substr(s, i, 1)
    if (st == "s" && c != "\047") c = " "
    else if (c == "\047" && st != "d") st = (st == "s") ? "n" : "s"
    else if (c == "\"") st = (st == "d") ? "n" : "d"
    else if (c == "\\") c = c substr(s, ++i, 1)
    t = t c
  }
  return t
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
# execs(s): 1 when s runs a kubectl exec, directly or through a function around
# kubectl, with HIT set to the secret in its arguments, if any.
function execs(s,    nm, from, found) {
  for (nm in kube) {
    from = 1
    while (wordat(s, nm, from)) {
      from = POS + 1
      scan(s, POS, 0)
      if (index(WORDS, " exec ")) { found = 1; if (HIT) return 1 }
    }
  }
  HIT = 0
  return found
}
# unmapped(s): s with each `create configmap` or `create cm` command blanked: a
# ConfigMap's values are not secret.
function unmapped(s,    from, p, m) {
  from = 1
  while (wordat(s, "create", from)) {
    p = POS; from = p + 1; scan(s, p, 0)
    if (WORDS !~ /^ +create +(configmap|cm) /) continue
    m = substr(s, p, STOP - p); gsub(/./, " ", m)
    s = substr(s, 1, p - 1) m substr(s, STOP)
  }
  return s
}
# add(set, key): put key in set; the fixed point below runs until nothing is new.
function add(set, key) { if (!(key in set)) { set[key] = 1; grew = 1 } }
# report(sink, pos): print the physical line that index pos of line L is on.
function report(sink, pos,    k) {
  for (k = parts[L]; k > 1 && begin[L, k] > pos; k--) ;
  k = lineno[L, k]; print sink ":" file ":" k ":" raw[k]
}
# check(): one file, in raw[1..lines].
function check(    n, r, l, k, j, s, from, m, p, q, a, f, shut, calls) {
  split(names, listed, "|"); for (k in listed) secret[listed[k]] = 1
  # Join continued lines, keeping where each physical line begins.
  for (r = 1; r <= lines; r++) {
    l = raw[r]
    if (l ~ /^[ \t]*#/) continue
    n++; parts[n] = 1; begin[n, 1] = 1; lineno[n, 1] = r
    while (l ~ /\\$/ && r < lines) {
      l = substr(l, 1, length(l) - 1) " " raw[++r]
      parts[n]++; begin[n, parts[n]] = length(l) - length(raw[r]) + 1; lineno[n, parts[n]] = r
    }
    text[n] = l
  }
  # fn[k] is the function line k is in: a one-line f() { ...; }, or a body up to
  # the line that closes it at the indentation of its definition. dropped[k] is
  # how many parameters the body shifted away before that line.
  for (k = 1; k <= n; k++) {
    s = text[k]
    if (!match(s, /^[ \t]*(function[ \t]+)?[A-Za-z_][A-Za-z0-9_:-]*[ \t]*(\(\))?[ \t]*[{(]/)) continue
    f = substr(s, 1, RLENGTH); l = substr(s, RLENGTH + 1)
    if (f !~ /\(\)/ && f !~ /function/) continue
    shut = (f ~ /\{$/) ? "\\}" : "\\)"
    sub(/^[ \t]*(function[ \t]+)?/, "", f); sub(/[ \t]*(\(\))?[ \t]*[{(]$/, "", f)
    sub(/[^ \t].*/, "", s)
    defined[f] = 1; fn[k] = f
    if (l !~ (shut "[ \t;]*$") || l ~ /^[ \t]*$/)
      for (j = k + 1; j <= n && text[j] !~ ("^" s shut); j++) fn[j] = f
  }
  for (k = 1; k <= n; k++) {
    if (!(k in fn)) fn[k] = ""
    dropped[k] = (fn[k] != "" && k > 1 && fn[k - 1] == fn[k]) ? dropped[k - 1] + shifts(text[k - 1]) : 0
    if (index(text[k], "$")) for (f in defined) if (wordat(text[k], f, 1)) { calls++; callline[calls] = k; callee[calls] = f }
  }
  # Follow each secret through assignments, loops, files and calls.
  do {
    grew = 0
    for (L = 1; L <= n; L++) {
      s = text[L]; from = 1
      if (index(s, "=")) while (match(substr(s, from), /(^|[ \t;&|(!])[A-Za-z_][A-Za-z0-9_]*\+?=/)) {
        m = substr(s, from + RSTART - 1, RLENGTH); from += RSTART - 1 + RLENGTH
        sub(/^[ \t;&|(!]/, "", m); sub(/\+?=$/, "", m)
        if (!(m in secret)) { scan(s, from, 1); if (HIT) add(secret, m) }
      }
      if (match(s, /(^|[ \t;])for[ \t]+[A-Za-z_][A-Za-z0-9_]*[ \t]+in[ \t]/)) {
        m = substr(s, RSTART, RLENGTH); p = RSTART + RLENGTH
        sub(/^[ \t;]*for[ \t]+/, "", m); sub(/[ \t].*/, "", m)
        scan(s, p, 0); if (HIT) add(secret, m)
      }
      if (match(s, /[ \t]create token [^|;>]*>[ \t]*/)) add(held, target(substr(s, RSTART + RLENGTH)))
    }
    for (j = 1; j <= calls; j++) {
      L = callline[j]; f = callee[j]; s = text[L]; from = 1
      while (wordat(s, f, from)) {
        from = p = POS + length(f)
        for (a = 1; a <= 20; a++) {
          while (substr(s, p, 1) ~ /[ \t]/) p++
          if (substr(s, p, 1) ~ /^[|;&<>)#]?$/) break
          scan(s, p, 1); if (HIT) add(param, f SUBSEP a)
          p = (STOP > p) ? STOP : p + 1
        }
      }
    }
  } while (grew)
  # kube: kubectl, and each function that runs it.
  kube["kubectl"] = 1
  do {
    grew = 0
    for (L = 1; L <= n; L++) if (fn[L] != "" && !(fn[L] in kube)) for (f in kube) if (wordat(text[L], f, 1)) { add(kube, fn[L]); break }
  } while (grew)
  for (L = 1; L <= n; L++) {
    s = text[L]
    if (s ~ literal && file !~ /^scripts\/(dev-env|mock-cluster)[.]sh$/) {
      m = unmapped(s); from = 1
      while (match(substr(m, from), literal)) { q = from + RSTART - 1; from = q + RLENGTH; report("literal", q) }
    }
    if (!index(s, "$")) continue
    if (execs(s)) { if (HIT) report("exec", HIT); s = podless(s) }
    from = 1
    while (match(substr(s, from), /(^|[ \t(+"\047])(-[A-Za-z]*[HudF]|--header|--user|--proxy-user|--oauth2-bearer|--data|--data-raw|--data-binary|--data-urlencode|--form|--form-string)/)) {
      q = from + RSTART - 1; m = substr(s, q, 1); p = from += RSTART - 1 + RLENGTH
      # "-H" "value" is the flag and its argument, "--header=value" is one word.
      if (m ~ /["\047]/) { if (substr(s, p, 1) == m) p++; else { scan(s, q, 1); if (HIT) report("curl", HIT); continue } }
      if (substr(s, p, 1) == "=") p++
      else while (substr(s, p, 1) ~ /[ \t]/) p++
      if (substr(s, p, 1) ~ /^[|;&<>)]?$/) continue
      scan(s, p, 1); if (HIT) report("curl", HIT)
    }
    for (j in tool) {
      from = 1
      while (wordat(s, tool[j], from)) { from = POS + 1; scan(s, POS, 0); if (HIT) report(tool[j], HIT) }
    }
  }
}
# command(s): line s of a document when it stands in a shell block, else "", so
# that line numbers hold. fence is what opened the block s is in, shell whether
# that is a shell block: one marked so, or not marked.
function command(s,    t, mark) {
  t = s; sub(/^[ \t]+/, "", t)
  if (match(t, /^(```+|~~~+)/)) {
    mark = substr(t, 1, RLENGTH); t = substr(t, RLENGTH + 1); sub(/[ \t]+$/, "", t)
    if (fence == "") {
      # ```text``` on one line is code in a sentence, not a block.
      if (t !~ /`/) { fence = mark; shell = (t == "" || t ~ /^[ \t]*((ba|z)?sh|shell)([ \t{].*)?$/) }
      return ""
    }
    if (t == "" && index(mark, fence) == 1) { fence = ""; return "" }
  }
  return (fence != "" && shell) ? s : ""
}
function reset() {
  lines = 0; fence = ""
  split("", raw); split("", text); split("", parts); split("", begin); split("", lineno); split("", fn)
  split("", dropped); split("", defined); split("", callline); split("", callee); split("", secret)
  split("", held); split("", param); split("", kube)
}
BEGIN { split("jq psql awk gawk mawk env", tool, " ") }
FNR == 1 { check(); reset(); file = FILENAME }
{ raw[++lines] = (file ~ /[.]md$/) ? command($0) : $0 }
END { check() }
AWK

# The files worth reading: git searches them for one pattern a line several times
# faster than for one long alternation. A search that fails is an error, not a
# pass.
patterns="$(tr '|' '\n' <<< "$names"; printf '%s\n' "$minted" "$literal")"
status=0
found="$(git grep -IlE -f - ${rev:+"$rev"} -- '*.sh' '*.md' ':(exclude).pm' \
  ":(exclude)$helper" ":(exclude)$self" <<< "$patterns")" || status=$?
if [ "$status" -gt 1 ]; then
  echo "error: git grep failed (exit $status); is $PWD a git checkout?" >&2
  exit 2
fi
files=()
while IFS= read -r file; do
  [ -z "$file" ] || files+=("${file#"${rev:+$rev:}"}")
done <<< "$found"
hits=""
if [ "${#files[@]}" -gt 0 ]; then
  root=.
  if [ -n "$rev" ]; then
    root="$(mktemp -d)"
    trap 'rm -rf -- "$root"' EXIT
    git archive "$rev" -- "${files[@]}" | tar -x -C "$root" || {
      echo "error: cannot read $rev" >&2
      exit 2
    }
  fi
  hits="$(cd "$root" && LC_ALL=C awk -v names="$names" -v minted="$minted" -v literal="$literal" "$scanner" "${files[@]}")" || {
    echo "error: the scan failed" >&2
    exit 2
  }
fi

[ -n "$hits" ] || exit 0

literals="$(sed -n 's/^literal://p' <<< "$hits" | awk '!seen[$0]++')"
hits="$(sed '/^literal:/d' <<< "$hits")"
if [ -n "$literals" ]; then
  echo "FAIL: a Secret value is passed to kubectl as --from-literal, where ps shows it to every local user:" >&2
  printf '%s\n' "$literals" | cut -c1-200 | sed 's/^/  /' >&2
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
awk '{ sub(/^[a-z]+:/, "") } !seen[$0]++' <<< "$hits" | cut -c1-200 | sed 's/^/  /' >&2
printf '\nPass it on stdin or in the environment instead (w3/m472):\n' >&2
while IFS= read -r sink; do
  case "$sink" in
    curl) cat << 'EOF' ;;
curl, after `source scripts/ops/lib/curl-auth.sh`:
  bex_curl_bearer HCLOUD_TOKEN <curl args...>
  bex_curl_bao BAO_ROOT_TOKEN <curl args...>
  bex_hydra_token_request BEX_BOOTSTRAP_CLIENT_SECRET <client-id> <token-url>
  curl ... -d @- <<< "<a body that expands the name>"
EOF
    exec) cat << 'EOF' ;;
kubectl exec: hand it to the command on stdin, or send it to the service's API:
  kubectl exec -i <pod> -- sh -c 'read -r value; ...' <<< "$value"
EOF
    jq) cat << 'EOF' ;;
jq: read it as a line of input, or an exported variable as env.NAME:
  jq -Rn '{password: input}' <<< "$value"
EOF
    psql) cat << 'EOF' ;;
psql: PGPASSWORD="$password" psql ..., or for a URI in an exported variable:
  python3 scripts/ops/lib/psql_uri.py <VAR_NAME> <psql args...>
EOF
    env) cat << 'EOF' ;;
env: export it in a subshell that then runs the command:
  (export NAME="$value"; exec <command>)
EOF
    *) cat << 'EOF' ;;
awk: NAME="$value" awk '... ENVIRON["NAME"] ...'
EOF
  esac
done <<< "$(cut -d: -f1 <<< "$hits" | sort -u)" >&2
cat >&2 << EOF
A secret is a name in $list, an operator-held one in
$self, a value the script mints (a token, an S3 secret
key, an unseal key), and in the same file each variable, loop variable and function
parameter that is given one.
EOF
exit 1
