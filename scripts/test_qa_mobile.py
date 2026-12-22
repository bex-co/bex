#!/usr/bin/env python3
"""Exercise the simulator helper with stand-ins for xcrun, osascript, sips and expo-mcp."""

import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest


SCRIPTS = Path(__file__).resolve().parent
SKILL = SCRIPTS.parent / ".claude/skills/qa-find-bugs-mobile/SKILL.md"
PASSWORD = 'Aa1_"\\~ z'
PHONE = {"name": "iPhone Test", "udid": "UDID-1", "deviceTypeIdentifier": "type-1"}

XCRUN = r'''#!/usr/bin/env python3
import json, os, pathlib, sys
args = sys.argv[2:]
here = pathlib.Path(os.environ["FAKE"])
if args[:2] == ["list", "devices"]:
    print((here / "devices.json").read_text())
elif args[:2] == ["list", "devicetypes"]:
    print(json.dumps({"devicetypes": [{"identifier": "type-1", "bundlePath": str(here / "type")}]}))
elif args[0] == "io":
    # A PNG header is all the helper reads: 1206x2622 pixels.
    pathlib.Path(args[3]).write_bytes(b"\x89PNG\r\n\x1a\n" + b"\0\0\0\rIHDR" + (1206).to_bytes(4, "big") + (2622).to_bytes(4, "big"))
'''
RECORDER = r'''#!/usr/bin/env python3
import json, os, pathlib, sys
name = pathlib.Path(sys.argv[0]).name
here = pathlib.Path(os.environ["FAKE"])
stdin = sys.stdin.read() if name == "osascript" else ""
(here / (name + ".json")).write_text(json.dumps({"argv": sys.argv[1:], "stdin": stdin}))
error = os.environ.get("FAKE_ERROR")
if error and name == "osascript":
    sys.exit(error)
'''
NODE = r'''#!/usr/bin/env python3
import json, os, sys
for line in sys.stdin:
    message = json.loads(line)
    if "id" not in message:
        continue
    params = message["params"]
    if message["method"] == "tools/call":
        found = params["arguments"].get("testID") != "missing"
        result = {"content": [{"type": "text", "text": json.dumps({"success": found, "arguments": params["arguments"]})}]}
    else:
        result = {}
    print(json.dumps({"jsonrpc": "2.0", "id": message["id"], "result": result}), flush=True)
'''


class QAMobileTest(unittest.TestCase):
    def setUp(self):
        self.root = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.root)
        for directory in ("scripts", "bin", "type/Contents/Resources", "tools/expo-mcp/node_modules/expo-mcp/bin"):
            (self.root / directory).mkdir(parents=True)
        for script in ("qa-mobile.py", "qa-login.sh"):
            shutil.copy(SCRIPTS / script, self.root / "scripts")
        (self.root / "tools/expo-mcp/node_modules/expo-mcp/bin/expo-mcp.mjs").touch()
        (self.root / "type/Contents/Resources/profile.plist").write_text(
            '<?xml version="1.0"?><plist version="1.0"><dict><key>mainScreenScale</key><real>3</real></dict></plist>')
        for name, body in {"xcrun": XCRUN, "osascript": RECORDER, "sips": RECORDER, "node": NODE}.items():
            stub = self.root / "bin" / name
            stub.write_text(body)
            stub.chmod(0o755)
        self.boot(PHONE)

    def boot(self, *phones):
        (self.root / "devices.json").write_text(json.dumps({"devices": {
            "com.apple.CoreSimulator.SimRuntime.iOS-26-5": phones,
            "com.apple.CoreSimulator.SimRuntime.watchOS-26-5": [{"name": "Watch", "udid": "W"}]}}))

    def run_command(self, *argv, **env):
        return subprocess.run(argv, capture_output=True, text=True, timeout=30, cwd=self.root, env={
            "PATH": f"{self.root / 'bin'}:{os.environ['PATH']}", "HOME": str(self.root), "FAKE": str(self.root), **env})

    def helper(self, *args, **env):
        return self.run_command(sys.executable, "scripts/qa-mobile.py", *args, **env)

    def recorded(self, name):
        return json.loads((self.root / f"{name}.json").read_text())

    def test_type_field_types_the_credential_without_showing_it(self):
        result = self.run_command("bash", "scripts/qa-login.sh", "--type-field", "password",
                                  QA_EMAIL="qa@example.test", QA_PASSWORD=PASSWORD)
        self.assertEqual(result.returncode, 0, result.stderr)
        sent = self.recorded("osascript")
        self.assertNotIn(PASSWORD, result.stdout + result.stderr + "".join(sent["argv"]))
        self.assertEqual(json.loads(sent["stdin"])["keys"], [
            [0, False, True], [51, False, False],  # Command-A, Delete: a retry replaces the field
            [0, True, False], [0, False, False], [18, False, False], [27, True, False], [39, True, False],
            [42, False, False], [50, True, False], [49, False, False], [6, False, False]])

    def test_a_failure_never_quotes_the_typed_value(self):
        leak = self.helper("type", "--env", "QA_PASSWORD", QA_PASSWORD=PASSWORD, FAKE_ERROR=f"syntax error near {PASSWORD}")
        self.assertEqual(leak.returncode, 1)
        self.assertNotIn(PASSWORD, leak.stdout + leak.stderr)
        reason = self.helper("type", "x", FAKE_ERROR="execution error: Error: QA: another app took the front")
        self.assertIn("another app took the front", reason.stderr)
        untypable = self.helper("type", "--env", "QA_PASSWORD", QA_PASSWORD="pässword")
        self.assertEqual(untypable.returncode, 1)
        self.assertNotIn("ä", untypable.stderr)

    def test_type_field_accepts_only_the_two_credentials(self):
        for argument in ((), ("QA_PASSWORD",)):
            result = self.run_command("bash", "scripts/qa-login.sh", "--type-field", *argument)
            self.assertEqual(result.returncode, 2)
        self.assertEqual(self.helper("type", "--env", "UNSET_NAME").returncode, 1)

    def test_only_the_one_booted_iphone_is_driven(self):
        for phones in ((), (PHONE, {**PHONE, "name": "Other", "udid": "UDID-2"})):
            self.boot(*phones)
            result = self.helper("tap", "1", "2")
            self.assertEqual(result.returncode, 1)
            self.assertIn("exactly one booted iOS simulator", result.stderr)

    def test_a_screenshot_is_one_pixel_per_point(self):
        result = self.helper("screenshot", str(self.root / "shot.png"))
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("402x874 points", result.stdout)
        self.assertEqual(self.recorded("sips")["argv"][:3], ["-z", "874", "402"])

    def test_a_drag_carries_the_screen_size_in_points(self):
        self.assertEqual(self.helper("drag", "201", "700", "201", "300").returncode, 0)
        self.assertEqual(json.loads(self.recorded("osascript")["stdin"])["drag"],
                         {"x1": 201, "y1": 700, "x2": 201, "y2": 300, "width": 402, "height": 874})

    def test_tap_reports_a_test_id_that_is_not_on_screen(self):
        hit = self.helper("tap", "--id", "resource-search")
        self.assertEqual(hit.returncode, 0, hit.stderr)
        self.assertIn('"platform": "ios"', hit.stdout)
        self.assertEqual(self.helper("tap", "--id", "missing").returncode, 1)
        self.assertEqual(self.helper("tap", "1").returncode, 2)

    def test_the_skill_names_only_commands_the_helper_has(self):
        usage = self.helper("--help").stdout
        named = {line.split("scripts/qa-mobile.py ")[1].split()[0]
                 for line in map(str.strip, SKILL.read_text().splitlines()) if line.startswith("python3 scripts/qa-mobile.py ")}
        self.assertTrue(named)
        for command in named:
            self.assertIn(f"  {command} ", usage)


if __name__ == "__main__":
    unittest.main()
