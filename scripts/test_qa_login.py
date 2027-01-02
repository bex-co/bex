#!/usr/bin/env python3
"""Exercise the password-isolated QA helper with a scripted curl replacement."""

import json
import os
from pathlib import Path
import shlex
import shutil
import stat
import subprocess
import tempfile
import time
import unittest
from urllib.parse import urlencode


SCRIPT = Path(__file__).with_name("qa-login.sh")
AUTH = "https://auth.example.test"
DASH = "https://dashboard.example.test"
OAUTH = "https://oauth.example.test"
EMAIL = "qa@example.test"
PASSWORD = 'test-only-password-$()"\\special'
CSRF = "test-csrf"
ACTION = AUTH + "/self-service/login?flow=test-flow"
SUCCESS = DASH + "/auth/device/success"
COOKIE = "#HttpOnly_auth.example.test\tFALSE\t/\tTRUE\t0\tory_kratos_session\ttest-session\n"

MOCK_CURL = r'''#!/usr/bin/env python3
import json, os, sys
from pathlib import Path
args = sys.argv[1:]
options, headers, url = {}, [], None
i = 0
while i < len(args):
    arg = args[i]
    if arg in ("-o", "-D", "-w", "-c", "-b", "--data-binary", "-H", "-X", "--connect-timeout", "--max-time"):
        value = args[i + 1]
        if arg == "-H":
            headers.append(value)
        else:
            options[arg] = value
        i += 2
    elif arg.startswith("-"):
        assert arg in ("-sS", "-fsS", "-L"), "unexpected curl flag"
        i += 1
    else:
        assert url is None, "multiple URLs"
        url = arg
        i += 1
assert options.get("--connect-timeout") == "10", "request has no bounded connection timeout"
assert options.get("--max-time") == "30", "request has no bounded total timeout"
log = Path(os.environ["MOCK_LOG"])
calls = json.loads(log.read_text()) if log.exists() else []
steps = json.loads(Path(os.environ["MOCK_STEPS"]).read_text())
if len(calls) >= len(steps):
    calls.append({"unexpected_request": True})
    log.write_text(json.dumps(calls))
assert len(calls) < len(steps), "unexpected request"
step = steps[len(calls)]
assert url == step["url"], "unexpected request URL"
assert options.get("-X") == step.get("method"), "unexpected request method"
assert headers == step.get("headers", []), "unexpected request headers"
if "required_cookie" in step:
    assert step["required_cookie"] in Path(options["-b"]).read_text(), "seed cookie missing"
if step.get("password"):
    assert "-L" not in args, "password submission must not follow redirects"
    assert "--data-binary" in options, "missing password body"
    assert options["--data-binary"].startswith("@"), "body must be passed by file"
    body = json.loads(Path(options["--data-binary"][1:]).read_text())
    assert body == {"method": "password", "identifier": os.environ["QA_EMAIL"],
                    "password": os.environ["QA_PASSWORD"], "csrf_token": "test-csrf"}, "wrong body"
elif "form" in step:
    assert options.get("--data-binary", "").startswith("@"), "form body must be passed by file"
    assert Path(options["--data-binary"][1:]).read_text() == step["form"], "unexpected form body"
else:
    assert "--data-binary" not in options, "redirect forwarded password body"
assert os.environ["QA_PASSWORD"] not in " ".join(args), "password in argv"
assert os.environ["QA_EMAIL"] not in " ".join(args), "email in argv"
calls.append({"url": url, "argv": args, "names": sorted(os.environ)})
if step.get("password"):
    calls[-1]["submitted"] = [body["identifier"], body["password"]]
log.write_text(json.dumps(calls))
if "-c" in options:
    jar = Path(options["-c"])
    previous = jar.read_text() if jar.exists() else "# Netscape HTTP Cookie File\n"
    jar.write_text(previous + step.get("cookie", ""))
code = step.get("status", 200)
if "-D" in options:
    text = "HTTP/1.1 %s Test\r\n" % code
    if "location" in step:
        text += "Location: %s\r\n" % step["location"]
    Path(options["-D"]).write_text(text + "\r\n")
body = step.get("body", {})
body = body if isinstance(body, str) else json.dumps(body)
if "-o" in options:
    if options["-o"] != "/dev/null":
        Path(options["-o"]).write_text(body)
else:
    sys.stdout.write(body)
if "-w" in options:
    assert options["-w"] == "%{http_code}"
    sys.stdout.write(str(code))
if "-fsS" in args and code >= 400:
    sys.exit(22)
'''


def challenge_url(challenge="test"):
    return AUTH + "/self-service/login/browser?" + urlencode({
        "return_to": DASH + "/", "login_challenge": challenge})


CLI = "429024F5E608930E2A65EF92591A25CC"


def consent_page(client=CLI):
    """The consent page, as React renders its form."""
    return ('<html><span>' + client + '</span><form method="post" action="/auth/consent">'
            '<input type="hidden" name="consent_challenge" value="c&amp;/+="/>'
            '<input type="hidden" name="csrf_token" value="t0k"/>'
            '<button type="submit" name="decision" value="approve">Approve</button></form></html>')


def approval(location):
    """The post the page's Approve button makes."""
    return {"url": DASH + "/auth/consent", "status": 303, "location": location,
            "headers": ["Origin: " + DASH, "Content-Type: application/x-www-form-urlencoded"],
            "form": urlencode({"consent_challenge": "c&/+=", "csrf_token": "t0k", "decision": "approve"})}


def flow(url=None, **extra):
    return {
        "url": url or AUTH + "/self-service/login/browser?return_to=" + DASH + "/",
        "headers": ["Accept: application/json"],
        "body": {"ui": {"action": ACTION, "nodes": [
            {"attributes": {"name": "csrf_token", "value": CSRF}}
        ]}, "refresh": True},
        **extra,
    }


def submit(**extra):
    return {"url": ACTION, "password": True, "cookie": COOKIE,
            "headers": ["Accept: application/json", "Content-Type: application/json"], **extra}


def whoami(status=200):
    return {"url": AUTH + "/sessions/whoami", "status": status}


def revoke_session():
    return [whoami(),
            {"url": AUTH + "/self-service/logout/browser?return_to=" + DASH + "/",
             "headers": ["Accept: application/json"],
             "body": {"logout_url": AUTH + "/self-service/logout?token=test"}},
            {"url": AUTH + "/self-service/logout?token=test"}, whoami(401)]


class QALoginTest(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        (self.root / "bin").mkdir()
        (self.root / "scripts/ops/lib").mkdir(parents=True)
        for script in ("qa-login.sh", "ops/lib/env-file.sh"):
            shutil.copyfile(SCRIPT.parent / script, self.root / "scripts" / script)
        self.mock = self.root / "bin/curl"
        self.mock.write_text(MOCK_CURL)
        self.mock.chmod(0o755)
        self.env = {**os.environ, "PATH": str(self.mock.parent) + os.pathsep + os.environ["PATH"],
                    "QA_EMAIL": EMAIL, "QA_PASSWORD": PASSWORD,
                    "KRATOS_PUB": AUTH, "DASH": DASH, "OAUTH_PUB": OAUTH,
                    "MOCK_STEPS": str(self.root / "steps.json"),
                    "MOCK_LOG": str(self.root / "calls.json")}

    def run_login(self, steps, *args, ok=True, cleanup=False):
        if cleanup:
            steps = steps + revoke_session()
        (self.root / "steps.json").write_text(json.dumps(steps))
        # A guard against a login that never ends, not a bound on how long one takes: a redirect
        # loop's 22 mocked requests outlasted 20 s on a starved CPU (w6/m1172/t005).
        result = subprocess.run(["bash", str(self.root / "scripts/qa-login.sh"), *args],
                                env=self.env, text=True, capture_output=True, timeout=180)
        self.assertNotIn(PASSWORD, result.stdout + result.stderr)
        self.assertNotIn(EMAIL, result.stdout + result.stderr)
        self.assertEqual(result.returncode == 0, ok, result.stderr)
        log = self.root / "calls.json"
        self.assertEqual(len(json.loads(log.read_text())) if log.exists() else 0, len(steps), result.stderr)
        if not ok:
            self.assertEqual(result.stdout, "")
            self.assertEqual(list(self.root.glob(".playwright-mcp/qa-session-*.jar")), [])
        return result

    def handles(self, result):
        """The (state, jar) paths a successful login printed on its two lines."""
        ok, logout = result.stdout.splitlines()
        self.assertTrue(ok.startswith("ok ") and logout.startswith("logout "), result.stdout)
        return Path(ok[3:]), Path(logout[len("logout "):])

    def assert_state(self, result, session="test-session", name="ory_kratos_session"):
        state, jar = self.handles(result)
        cookies = json.loads(state.read_text())["cookies"]
        self.assertEqual(next(c["value"] for c in cookies if c["name"] == name), session)
        self.assertRegex(jar.name, r"^qa-session-[0-9a-f]{12}\.jar$")
        for path in (state, jar):
            self.assertEqual(stat.S_IMODE(path.stat().st_mode), 0o600)
        return state, jar

    def write_env_file(self, name, mode=0o600, **values):
        path = self.root / name
        path.write_text("".join(f"{key}={shlex.quote(value)}\n" for key, value in values.items()))
        path.chmod(mode)

    def test_a_login_takes_only_the_two_qa_values_from_the_env_file(self):
        del self.env["QA_EMAIL"], self.env["QA_PASSWORD"]
        others = {"HCLOUD_TOKEN": "h", "BAO_ROOT_TOKEN": "b"}
        for name in others:
            self.env.pop(name, None)
        self.write_env_file(".env", QA_EMAIL=EMAIL, QA_PASSWORD=PASSWORD, **others)
        self.run_login([flow(), submit(), whoami()])
        for call in json.loads((self.root / "calls.json").read_text()):
            self.assertEqual({"QA_EMAIL", "QA_PASSWORD", *others} & set(call["names"]), {"QA_EMAIL", "QA_PASSWORD"})

    def test_an_env_file_that_others_can_read_is_refused_before_any_request(self):
        del self.env["QA_EMAIL"], self.env["QA_PASSWORD"]
        for name in (".env", "muse.env"):
            with self.subTest(name):
                self.write_env_file(name, 0o644, QA_EMAIL=EMAIL, QA_PASSWORD=PASSWORD)
                result = self.run_login([], ok=False)
                self.assertEqual(result.returncode, 1)
                self.assertIn(f"chmod 600 ./{name}", result.stderr)
                (self.root / name).unlink()

    def test_the_environment_wins_over_the_env_file_and_that_over_muse_env(self):
        def values(email, password):
            return {"QA_EMAIL": email, "QA_PASSWORD": password}
        ours, other, blank = values(EMAIL, PASSWORD), values("other@example.test", "other"), values("", "")
        for environment, env_file, muse in (
                (ours, other, other), ({"QA_EMAIL": EMAIL}, values("other@example.test", PASSWORD), other),
                ({}, ours, other), (blank, blank, ours), ({}, values("other@example.test", ""), ours)):
            with self.subTest(environment=environment, env_file=env_file, muse=muse):
                self.env = {**{k: v for k, v in self.env.items() if k not in ours}, **environment}
                self.write_env_file(".env", **env_file)
                self.write_env_file("muse.env", **muse)
                self.run_login([flow(), submit(), whoami()])
                calls = json.loads((self.root / "calls.json").read_text())
                self.assertEqual(calls[1]["submitted"], [EMAIL, PASSWORD])
                (self.root / "calls.json").unlink()  # the mock replays steps by call count

    def test_ordinary_login_preserves_state_and_jar(self):
        result = self.run_login([flow(), submit(), whoami()], "custom/state.json")
        state, _ = self.assert_state(result)
        self.assertEqual(state, self.root / "custom/state.json")

    def test_a_login_takes_productions_host_only_session_cookie(self):
        # Production's Kratos names it __Host-ory_kratos_session, host-only on
        # the dashboard's host (kratos.values.yaml, session.cookie).
        host_only = "#HttpOnly_dashboard.example.test\tFALSE\t/\tTRUE\t0\t__Host-ory_kratos_session\ttest-session\n"
        result = self.run_login([flow(), submit(cookie=host_only), whoami()])
        state, _ = self.assert_state(result, name="__Host-ory_kratos_session")
        cookie = json.loads(state.read_text())["cookies"][0]
        self.assertEqual((cookie["domain"], cookie["path"], cookie["secure"], cookie["httpOnly"]),
                         ("dashboard.example.test", "/", True, True))

    def test_a_cookie_that_only_starts_with_the_name_is_no_session(self):
        other = COOKIE.replace("\tory_kratos_session\t", "\tory_kratos_session_other\t")
        result = self.run_login([flow(), submit(cookie=other), whoami()], ok=False)
        self.assertIn("no Kratos session cookie", result.stderr)

    def test_concurrent_logins_keep_separate_logout_handles(self):
        # w4/343: two hunts in one checkout shared one jar, so one run's
        # --logout revoked the other's session. Each login now gets its own.
        first = self.assert_state(self.run_login([flow(), submit(), whoami()]))
        snapshot = [path.read_bytes() for path in first]
        (self.root / "calls.json").unlink()  # the mock replays steps by call count
        other = submit(cookie=COOKIE.replace("test-session", "other-session"))
        second = self.assert_state(self.run_login([flow(), other, whoami()]), session="other-session")
        self.assertTrue(set(first).isdisjoint(second), (first, second))
        self.assertEqual([path.read_bytes() for path in first], snapshot)

    def test_logout_requires_the_printed_handle(self):
        # A jar at the old shared path is someone else's session: a bare
        # --logout must refuse, not revoke whatever it finds there.
        shared = self.root / ".playwright-mcp/qa-session.jar"
        shared.parent.mkdir(parents=True, exist_ok=True)
        shared.write_text("# Netscape HTTP Cookie File\n" + COOKIE)
        result = self.run_login([], "--logout", ok=False)
        self.assertEqual(result.returncode, 2)
        self.assertIn("requires the path", result.stderr)

    def test_a_phones_logout_revokes_only_its_session_started_after_the_time(self):
        def started(id, at, agent):
            return {"id": id, "authenticated_at": at, "devices": [{"user_agent": agent}]}
        iphone = "Mozilla/5.0 (iPhone; CPU iPhone OS 26_5 like Mac OS X)"
        android = "Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 Chrome/133.0.0.0 Mobile Safari/537.36"
        for option, phone, other in (("--logout-iphone", iphone, android), ("--logout-android", android, iphone)):
            ours = started("ours", "2026-12-21T09:30:05.123456Z", phone)
            others = [started("earlier-phone", "2026-12-21T09:29:59Z", phone),
                      started("later-phone", "2026-12-21T09:33:00Z", phone),
                      started("same-time-other-phone", "2026-12-21T09:30:05Z", other),
                      started("same-time-curl", "2026-12-21T09:30:05Z", "curl/8.7.1")]
            for sessions, revoked in (([*others, ours], True), (others, False),
                                      ([ours, {**ours, "id": "second-run"}], False)):
                with self.subTest(option, sessions=[s["id"] for s in sessions]):
                    (self.root / "calls.json").unlink(missing_ok=True)
                    steps = [flow(), submit(), whoami(),
                             {"url": AUTH + "/sessions?active=true&per_page=250",
                              "headers": ["Accept: application/json"], "body": sessions}]
                    if revoked:
                        steps.append({"url": AUTH + "/sessions/ours", "method": "DELETE", "status": 204})
                    # The temporary login is ended whether or not one matched.
                    result = self.run_login(steps, option, "2026-12-21T09:30:00Z", ok=revoked, cleanup=True)
                    if not revoked:
                        self.assertIn("revoked none", result.stderr)
            (self.root / "calls.json").unlink()
            self.run_login([], option, "today", ok=False)

    def test_challenge_is_encoded_and_json_redirects_finish_consent(self):
        challenge = "opaque/+&? #=%challenge"
        bootstrap = challenge_url(challenge)
        success = SUCCESS + "?client_id=429024F5E608930E2A65EF92591A25CC"
        result = self.run_login([
            flow(bootstrap),
            submit(status=422, body={"redirect_browser_to": OAUTH + "/oauth2/auth?login_verifier=v"}),
            {"url": OAUTH + "/oauth2/auth?login_verifier=v", "status": 302,
             "location": "/oauth2/continue"},
            {"url": OAUTH + "/oauth2/continue", "status": 303,
             "location": DASH + "/auth/consent?consent_challenge=c"},
            {"url": DASH + "/auth/consent?consent_challenge=c", "status": 303,
             "location": OAUTH + "/oauth2/device/verify?consent_verifier=c"},
            {"url": OAUTH + "/oauth2/device/verify?consent_verifier=c", "status": 302,
             "location": success},
            {"url": success, "body": "<html>Authorized</html>"}, whoami(),
        ], "--login-challenge", challenge)
        self.assert_state(result)

    def test_challenge_is_decoded_before_it_is_encoded_into_the_bootstrap(self):
        # Hydra's challenge is base64url, so its "=" padding rides the redirect
        # as "%3D". Pasting that raw value used to be encoded a second time
        # ("%253D") and Kratos answered 400; a decoded value must not change.
        decoded = "abc_-def=="
        for given in (decoded, "abc_-def%3D%3D", "abc_-def%253D%253D"):
            with self.subTest(given=given):
                self.run_login([flow(challenge_url(decoded)), submit(status=307, location=SUCCESS),
                                {"url": SUCCESS}, whoami()], "--login-challenge", given)
                (self.root / "calls.json").unlink()  # the mock replays steps by call count

    def test_post_307_becomes_get_without_forwarding_credentials(self):
        bootstrap = challenge_url()
        self.run_login([flow(bootstrap), submit(status=307, location=SUCCESS),
                        {"url": SUCCESS}, whoami()], "--login-challenge", "test")

    def test_bootstrap_can_redirect_without_a_password_form(self):
        bootstrap = challenge_url()
        self.run_login([flow(bootstrap, status=422, body={"redirect_browser_to": SUCCESS}, cookie=COOKIE),
                        {"url": SUCCESS}, whoami()], "--login-challenge", "test")

    def test_null_bootstrap_reasks_as_browser(self):
        bootstrap = challenge_url()
        self.run_login([
            flow(bootstrap, body="null", cookie=COOKIE),
            {"url": bootstrap, "status": 303, "location": SUCCESS},
            {"url": SUCCESS}, whoami(),
        ], "--login-challenge", "test")

    def test_session_already_available_reasks_as_browser(self):
        # A seeded session that needs no refresh refuses the JSON flow; asked as
        # a browser, Kratos accepts the challenge against it (w8/124).
        bootstrap = challenge_url()
        seed = self.root / "seeded.jar"
        seed.write_text(COOKIE)
        for body in ({"id": "session_already_available"},
                     {"error": {"id": "session_already_available", "code": 400}}):
            with self.subTest(body=body):
                (self.root / "calls.json").unlink(missing_ok=True)
                self.run_login([
                    flow(bootstrap, status=400, body=body),
                    {"url": bootstrap, "status": 303, "location": SUCCESS, "required_cookie": "test-session"},
                    {"url": SUCCESS}, whoami(),
                ], "--login-challenge", "test", "--cookie-jar", str(seed))

    def test_seed_jar_preserves_hydra_cookies_without_modifying_input(self):
        bootstrap = challenge_url()
        seed = self.root / "device.jar"
        original = "# Netscape HTTP Cookie File\n" + (
            "oauth.example.test\tFALSE\t/\tTRUE\t0\toauth_csrf\ttest-hydra-csrf\n")
        seed.write_text(original)
        result = self.run_login([
            flow(bootstrap, required_cookie="test-hydra-csrf"),
            submit(status=422, body={"redirect_browser_to": SUCCESS}),
            {"url": SUCCESS, "required_cookie": "test-hydra-csrf"}, whoami(),
        ], "--login-challenge", "test", "--cookie-jar", str(seed))
        self.assertEqual(seed.read_text(), original)
        _, jar = self.assert_state(result)
        self.assertIn("test-hydra-csrf", jar.read_text())

    def test_continue_with_redirect(self):
        bootstrap = challenge_url()
        self.run_login([flow(bootstrap), submit(body={"continue_with": [
            {"action": "redirect_browser_to", "redirect_browser_to": SUCCESS}]}),
            {"url": SUCCESS}, whoami()], "--login-challenge", "test")

    def test_untrusted_form_action_is_refused_before_password_submission(self):
        response = flow()
        response["body"]["ui"]["action"] = "https://attacker.example.test/login"
        result = self.run_login([response], ok=False)
        self.assertIn("refusing an untrusted login action", result.stderr)

    def test_untrusted_redirects_are_refused(self):
        bootstrap = challenge_url()
        for target in ("https://attacker.example.test/", "file:///tmp/secret",
                       "http://oauth.example.test/", "https://oauth.example.test:8443/",
                       "https://user:password@oauth.example.test/"):
            with self.subTest(target=target):
                (self.root / "calls.json").unlink(missing_ok=True)
                result = self.run_login([flow(bootstrap), submit(status=303, location=target)],
                                        "--login-challenge", "test", ok=False, cleanup=True)
                self.assertIn("refusing an untrusted login redirect", result.stderr)

    def test_refused_challenge_never_falls_back_to_ordinary_login(self):
        bootstrap = challenge_url("expired")
        self.run_login([flow(bootstrap, status=400, body={"error": {"reason": PASSWORD}})],
                       "--login-challenge", "expired", ok=False)

    def test_consent_html_is_not_mistaken_for_completed_authorization(self):
        bootstrap = challenge_url()
        consent = DASH + "/auth/consent?consent_challenge=c"
        result = self.run_login([flow(bootstrap), submit(status=303, location=consent),
                        {"url": consent, "body": "<html>Allow this app?</html>"}],
                       "--login-challenge", "test", ok=False, cleanup=True)
        self.assertIn("endpoint dashboard /auth/consent; query keys: consent_challenge", result.stderr)
        self.assertNotIn("consent_challenge=c", result.stderr)
        self.assertIn("revoked the temporary QA session", result.stderr)

    def test_failed_challenge_never_revokes_a_seeded_session(self):
        bootstrap = challenge_url()
        seed = self.root / "existing.jar"
        seed.write_text(COOKIE)
        result = self.run_login([flow(bootstrap), submit(status=303, location=DASH + "/auth/login"),
                                {"url": DASH + "/auth/login", "body": "<html>Login</html>"}],
                               "--cookie-jar", str(seed), "--login-challenge", "test", ok=False)
        self.assertNotIn("temporary QA session", result.stderr)
        self.assertEqual(seed.read_text(), COOKIE)

    def test_failed_success_landing_and_redirect_loops_are_refused(self):
        bootstrap = challenge_url()
        self.run_login([flow(bootstrap), submit(status=303, location=SUCCESS),
                        {"url": SUCCESS, "status": 403, "body": PASSWORD}],
                       "--login-challenge", "test", ok=False, cleanup=True)
        (self.root / "calls.json").unlink()
        loop = OAUTH + "/loop"
        result = self.run_login([flow(bootstrap), submit(status=303, location=loop)] +
                                [{"url": loop, "status": 302, "location": loop}] * 20,
                                "--login-challenge", "test", ok=False, cleanup=True)
        self.assertIn("exceeded the redirect limit", result.stderr)

    def test_success_landing_with_error_query_is_refused_without_query_values(self):
        bootstrap = challenge_url()
        for query in ("error=private-error-value", "client_id=private-error-value", "client_id=",
                      "client_id=429024F5E608930E2A65EF92591A25CC&error=private-error-value",
                      "client_id=429024F5E608930E2A65EF92591A25CC&client_id=private-error-value"):
            with self.subTest(query=query):
                (self.root / "calls.json").unlink(missing_ok=True)
                target = SUCCESS + "?" + query
                result = self.run_login([flow(bootstrap), submit(status=303, location=target), {"url": target}],
                                        "--login-challenge", "test", ok=False, cleanup=True)
                self.assertIn("endpoint dashboard /auth/device/success; query keys:", result.stderr)
                self.assertNotIn("private-error-value", result.stderr)

    def test_failed_login_does_not_print_server_echo_of_credentials(self):
        self.run_login([flow(), submit(status=400, body={"ui": {"messages": [{"text": PASSWORD}]}}),
                        whoami(401)], ok=False)

    def test_invalid_challenge_options_do_not_contact_kratos(self):
        for args in (("--login-challenge",), ("--login-challenge", ""),
                     ("--cookie-jar",), ("--cookie-jar", ""),
                     ("--login-challenge", "test", "--login-challenge", "again"),
                     ("--login-challenge", "test", "--logout"),
                     ("--logout", "--login-challenge", "test"),
                     ("--cookie-jar", "seed.jar", "--logout")):
            with self.subTest(args=args):
                self.run_login([], *args, ok=False)

    def device_steps(self):
        """bex login's URL to the challenge Hydra issues once the code is confirmed."""
        verify = OAUTH + "/oauth2/device/verify?user_code=ABCD-EFGH"
        page = DASH + "/auth/device?" + urlencode({"device_challenge": "dc/+=", "user_code": "ABCD-EFGH"})
        return verify, [
            {"url": verify, "status": 302, "location": page},
            {"url": DASH + "/auth/device", "status": 302,
             "headers": ["Origin: " + DASH, "Content-Type: application/x-www-form-urlencoded"],
             "form": urlencode({"user_code": "ABCD-EFGH", "device_challenge": "dc/+="}),
             "location": OAUTH + "/oauth2/device/verify?device_verifier=v"},
            {"url": OAUTH + "/oauth2/device/verify?device_verifier=v", "status": 302,
             "location": DASH + "/auth/login?login_challenge=lc"},
        ]

    def test_device_url_pairs_the_code_and_approves_consent_on_its_own_session(self):
        verify, device = self.device_steps()
        bootstrap = challenge_url("lc")
        success = SUCCESS + "?client_id=429024F5E608930E2A65EF92591A25CC"
        result = self.run_login([
            flow(), submit(), whoami(), *device,
            flow(bootstrap, status=400, body={"error": {"id": "session_already_available"}}),
            {"url": bootstrap, "status": 303, "location": OAUTH + "/oauth2/auth?login_verifier=x",
             "required_cookie": "test-session"},
            {"url": OAUTH + "/oauth2/auth?login_verifier=x", "status": 303,
             "location": DASH + "/auth/consent?consent_challenge=c"},
            {"url": DASH + "/auth/consent?consent_challenge=c", "body": consent_page()},
            approval(OAUTH + "/oauth2/device/verify?consent_verifier=c"),
            {"url": OAUTH + "/oauth2/device/verify?consent_verifier=c", "status": 302, "location": success},
            {"url": success, "body": "<html>Authorized</html>"}, whoami(),
        ], "--device-url", verify)
        self.assert_state(result)
        self.assertNotIn("ABCD-EFGH", result.stdout + result.stderr)

    def test_only_the_clis_own_consent_page_is_approved_and_only_once(self):
        bootstrap = challenge_url()
        consent = DASH + "/auth/consent?consent_challenge=c"
        for page, answers in ((consent_page("another-client"), []),
                              (consent_page(), [approval(consent), {"url": consent, "body": consent_page()}])):
            with self.subTest(answers=len(answers)):
                (self.root / "calls.json").unlink(missing_ok=True)
                result = self.run_login([
                    flow(bootstrap), submit(status=307, location=consent), {"url": consent, "body": page}, *answers,
                ], "--login-challenge", "test", ok=False, cleanup=True)
                self.assertIn("did not reach the device success page", result.stderr)

    def test_device_url_that_never_reaches_a_challenge_revokes_the_new_session(self):
        verify, device = self.device_steps()
        device[-1] = {"url": OAUTH + "/oauth2/device/verify?device_verifier=v",
                      "body": "<html>device_error</html>"}
        result = self.run_login([flow(), submit(), whoami(), *device], "--device-url", verify,
                                ok=False, cleanup=True)
        self.assertIn("did not continue the OAuth flow", result.stderr)
        self.assertNotIn("ABCD-EFGH", result.stderr)

    def test_device_url_that_is_not_hydras_verification_page_contacts_nothing(self):
        for url in ("https://evil.example.test/oauth2/device/verify?user_code=x",
                    OAUTH + "/oauth2/auth?user_code=x",
                    OAUTH + "/oauth2/device/verify?user_code=x&redirect=y",
                    "http://oauth.example.test/oauth2/device/verify?user_code=x"):
            with self.subTest(url=url):
                result = self.run_login([], "--device-url", url, ok=False)
                self.assertIn("--device-url must be", result.stderr)

    def test_device_url_refuses_options_it_cannot_combine_with(self):
        verify, _ = self.device_steps()
        for args in (("--device-url",), ("--device-url", ""),
                     ("--device-url", verify, "--login-challenge", "x"),
                     ("--device-url", verify, "--cookie-jar", "seed.jar"),
                     ("--device-url", verify, "--serve"),
                     ("--device-url", verify, "--logout")):
            with self.subTest(args=args):
                self.run_login([], *args, ok=False)

    def test_logout_still_revokes_storage_state(self):
        state = self.root / "state.json"
        state.write_text(json.dumps({"cookies": [{"domain": "auth.example.test", "path": "/",
                         "httpOnly": True, "name": "ory_kratos_session", "value": "test-session"}]}))
        result = self.run_login(revoke_session(), "--logout", str(state))
        self.assertEqual(result.stdout, "ok logged-out\n")

    def test_logout_names_session_files_other_runs_left(self):
        folder = self.root / ".playwright-mcp"
        folder.mkdir()
        day_ago = time.time() - 25 * 3600
        for name, old in (("qa-session-old.jar", True), ("qa-storage-state-old.json", True),
                          ("qa-session-new.jar", False), ("notes.jar", True)):
            (folder / name).write_text(COOKIE)
            if old:
                os.utime(folder / name, (day_ago, day_ago))
        jar = self.root / "session.jar"
        jar.write_text(COOKIE)
        result = self.run_login(revoke_session(), "--logout", str(jar))
        self.assertEqual(result.stdout, "ok logged-out\n")
        self.assertEqual(result.stderr.splitlines()[1:], [
            f"  bash scripts/qa-login.sh --logout {path} && rm -f {path}"
            for path in (".playwright-mcp/qa-session-old.jar", ".playwright-mcp/qa-storage-state-old.json")])
        self.assertNotIn("test-session", result.stderr)
        self.assertEqual(len(list(folder.iterdir())), 4, "a session file was deleted")

    def test_logout_names_old_fixtures_first_and_goes_on_without_them(self):
        # A stand-in for qa-mcp.py, whose own test covers the reading.
        helper = self.root / "scripts/qa-mcp.py"
        jar = self.root / "session.jar"
        self.env["API_PUB"] = "https://api.example.test"
        for code in (0, 3):
            with self.subTest(exit=code):
                (self.root / "calls.json").unlink(missing_ok=True)
                helper.write_text(f"import sys; print('args', *sys.argv[1:-1]); sys.exit({code})")
                jar.write_text(COOKIE)
                result = self.run_login(revoke_session(), "--logout", str(jar))
                self.assertEqual(result.stdout, "ok logged-out\n")
                self.assertIn("--url https://api.example.test/mcp --timeout 15 stale-fixtures --jar", result.stderr)


if __name__ == "__main__":
    unittest.main()
