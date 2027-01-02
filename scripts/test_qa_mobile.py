#!/usr/bin/env python3
"""Exercise the simulator helper with stand-ins for the macOS tools and expo-mcp."""

import json
import os
from pathlib import Path
import plistlib
import shutil
import signal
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
if args[-1] == "--show-sdk-platform-path":
    print(here / "platform")
elif "clang" in args:
    with open(here / "builds", "a") as builds:
        builds.write("built\n")
    source = next(arg for arg in args if arg.endswith(".m"))
    (here / "built.m").write_text(pathlib.Path(source).read_text())
    if os.environ.get("FAKE_BUILD_FAILS"):
        sys.exit("error: no such module")
    pathlib.Path(args[args.index("-o") + 1]).touch()
elif args[:2] == ["list", "devices"]:
    print((here / "devices.json").read_text())
elif args[:2] == ["list", "devicetypes"]:
    print(json.dumps({"devicetypes": [{"identifier": "type-1", "bundlePath": str(here / "type")}]}))
elif args[0] == "spawn":
    assert args[1:] == ["UDID-1", "launchctl", "list"], args
    # Each listing shows the next daemon, as launchd starts a new one for the one that ended.
    pid, *later = (here / "daemons").read_text().split()
    (here / "daemons").write_text(" ".join(later))
    print(f"PID\tStatus\tLabel\n1\t0\tcom.apple.SpringBoard\n{pid}\t0\tcom.apple.testmanagerd")
elif args[0] == "io":
    # The test's directory stands for the external volume simctl cannot write to.
    if pathlib.Path(args[3]).resolve().is_relative_to(here.resolve()):
        sys.exit("NSCocoaErrorDomain, code=513")
    # A PNG header is all the helper reads: 1206x2622 pixels.
    pathlib.Path(args[3]).write_bytes(b"\x89PNG\r\n\x1a\n" + b"\0\0\0\rIHDR" + (1206).to_bytes(4, "big") + (2622).to_bytes(4, "big"))
'''
RECORDER = r'''#!/usr/bin/env python3
import json, os, pathlib, sys
name = pathlib.Path(sys.argv[0]).name
here = pathlib.Path(os.environ["FAKE"])
if name == "osascript" and "-l" not in sys.argv:
    sys.exit(print((here / "front").read_text()))
stdin = sys.stdin.read() if name == "osascript" else ""
(here / (name + ".json")).write_text(json.dumps({"argv": sys.argv[1:], "stdin": stdin}))
if name == "osascript" and "FAKE_MEANWHILE" in os.environ:
    state, value = os.environ["FAKE_MEANWHILE"].split("=")
    (here / state).write_text(value)
error = os.environ.get("FAKE_ERROR")
if error and name == "osascript":
    sys.exit(error)
'''
IOREG = r'''#!/usr/bin/env python3
import os, pathlib, plistlib, sys
here = pathlib.Path(os.environ["FAKE"])
user = {"kCGSSessionOnConsoleKey": True}
if (here / "holder").exists():
    user["kCGSSessionSecureInputPID"] = 99994
sys.stdout.buffer.write(plistlib.dumps({"IOConsoleLocked": (here / "locked").exists(), "IOConsoleUsers": [user]}))
'''
PS = r'''#!/usr/bin/env python3
import os, pathlib, sys
assert sys.argv[1:] == ["-o", "comm=", "-p", "99994"], sys.argv
print((pathlib.Path(os.environ["FAKE"]) / "holder").read_text())
'''
# Settings of the Simulator: another device's keyboard is off, and FAKE_KEYBOARD is this one's setting.
DEFAULTS = r'''#!/usr/bin/env python3
import os, plistlib, sys
assert sys.argv[1:] == ["export", "com.apple.iphonesimulator", "-"], sys.argv
devices = {"UDID-2": {"ConnectHardwareKeyboard": False}}
if "FAKE_KEYBOARD" in os.environ:
    devices["UDID-1"] = {"ConnectHardwareKeyboard": os.environ["FAKE_KEYBOARD"] == "on"}
sys.stdout.buffer.write(plistlib.dumps({"DevicePreferences": devices}))
'''
LSOF = r'''#!/usr/bin/env python3
import os, sys
assert sys.argv[1:4] == ["-a", "-U", "-p"], sys.argv
print(f"p{sys.argv[4]}\n" + os.environ.get("FAKE_SOCKETS", "f3"))
'''
HOLDER, OTHER = "99994", "1"
SECURITY_AGENT = "/System/Library/Security.framework/SecurityAgent.bundle/Contents/MacOS/SecurityAgent"
XCODEBUILD = r'''#!/usr/bin/env python3
import json, os, pathlib, sys
if sys.argv[1:] == ["-version"]:
    sys.exit(print(os.environ.get("FAKE_XCODE", "Xcode 1.0")))
sent = {name[12:]: value for name, value in os.environ.items() if name.startswith("TEST_RUNNER_")}
(pathlib.Path(os.environ["FAKE"]) / "xcodebuild.json").write_text(json.dumps({"argv": sys.argv[1:], "sent": sent}))
with open(pathlib.Path(os.environ["FAKE"]) / "touches", "a+") as touches:
    touches.write("touch\n")
    touches.seek(0)
    count = len(touches.readlines())
if "FAKE_OUTPUT" in os.environ:
    print(os.environ["FAKE_OUTPUT"])
if count <= int(os.environ.get("FAKE_NEVER_BEGINS", 0)):
    sys.exit("""Failed to initialize for UI testing: (null)
Testing failed:
	Runner (56564) encountered an error (Early unexpected exit, operation never finished bootstrapping - no restart will \
be attempted. (Underlying Error: Test crashed with signal kill while preparing to run tests.))

** TEST EXECUTE FAILED **""")
if os.environ.get("FAKE_TEST_FAILS") == "silently":
    sys.exit(65)
if os.environ.get("FAKE_TEST_FAILS"):
    sys.exit("Testing failed:\nTouch.m:9: error: -[Touch testTouch] : ((view) is true) failed - no such view")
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
# An emulator whose shell is sh, with a finger and settings that note what they are asked, and one text field on the
# screen, which field.json holds, unless the file screen does. The helper passes it no FAKE.
ADB = r'''#!/usr/bin/env python3
import json, os, pathlib, subprocess, sys
from xml.etree import ElementTree
here = pathlib.Path(sys.argv[0]).resolve().parent.parent
looks = sys.argv[3:] == ["exec-out", "uiautomator", "dump", "/dev/tty"]
assert looks or sys.argv[3:] == ["shell"], sys.argv
line = "" if looks else sys.stdin.read()
with open(here / "adb", "a") as calls:
    calls.write(json.dumps({"argv": sys.argv[1:], "names": list(os.environ)}) + "\n")
if (here / "offline").exists():
    sys.exit(f"adb: device offline, sh: {line or (here / 'field.json').read_text()}")
if not looks:
    path = f"{here / 'android'}:{os.environ['PATH']}"
    sys.exit(subprocess.run(["sh"], input=line, text=True, env={**os.environ, "PATH": path}).returncode)
if (here / "screen").exists():
    sys.exit(print((here / "screen").read_text()))
field = json.loads((here / "field.json").read_text())
if field["busy"]:
    field["busy"] -= 1
    (here / "field.json").write_text(json.dumps(field))
    sys.exit(print("ERROR: could not get idle state."))
shown = "\u2022" * len(field["text"]) if field["dots"] else field["text"]
screen = ElementTree.Element("hierarchy")
# In Chrome the page around the field can have the focus too.
for name, text, focused in (("widget.FrameLayout", "Web View", True), ("widget.EditText", shown, field["focused"])):
    ElementTree.SubElement(screen, "node", {
        "class": f"android.{name}", "text": text or field["hint"], "hint": field["hint"], "package": "com.example",
        "resource-id": field["id"], "password": field["password"], "focused": str(focused).lower()})
print(ElementTree.tostring(screen, encoding="unicode") + "UI hierchary dumped to: /dev/tty")
'''
ANDROID = r'''#!/usr/bin/env python3
import json, pathlib, sys
here = pathlib.Path(sys.argv[0]).resolve().parent.parent
step = [pathlib.Path(sys.argv[0]).name, *sys.argv[1:]]
with open(here / "steps", "a") as steps:
    steps.write(json.dumps(step) + "\n")
field = json.loads((here / "field.json").read_text())
if step[:2] == ["input", "keyevent"]:
    # Delete, which takes one letter when it overtakes Control-A.
    field["text"] = field["text"][:-1] if field["overtaken"] else ""
    field["overtaken"] = max(0, field["overtaken"] - 1)
elif step[:2] == ["input", "text"]:
    # A letter that the emulator swallows is lost for each number in swallows, counted from the first one typed.
    for letter in step[2].replace("%s", " "):
        field["typed"] += 1
        if field["typed"] not in field["swallows"]:
            field["text"] += letter
    field.update(field["then"])
(here / "field.json").write_text(json.dumps(field))
'''

# Plays the helper's osascript script on a clock of its own and prints when each letter goes down, and into which window.
# WINDOWS holds the ones the Simulator has open, the front one first.
MACOS = r'''
let now = 0;
const letters = [], shift = 56, command = 55;
const delay = (seconds) => { now += seconds; };
const ObjC = { import() {}, bindFunction() {} };
const windows = JSON.parse(process.env.WINDOWS);
let front = windows[0];
const names = ["Minimize", null, ...windows];
const items = Object.assign(names.map((name) => ({ click() { front = name; } })), { name: () => names });
const Application = () => ({ activate() {}, processes: { whose: () => [{
  bundleIdentifier: () => "com.apple.iphonesimulator",
  menuBars: [{ menuBarItems: { byName: () => ({ menus: [{ menuItems: items }] }) } }] }] } });
const $ = Object.assign(() => null, {
  NSString: { alloc: { initWithDataEncoding: (text) => ({ js: text }) } },
  NSFileHandle: { fileHandleWithStandardInput: {
    get readDataToEndOfFile() { return require("fs").readFileSync(0, "utf8"); } } },
  NSRunningApplication: { runningApplicationsWithBundleIdentifier: () => ({ js: [{ processIdentifier: 1 }] }) },
  AXIsProcessTrusted: () => true,
  CGEventCreateKeyboardEvent: (source, key, down) => ({ key, down }),
  CGEventSetFlags() {},
  CGEventPostToPid(pid, { key, down }) { if (down && key !== shift && key !== command) letters.push([now, front]); },
});
process.on("exit", () => console.log(JSON.stringify(letters)));
process.on("uncaughtException", (error) => { console.error(String(error)); process.exitCode = 1; });
'''


class QAMobileTest(unittest.TestCase):
    def setUp(self):
        self.root = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.root)
        runner = "platform/Developer/Library/Xcode/Agents/XCTRunner.app"
        for directory in ("scripts", "bin", "type/Contents/Resources", "tools/expo-mcp/node_modules/expo-mcp/bin",
                          "mobile", "android", runner):
            (self.root / directory).mkdir(parents=True)
        (self.root / runner / "Info.plist").write_bytes(plistlib.dumps({"CFBundleExecutable": "$(WRAPPEDPRODUCTNAME)"}))
        for script in ("qa-mobile.py", "qa-login.sh"):
            shutil.copy(SCRIPTS / script, self.root / "scripts")
        (self.root / "tools/expo-mcp/node_modules/expo-mcp/bin/expo-mcp.mjs").touch()
        (self.root / "mobile/app.json").write_text('{"expo": {"ios": {"bundleIdentifier": "co.example.app"}}}')
        (self.root / "type/Contents/Resources/profile.plist").write_text(
            '<?xml version="1.0"?><plist version="1.0"><dict><key>mainScreenScale</key><real>3</real></dict></plist>')
        for name, body in {"xcrun": XCRUN, "osascript": RECORDER, "sips": RECORDER, "node": NODE,
                           "ioreg": IOREG, "ps": PS, "lsof": LSOF, "defaults": DEFAULTS, "xcodebuild": XCODEBUILD,
                           "adb": ADB, "../android/input": ANDROID, "../android/settings": ANDROID}.items():
            stub = self.root / "bin" / name
            stub.write_text(body)
            stub.chmod(0o755)
        self.boot(PHONE)
        self.field()

    def field(self, **state):
        """Put this field on the emulator's screen, with nothing asked of the emulator so far."""
        (self.root / "steps").write_text("")
        (self.root / "field.json").write_text(json.dumps({
            "text": "", "hint": "Password", "id": "password", "password": "true", "focused": True, "dots": False,
            "busy": 0, "overtaken": 0, "typed": 0, "swallows": [], "then": {}, **state}))

    def steps(self, *kind):
        """What the emulator was asked to do, or only its steps of this kind."""
        steps = [json.loads(line) for line in (self.root / "steps").read_text().splitlines()]
        return [step for step in steps if step[:len(kind)] == list(kind)]

    def boot(self, *phones):
        (self.root / "devices.json").write_text(json.dumps({"devices": {
            "com.apple.CoreSimulator.SimRuntime.iOS-26-5": phones,
            "com.apple.CoreSimulator.SimRuntime.watchOS-26-5": [{"name": "Watch", "udid": "W"}]}}))

    def run_command(self, *argv, **env):
        return subprocess.run(argv, capture_output=True, text=True, timeout=30, cwd=self.root, env={
            "PATH": f"{self.root / 'bin'}:{os.environ['PATH']}", "HOME": str(self.root), "FAKE": str(self.root), **env})

    def helper(self, *args, **env):
        return self.run_command(sys.executable, "scripts/qa-mobile.py", *args, **env)

    def android(self, *args):
        return self.helper(*args, QA_ANDROID_SERIAL="emulator-5588")

    def recorded(self, name):
        return json.loads((self.root / f"{name}.json").read_text())

    def play(self, text, *windows):
        """What `type TEXT` does with these windows open: ([when a letter goes down, its window] each, stderr)."""
        self.assertEqual(self.helper("type", text).returncode, 0)
        sent = self.recorded("osascript")
        script = sent["argv"][sent["argv"].index("-e") + 1]
        played = subprocess.run([shutil.which("node"), "-e", f"{MACOS}{script}\nrun();"], input=sent["stdin"],
                                capture_output=True, text=True, timeout=30,
                                env={**os.environ, "WINDOWS": json.dumps(windows)})
        self.assertEqual(played.returncode, 1 if played.stderr else 0, played.stderr)
        return json.loads(played.stdout), played.stderr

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

    def type_field(self, password, serial="emulator-5588"):
        return self.run_command("bash", "scripts/qa-login.sh", "--type-field", "password", QA_ANDROID_SERIAL=serial,
                                QA_EMAIL="qa@example.test", QA_PASSWORD=password)

    def test_type_field_types_into_the_named_emulator_of_a_locked_mac_without_showing_it(self):
        (self.root / "locked").touch()
        for password in (PASSWORD, "a%sb% s%%s%", "'$(id)`id`$HOME'\\;&|<>*", "-d 5"):
            self.field(text="an old one", overtaken=2)
            result = self.type_field(password)
            self.assertEqual((result.returncode, result.stdout), (0, "emulator-5588\ntyped\n"), result.stderr)
            self.assertEqual(self.recorded("field")["text"], password)
            before = [["input", "keycombination", "113", "29"], ["input", "keyevent", "67"]] * 3 + [
                ["settings", "put", "system", "show_password", "0"]]
            self.assertEqual(self.steps()[:len(before)], before)
            self.assertEqual({tuple(step[:2]) for step in self.steps()[len(before):]}, {("input", "text")})
        for call in map(json.loads, (self.root / "adb").read_text().splitlines()):
            self.assertIn(call["argv"], (["-s", "emulator-5588", "shell"],
                                         ["-s", "emulator-5588", "exec-out", "uiautomator", "dump", "/dev/tty"]))
            # An adb that starts its server leaves it running with this environment.
            self.assertFalse([name for name in call["names"] if name.startswith("QA_")])
        self.assertFalse((self.root / "osascript.json").exists())

    def test_a_busy_emulator_gets_the_text_in_parts_that_arrive_before_android_drops_them(self):
        text = "Rewrite the billing page so that every invoice shows its currency"
        self.assertEqual(self.android("type", text).returncode, 0)
        self.assertLessEqual(max(len(step[2]) for step in self.steps("input", "text")), 8)

    def assert_failed_in_silence(self, result, reason, *secrets):
        """It gives this reason, does not say "typed", and tells neither the text nor how long it is."""
        self.assertEqual((result.returncode, result.stdout), (1, ""), result.stderr)
        self.assertIn(reason, result.stderr)
        self.assertNotRegex(result.stderr, r"\d")
        for secret in secrets:
            self.assertNotIn(secret, result.stderr)

    def test_a_field_that_swallows_a_part_is_cleared_and_filled_once_more(self):
        for swallows in ([1], [2, 3], [6]):
            self.field(text="old", swallows=swallows)
            result = self.type_field("s3cret")
            self.assertEqual((result.returncode, result.stdout), (0, "emulator-5588\ntyped\n"), result.stderr)
            self.assertEqual(self.recorded("field")["text"], "s3cret")

    def test_a_text_that_never_arrives_whole_is_not_typed_and_no_output_has_it(self):
        for password in ("true", "false"):
            self.field(password=password, swallows=[1, 12])  # the first letter, and then the last one
            result = self.type_field("s3cret")
            self.assert_failed_in_silence(result, "only a part of the text arrived", "3cret", "s3cre")
            self.assertEqual(len(self.steps("input", "text")), 2)

    def test_what_cannot_be_checked_is_not_typed(self):
        for state, reason in (({"dots": True}, "only dots"), ({"hint": "s3cret"}, "a hint that says the same"),
                              ({"then": {"busy": 3}}, "a screen that keeps changing"),
                              ({"then": {"focused": False}}, "the focus left the field")):
            self.field(**state)
            result = self.type_field("s3cret")
            self.assert_failed_in_silence(result, "could not check what arrived", "s3cret")
            self.assertIn(reason, result.stderr)
        # A screen that comes to rest is checked.
        self.field(then={"busy": 0}, busy=2)
        self.assertEqual(self.type_field("s3cret").returncode, 0)

    def test_a_password_is_not_typed_again_into_another_field(self):
        for other in ({"password": "false"}, {"id": "email"}):
            self.field(swallows=[1], then=other)
            self.assert_failed_in_silence(self.type_field("s3cret"), "the focus left the field", "3cret")
            self.assertEqual(len(self.steps("input", "text")), 1)

    def test_nothing_is_typed_without_a_focused_field_or_into_one_that_does_not_clear(self):
        for state, reason in (({"focused": False}, "no text field on the screen has the focus; nothing was typed"),
                              ({"text": "a former one", "overtaken": 9}, "still holds something")):
            self.field(**state)
            self.assert_failed_in_silence(self.type_field("s3cret"), reason, "s3cret", "former")
            self.assertEqual(self.steps("input", "text"), [])

    def test_without_clear_the_text_joins_what_the_field_holds(self):
        self.field(text="old, ")
        self.assertEqual(self.android("type", "new").returncode, 0)
        self.assertEqual(self.recorded("field")["text"], "old, new")
        self.field(text="old, ", swallows=[1])
        self.assert_failed_in_silence(self.android("type", "new"), "only a part of the text arrived", "old", "ew")
        self.assertEqual(self.recorded("field")["text"], "old, ew")
        self.field(swallows=[1])
        self.assertEqual(self.android("type", "new").returncode, 0)
        self.assertEqual(self.recorded("field")["text"], "new")

    def test_nothing_is_typed_into_a_real_phone_or_if_a_us_keyboard_cannot_type_it(self):
        for serial, password in (("R5CT1234567", PASSWORD), ("", PASSWORD), ("emulator-5588", "pässword")):
            result = self.type_field(password, serial)
            self.assertEqual(result.returncode, 1, serial)
            self.assertIn("nothing was", result.stderr)
            self.assertNotIn(password, result.stdout + result.stderr)
            self.assertNotIn("typed\n", result.stdout)
        self.assertFalse((self.root / "adb").exists())
        self.assertFalse((self.root / "osascript.json").exists())

    def test_a_failure_of_adb_is_named_without_its_message(self):
        (self.root / "offline").touch()
        self.field(text="s3cret")
        for result in (self.type_field("s3cret"), self.android("read")):
            self.assertEqual((result.returncode, result.stdout), (1, ""))
            self.assertIn("adb failed on emulator-5588", result.stderr)
            self.assertNotIn("s3cret", result.stderr)
            self.assertNotIn("offline", result.stderr)

    def test_read_shows_the_emulators_screen_but_not_what_a_password_field_holds(self):
        node = '<node text="{}" content-desc="{}" hint="{}" password="{}" focused="{}" bounds="{}" />'
        nodes = [("", "", "", "false", "false", "[0,0][1080,2400]"),
                 ("Deploy &gt;\nlatest", "", "", "false", "false", "[0,10][100,30]"),
                 ("\ue900", "", "", "false", "false", "[0,10][20,30]"),
                 ("off screen", "", "", "false", "false", "[0,0][0,0]"),
                 ("s3cret", "", "Password", "true", "true", "[126,132][1080,321]"),
                 ("", "Show password", "", "false", "false", "[900,132][1000,321]")]
        (self.root / "screen").write_text(
            "<?xml version='1.0' encoding='UTF-8' standalone='yes' ?><hierarchy rotation=\"0\">"
            + "".join(node.format(*values) for values in nodes) + "</hierarchy>UI hierchary dumped to: /dev/tty")
        result = self.android("read")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.stdout.splitlines(), [
            "50 20 Deploy > latest", "603 226 (hidden) / Password [focused]", "950 226 Show password"])
        (self.root / "screen").write_text("ERROR: could not get idle state.")
        busy = self.android("read")
        self.assertEqual((busy.returncode, busy.stdout), (1, ""))
        self.assertIn("a screen that keeps changing", busy.stderr)
        self.assertIn("must name an emulator", self.helper("read").stderr)

    def test_typing_leaves_the_apps_own_fields_time_for_each_letter(self):
        letters, _ = self.play("East-1", "iPhone Test \u2013 iOS 26.5")
        self.assertEqual(len(letters), 6)
        for (before, _), (after, _) in zip(letters, letters[1:]):
            self.assertGreaterEqual(after - before, 0.09)

    def test_without_a_window_of_the_device_nothing_is_typed_and_the_window_is_named(self):
        for title in ("iPhone Test", "iPhone Test \u2013 iOS 26.5", "iPhone Test \u2013 External Display"):
            letters, error = self.play("abc", "Apple Watch \u2013 watchOS 26.5", title)
            self.assertEqual(([window for _, window in letters], error), ([title] * 3, ""))
        for windows in ((), ("iPhone Test Pro \u2013 iOS 26.5",)):
            letters, error = self.play("abc", *windows)
            self.assertEqual(letters, [], windows)
            result = self.helper("type", "abc", FAKE_ERROR=error)
            self.assertEqual(result.returncode, 1)
            self.assertIn("no window of iPhone Test; open it with File > Open Simulator > iPhone Test", result.stderr)
            self.assertNotIn("typed", result.stdout)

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
        self.assertTrue((self.root / "shot.png").read_bytes().startswith(b"\x89PNG"))
        unwritable = self.helper("screenshot", str(self.root / "missing/shot.png"))
        self.assertEqual(unwritable.returncode, 1)
        self.assertIn("error: could not write", unwritable.stderr)

    def test_a_drag_runs_in_the_simulator_of_a_locked_mac_and_is_built_once(self):
        (self.root / "locked").touch()

        def checkout():
            return {path for name in ("scripts", "tools", "mobile") for path in (self.root / name).rglob("*")}

        def builds():
            return len((self.root / "builds").read_text().splitlines())

        before = checkout()
        for _ in range(2):
            result = self.helper("drag", "201", "700", "201", "300")
            self.assertEqual(result.returncode, 0, result.stderr)
        self.assertFalse((self.root / "osascript.json").exists())
        run = self.recorded("xcodebuild")
        self.assertEqual(run["sent"], {"X1": "201.0", "Y1": "700.0", "X2": "201.0", "Y2": "300.0"})
        self.assertIn("platform=iOS Simulator,id=UDID-1", run["argv"])
        xctestrun = Path(run["argv"][run["argv"].index("-xctestrun") + 1])
        test = plistlib.loads(xctestrun.read_bytes())["Touch"]
        host = Path(test["TestHostPath"].replace("__TESTROOT__", str(xctestrun.parent)))
        self.assertTrue((host / "PlugIns/Touch.xctest/Touch").exists())
        info = plistlib.loads((host / "Info.plist").read_bytes())
        self.assertEqual(info["CFBundleExecutable"], "XCTRunner")
        self.assertEqual(info["CFBundleIdentifier"], test["TestHostBundleIdentifier"])
        # Its results go with the command, and nothing lands in the checkout.
        self.assertFalse(Path(run["argv"][run["argv"].index("-derivedDataPath") + 1]).exists())
        self.assertEqual(checkout(), before)
        self.assertEqual(builds(), 1)
        self.assertEqual(self.helper("drag", "1", "2", "3", "4", FAKE_XCODE="Xcode 2.0").returncode, 0)
        self.assertEqual(builds(), 2)
        # Under the same id, the simulator can go on running the build it already has.
        hosts = [plistlib.loads(path.read_bytes())["Touch"]["TestHostBundleIdentifier"]
                 for path in (self.root / "Library/Caches/bex-qa-mobile").glob("*/touch.xctestrun")]
        self.assertEqual(len(set(hosts)), 2)

    def test_a_drag_that_fails_says_why_and_a_failed_build_is_not_kept(self):
        broken = self.helper("drag", "1", "2", "3", "4", FAKE_BUILD_FAILS="1")
        self.assertEqual(broken.returncode, 1)
        self.assertIn("could not build the touch test: error: no such module", broken.stderr)
        self.assertEqual(list((self.root / "Library/Caches/bex-qa-mobile").iterdir()), [])
        failed = self.helper("drag", "1", "2", "3", "4", FAKE_TEST_FAILS="1")
        self.assertEqual(failed.returncode, 1)
        self.assertIn("the touch test failed: no such view", failed.stderr)
        silent = self.helper("drag", "1", "2", "3", "4", FAKE_TEST_FAILS="silently")
        self.assertEqual(silent.returncode, 1)
        self.assertIn("the touch test failed: xcodebuild exited 65 and gave no reason", silent.stderr)

    def test_a_turn_runs_in_the_simulator_of_a_locked_mac(self):
        (self.root / "locked").touch()
        # The numbers are UIKit's, for the side that the top of the device goes to.
        for side, number in (("landscape-left", "3"), ("landscape-right", "4"), ("portrait", "1")):
            result = self.helper("turn", side)
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertTrue(result.stdout.endswith("\nturned\n"), result.stdout)
            self.assertEqual(self.recorded("xcodebuild")["sent"], {"TURN": number})
        self.assertIn('sent[@"TURN"]', (self.root / "built.m").read_text())
        self.assertFalse((self.root / "osascript.json").exists())
        failed = self.helper("turn", "portrait", FAKE_TEST_FAILS="1")
        self.assertEqual(failed.returncode, 1)
        self.assertIn("the touch test failed: no such view", failed.stderr)
        self.assertNotIn("turned", failed.stdout)
        for side in ((), ("landscape",)):
            self.assertEqual(self.helper("turn", *side).returncode, 2, side)

    def touch_with_daemons(self, **env):
        """A tap, how often it ran the touch test, and how each of two test daemons in a row ended (None: it runs)."""
        daemons = [subprocess.Popen(["sleep", "60"]) for _ in range(2)]
        try:
            (self.root / "daemons").write_text(" ".join(str(daemon.pid) for daemon in daemons))
            (self.root / "touches").unlink(missing_ok=True)
            result = self.helper("tap", "1", "2", **env)
            ends = []
            for daemon in daemons:
                try:
                    ends.append(daemon.wait(0.5))
                except subprocess.TimeoutExpired:
                    ends.append(None)
            return result, len((self.root / "touches").read_text().splitlines()), ends
        finally:
            for daemon in daemons:
                daemon.kill()
                daemon.wait()

    def test_a_touch_that_never_began_is_tried_once_more_with_a_new_test_daemon(self):
        again, touches, daemons = self.touch_with_daemons(FAKE_NEVER_BEGINS="1")
        self.assertEqual((again.returncode, touches, daemons), (0, 2, [-signal.SIGTERM, None]), again.stderr)
        self.assertIn("restarted the simulator's test daemon", again.stdout)
        self.assertTrue(again.stdout.endswith("\ntapped\n"), again.stdout)
        failed, touches, daemons = self.touch_with_daemons(FAKE_NEVER_BEGINS="2")
        self.assertEqual((failed.returncode, touches, daemons), (1, 2, [-signal.SIGTERM, None]))
        self.assertIn("the touch test failed: Runner (56564) encountered an error (Early unexpected exit", failed.stderr)
        self.assertNotIn("tapped", failed.stdout)

    def test_a_touch_is_not_repeated_if_it_may_have_been_sent_or_the_daemon_serves_another_test(self):
        never = "operation never finished bootstrapping"
        for env, reason in (
                ({"FAKE_TEST_FAILS": "1"}, "no such view"),
                ({"FAKE_NEVER_BEGINS": "1", "FAKE_OUTPUT": "Test Case '-[Touch testTouch]' started."}, never),
                ({"FAKE_NEVER_BEGINS": "1", "FAKE_SOCKETS": "f3\nf4\nf6"}, "another test is using it")):
            result, touches, daemons = self.touch_with_daemons(**env)
            self.assertEqual((result.returncode, touches, daemons), (1, 1, [None, None]), env)
            self.assertIn(reason, result.stderr)
            self.assertNotIn("tapped", result.stdout)
        self.assertIn(never, result.stderr)

    def test_a_locked_mac_is_named_and_gets_no_events(self):
        self.assertEqual(self.helper("unlocked").returncode, 0)
        (self.root / "locked").touch()
        for command in (("unlocked",), ("type", "x"), ("key", "return")):
            result = self.helper(*command)
            self.assertEqual(result.returncode, 1, command)
            self.assertIn("screen is locked and must be unlocked", result.stderr)
        self.assertFalse((self.root / "osascript.json").exists())
        for command in (("screenshot", str(self.root / "shot.png")), ("tap", "1", "2")):
            self.assertEqual(self.helper(*command).returncode, 0, command)

    def test_a_password_dialog_is_named_and_gets_no_events(self):
        for holder, front in ((SECURITY_AGENT, OTHER), (SECURITY_AGENT, HOLDER), ("/usr/bin/osascript", OTHER)):
            (self.root / "holder").write_text(holder)
            (self.root / "front").write_text(front)
            for command in (("unlocked",), ("type", "x"), ("key", "return")):
                result = self.helper(*command)
                self.assertEqual(result.returncode, 1, (holder, command))
                self.assertIn(f"{Path(holder).name} shows a password dialog", result.stderr)
                self.assertIn("the user must answer or close the dialog", result.stderr)
            self.assertFalse((self.root / "osascript.json").exists())
            self.assertEqual(self.helper("tap", "1", "2").returncode, 0)
        (self.root / "holder").unlink()
        for command in (("unlocked",), ("type", "x"), ("key", "return")):
            self.assertEqual(self.helper(*command).returncode, 0, command)

    def test_the_app_in_front_is_refused_only_if_it_keeps_secure_entry_behind_the_simulator(self):
        terminal = "/Applications/iTerm.app/Contents/MacOS/iTerm2"
        for meanwhile, code in (("holder=", 0), (f"front={OTHER}", 1)):
            (self.root / "holder").write_text(terminal)
            (self.root / "front").write_text(HOLDER)
            self.assertEqual(self.helper("unlocked").returncode, 0)
            result = self.helper("type", "x", FAKE_MEANWHILE=meanwhile)
            self.assertEqual(result.returncode, code, meanwhile)
            self.assertEqual("iTerm2 shows a password dialog or has secure" in result.stderr, bool(code))
            self.assertEqual("typed" in result.stdout, not code)

    def test_a_simulator_whose_hardware_keyboard_is_off_gets_no_events_and_the_menu_item_is_named(self):
        for command in (("type", "x"), ("key", "return")):
            result = self.helper(*command, FAKE_KEYBOARD="off")
            self.assertEqual(result.returncode, 1, command)
            self.assertIn("turn on I/O > Keyboard > Connect Hardware Keyboard", result.stderr)
            self.assertNotIn("typed", result.stdout)
        self.assertFalse((self.root / "osascript.json").exists())
        self.assertEqual(self.helper("tap", "1", "2", FAKE_KEYBOARD="off").returncode, 0)
        for env in ({"FAKE_KEYBOARD": "on"}, {}):  # no entry until the setting is first changed
            self.assertEqual(self.helper("type", "x", **env).returncode, 0, env)

    def test_a_lock_or_a_dialog_that_comes_while_typing_is_named(self):
        (self.root / "front").write_text(OTHER)
        another = "Error: QA: another app took the front"
        for meanwhile, reason in (("locked=", "screen is locked"), (f"holder={SECURITY_AGENT}", "password dialog")):
            for error in ({"FAKE_ERROR": another}, {}):  # the Simulator can stay in front behind a dialog
                result = self.helper("type", "x", FAKE_MEANWHILE=meanwhile, **error)
                self.assertEqual(result.returncode, 1, meanwhile)
                self.assertIn(reason, result.stderr)
                self.assertNotIn("another app", result.stderr)
                self.assertNotIn("typed", result.stdout)
                (self.root / meanwhile.partition("=")[0]).unlink()

    def test_a_tap_lands_where_the_screenshot_shows_it_without_expo_mcp(self):
        # expo-mcp's tap accepts alerts, turns its points with the device and waits for animations to end.
        shutil.rmtree(self.root / "tools")
        tap = self.helper("tap", "121", "486")
        self.assertEqual(tap.returncode, 0, tap.stderr)
        self.assertEqual(self.recorded("xcodebuild")["sent"], {"X1": "121.0", "Y1": "486.0"})
        # Points go in as read off the screenshot, which stays portrait when the device turns.
        self.assertIn("interfaceOrientation:UIInterfaceOrientationPortrait]", (self.root / "built.m").read_text())
        by_id = self.helper("tap", "--id", "resource-search")
        self.assertEqual(by_id.returncode, 0, by_id.stderr)
        self.assertEqual(self.recorded("xcodebuild")["sent"], {"APP": "co.example.app", "ID": "resource-search"})
        missing = self.helper("tap", "--id", "missing", FAKE_TEST_FAILS="1")
        self.assertEqual(missing.returncode, 1)
        self.assertIn("the touch test failed: no such view", missing.stderr)
        self.assertEqual(self.helper("tap", "1").returncode, 2)

    def test_call_reports_a_test_id_that_is_not_on_screen(self):
        hit = self.helper("call", "automation_find_view", '{"testID": "resource-search"}')
        self.assertEqual(hit.returncode, 0, hit.stderr)
        self.assertIn('"platform": "ios"', hit.stdout)
        self.assertEqual(self.helper("call", "automation_find_view", '{"testID": "missing"}').returncode, 1)

    def test_the_skill_names_only_commands_the_helper_has(self):
        usage = self.helper("--help").stdout
        named = {line.split("scripts/qa-mobile.py ")[1].split()[0]
                 for line in map(str.strip, SKILL.read_text().splitlines()) if line.startswith("python3 scripts/qa-mobile.py ")}
        self.assertTrue(named)
        for command in named:
            self.assertIn(f"  {command} ", usage)


if __name__ == "__main__":
    unittest.main()
