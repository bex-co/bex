#!/usr/bin/env bash
# End-to-end email-flow check (docs/ADR012-auth.md §11, w4/m7): proves Kratos's courier
# actually delivers, so account recovery + address verification work start to
# finish — the flows the dashboard advertises but that dead-ended with no SMTP.
#
# It stands up the SAME machinery prod runs — a real Kratos with the courier
# enabled and `code` recovery/verification (exactly the base kratos.values.yaml
# shape) — plus a Mailpit catcher in place of SendGrid, then drives the flows
# over Kratos's public API and reads the delivered mail back through Mailpit's
# HTTP API:
#
#   RECOVERY:     admin-create identity → submit recovery → pull the code from
#                 Mailpit → complete it → change the password in the privileged
#                 session → the NEW password logs in and the OLD one is rejected;
#                 a session opened before the recovery is signed out, and the
#                 recovering one is not; the browser then goes on to the
#                 return_to that the recovery began with.
#   SIGN-UP:      submit an email → a code arrives and no identity exists → a
#                 wrong code creates none → the right one creates it, verified,
#                 with a session → that session sets the password, which signs in.
#                 A password never starts a sign-up and a code never signs in.
#                 The same code sent again says that Kratos took it before.
#   VERIFICATION: an identity whose address was never verified gets no session at
#                 login; the verification flow mails a code, and submitting it
#                 flips the address to verified.
#   NEGATIVE:     a garbage recovery code is rejected (no session); recovery for
#                 an unknown email returns the same "sent" state but sends NO mail
#                 (anti-enumeration) — proving the flow never leaks who exists.
#
# Same self-contained-Docker shape as scripts/auth-oidc-e2e.sh (in-memory Kratos,
# throwaway Mailpit) so it runs in CI without the CAPD/Argo/CNPG substrate — and
# so it sidesteps the mock-cluster pool-label precondition entirely. The cluster
# Mailpit (deploy/gitops/overlays/local) is the same image; the dashboard's
# forgot-password → reset-password click-through stays a manual browser check (t005).
#
# Self-contained: Kratos + Mailpit as throwaway Docker containers. Requires:
# docker, curl, python3, yq (mikefarah v4).
#
# Usage: scripts/auth-mail-e2e.sh
set -euo pipefail
cd "$(dirname "$0")/.."

# shellcheck source=lib/kratos-e2e.sh
. scripts/lib/kratos-e2e.sh
trap kratos_e2e_stop EXIT

echo "-> 1/5 mailpit (SMTP :1025 + HTTP API :8025), kratos joins its netns..."
echo "-> 2/5 kratos (in-memory) — courier enabled, production's methods and hooks..."
kratos_e2e_start bexmail-e2e
echo "  ✓ mailpit and kratos up, the courier watching"

echo "-> 3/5 recovery: reset a forgotten password end-to-end via the emailed code..."
echo "-> 4/5 sign-up starts from the emailed code; an older unverified address is confirmed by one..."
echo "-> 5/5 negatives: bad code rejected; unknown email sends no mail (anti-enum)..."
hook_host="$(stub_host)"
python3 - "$KRATOS_PUB" "$KRATOS_ADM" "$MAILPIT_API" "$hook_host" "$KRATOS_HOOK_PORT" <<'PY'
import http.cookiejar, http.server, json, re, sys, threading, time, urllib.error, urllib.parse, urllib.request

kratos_pub, kratos_adm, mailpit, hook_host, hook_port = sys.argv[1:6]

# bex-api's side of the two sign-up hooks (lego/backend/internal/settingsguard/
# signup.go, whose own tests pin its answers): a refusal, whatever the request.
hook_calls = []

class Hook(http.server.BaseHTTPRequestHandler):
    def do_POST(self):
        self.rfile.read(int(self.headers.get('Content-Length', 0)))
        hook_calls.append(self.path)
        out = json.dumps({'messages': [{'instance_ptr': '#/', 'messages': [
            {'id': 4100005, 'text': 'refused by the e2e hook', 'type': 'error'}]}]}).encode()
        self.send_response(403)
        self.send_header('Content-Type', 'application/json')
        self.send_header('Content-Length', str(len(out)))
        self.end_headers()
        self.wfile.write(out)
    def log_message(self, *args):
        pass

hooks = http.server.ThreadingHTTPServer((hook_host, int(hook_port)), Hook)
threading.Thread(target=hooks.serve_forever, daemon=True).start()

# One cookie jar for the whole run: browser recovery/verification flows set the
# csrf + continuity cookies (and, on recovery success, the privileged session
# cookie) that the settings handoff needs — exactly how the dashboard's browser
# rides these flows. API login calls simply ignore the jar.
_jar = http.cookiejar.CookieJar()
_opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(_jar))
# A cookie-FREE opener for the login checks: a stale session cookie in the jar
# would short-circuit an API login to session_already_available and mask the
# password check.
_nocookie = urllib.request.build_opener()

def _parse(raw):
    if not raw:
        return {}
    try:
        return json.loads(raw)
    except Exception:
        return raw

def req(method, url, body=None, headers=None, opener=None):
    data = json.dumps(body).encode() if body is not None else None
    r = urllib.request.Request(url, data=data, method=method)
    r.add_header('Accept', 'application/json')
    if data is not None:
        r.add_header('Content-Type', 'application/json')
    for k, v in (headers or {}).items():
        r.add_header(k, v)
    try:
        with (opener or _opener).open(r) as resp:
            return resp.status, _parse(resp.read().decode())
    except urllib.error.HTTPError as e:
        return e.code, _parse(e.read().decode())

def fail(msg):
    sys.exit('  ✗ ' + msg)

def action_of(flow):
    return flow['ui']['action']

def csrf_of(flow):
    for n in flow.get('ui', {}).get('nodes', []):
        a = n.get('attributes', {})
        if a.get('name') == 'csrf_token':
            return a.get('value')
    return None

# --- Mailpit helpers -------------------------------------------------------
def mp_clear():
    req('DELETE', f'{mailpit}/api/v1/messages')

def mp_messages_to(addr):
    _, body = req('GET', f'{mailpit}/api/v1/messages')
    out = []
    for m in body.get('messages', []):
        tos = [t.get('Address', '').lower() for t in m.get('To', [])]
        if addr.lower() in tos:
            out.append(m)
    return out

def mp_wait_code(addr, attempts=30):
    """Poll Mailpit for a message to addr; return (code, message_id)."""
    for _ in range(attempts):
        msgs = mp_messages_to(addr)
        if msgs:
            mid = msgs[0]['ID']
            _, full = req('GET', f'{mailpit}/api/v1/message/{mid}')
            text = (full.get('Text') or '') + ' ' + (full.get('Snippet') or '')
            m = re.search(r'\b(\d{6})\b', text)
            if m:
                return m.group(1), mid
        time.sleep(1)
    fail(f'no 6-digit code mail delivered to {addr} within {attempts}s')

def admin_create_identity(email, password, verified=True):
    code, body = req('POST', f'{kratos_adm}/admin/identities', {
        # An unverified address gets no session at login (require_verified_address).
        'verifiable_addresses': [{'value': email, 'verified': verified, 'via': 'email',
                                  'status': 'completed' if verified else 'pending'}],
        'schema_id': 'default',
        'traits': {'email': email},
        'credentials': {'password': {'config': {'password': password}}},
    })
    if code not in (200, 201):
        fail(f'admin create identity failed: {code} {json.dumps(body)[:400]}')
    return body['id']

def password_login(email, password):
    """Log in over the API with the cookie-free opener. Returns (status, token)."""
    _, flow = req('GET', f'{kratos_pub}/self-service/login/api', opener=_nocookie)
    code, body = req('POST', action_of(flow), {
        'method': 'password', 'identifier': email, 'password': password,
    }, opener=_nocookie)
    tok = body.get('session_token') if isinstance(body, dict) else None
    return code, tok

def start_recovery(email, return_to=kratos_pub):
    """Init a browser recovery flow and submit the email. Returns (flow, csrf,
    status, body); the emailed code (if any) is read from Mailpit by the caller."""
    _, flow = req('GET', f'{kratos_pub}/self-service/recovery/browser?{urllib.parse.urlencode({"return_to": return_to})}')
    csrf = csrf_of(flow)
    st, body = req('POST', action_of(flow),
                   {'method': 'code', 'email': email, 'csrf_token': csrf})
    return flow, csrf, st, body

# ===========================================================================
# RECOVERY — driven as a BROWSER flow (what the dashboard does): the code
# handoff to settings rides the privileged session cookie, not an API token.
# ===========================================================================
mp_clear()
_jar.clear()
rec_email = 'recover-me@bex.co'
old_pw, new_pw = 'OldPassw0rd!123', 'NewPassw0rd!456'
admin_create_identity(rec_email, old_pw)

def whoami(token=None):
    """The session's /sessions/whoami status: the token's, or the jar's cookie's."""
    if token:
        return req('GET', f'{kratos_pub}/sessions/whoami', headers={'X-Session-Token': token}, opener=_nocookie)[0]
    return req('GET', f'{kratos_pub}/sessions/whoami')[0]

# Sanity: the old password logs in before the reset.
st, earlier = password_login(rec_email, old_pw)
if st != 200 or whoami(earlier) != 200:
    fail(f'precondition: old password should log in, got {st}')

# Init a browser recovery flow, submit the email → Kratos mails a code.
app_sign_in = f'{kratos_pub}/auth/login?login_challenge=e2e'
flow, csrf, st, body = start_recovery(rec_email, app_sign_in)
if st not in (200, 400):  # 200/400 both carry the "enter the code" state
    fail(f'recovery submit-email unexpected status {st}: {json.dumps(body)[:400]}')
code, _ = mp_wait_code(rec_email)
print(f'  ✓ recovery code delivered to Mailpit ({code[:2]}****)')

# Submit the code against the SAME flow → on success Kratos sets the privileged
# session cookie and answers 422 browser_location_change_required pointing at the
# settings flow (the mandatory password-change handoff).
st, body = req('POST', action_of(flow),
               {'method': 'code', 'code': code, 'csrf_token': csrf})
redirect = body.get('redirect_browser_to') if isinstance(body, dict) else None
if st != 422 or not redirect or 'settings' not in redirect:
    fail(f'valid code should hand off to the settings flow, got {st}: {json.dumps(body)[:500]}')
settings_flow_id = urllib.parse.parse_qs(urllib.parse.urlparse(redirect).query).get('flow', [None])[0]
if not settings_flow_id:
    fail(f'no settings flow id in the recovery redirect: {redirect}')
print('  ✓ valid code accepted → privileged session + settings handoff')

if whoami(earlier) != 401:
    fail(f'a session opened before the recovery answers {whoami(earlier)}, want 401')
if whoami() != 200:
    fail(f'the recovering session answers {whoami()}, want 200')
print('  ✓ the earlier session is signed out; the recovering one is not')

# Change the password inside that privileged session (cookie carried by the jar).
_, sflow = req('GET', f'{kratos_pub}/self-service/settings/flows?id={settings_flow_id}')
st, body = req('POST', action_of(sflow),
               {'method': 'password', 'password': new_pw, 'csrf_token': csrf_of(sflow)})
if st != 200:
    fail(f'password update in the recovery session failed: {st} {json.dumps(body)[:400]}')
print('  ✓ new password set in the privileged session')

# The settings flow took the recovery's return_to: how a reset that an app's
# sign-in began goes on to the app (dashboard, use-ory-flow.ts).
goes_to = [c.get('redirect_browser_to') for c in body.get('continue_with') or []]
if goes_to != [app_sign_in]:
    fail(f'after the new password Kratos sends the browser to {goes_to}, want {app_sign_in}')
print("  ✓ after it the browser goes on to the recovery's return_to")

# The payoff: new password logs in, old password is rejected.
st, tok = password_login(rec_email, new_pw)
if st != 200 or not tok:
    fail(f'new password should log in, got {st}')
st, _ = password_login(rec_email, old_pw)
if st == 200:
    fail('old password STILL logs in after reset — recovery did not rotate it')
print(f'  ✓ new password logs in; old password rejected ({st})')

# ===========================================================================
# SIGN-UP — the email, the emailed code, then the password (ADR075 D8).
# ===========================================================================
def identities(email):
    return req('GET', f'{kratos_adm}/admin/identities?credentials_identifier={urllib.parse.quote(email)}')[1]

def errors(body):
    ui = body.get('ui', {}) if isinstance(body, dict) else {}
    return [m['id'] for m in ui.get('messages') or [] if m['type'] == 'error']

def sign_up(email):
    """Submit the email in a fresh browser. Returns the flow, waiting for its code."""
    mp_clear()
    _jar.clear()
    _, flow = req('GET', f'{kratos_pub}/self-service/registration/browser')
    st, body = req('POST', action_of(flow), {'method': 'code', 'traits': {'email': email}, 'csrf_token': csrf_of(flow)})
    if st != 400 or body.get('state') != 'sent_email':
        fail(f'the email step answered {st}: {json.dumps(body)[:400]}')
    return body

def submit_code(flow, code, email):
    return req('POST', action_of(flow), {'method': 'code', 'code': code, 'traits': {'email': email}, 'csrf_token': csrf_of(flow)})

up_email, up_pw = 'sign-me-up@bex.co', 'SignUpPassw0rd!789'
flow = sign_up(up_email)
code, _ = mp_wait_code(up_email)
if identities(up_email) or whoami() != 401:
    fail('an account or a session exists before the code was entered')
print(f'  ✓ sign-up code delivered ({code[:2]}****); no account and no session yet')
st, body = submit_code(flow, '000000' if code != '000000' else '111111', up_email)
if st != 400 or not errors(body) or identities(up_email):
    fail(f'a wrong code answered {st} {errors(body)}, accounts {len(identities(up_email))}')
# The address the code went to is the only one it proves, however often another
# is sent with it: Kratos keeps the last address submitted, not the code's.
for _ in range(2):
    st, body = submit_code(flow, code, 'someone-else@bex.co')
    if st != 400 or identities('someone-else@bex.co') or whoami() != 401:
        fail(f'the code was taken for another address: {st}')
print('  ✓ a wrong code, or the code for another address, creates nothing')
flow = sign_up(up_email)
code, _ = mp_wait_code(up_email)
st, body = submit_code(flow, code, up_email)
if st != 200 or whoami() != 200:
    fail(f'the right code answered {st}: {json.dumps(body)[:400]}')
methods = [m['method'] for m in body['session']['authentication_methods']]
if methods != ['code'] or not body['identity']['verifiable_addresses'][0]['verified']:
    fail(f'the new session: methods {methods}, addresses {body["identity"]["verifiable_addresses"]}')
print('  ✓ the right code creates the account, verified, and signs it in')
_, sflow = req('GET', f'{kratos_pub}/self-service/settings/browser')
st, body = req('POST', action_of(sflow), {'method': 'password', 'password': up_pw, 'csrf_token': csrf_of(sflow)})
if st != 200:
    fail(f'setting the first password failed: {st} {json.dumps(body)[:400]}')
# What the dashboard's password step does next: the session then records the
# password, which is how it knows the step is done.
_, lflow = req('GET', f'{kratos_pub}/self-service/login/browser?refresh=true')
st, body = req('POST', action_of(lflow), {'method': 'password', 'identifier': up_email, 'password': up_pw, 'csrf_token': csrf_of(lflow)})
methods = [m['method'] for m in req('GET', f'{kratos_pub}/sessions/whoami')[1]['authentication_methods']]
if st != 200 or methods != ['code', 'password']:
    fail(f'signing the same session in with the password: {st}, methods {methods}')
if password_login(up_email, up_pw)[0] != 200:
    fail('the new password does not sign in')
print('  ✓ that session sets the password, records it, and the password signs in')

# A browser that never got the answer to its code sends it again. The dashboard
# reads this state and message as "the account exists" (sign-up-code.ts).
lost_email = 'answer-lost@bex.co'
flow = sign_up(lost_email)
code, _ = mp_wait_code(lost_email)
had = list(_jar)
submit_code(flow, code, lost_email)
_jar.clear()
for cookie in had:
    _jar.set_cookie(cookie)
st, body = submit_code(flow, code, lost_email)
if (st, body.get('state'), errors(body)) != (400, 'passed_challenge', [4010003]) or len(identities(lost_email)) != 1:
    fail(f'a code sent again answered {st}, state {body.get("state")}, {errors(body)}')
print('  ✓ a code sent again, its first answer lost, is told apart from a wrong one')

# A password never starts a sign-up, and an emailed code never signs in.
no_email, no_pw = 'password-first@bex.co', 'PasswordFirst!123'
_, flow = req('GET', f'{kratos_pub}/self-service/registration/api', opener=_nocookie)
st, body = req('POST', action_of(flow), {'method': 'password', 'password': no_pw, 'traits': {'email': no_email}}, opener=_nocookie)
if st != 400 or errors(body) != [4100005] or identities(no_email):
    fail(f'a sign-up by password answered {st} {errors(body)}, accounts {len(identities(no_email))}')
mp_clear()
_, flow = req('GET', f'{kratos_pub}/self-service/login/api', opener=_nocookie)
_, body = req('POST', action_of(flow), {'method': 'code', 'identifier': up_email}, opener=_nocookie)
code, _ = mp_wait_code(up_email)
st, body = req('POST', action_of(body), {'method': 'code', 'code': code, 'identifier': up_email}, opener=_nocookie)
if st != 400 or errors(body) != [4100005] or 'session_token' in body:
    fail(f'a sign-in by code answered {st} {json.dumps(body)[:400]}')
want = [f'/internal/kratos/sign-up-guard?rule={rule}' for rule in ('password-sign-up', 'code-sign-in')]
if hook_calls != want:
    fail(f'Kratos asked {hook_calls}, want {want}')
hooks.shutdown()
hooks.server_close()
_, flow = req('GET', f'{kratos_pub}/self-service/registration/api', opener=_nocookie)
st, _ = req('POST', action_of(flow), {'method': 'password', 'password': no_pw, 'traits': {'email': no_email}}, opener=_nocookie)
if st == 200 or identities(no_email):
    fail(f'with nobody answering the hook a sign-up by password answered {st}, accounts {len(identities(no_email))}')
print('  ✓ no sign-up by password and no sign-in by code, also when the hook cannot answer')

# ===========================================================================
# VERIFICATION — an account from before sign-up started with the code.
# ===========================================================================
mp_clear()
_jar.clear()
ver_email, ver_pw = 'verify-me@bex.co', 'VerifyPassw0rd!789'
ident_id = admin_create_identity(ver_email, ver_pw, verified=False)
st, tok = password_login(ver_email, ver_pw)
if tok:
    fail(f'an unverified address signed in ({st})')
_, vflow = req('GET', f'{kratos_pub}/self-service/verification/browser')
_, vflow = req('POST', action_of(vflow), {'method': 'code', 'email': ver_email, 'csrf_token': csrf_of(vflow)})
code, _ = mp_wait_code(ver_email)
print(f'  ✓ no session for an unverified address; verification code delivered ({code[:2]}****)')
st, body = req('POST', action_of(vflow), {'method': 'code', 'code': code, 'csrf_token': csrf_of(vflow)})
if st != 200:
    fail(f'verification submit-code failed: {st} {json.dumps(body)[:400]}')
_, ident = req('GET', f'{kratos_adm}/admin/identities/{ident_id}')
addrs = ident.get('verifiable_addresses', [])
if not addrs or not addrs[0].get('verified'):
    fail(f'address not marked verified: {json.dumps(addrs)[:400]}')
if password_login(ver_email, ver_pw)[0] != 200:
    fail('the verified address still does not sign in')
print('  ✓ the address is now verified: true (admin API), and signs in')

# ===========================================================================
# NEGATIVES
# ===========================================================================
# (a) A garbage code must NOT complete recovery: no settings handoff (a VALID
# code answers 422 → settings; a wrong one must not), and the flow surfaces an error.
mp_clear()
_jar.clear()
neg_email = 'neg-code@bex.co'
admin_create_identity(neg_email, 'NegPassw0rd!123')
flow, csrf, _, _ = start_recovery(neg_email)
mp_wait_code(neg_email)  # a real code was mailed; we deliberately submit a wrong one
st, body = req('POST', action_of(flow), {'method': 'code', 'code': '000000', 'csrf_token': csrf})
redirect = body.get('redirect_browser_to') if isinstance(body, dict) else None
if st == 422 or redirect:
    fail(f'a garbage recovery code was accepted (status {st}, redirect {redirect}) — must be rejected')
msgs = ' '.join(m.get('text', '') for m in (body.get('ui', {}).get('messages', []) if isinstance(body, dict) else []))
if 'invalid' not in msgs.lower() and 'submitted' not in msgs.lower():
    fail(f'garbage code did not surface an error message: {json.dumps(body)[:400]}')
print(f'  ✓ garbage recovery code rejected (no handoff, error surfaced, status {st})')

# (b) Anti-enumeration: recovery for an unknown email returns the same "sent"
# state but delivers NO mail (Kratos default: notify_unknown_recipients=false).
mp_clear()
_jar.clear()
unknown = 'nobody-here@bex.co'
_, _, st, body = start_recovery(unknown)
state = body.get('state') if isinstance(body, dict) else None
if state != 'sent_email':
    fail(f'unknown-email recovery should report state=sent_email (anti-enum), got {state!r}')
time.sleep(3)  # give any (erroneous) courier dispatch a chance to land
if len(mp_messages_to(unknown)) != 0:
    fail('recovery for an unknown email delivered mail — leaks which accounts exist')
print('  ✓ unknown-email recovery: same "sent_email" state, zero mail delivered')

print('\n✓ email flows end-to-end: courier delivers; recovery resets a password;')
print('  sign-up starts from its code; verification confirms an older address;')
print('  invalid codes and unknown recipients')
print('  are handled without leaking. Same wiring prod runs (ADR012 §11).')
PY

echo
echo "PASS: Kratos courier + recovery + sign-up + verification verified end-to-end via Mailpit"
