#!/usr/bin/env bash
# Sign the QA user in and hand the Playwright MCP browser a live session —
# without QA_PASSWORD ever passing through the agent's context.
#
#   bash scripts/qa-login.sh [OUT]           write a storage-state file
#   bash scripts/qa-login.sh --serve         serve the state once over loopback
#   bash scripts/qa-login.sh --logout PATH   revoke the Kratos session in PATH,
#                                           after naming on stderr the qa-
#                                           fixtures over 2 hours old, then the
#                                           session files over a day old
#   bash scripts/qa-login.sh --login-challenge CHALLENGE [--cookie-jar PATH] [OUT]
#                                           finish a CLI device OAuth login
#   bash scripts/qa-login.sh --device-url URL [OUT]
#                                           approve a CLI device login with no
#                                           browser: URL is the one `bex login`
#                                           prints while it waits
#   bash scripts/qa-login.sh --type-field email|password
#                                           type that credential into the focused
#                                           field of the booted iOS simulator, or
#                                           of the Android emulator that
#                                           QA_ANDROID_SERIAL names
#   bash scripts/qa-login.sh --logout-iphone SINCE
#   bash scripts/qa-login.sh --logout-android SINCE
#                                           revoke the one iPhone or iPad, or the
#                                           one Android, session started within 2
#                                           minutes of SINCE
#
# The mobile app signs in through a system browser whose Kratos cookie no
# script can read, and the app's own logout ends only its OAuth grant. SINCE is
# the UTC time (2026-12-21T09:30:00Z) noted just before that password was
# submitted. Anything but exactly one match is refused, since the account may
# hold sessions of other runs or of a real phone.
#
# CHALLENGE is Hydra's login_challenge exactly as the redirect carries it,
# percent-encoded in the Location query (a base64url value whose "=" padding is
# "%3D"), or already decoded: the script percent-decodes it before encoding it
# into the Kratos request, so pasting the raw value no longer double-encodes it
# (Kratos answered that with 400). It decodes until the value stops changing,
# and a Hydra challenge never contains "%" once decoded, so a second pass is a
# no-op. Never pass it through any other decoding that maps "+" to a space.
#
# --login-challenge approves on the consent page the login ends at, for the
# CLI's own client only.
#
# --device-url signs the QA user in, pairs the code as the dashboard's device
# page does by itself (a same-origin POST of user_code and device_challenge),
# follows Hydra to the login challenge it then issues, and completes that
# challenge and consent as --login-challenge does, on the session it just made.
# Start `bex login` first (with its own HOME, so the user's config is
# untouched), keep it waiting, and pass the URL it prints; it saves its token
# once this prints. Never print the URL or its code.
#
# Reads QA_EMAIL/QA_PASSWORD from the environment, .env, or muse.env (only those
# two names, and a file that other users can read is refused), completes the
# Kratos password login against $KRATOS_PUB, and writes OUT: a Playwright
# storage-state file (cookies only, mode 600) that /qa-find-bugs restores with
# the browser_set_storage_state MCP tool. Credentials go to curl by file, never
# in argv (ps leaks argv), and stdout is exactly two lines — "ok <path-or-url>"
# then "logout <jar>" — so no secret is ever printed. Consumed by
# .claude/skills/qa-find-bugs/SKILL.md.
#
# Every successful login also writes this run's own 0600 Netscape cookie jar at
# .playwright-mcp/qa-session-<run>.jar (gitignored), printed on the logout line,
# so the hunt can revoke the session later without putting cookies in the agent
# transcript. Per-run paths keep concurrent hunts in one checkout from
# overwriting or revoking each other's sessions (w4/343), which is also why
# --logout takes the handle explicitly instead of guessing a shared default. The
# session must outlive this script (the browser uses it for the whole hunt), so
# revocation is NOT in the EXIT trap — callers must run --logout when the hunt
# ends (Phase 8).
#
# OUT defaults to .playwright-mcp/qa-storage-state-<run>.json. Delete OUT and
# the jar after --logout: they carried a live session cookie.
# --cookie-jar seeds a private copy of a jar or storage state. KRATOS_PUB, DASH,
# and OAUTH_PUB configure the only origins allowed during OAuth continuation.
set -euo pipefail
cd "$(dirname "$0")/.."

# Production's Kratos as the dashboard's browser reaches it: on the dashboard's
# own host, where its session cookie is host-only.
KRATOS_PUB="${KRATOS_PUB:-https://dashboard.bex.co/kratos}"
DASH="${DASH:-https://dashboard.bex.co}"
OAUTH_PUB="${OAUTH_PUB:-https://oauth.bex.co}"
# Read by --logout only. Another Kratos means another API: none unless named.
if [ "$KRATOS_PUB" = https://dashboard.bex.co/kratos ]; then API_PUB="${API_PUB:-https://api.bex.co}"; fi
# Kratos's session cookie: production's host-only name, or Kratos's default,
# which a local Kratos on its own plain-http port keeps
# (deploy/gitops/base/values/kratos.values.yaml, session.cookie).
SESSION_COOKIES="__Host-ory_kratos_session ory_kratos_session"
API_PUB="${API_PUB:-}"
RUN_ID="$(python3 -c 'import secrets; print(secrets.token_hex(6))')"
DEFAULT_OUT=".playwright-mcp/qa-storage-state-$RUN_ID.json"
RUN_JAR=".playwright-mcp/qa-session-$RUN_ID.jar"

qa_curl() {
  curl --connect-timeout 10 --max-time 30 "$@"
}

MODE=login
SERVE=0
OUT=""
LOGOUT_PATH=""
LOGIN_CHALLENGE=""
DEVICE_URL=""
SEED_JAR=""
TYPE_FIELD=""
SINCE=""

while [ $# -gt 0 ]; do
  case "$1" in
    --cookie-jar)
      if [ -n "$SEED_JAR" ] || [ $# -lt 2 ] || [ -z "$2" ] || [[ "$2" == --* ]]; then
        echo "error: --cookie-jar requires one session-file path" >&2
        exit 2
      fi
      SEED_JAR="$2"
      shift 2
      ;;
    --login-challenge)
      if [ -n "$LOGIN_CHALLENGE" ] || [ $# -lt 2 ] || [ -z "$2" ] || [[ "$2" == --* ]]; then
        echo "error: --login-challenge requires one nonempty challenge" >&2
        exit 2
      fi
      LOGIN_CHALLENGE="$2"
      shift 2
      ;;
    --device-url)
      if [ -n "$DEVICE_URL" ] || [ $# -lt 2 ] || [ -z "$2" ] || [[ "$2" == --* ]]; then
        echo "error: --device-url requires one verification URL" >&2
        exit 2
      fi
      DEVICE_URL="$2"
      shift 2
      ;;
    --logout)
      MODE=logout
      shift
      if [ $# -gt 0 ] && [[ "$1" != --* ]]; then
        LOGOUT_PATH="$1"
        shift
      fi
      ;;
    --type-field)
      if [ "${2:-}" != email ] && [ "${2:-}" != password ]; then
        echo "error: --type-field takes email or password" >&2
        exit 2
      fi
      MODE=type-field
      TYPE_FIELD="$2"
      shift 2
      ;;
    --logout-iphone | --logout-android)
      if ! [[ "${2:-}" =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$ ]]; then
        echo "error: $1 takes a UTC time such as 2026-12-21T09:30:00Z" >&2
        exit 2
      fi
      MODE="${1#--}"
      SINCE="$2"
      shift 2
      ;;
    --serve)
      SERVE=1
      shift
      ;;
    -h | --help)
      sed -n '2,/^set -euo pipefail/{ /^set -euo pipefail/d; s/^# \{0,1\}//; p; }' "$0"
      exit 0
      ;;
    -*)
      echo "error: unknown flag $1 (try --help)" >&2
      exit 2
      ;;
    *)
      if [ -n "$OUT" ]; then
        echo "error: unexpected argument $1" >&2
        exit 2
      fi
      OUT="$1"
      shift
      ;;
  esac
done

OUT="${OUT:-$DEFAULT_OUT}"
if [ "$MODE" = logout ] && { [ -n "$LOGIN_CHALLENGE" ] || [ -n "$SEED_JAR" ]; }; then
  echo "error: --login-challenge/--cookie-jar cannot be used with --logout" >&2
  exit 2
fi

if [ -n "$DEVICE_URL" ]; then
  if [ "$MODE" != login ] || [ -n "$LOGIN_CHALLENGE" ] || [ -n "$SEED_JAR" ] || [ "$SERVE" = 1 ]; then
    echo "error: --device-url cannot be used with --login-challenge, --cookie-jar, --serve or a logout" >&2
    exit 2
  fi
  # Only Hydra's own verification page, refused before any request.
  if ! python3 -c '
import sys
from urllib.parse import parse_qs, urlsplit
url, oauth = (urlsplit(v) for v in sys.argv[1:])
ok = (url.scheme, url.netloc) == (oauth.scheme, oauth.netloc) and url.scheme == "https" and \
    url.path == oauth.path.rstrip("/") + "/oauth2/device/verify" and \
    url.username is None and url.password is None and not url.fragment and \
    list(parse_qs(url.query, keep_blank_values=True)) == ["user_code"]
sys.exit(0 if ok else 1)
' "$DEVICE_URL" "$OAUTH_PUB"; then
    echo "error: --device-url must be $OAUTH_PUB/oauth2/device/verify?user_code=…, as bex login prints it" >&2
    exit 2
  fi
fi

# The bootstrap URL encodes the challenge once, so it must start decoded (see
# the header). Decode until stable, bounded, so a decoded value is unchanged.
if [ -n "$LOGIN_CHALLENGE" ]; then
  LOGIN_CHALLENGE="$(python3 -c '
import sys
from urllib.parse import unquote
value = sys.argv[1]
for _ in range(3):
    decoded = unquote(value)
    if decoded == value:
        break
    value = decoded
sys.stdout.write(value)
' "$LOGIN_CHALLENGE")"
fi

# Precedence: environment, then .env, then muse.env (both gitignored by *.env).
# Each value is read in a subshell, so nothing else in those files reaches this
# script's children.
load_qa_env() {
  local f name value missing=()
  for name in QA_EMAIL QA_PASSWORD; do
    [ -n "${!name:-}" ] || missing+=("$name")
  done
  for f in ./.env ./muse.env; do
    [ -n "${QA_EMAIL:-}" ] && [ -n "${QA_PASSWORD:-}" ] && break
    [ -f "$f" ] || continue
    . scripts/ops/lib/env-file.sh
    for name in "${missing[@]}"; do
      value="$(bex_load_env "$f" >/dev/null && printf '%s' "${!name:-}")" || {
        echo "error: could not load $f" >&2
        exit 1
      }
      [ -z "$value" ] || printf -v "$name" '%s' "$value"
    done
  done
  [ -n "${QA_EMAIL:-}" ] && [ -n "${QA_PASSWORD:-}" ] || {
    echo "error: QA_EMAIL/QA_PASSWORD are unset or empty — fill them in .env or muse.env (names live in .env.example)" >&2
    exit 2
  }
  export QA_EMAIL QA_PASSWORD
}

# Playwright storage-state JSON -> Netscape cookie jar (curl -c/-b format).
state_to_jar() {
  python3 -c '
import json, sys
state = json.load(open(sys.argv[1]))
cookies = state.get("cookies") or []
out = open(sys.argv[2], "w")
out.write("# Netscape HTTP Cookie File\n")
for c in cookies:
    domain = c.get("domain") or ""
    flag = "TRUE" if domain.startswith(".") else "FALSE"
    path = c.get("path") or "/"
    secure = "TRUE" if c.get("secure") else "FALSE"
    expires = c.get("expires", -1)
    try:
        expires_i = int(expires)
    except (TypeError, ValueError):
        expires_i = 0
    if expires_i < 0:
        expires_i = 0
    name = c.get("name") or ""
    value = c.get("value") or ""
    if c.get("httpOnly"):
        out.write("#HttpOnly_")
    out.write("\t".join([domain, flag, path, secure, str(expires_i), name, value]) + "\n")
' "$1" "$2"
}

# Name the session files that runs left here over a day ago: a run that stopped
# early never revoked its session, and each file may still sign in as the QA
# user. They are not this run's, so nothing here revokes or deletes them.
name_old_sessions() {
  local old
  [ -d .playwright-mcp ] || return 0
  old="$(find .playwright-mcp -maxdepth 1 -type f -mmin +1440 \
    \( -name 'qa-session-*.jar' -o -name 'qa-storage-state-*.json' \) 2>/dev/null | sort)"
  [ -n "$old" ] || return 0
  {
    echo "session files over a day old, which may still sign in. If no run uses one, end its session with --logout and then delete it:"
    while IFS= read -r file; do echo "  bash scripts/qa-login.sh --logout $file && rm -f $file"; done <<<"$old"
  } >&2
}

# Resolve PATH to a Netscape jar in $2. Accepts Playwright storage-state JSON
# or an existing Netscape jar.
resolve_jar() {
  local src="$1" dest="$2"
  if [ ! -f "$src" ]; then
    echo "error: no session file at $src — pass a storage-state JSON or cookie jar" >&2
    exit 1
  fi
  if python3 -c 'import json,sys; json.load(open(sys.argv[1])); sys.exit(0)' "$src" 2>/dev/null; then
    state_to_jar "$src" "$dest"
  else
    cp "$src" "$dest"
  fi
}

# Revoke the Kratos session carried by a Netscape jar via the browser logout
# flow (same shape dashboard/src/common/lib/ory/logout.ts uses).
logout_jar() {
  local jar="$1"
  local tmp_logout
  tmp_logout="$(mktemp -d)"
  # shellcheck disable=SC2064
  trap "rm -rf '$tmp_logout'" RETURN

  local code
  code="$(qa_curl -sS -o /dev/null -w '%{http_code}' -b "$jar" "$KRATOS_PUB/sessions/whoami" || true)"
  if [ "$code" = "401" ] || [ "$code" = "403" ]; then
    echo "ok already-signed-out"
    return 0
  fi
  if [ "$code" != "200" ]; then
    echo "error: whoami returned HTTP $code — cannot logout" >&2
    return 1
  fi

  qa_curl -fsS -c "$jar" -b "$jar" -H 'Accept: application/json' \
    "$KRATOS_PUB/self-service/logout/browser?return_to=$DASH/" >"$tmp_logout/flow.json" || {
    echo "error: no logout flow from $KRATOS_PUB" >&2
    return 1
  }
  local logout_url
  logout_url="$(python3 -c "
import json, sys
f = json.load(open(sys.argv[1]))
url = f.get('logout_url') or ''
if not url:
    token = f.get('logout_token') or ''
    if not token:
        sys.exit('error: logout flow missing logout_url/logout_token')
    url = sys.argv[2].rstrip('/') + '/self-service/logout?token=' + token
print(url)
" "$tmp_logout/flow.json" "$KRATOS_PUB")" || return 1

  # Kratos may 303 to return_to (dashboard); follow redirects, ignore body.
  # Ground truth is whoami afterwards (see endBrowserSession).
  qa_curl -sS -o /dev/null -c "$jar" -b "$jar" -L "$logout_url" || true

  code="$(qa_curl -sS -o /dev/null -w '%{http_code}' -b "$jar" "$KRATOS_PUB/sessions/whoami" || true)"
  if [ "$code" = "401" ] || [ "$code" = "403" ]; then
    echo "ok logged-out"
    return 0
  fi
  echo "error: logout completed but whoami still returns HTTP $code" >&2
  return 1
}

if [ "$MODE" = logout ]; then
  if [ -z "$LOGOUT_PATH" ]; then
    echo "error: --logout requires the path your login printed on its logout line" >&2
    exit 2
  fi
  tmp="$(mktemp -d)"
  trap 'rm -rf "$tmp"' EXIT
  resolve_jar "$LOGOUT_PATH" "$tmp/jar"
  chmod 600 "$tmp/jar"
  # While the session still works, name the fixtures runs left behind. It never
  # stops the logout: a session left alive is the worse leftover.
  if [ -n "$API_PUB" ]; then
    python3 -I scripts/qa-mcp.py --url "$API_PUB/mcp" --timeout 15 stale-fixtures --jar "$tmp/jar" >&2 || true
  fi
  logout_jar "$tmp/jar"
  name_old_sessions
  exit 0
fi

load_qa_env

if [ "$MODE" = type-field ]; then
  # The mobile hunt signs in through the app's own browser sheet. The value
  # crosses in the environment, never in argv, and is never printed.
  variable=QA_EMAIL
  [ "$TYPE_FIELD" = email ] || variable=QA_PASSWORD
  exec python3 scripts/qa-mobile.py type --clear --env "$variable"
fi

tmp="$(mktemp -d)"
jar="$tmp/jar"
seeded_session=0

has_session_cookie() {
  python3 -c '
import sys
names = sys.argv[2].split()
try:
    for line in open(sys.argv[1]):
        parts = line.rstrip("\n").split("\t")
        if len(parts) == 7 and parts[5] in names and parts[6]:
            sys.exit(0)
except OSError:
    pass
sys.exit(1)
' "$1" "$SESSION_COOKIES"
}

cleanup_login() {
  local status=$?
  trap - EXIT
  # A failed challenge may already have created a session. Revoke that session
  # before discarding its only logout handle, while leaving seeded sessions alone.
  if [ "$status" -ne 0 ] && { [ -n "$LOGIN_CHALLENGE" ] || [ -n "$DEVICE_URL" ]; } && [ "$seeded_session" = 0 ] && has_session_cookie "$jar"; then
    if logout_jar "$jar" >"$tmp/cleanup-result" 2>/dev/null; then
      echo "error: revoked the temporary QA session after failed OAuth completion" >&2
    else
      echo "error: could not revoke the temporary QA session after failed OAuth completion" >&2
    fi
  fi
  rm -rf "$tmp"
  exit "$status"
}
trap cleanup_login EXIT
if [ -n "$SEED_JAR" ]; then
  # Keep Hydra's authorization CSRF cookie across the device flow. Work on a
  # private copy so a failed challenge does not alter the caller's session.
  resolve_jar "$SEED_JAR" "$jar"
  if has_session_cookie "$jar"; then
    seeded_session=1
  fi
fi

# Passwords are only ever submitted to Kratos. Provider continuations are GETs
# on these three configured origins; never use curl -L on the password POST
# (a 307/308 would resend its body to the redirect target).
login_url() {
  python3 -c '
import sys
from urllib.parse import urljoin, urlsplit
candidate, base, kind, *trusted = sys.argv[1:]
url = urljoin(base, candidate)
def origin(value):
    p = urlsplit(value)
    if (p.scheme not in ("https", "http") or not p.hostname or
            p.username is not None or p.password is not None or
            any(c.isspace() or ord(c) < 32 for c in value)):
        raise ValueError()
    return p.scheme, p.hostname.lower(), p.port or (443 if p.scheme == "https" else 80)
try:
    allowed = [base] if kind == "action" else trusted
    if origin(url) not in [origin(u) for u in allowed]:
        raise ValueError()
except (ValueError, TypeError):
    sys.exit("error: refusing an untrusted login " + kind + " URL")
print(url)
' "$1" "$2" "$3" "$KRATOS_PUB" "$DASH" "$OAUTH_PUB"
}

# Read either a normal HTTP redirect or Kratos's JSON browser-navigation
# response. URLs and response bodies stay private, including on refusal.
login_redirect() {
  python3 -c '
import json, sys
from email.parser import Parser
headers = open(sys.argv[1]).read().replace("\r\n", "\n")
for block in reversed(headers.strip().split("\n\n")):
    if block.startswith("HTTP/"):
        location = Parser().parsestr(block.partition("\n")[2]).get("Location")
        if location and sys.argv[3] in ("301", "302", "303", "307", "308"):
            print(location)
            sys.exit(0)
        break
try:
    body = json.load(open(sys.argv[2]))
except (ValueError, OSError):
    body = None
if isinstance(body, dict) and sys.argv[3] in ("200", "201", "422"):
    target = body.get("redirect_browser_to")
    if not target:
        target = next((c.get("redirect_browser_to") for c in body.get("continue_with", [])
                       if isinstance(c, dict) and c.get("action") == "redirect_browser_to"), None)
    if isinstance(target, str):
        print(target)
' "$1" "$2" "$3"
}

describe_login_endpoint() {
  python3 -c '
import sys
from urllib.parse import parse_qsl, urlsplit
p = urlsplit(sys.argv[1])
origins = {urlsplit(value).netloc: label for value, label in zip(sys.argv[2:], ("Kratos", "dashboard", "OAuth"))}
paths = {"/auth/device/success", "/auth/device", "/auth/consent", "/auth/login",
         "/oauth2/device/verify", "/oauth2/auth", "/self-service/login/browser", "/self-service/login"}
names = {"login_challenge", "login_verifier", "consent_challenge", "consent_verifier",
         "device_challenge", "device_error", "user_code", "flow", "error", "error_description",
         "state", "code", "scope", "client_id", "redirect_uri", "response_type", "return_to"}
keys = sorted({key if key in names else "other" for key, _ in parse_qsl(p.query, keep_blank_values=True)})
print("endpoint " + origins.get(p.netloc, "unexpected origin") + " " +
      (p.path if p.path in paths else "unexpected path") + "; query keys: " + (", ".join(keys) or "none"))
' "$1" "$KRATOS_PUB" "$DASH" "$OAUTH_PUB"
}

# approve_consent PAGE URL: PAGE is the CLI's consent page at URL. Post its form
# as its Approve button does, leaving the answer in $tmp/continue-*, and print
# its HTTP status. Fails, sending nothing, for any other page.
approve_consent() {
  python3 -c '
import html, re, sys
from urllib.parse import urlencode, urlsplit
page, url, dash, client, form = sys.argv[1:]
actual, base = urlsplit(url), urlsplit(dash)
if ((actual.scheme, actual.netloc) != (base.scheme, base.netloc)
        or actual.path != base.path.rstrip("/") + "/auth/consent"):
    sys.exit(1)
body = open(page).read()
fields = {}
for tag in re.findall(r"<input\b[^>]*>", body):
    pair = dict(re.findall(r"\b(name|value)=\"([^\"]*)\"", tag))
    fields[pair.get("name")] = html.unescape(pair.get("value", ""))
fields = {k: fields.get(k) for k in ("consent_challenge", "csrf_token")}
if client not in body or not all(fields.values()):
    sys.exit(1)
open(form, "w").write(urlencode({**fields, "decision": "approve"}))
' "$1" "$2" "$DASH" 429024F5E608930E2A65EF92591A25CC "$tmp/consent-form" || return 1
  qa_curl -sS -o "$tmp/continue-body" -D "$tmp/continue-headers" -w '%{http_code}' -c "$jar" -b "$jar" \
    -H "Origin: $DASH" -H 'Content-Type: application/x-www-form-urlencoded' \
    --data-binary "@$tmp/consent-form" "$DASH/auth/consent"
}

complete_device_login() {
  local current="$1" code="$2" headers="$3" body="$4" target approved=0 answer
  for _ in $(seq 1 20); do
    target="$(login_redirect "$headers" "$body" "$code")"
    if [ -z "$target" ]; then
      # The one click a CLI login asks for (docs/ADR012-auth.md §8a).
      if [ "$approved" = 0 ] && [[ "$code" == 2?? ]] && answer="$(approve_consent "$body" "$current")"; then
        approved=1
        code="$answer"
        headers="$tmp/continue-headers"
        body="$tmp/continue-body"
        continue
      fi
      # A live Kratos session alone does not prove that OAuth consent finished.
      # Refuse login/consent/error HTML instead of reporting a false success.
      if [[ "$code" == 2?? ]] && python3 -c '
import sys
from urllib.parse import parse_qsl, urlsplit
actual, dash = (urlsplit(v) for v in sys.argv[1:])
query = parse_qsl(actual.query, keep_blank_values=True)
# Hydra adds client_id to its configured post-device URL after accepting the
# grant (oauth2/handler.go, DeviceDoneURL). No error or arbitrary query is valid.
safe_query = not query or query == [("client_id", "429024F5E608930E2A65EF92591A25CC")]
sys.exit(0 if (actual.scheme, actual.netloc) == (dash.scheme, dash.netloc) and
         actual.path == dash.path.rstrip("/") + "/auth/device/success" and
         safe_query and not actual.fragment else 1)
' "$current" "$DASH"; then
        return 0
      fi
      echo "error: OAuth login did not reach the device success page (HTTP $code; $(describe_login_endpoint "$current"))" >&2
      return 1
    fi
    # Redirecting a credential-bearing POST uses a fresh GET, even for 307/308.
    current="$(login_url "$target" "$current" redirect)" || return 1
    code="$(qa_curl -sS -o "$tmp/continue-body" -D "$tmp/continue-headers" \
      -w '%{http_code}' -c "$jar" -b "$jar" "$current")" || return 1
    headers="$tmp/continue-headers"
    body="$tmp/continue-body"
  done
  echo "error: OAuth login exceeded the redirect limit" >&2
  return 1
}

submit_password_login() {
  local code="$1" action csrf
  if [[ "$code" != 2?? ]]; then
    echo "error: no login flow from $KRATOS_PUB (HTTP $code)" >&2
    return 1
  fi
  action="$(python3 -c '
import json, sys
try:
    print(json.load(open(sys.argv[1]))["ui"]["action"])
except (ValueError, KeyError, TypeError):
    sys.exit("error: login flow is missing its form action")
' "$tmp/flow.json")"
  action="$(login_url "$action" "$KRATOS_PUB" action)"
  csrf="$(python3 -c "
import sys, json
f = json.load(open(sys.argv[1]))
print(next(n['attributes']['value'] for n in f['ui']['nodes'] if n['attributes'].get('name') == 'csrf_token'))
" "$tmp/flow.json")"

  # 2. Submit the password. Body is built in a file (mode 700 tmpdir) and fed to
  #    curl with @file, so neither the password nor the token reaches argv.
  QA_CSRF="$csrf" python3 -c "
import json, os, sys
json.dump({'method': 'password', 'identifier': os.environ['QA_EMAIL'],
           'password': os.environ['QA_PASSWORD'], 'csrf_token': os.environ['QA_CSRF']},
          open(sys.argv[1], 'w'))
" "$tmp/body.json"
  code="$(qa_curl -sS -o "$tmp/resp.json" -D "$tmp/resp-headers" -w '%{http_code}' -c "$jar" -b "$jar" \
    -H 'Accept: application/json' -H 'Content-Type: application/json' \
    --data-binary "@$tmp/body.json" "$action")"
  if [ -n "$LOGIN_CHALLENGE" ]; then
    complete_device_login "$action" "$code" "$tmp/resp-headers" "$tmp/resp.json"
  fi
}

# login_flow: sign in, or complete $LOGIN_CHALLENGE when it is set, and check
# the session is real.
login_flow() {
  local bootstrap code
  # 1. Browser-shaped login flow: gives us the form action + the CSRF token, and
  #    seeds the jar with Kratos's CSRF cookie.
  bootstrap="$KRATOS_PUB/self-service/login/browser?return_to=$DASH/"
  if [ -n "$LOGIN_CHALLENGE" ]; then
    bootstrap="$(python3 -c '
import sys
from urllib.parse import urlencode
print(sys.argv[1].rstrip("/") + "/self-service/login/browser?" +
      urlencode({"return_to": sys.argv[2].rstrip("/") + "/", "login_challenge": sys.argv[3]}))
  ' "$KRATOS_PUB" "$DASH" "$LOGIN_CHALLENGE")"
  fi
  code="$(qa_curl -sS -c "$jar" -b "$jar" -H 'Accept: application/json' \
    -D "$tmp/flow-headers" -o "$tmp/flow.json" -w '%{http_code}' "$bootstrap")" || {
    echo "error: no login flow from $KRATOS_PUB — is it reachable?" >&2
    exit 1
  }

  if [ -n "$LOGIN_CHALLENGE" ] && ! python3 -c '
import json, sys
try:
    f = json.load(open(sys.argv[1]))
    sys.exit(0 if isinstance(f, dict) and isinstance(f.get("ui"), dict) else 1)
except (ValueError, OSError):
    sys.exit(1)
  ' "$tmp/flow.json"; then
    # Kratos can satisfy a challenge without a form. Its JSON answer is `null`,
    # or `400 session_already_available` for a live session Hydra remembers (the
    # id may be top-level or under `error`). Either way a browser-shaped request
    # obtains the provider redirect, as the dashboard hands the challenge back
    # (use-ory-flow.ts, w8/124).
    if python3 -c '
import json, sys
try:
    f = json.load(open(sys.argv[1]))
except (ValueError, OSError):
    sys.exit(1)
error = f.get("error") if isinstance(f, dict) and isinstance(f.get("error"), dict) else f
sys.exit(0 if (sys.argv[2] == "200" and f is None) or (sys.argv[2] == "400" and
         isinstance(error, dict) and error.get("id") == "session_already_available") else 1)
  ' "$tmp/flow.json" "$code"; then
      code="$(qa_curl -sS -c "$jar" -b "$jar" -D "$tmp/flow-headers" \
        -o "$tmp/flow.json" -w '%{http_code}' "$bootstrap")"
    fi
    complete_device_login "$bootstrap" "$code" "$tmp/flow-headers" "$tmp/flow.json"
  else
    submit_password_login "$code"
  fi

  # 3. The session is real only if Kratos says so.
  if [ "$(qa_curl -sS -o /dev/null -w '%{http_code}' -b "$jar" "$KRATOS_PUB/sessions/whoami")" != "200" ]; then
    # A server may echo submitted fields in a failed flow. Never print that body.
    echo "error: login failed — no session established" >&2
    exit 1
  fi
}

# --device-url: post the dashboard's device page's form as the signed-in QA
# user, as the page itself does, then follow Hydra to the login challenge
# it issues and leave it in $LOGIN_CHALLENGE for login_flow. URLs, the code and
# the challenge stay private, including on refusal.
approve_device() {
  local current code target
  current="$(login_url "$DEVICE_URL" "$OAUTH_PUB" redirect)" || return 1
  code="$(qa_curl -sS -o "$tmp/device-body" -D "$tmp/device-headers" \
    -w '%{http_code}' -c "$jar" -b "$jar" "$current")" || return 1
  target="$(login_redirect "$tmp/device-headers" "$tmp/device-body" "$code")"
  if [ -z "$target" ]; then
    echo "error: the device verification URL did not redirect (HTTP $code; $(describe_login_endpoint "$current"))" >&2
    return 1
  fi
  current="$(login_url "$target" "$current" redirect)" || return 1
  if ! python3 -c '
import sys
from urllib.parse import parse_qs, urlencode, urlsplit
page, dash = (urlsplit(v) for v in sys.argv[1:3])
query = parse_qs(page.query)
if ((page.scheme, page.netloc) != (dash.scheme, dash.netloc) or page.path != dash.path.rstrip("/") + "/auth/device"
        or [len(query.get(k, [])) for k in ("user_code", "device_challenge")] != [1, 1]):
    sys.exit(1)
open(sys.argv[3], "w").write(urlencode({"user_code": query["user_code"][0],
                                        "device_challenge": query["device_challenge"][0]}))
' "$current" "$DASH" "$tmp/device-form"; then
    echo "error: the device verification URL did not lead to the dashboard's device page ($(describe_login_endpoint "$current"))" >&2
    return 1
  fi
  # The same-origin form post the page sends.
  current="$DASH/auth/device"
  code="$(qa_curl -sS -o "$tmp/device-body" -D "$tmp/device-headers" -w '%{http_code}' -c "$jar" -b "$jar" \
    -H "Origin: $DASH" -H 'Content-Type: application/x-www-form-urlencoded' \
    --data-binary "@$tmp/device-form" "$current")" || return 1
  for _ in $(seq 1 10); do
    target="$(login_redirect "$tmp/device-headers" "$tmp/device-body" "$code")"
    if [ -z "$target" ]; then
      echo "error: pairing the device code did not continue the OAuth flow (HTTP $code; $(describe_login_endpoint "$current"))" >&2
      return 1
    fi
    current="$(login_url "$target" "$current" redirect)" || return 1
    LOGIN_CHALLENGE="$(python3 -c '
import sys
from urllib.parse import parse_qs, urlsplit
page, dash = (urlsplit(v) for v in sys.argv[1:])
challenge = parse_qs(page.query).get("login_challenge", [])
if (page.scheme, page.netloc) == (dash.scheme, dash.netloc) and page.path == dash.path.rstrip("/") + "/auth/login" and len(challenge) == 1:
    print(challenge[0])
' "$current" "$DASH")"
    [ -z "$LOGIN_CHALLENGE" ] || return 0
    code="$(qa_curl -sS -o "$tmp/device-body" -D "$tmp/device-headers" \
      -w '%{http_code}' -c "$jar" -b "$jar" "$current")" || return 1
  done
  echo "error: pairing the device code exceeded the redirect limit" >&2
  return 1
}

login_flow
if [ -n "$DEVICE_URL" ]; then
  approve_device || exit 1
  login_flow
fi

if [ "$MODE" = logout-iphone ] || [ "$MODE" = logout-android ]; then
  # This login only lists and revokes the other session; it ends either way.
  trap 'logout_jar "$jar" >/dev/null 2>&1 || echo "error: could not end the temporary session" >&2; rm -rf "$tmp"' EXIT
  qa_curl -fsS -b "$jar" -H 'Accept: application/json' \
    "$KRATOS_PUB/sessions?active=true&per_page=250" >"$tmp/sessions.json"
  session="$(python3 -c '
import datetime, json, sys
def when(value):
    return datetime.datetime.fromisoformat(value[:19] + "+00:00")
since = when(sys.argv[2])
phones = "Android" if sys.argv[3] == "logout-android" else "iPhone or iPad"
found = [s["id"] for s in json.load(open(sys.argv[1]))
         if 0 <= (when(s["authenticated_at"]) - since).total_seconds() <= 120
         and any(d in (device.get("user_agent") or "") for device in s.get("devices") or [] for d in phones.split(" or "))]
if len(found) != 1:
    sys.exit(f"error: {len(found)} {phones} sessions started within 2 minutes of {sys.argv[2]}; revoked none")
print(found[0])
' "$tmp/sessions.json" "$SINCE" "$MODE")"
  code="$(qa_curl -sS -o /dev/null -w '%{http_code}' -b "$jar" -X DELETE "$KRATOS_PUB/sessions/$session")"
  if [ "$code" != "204" ]; then
    echo "error: revoking the session returned HTTP $code" >&2
    exit 1
  fi
  echo "ok logged-out-${MODE#logout-}"
  exit 0
fi

# 4. Netscape jar -> Playwright storage state (cookies only). --serve keeps it
#    in memory and hands it out exactly once over loopback so cookies stay out
#    of the agent transcript; otherwise it is written 0600 to OUT. Either way
#    this run's jar is installed at RUN_JAR for Phase 8 --logout.
jar_to_state() { # jar -> {"cookies":[…],"origins":[]} on stdout
  python3 -c "
import json, sys
cookies = []
for raw in open(sys.argv[1]):
    http_only = raw.startswith('#HttpOnly_')
    line = raw[len('#HttpOnly_'):] if http_only else raw
    if line.startswith('#') or not line.strip():
        continue
    parts = line.rstrip('\n').split('\t')
    if len(parts) != 7:
        continue
    domain, _flag, path, secure, expires, name, value = parts
    cookies.append({'name': name, 'value': value, 'domain': domain, 'path': path,
                    'expires': int(expires) if expires.isdigit() and int(expires) else -1,
                    'httpOnly': http_only, 'secure': secure.upper() == 'TRUE',
                    'sameSite': 'Lax'})
if not any(c['name'] in sys.argv[2].split() for c in cookies):
    sys.exit('error: login reported success but produced no Kratos session cookie')
json.dump({'cookies': cookies, 'origins': []}, sys.stdout)
" "$1" "$SESSION_COOKIES"
}

install_logout_jar() {
  mkdir -p "$(dirname "$RUN_JAR")"
  install -m 600 "$jar" "$RUN_JAR"
}

print_logout_handle() {
  echo "logout $(cd "$(dirname "$RUN_JAR")" && pwd)/$(basename "$RUN_JAR")"
}

if [ "$SERVE" = 1 ]; then
  # Hand the state out exactly once, on loopback, at an unguessable path, then
  # exit. This run's jar is the Phase 8 logout handle.
  state="$tmp/state.json"
  jar_to_state "$jar" >"$state"
  url_file="$(mktemp)"
  nohup python3 -c "
import http.server, secrets, sys, threading
data = open(sys.argv[1], 'rb').read()
token = secrets.token_urlsafe(16)
class H(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path != '/' + token + '.json':
            self.send_error(404)
            return
        self.send_response(200)
        self.send_header('Content-Type', 'application/json')
        self.send_header('Content-Length', str(len(data)))
        self.end_headers()
        self.wfile.write(data)
        threading.Thread(target=self.server.shutdown, daemon=True).start()
    def log_message(self, *a):
        pass
srv = http.server.HTTPServer(('127.0.0.1', 0), H)
print('ok http://127.0.0.1:%d/%s.json' % (srv.server_address[1], token), flush=True)
threading.Timer(${QA_SERVE_TTL:-300}, srv.shutdown).start()
srv.serve_forever()
" "$state" >"$url_file" 2>/dev/null &
  for _ in $(seq 1 100); do
    [ -s "$url_file" ] && break
    sleep 0.1
  done
  [ -s "$url_file" ] || {
    # No handle was printed, so nothing could revoke this session later.
    logout_jar "$jar" >/dev/null 2>&1 || true
    echo "error: one-shot session server did not start" >&2
    rm -f "$url_file"
    exit 1
  }
  install_logout_jar
  cat "$url_file"
  rm -f "$url_file"
  print_logout_handle
  exit 0
fi

mkdir -p "$(dirname "$OUT")"
jar_to_state "$jar" >"$tmp/state.json"
install -m 600 "$tmp/state.json" "$OUT"
install_logout_jar
echo "ok $(cd "$(dirname "$OUT")" && pwd)/$(basename "$OUT")"
print_logout_handle
