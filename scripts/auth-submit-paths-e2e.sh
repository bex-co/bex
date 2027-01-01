#!/usr/bin/env bash
# Kratos takes each self-service submit at its exact path only, and by GET only
# a verification that names an email. The edge budgets each client's sign-in,
# sign-up, recovery and verification submits on exactly POST
# /self-service/login, /registration, /recovery and /verification, and refuses
# that one GET (deploy/gitops/charts/kratos-submit-limits/ingressroute.yaml).
# It passes any other path or method to Kratos as sent, so the budgets count
# every submit Kratos takes only while Kratos answers any other spelling of
# those paths 404 and acts on no other GET. This checks that on the Kratos of
# scripts/lib/kratos-e2e.sh, whose version bump runs it
# (.github/workflows/acceptance.yml).
#
# For each of the four flows, in a browser of its own with the flow's CSRF
# cookie and token:
#   1. the flow names the exact path as the one its form submits to;
#   2. the submit sent to each spelling below answers 404;
#   3. the same submit at the exact path then answers with the flow, so the
#      404s came from the path alone;
#   4. it does what the same submit in the query of a GET had not done, a
#      verification's without its email, which the edge refuses.
#
# Usage: scripts/auth-submit-paths-e2e.sh      # exits 0 on pass
# Requires: docker, curl, python3, yq (mikefarah v4).
set -euo pipefail
cd "$(dirname "$0")/.."

# shellcheck source=lib/kratos-e2e.sh
. scripts/lib/kratos-e2e.sh
trap kratos_e2e_stop EXIT

echo "==> kratos (in-memory) on production's version, methods and hooks"
kratos_e2e_start bexpaths-e2e

echo "==> each submit is taken at its exact path only"
python3 - "$KRATOS_PUB" <<'PY'
import http.cookiejar, json, sys, urllib.error, urllib.parse, urllib.request

kratos_pub = sys.argv[1]

# Every other spelling of /self-service/<flow>; {f} is the flow's name.
SPELLINGS = (
    '/self-service%2f{f}',
    '/self-service%2F{f}',
    '/self-service/{f}%2f',
    '/self-service/{f}%2F',
    '/%2fself-service/{f}',
    '/self-service/{f}/',
    '/Self-Service/{f}',
    '/self-service/{F}',
)
# A submit each flow answers with itself, creating no account and no session.
# Sent as a browser's form posts it, which Kratos's CSRF check takes with the
# flow's token, so only the path can refuse it.
EMAIL = 'submit-paths@bex.co'
SUBMITS = {
    'login': {'method': 'password', 'identifier': EMAIL, 'password': 'Not-the-password-1'},
    'registration': {'method': 'code', 'traits.email': EMAIL},
    'recovery': {'method': 'code', 'email': EMAIL},
    'verification': {'method': 'code', 'email': EMAIL},
}

jar = http.cookiejar.CookieJar()
browser = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar))

def req(method, url, form=None):
    data = urllib.parse.urlencode(form).encode() if form is not None else None
    r = urllib.request.Request(url, data=data, method=method)
    r.add_header('Accept', 'application/json')
    if data is not None:
        r.add_header('Content-Type', 'application/x-www-form-urlencoded')
    try:
        with browser.open(r) as resp:
            status, raw = resp.status, resp.read()
    except urllib.error.HTTPError as e:
        status, raw = e.code, e.read()
    try:
        return status, json.loads(raw)
    except ValueError:
        return status, raw.decode(errors='replace')

def csrf_of(flow):
    for node in flow['ui']['nodes']:
        if node['attributes'].get('name') == 'csrf_token':
            return node['attributes']['value']
    return None

def outcome(flow):
    """What a submit did: the flow's state and the messages it now shows."""
    if not isinstance(flow, dict) or 'ui' not in flow:
        return None
    return flow.get('state'), [m['id'] for m in flow['ui'].get('messages') or []]

failed = False
for name, fields in SUBMITS.items():
    jar.clear()
    exact = f'/self-service/{name}'
    st, flow = req('GET', f'{kratos_pub}{exact}/browser')
    csrf = csrf_of(flow) if st == 200 and isinstance(flow, dict) else None
    if not csrf:
        sys.exit(f'  ✗ starting a {name} flow answered {st}: {str(flow)[:400]}')
    query = f'?flow={flow["id"]}'
    if flow['ui']['action'] != kratos_pub + exact + query:
        sys.exit(f'  ✗ the {name} form submits to {flow["ui"]["action"]}, want {exact}{query}: '
                 'the edge budgets that path (deploy/gitops/charts/kratos-submit-limits)')
    submit = dict(fields, csrf_token=csrf)
    taken = []
    for spelling in SPELLINGS:
        path = spelling.format(f=name, F=name.upper())
        st, _ = req('POST', kratos_pub + path + query, submit)
        if st != 404:
            taken.append(f'{path} answered {st}')
    if taken:
        failed = True
        print(f'  ✗ {name}: only {exact} may take the submit, want 404 from every other path: ' + '; '.join(taken))
        continue
    by_get = {k: v for k, v in submit.items() if (name, k) != ('verification', 'email')}
    _, got = req('GET', f'{kratos_pub}{exact}{query}&{urllib.parse.urlencode(by_get)}')
    st, answer = req('POST', kratos_pub + exact + query, submit)
    if st not in (200, 400) or not isinstance(answer, dict) or answer.get('id') != flow['id']:
        sys.exit(f'  ✗ {exact} answered {st} without its flow, so the 404s above say nothing: {str(answer)[:400]}')
    if outcome(got) == outcome(answer):
        failed = True
        print(f'  ✗ {name}: a GET of {exact} did what its POST does, {outcome(got)}, and the edge budgets POST alone')
        continue
    print(f'  ✓ {name}: {len(SPELLINGS)} other spellings answer 404 and a GET submits nothing; {exact} answers {st} with its flow')
sys.exit(1 if failed else 0)
PY

echo
echo "PASS: Kratos takes each self-service submit at its exact path, by POST, only"
