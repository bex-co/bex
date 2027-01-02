#!/usr/bin/env python3
"""Drive the bex mobile app as the QA user, in the iOS simulator and in part on an Android emulator.

    python3 scripts/qa-mobile.py COMMAND ...

The /qa-find-bugs-mobile hunt (.claude/skills/qa-find-bugs-mobile/SKILL.md)
drives the app through this script. Except on Android (below), every command
acts on the only booted iOS simulator and names it; none or several booted is an
error, as in expo-mcp.

  screenshot OUT.png [--full]   the screen, one image pixel per iOS point, so a
                                position read off the image is a `tap` position
                                (--full: device pixels, for a finding's evidence)
  tap X Y | tap --id TESTID     a touch at a point, or on a React Native testID
                                of bex that is in view
  drag X1 Y1 X2 Y2              a finger drag between two points: scroll, pull
                                to refresh, close a sheet
  turn portrait|landscape-left|landscape-right
                                turn the device: its top goes to that side
  type TEXT [--clear]           text into the focused field (US keyboard), about
                                10 characters a second
  type --env NAME [--clear]     environment variable NAME's value, never
                                printed: `scripts/qa-login.sh --type-field`
                                calls this with the QA credentials
  key return|tab|delete|escape
  read                          Android only: each text on the emulator's screen
                                after the point to tap, "(hidden)" for what a
                                password field holds
  unlocked                      exit 1 when the Mac's screen is locked or a
                                password dialog is open on it, which stops type
                                and key; needs no simulator
  tools                         expo-mcp's own tools and arguments
  call TOOL [JSON] [--out FILE] one of them; projectRoot and platform are filled
                                in, and an image answer is written to FILE

tap and drag touch whatever is in front at that point of the screenshot, system
alerts and sheets included, whichever way the device is turned: a screenshot
stays portrait, so a turned page lies on its side in it. tap, drag and turn run a
UI test of our own, on a locked Mac too, built once per version of Xcode and of
this script into ~/Library/Caches/bex-qa-mobile. When that test does not start,
which touches nothing, they restart the simulator's test daemon and try once
more, unless another test is using the daemon. tools and call run the expo-mcp
locked in tools/expo-mcp (`npm ci --prefix tools/expo-mcp --ignore-scripts`).

In the simulator, type and key post events through macOS, which needs the
terminal's Accessibility permission. They bring the device's window and
Simulator.app to the front, stop as soon as another app takes it, and exit 1 when
the device has no window there or its I/O > Keyboard > Connect Hardware Keyboard
is off. Keys go to the Simulator process alone, so a password can never land in
another window. On a locked Mac, or behind a password dialog, they exit 1:
unlocking it or answering the dialog is the user's to do.

With QA_ANDROID_SERIAL=emulator-PORT, type goes to that Android emulator instead,
through adb, so on a locked Mac too. It first turns off the emulator's setting
that shows each letter of a password for a moment. A text field must have the
focus. type then compares the field with the text: it clears a field that has
only a part and types once more, and says "typed" only when all of it is there.
read needs the same variable. Every other command stays with the iOS simulator.

Exit 0 when done, 1 when the simulator or a tool failed, 2 for usage.
"""

import argparse
import base64
import hashlib
import json
import os
import pathlib
import platform
import plistlib
import re
import shlex
import shutil
import signal
import subprocess
import sys
import tempfile
from xml.etree import ElementTree

ROOT = pathlib.Path(__file__).resolve().parent.parent
MOBILE = ROOT / "mobile"
EXPO_MCP = ROOT / "tools/expo-mcp/node_modules/expo-mcp/bin/expo-mcp.mjs"
CACHE = pathlib.Path.home() / "Library/Caches/bex-qa-mobile"
KEYS = {"return": 36, "tab": 48, "delete": 51, "escape": 53}
TURNS = {"portrait": 1, "landscape-left": 3, "landscape-right": 4}  # UIDeviceOrientation

# macOS virtual key codes of the US layout, which the simulated hardware
# keyboard uses whatever the Mac's own layout is.
PLAIN = dict(zip(
    "asdfhgzxcvbqweryt123465=97-80]ou[ip",
    [0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31,
     32, 33, 34, 35],
)) | {"l": 37, "j": 38, "'": 39, "k": 40, ";": 41, "\\": 42, ",": 43, "/": 44, "n": 45, "m": 46, ".": 47, " ": 49,
      "`": 50}
SHIFTED = dict(zip('!@#$%^&*()_+{}|:"<>?~', "1234567890-=[]\\;',./`"))

# Run by osascript with the events on stdin, as JSON, so typed text never
# reaches argv. The simulator is checked before every eighth key.
JXA = r"""
ObjC.import("AppKit"); ObjC.import("CoreGraphics");
ObjC.bindFunction("AXIsProcessTrusted", ["bool", []]);
const HOST = "com.apple.iphonesimulator";
function run() {
  const input = $.NSString.alloc.initWithDataEncoding(
    $.NSFileHandle.fileHandleWithStandardInput.readDataToEndOfFile, $.NSUTF8StringEncoding);
  const job = JSON.parse(input.js);
  if (!$.AXIsProcessTrusted()) throw new Error("QA: allow this terminal in System Settings > Privacy & Security > Accessibility.");
  const app = $.NSRunningApplication.runningApplicationsWithBundleIdentifier(HOST).js[0];
  if (!app) throw new Error("QA: Simulator.app is not running; open it on the booted device.");
  const pid = app.processIdentifier;
  const processes = Application("System Events").processes;
  // Keys go to the Simulator's front window, and nowhere without one. Its Window menu names each open window, as in
  // "iPhone 17e \u2013 iOS 26.5", and brings it to the front. System Events' own list of windows is empty on a locked Mac.
  const windows = processes.whose({ bundleIdentifier: HOST })[0].menuBars[0].menuBarItems.byName("Window").menus[0].menuItems;
  const mine = windows.name().findIndex((name) => `${name} \u2013 `.startsWith(`${job.device} \u2013 `));
  if (mine < 0) throw new Error(`QA: Simulator.app shows no window of ${job.device}; open it with File > Open Simulator > ${job.device}.`);
  windows[mine].click();
  Application(HOST).activate();
  delay(0.6);
  const requireFront = () => {
    // System Events, because NSWorkspace's answer is cached without a run loop.
    const front = processes.whose({ frontmost: true })[0].bundleIdentifier();
    if (front !== HOST) throw new Error("QA: another app took the front; stopped before finishing.");
  };
  requireFront();
  let sent = 0;
  for (const [code, shift, command] of job.keys) {
    if (sent++ % 8 === 0) requireFront();
    const flags = (shift ? $.kCGEventFlagMaskShift : 0) | (command ? $.kCGEventFlagMaskCommand : 0);
    const post = (key, down, mask) => {
      const event = $.CGEventCreateKeyboardEvent($(), key, down);
      $.CGEventSetFlags(event, mask);
      $.CGEventPostToPid(pid, event);
      // About 10 keys a second. At 40, the app's search field lost letters just after a launch.
      delay(0.05);
    };
    // The simulator tracks modifiers by their own key events, not by flags.
    if (shift) post(56, true, flags);
    if (command) post(55, true, flags);
    post(code, true, flags);
    post(code, false, flags);
    if (command) post(55, false, 0);
    if (shift) post(56, false, 0);
  }
  requireFront();
  return "ok";
}
"""

# Our own UI test, because expo-mcp has no drag or turn and its tap goes through XCTest's public API. That API accepts
# a system alert before it touches, turns its points with the device, and waits 60 s, three times, for animations that
# never end. The event records under it do none of this and take a screenshot's points. They come from inside the
# simulator, so a locked Mac does not stop them.
TOUCH = r"""
@import XCTest;

@interface XCPointerEventPath : NSObject
- (instancetype)initForTouchAtPoint:(CGPoint)point offset:(NSTimeInterval)offset;
- (void)moveToPoint:(CGPoint)point atOffset:(NSTimeInterval)offset;
- (void)liftUpAtOffset:(NSTimeInterval)offset;
@end

@interface XCSynthesizedEventRecord : NSObject
- (instancetype)initWithName:(NSString *)name interfaceOrientation:(UIInterfaceOrientation)orientation;
- (void)addPointerEventPath:(XCPointerEventPath *)path;
- (BOOL)synthesizeWithError:(NSError **)error;
@end

@interface Touch : XCTestCase
@end

@implementation Touch
- (void)testTouch {
  self.continueAfterFailure = NO;
  NSDictionary<NSString *, NSString *> *sent = NSProcessInfo.processInfo.environment;
  if (sent[@"TURN"]) {
    XCUIDevice.sharedDevice.orientation = sent[@"TURN"].integerValue;  // fails the test when the device does not turn
    return;
  }
  CGPoint from = CGPointMake(sent[@"X1"].doubleValue, sent[@"Y1"].doubleValue);
  if (sent[@"ID"]) {
    XCUIApplication *app = [[XCUIApplication alloc] initWithBundleIdentifier:sent[@"APP"]];
    XCUIElement *view = [app descendantsMatchingType:XCUIElementTypeAny][sent[@"ID"]].firstMatch;
    XCTAssertTrue([view waitForExistenceWithTimeout:2], @"no view on screen has this testID");
    XCTAssertTrue(view.hittable, @"the view is off screen or covered");
    from = [view coordinateWithNormalizedOffset:CGVectorMake(0.5, 0.5)].screenPoint;
  }
  XCPointerEventPath *finger = [[XCPointerEventPath alloc] initForTouchAtPoint:from offset:0];
  NSTimeInterval end = 0.05;
  if (sent[@"X2"]) {
    CGPoint to = CGPointMake(sent[@"X2"].doubleValue, sent[@"Y2"].doubleValue);
    end = MAX(0.2, hypot(to.x - from.x, to.y - from.y) / 1000);
    [finger moveToPoint:to atOffset:end];
    end += 0.5;  // a finger that rests before it lifts leaves no momentum
  }
  [finger liftUpAtOffset:end];
  XCSynthesizedEventRecord *event = [[XCSynthesizedEventRecord alloc]
      initWithName:@"touch" interfaceOrientation:UIInterfaceOrientationPortrait];
  [event addPointerEventPath:finger];
  NSError *error;
  XCTAssertTrue([event synthesizeWithError:&error], @"%@", error);
}
@end
"""


class Failure(Exception):
    pass


class NeverBegan(Failure):
    """The touch test ended before it began, so nothing was touched."""


def run(*argv, **kwargs):
    return subprocess.run(argv, capture_output=True, timeout=kwargs.pop("timeout", 60), **kwargs)


def simctl(*args):
    result = run("xcrun", "simctl", *args)
    if result.returncode:
        raise Failure(f"simctl {args[0]} failed: {result.stderr.decode(errors='replace').strip()[:300]}")
    return result.stdout


def booted_device():
    devices = [
        device
        for runtime, found in json.loads(simctl("list", "devices", "booted", "--json"))["devices"].items()
        if ".iOS-" in runtime
        for device in found
    ]
    if len(devices) != 1:
        names = ", ".join(f"{d['name']} ({d['udid']})" for d in devices) or "none"
        raise Failure(f"exactly one booted iOS simulator is needed; booted: {names}")
    return devices[0]


def screen_scale(device):
    """Device pixels per point, from the device type's own profile."""
    types = json.loads(simctl("list", "devicetypes", "--json"))["devicetypes"]
    bundle = next((t["bundlePath"] for t in types if t["identifier"] == device["deviceTypeIdentifier"]), None)
    if not bundle:
        raise Failure(f"no device type for {device['name']}")
    with open(pathlib.Path(bundle) / "Contents/Resources/profile.plist", "rb") as profile:
        return float(plistlib.load(profile)["mainScreenScale"])


def png_size(path):
    with open(path, "rb") as image:
        head = image.read(24)
    return int.from_bytes(head[16:20], "big"), int.from_bytes(head[20:24], "big")


def screenshot(device, full, out):
    """Write the screen to out; returns its size in points."""
    # simctl's own service writes the file, and macOS refuses it an external volume.
    with tempfile.TemporaryDirectory() as scratch:
        shot = pathlib.Path(scratch) / "screen.png"
        simctl("io", device["udid"], "screenshot", str(shot))
        scale = screen_scale(device)
        width, height = (round(side / scale) for side in png_size(shot))
        if not full:
            result = run("sips", "-z", str(height), str(width), str(shot))
            if result.returncode:
                raise Failure("sips could not resize the screenshot")
        try:
            shutil.copyfile(shot, out)
        except OSError as error:
            raise Failure(f"could not write {out}: {error.strerror}") from error
    return width, height


def key_events(text, clear=False):
    """[key code, shift, command] for each character of text."""
    events = [[0, False, True], [KEYS["delete"], False, False]] if clear else []
    for char in text:
        shift = char in SHIFTED or char.isupper()
        code = PLAIN.get(SHIFTED.get(char, char.lower()))
        if code is None:
            raise Failure("the text has a character the US keyboard cannot type; nothing was typed")
        events.append([code, shift, False])
    return events


def require_keyboard():
    """Neither a lock screen nor a password dialog lets a key event reach the simulator."""
    result = run("ioreg", "-a", "-n", "Root", "-d", "1")
    if result.returncode:
        raise Failure("ioreg could not say whether the Mac's screen is locked")
    console = plistlib.loads(result.stdout)
    if console.get("IOConsoleLocked"):
        raise Failure("the Mac's screen is locked and must be unlocked by the user before type or key can work")
    # The process with secure keyboard entry on. While it is not the app in front, macOS drops our keys without an
    # error: its own password dialog and one of osascript both did, with the Simulator in front. The app in front may
    # let go when the Simulator takes its place, so it is judged by the look after typing.
    user = next((user for user in console.get("IOConsoleUsers", []) if user.get("kCGSSessionOnConsoleKey")), {})
    holder = user.get("kCGSSessionSecureInputPID")
    if not holder:
        return
    name = pathlib.Path(run("ps", "-o", "comm=", "-p", str(holder)).stdout.decode().strip()).name
    front = run("osascript", "-e", 'tell application "System Events" to get unix id of first process whose frontmost '
                "is true").stdout.decode().strip()
    if name and (name == "SecurityAgent" or front != str(holder)):
        raise Failure(f"{name} shows a password dialog or has secure keyboard entry on, which stops type and key: "
                      "the user must answer or close the dialog, or turn that off")


def require_hardware_keyboard(device):
    """With this setting of the device off, the Simulator drops our keys without an error."""
    # From `defaults`, which follows the menu at once: the preferences file lags, and so does the menu's check mark while
    # another app is in front. A device whose setting was never changed has no entry, and it is on.
    result = run("defaults", "export", "com.apple.iphonesimulator", "-")
    if result.returncode:
        raise Failure("defaults could not read the Simulator's settings")
    preferences = plistlib.loads(result.stdout).get("DevicePreferences", {}).get(device["udid"], {})
    if preferences.get("ConnectHardwareKeyboard") is False:
        raise Failure(f"the hardware keyboard of {device['name']} is off, so nothing was typed; turn on I/O > Keyboard > "
                      "Connect Hardware Keyboard in Simulator.app")


def post_events(device, keys):
    require_hardware_keyboard(device)
    # -e carries the script and stdin the events, so argv holds no typed text.
    job = json.dumps({"device": device["name"], "keys": keys})
    result = run("osascript", "-l", "JavaScript", "-e", JXA, input=job.encode())
    require_keyboard()  # the Mac may have locked, or a dialog opened, since main() checked
    if result.returncode:
        # Only the script's own reasons are shown; an osascript error could quote its input.
        reason = result.stderr.decode(errors="replace").partition("QA: ")[2].splitlines()
        raise Failure(reason[0] if reason else "osascript could not post the events")


def adb(serial, *args, **kwargs):
    """Run adb on the Android emulator with this serial, and on nothing else."""
    if not re.fullmatch(r"emulator-\d+", serial):
        raise Failure("QA_ANDROID_SERIAL must name an emulator, such as emulator-5588; nothing was done")
    tools = pathlib.Path.home() / "Library/Android/sdk/platform-tools"
    program = shutil.which("adb", path=f"{os.environ['PATH']}:{tools}")
    if not program:
        raise Failure(f"adb is neither on the PATH nor in {tools}")
    # An adb that has to start its server leaves it running with a copy of this environment, so it gets no credential.
    result = run(program, "-s", serial, *args, env={name: os.environ[name] for name in ("HOME", "PATH")}, **kwargs)
    if result.returncode:
        # Its own message could quote the typed text.
        raise Failure(f"adb failed on {serial}; check that `adb devices` lists it as a device")
    return result.stdout


def screen_of(serial, tries=1):
    """Each element on the emulator's screen."""
    for _ in range(tries):
        # Chrome tells uiautomator a password in plain text. exec-out with /dev/tty leaves no file that holds it.
        dump = adb(serial, "exec-out", "uiautomator", "dump", "/dev/tty").decode(errors="replace")
        xml, end, _ = dump.partition("</hierarchy>")
        if end:
            return ElementTree.fromstring(xml + end).iter("node")
    raise Failure("uiautomator cannot read a screen that keeps changing, as a busy live log does; "
                  "try again or take a screenshot")


def focused_field(serial, before=None):
    """The text field that has the focus on the emulator, which must be the same one as before."""
    field = next((node for node in screen_of(serial, tries=3) if node.get("focused") == "true"
                  and node.get("class").endswith(("EditText", "AutoCompleteTextView"))), None)
    if before is None:
        if field is None:
            raise Failure("no text field on the screen has the focus; nothing was typed")
    elif field is None or any(field.get(name) != before.get(name)
                              for name in ("package", "resource-id", "class", "password")):
        raise Failure("the focus left the field, so a part of the text may be somewhere else")
    return field


def held_by(field):
    """What the field holds. An empty field of an Android app says its hint."""
    return "" if field.get("text") == field.get("hint") else field.get("text")


def emptied(serial, field):
    """The field, seen empty: letters typed while it still empties can get lost."""
    for _ in range(3):
        if not held_by(field):
            return field
        adb(serial, "shell", input=b"input keycombination 113 29 && input keyevent 67\n")  # Control-A, Delete
        field = focused_field(serial, field)
    if held_by(field):
        raise Failure("the field still holds something after three tries to clear it")
    return field


def type_on_android(serial, text, clear):
    """Type text into the emulator's focused field and see that it arrived. No message says what the field holds."""
    key_events(text)  # refuses what a US keyboard cannot type
    steps = ["settings put system show_password 0"]
    # Android drops the keys that wait 10 s after their `input` began, and a busy emulator takes up to half a second for
    # each: hence short parts. `input text` turns %s into a space, so a real %s goes in two parts.
    for piece in text.replace("%s", "%\0s").split("\0"):
        steps += [f"input text {shlex.quote(piece[at:at + 8])}" for at in range(0, len(piece), 8)]
    field = focused_field(serial)
    for _ in range(2):
        if clear:
            field = emptied(serial, field)
        before = held_by(field)
        # On stdin, so argv holds no typed text.
        adb(serial, "shell", input=(" && ".join(steps) + "\n").encode(), timeout=60 + len(text))
        try:
            # The same field, so that a second try cannot put a password where it shows.
            field = focused_field(serial, field)
            if set(field.get("text")) == {"\u2022"} or text == field.get("hint"):
                raise Failure("the field shows only dots, or a hint that says the same")
        except Failure as failure:
            raise Failure(f"could not check what arrived: {failure}") from None
        if any(field.get("text") == before[:at] + text + before[at:] for at in range(len(before) + 1)):
            return
        if before:
            break  # what the field held is not ours to clear
        clear = True
    raise Failure("only a part of the text arrived, or the field changed it")


def read_android(serial):
    """Print what the emulator's screen says: each element that says something or has the focus, with its middle."""
    for node in screen_of(serial):
        text = node.get("text") and ("(hidden)" if node.get("password") == "true" else node.get("text"))
        said = " / ".join(dict.fromkeys(filter(None, (text, node.get("content-desc"), node.get("hint")))))
        # On one line, and without the letters of an icon font.
        said = " ".join("".join(char if char.isprintable() else " " for char in said).split())
        said += " [focused]" * (node.get("focused") == "true")
        left, top, right, bottom = map(int, re.findall(r"-?\d+", node.get("bounds")))
        if said and left < right and top < bottom:
            print((left + right) // 2, (top + bottom) // 2, said.strip())


def touch_test():
    """The .xctestrun of TOUCH, built on first use of this script with this Xcode."""
    version = run("xcodebuild", "-version")
    if version.returncode:
        raise Failure("xcodebuild is not available")
    built = CACHE / hashlib.sha256(pathlib.Path(__file__).read_bytes() + version.stdout).hexdigest()[:16]
    if built.exists():
        return built / "touch.xctestrun"
    CACHE.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=CACHE) as scratch:
        scratch = pathlib.Path(scratch)
        sdk = ("xcrun", "--sdk", "iphonesimulator")
        developer = pathlib.Path(run(*sdk, "--show-sdk-platform-path").stdout.decode().strip()) / "Developer"
        # Xcode's own host app for UI tests, with its build settings filled in.
        host = scratch / "build/Runner.app"
        shutil.copytree(developer / "Library/Xcode/Agents/XCTRunner.app", host)
        info = plistlib.loads((host / "Info.plist").read_bytes())
        # An id for each build: a simulator that replaces an app can go on launching the old one.
        name, bundle = "XCTRunner", f"co.bex.qa-mobile.{built.name}"
        info |= {"CFBundleExecutable": name, "CFBundleName": name, "CFBundleIdentifier": f"{bundle}.xctrunner"}
        (host / "Info.plist").write_bytes(plistlib.dumps(info))
        test = host / "PlugIns/Touch.xctest"
        test.mkdir(parents=True)
        (test / "Info.plist").write_bytes(plistlib.dumps(
            {"CFBundleExecutable": "Touch", "CFBundleIdentifier": bundle, "CFBundlePackageType": "BNDL"}))
        source = scratch / "Touch.m"
        source.write_text(TOUCH)
        result = run(
            *sdk, "clang", "-fobjc-arc", "-fmodules", "-bundle",
            "-target", f"{platform.machine()}-apple-ios16.0-simulator", "-F", str(developer / "Library/Frameworks"),
            "-framework", "XCTest", str(source), "-o", str(test / "Touch"), timeout=180)
        if result.returncode:
            raise Failure(f"could not build the touch test: {result.stderr.decode(errors='replace').strip()[:300]}")
        libraries = "__PLATFORMS__/iPhoneSimulator.platform/Developer"
        (scratch / "build/touch.xctestrun").write_bytes(plistlib.dumps({
            "__xctestrun_metadata__": {"FormatVersion": 1},
            "Touch": {
                "IsUITestBundle": True,
                "IsXCTRunnerHostedTestBundle": True,
                "ProductModuleName": "Touch",
                "TestBundlePath": "__TESTHOST__/PlugIns/Touch.xctest",
                "TestHostBundleIdentifier": f"{bundle}.xctrunner",
                "TestHostPath": "__TESTROOT__/Runner.app",
                "TestingEnvironmentVariables": {"DYLD_FRAMEWORK_PATH": f"{libraries}/Library/Frameworks",
                                                "DYLD_LIBRARY_PATH": f"{libraries}/usr/lib"},
                # Required, but never launched: the test drives whatever is on screen.
                "UITargetAppPath": "__TESTROOT__/Runner.app",
            }}))
        try:
            (scratch / "build").rename(built)
        except OSError:
            if not built.exists():  # another run built the same thing first
                raise
    return built / "touch.xctestrun"


def restart_test_daemon(device):
    """End this device's testmanagerd, unless it serves another test; the system starts a new one for the next test."""
    services = simctl("spawn", device["udid"], "launchctl", "list").decode().splitlines()
    pid = next((line.split()[0] for line in services if line.endswith("\tcom.apple.testmanagerd")), "-")
    if pid == "-":
        return True
    # It holds the socket it listens on, and more for each test. Our own test is over by now.
    sockets = run("lsof", "-a", "-U", "-p", pid, "-F", "f").stdout.decode().splitlines()
    if sum(line.startswith("f") for line in sockets) != 1:
        return False
    os.kill(int(pid), signal.SIGTERM)
    return True


def touch(device, **sent):
    """Run TOUCH on the simulator, with sent as its environment."""
    try:
        run_touch(device, sent)
    except NeverBegan as failure:
        # The device's test daemon can get stuck, and then every test ends like this until the daemon is restarted.
        if not restart_test_daemon(device):
            raise Failure(f"{failure}; the simulator's test daemon may be stuck, but another test is using it: "
                          "try again when that test has ended") from None
        print("the touch test did not start; restarted the simulator's test daemon to try once more")
        run_touch(device, sent)


def run_touch(device, sent):
    with tempfile.TemporaryDirectory() as scratch:
        result = run(
            "xcodebuild", "test-without-building", "-xctestrun", str(touch_test()),
            "-destination", f"platform=iOS Simulator,id={device['udid']}", "-derivedDataPath", scratch,
            "-parallel-testing-enabled", "NO", "-collect-test-diagnostics", "never", timeout=180,
            env={**os.environ, **{f"TEST_RUNNER_{name}": str(value) for name, value in sent.items()}})
    if result.returncode:
        lines = (result.stdout + result.stderr).decode(errors="replace").splitlines()
        error = next((line for sign in ("error:", "encountered an error") for line in lines if sign in line),
                     f"xcodebuild exited {result.returncode} and gave no reason")
        began = any("testTouch]' started" in line for line in lines)
        never = "operation never finished bootstrapping" in error and not began
        reason = error.rpartition("failed - ")[2].strip()[:300]
        raise (NeverBegan if never else Failure)(f"the touch test failed: {reason}")


class ExpoMcp:
    """One expo-mcp stdio server, for one command."""

    def __enter__(self):
        if not EXPO_MCP.exists():
            raise Failure("expo-mcp is not installed; run: npm ci --prefix tools/expo-mcp --ignore-scripts")
        self.process = subprocess.Popen(
            ["node", str(EXPO_MCP), "--dev-server-url", os.environ.get("QA_METRO_URL", "http://localhost:8081"),
             "--root", str(MOBILE)],
            stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True,
        )
        self.last_id = 0
        self.request("initialize", {"protocolVersion": "2025-06-18", "capabilities": {},
                                    "clientInfo": {"name": "qa-mobile", "version": "1"}})
        self.send({"method": "notifications/initialized"})
        return self

    def __exit__(self, *_):
        self.process.terminate()
        self.process.wait(timeout=10)

    def send(self, message):
        self.process.stdin.write(json.dumps({"jsonrpc": "2.0", **message}) + "\n")
        self.process.stdin.flush()

    def request(self, method, params):
        self.last_id += 1
        self.send({"id": self.last_id, "method": method, "params": params})
        for line in self.process.stdout:
            try:
                message = json.loads(line)
            except ValueError:
                continue
            if message.get("id") == self.last_id:
                if "error" in message:
                    raise Failure(f"expo-mcp {method}: {message['error'].get('message')}")
                return message["result"]
        raise Failure("expo-mcp exited without an answer")

    def call(self, tool, arguments, out=None):
        result = self.request("tools/call", {
            "name": tool, "arguments": {"projectRoot": str(MOBILE), "platform": "ios", **arguments}})
        failed = False
        for item in result.get("content", []):
            if item["type"] == "image":
                if not out:
                    raise Failure(f"{tool} answered an image; pass --out FILE")
                pathlib.Path(out).write_bytes(base64.b64decode(item["data"]))
                print(out)
            else:
                text = item.get("text", json.dumps(item))
                print(text)
                # A tap on a testID that is not on screen answers without isError.
                failed = failed or '"success":false' in text.replace(" ", "")
        if failed or result.get("isError"):
            raise Failure(f"expo-mcp {tool} failed")


def parse(argv):
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    commands = parser.add_subparsers(dest="command", required=True)
    shot = commands.add_parser("screenshot")
    shot.add_argument("out")
    shot.add_argument("--full", action="store_true")
    tap = commands.add_parser("tap")
    tap.add_argument("point", nargs="*", type=float)
    tap.add_argument("--id")
    dragging = commands.add_parser("drag")
    for name in ("x1", "y1", "x2", "y2"):
        dragging.add_argument(name, type=float)
    commands.add_parser("turn").add_argument("to", choices=TURNS)
    typing = commands.add_parser("type")
    typing.add_argument("text", nargs="?")
    typing.add_argument("--env")
    typing.add_argument("--clear", action="store_true")
    commands.add_parser("read")
    commands.add_parser("key").add_argument("name", choices=sorted(KEYS))
    commands.add_parser("unlocked")
    commands.add_parser("tools")
    call = commands.add_parser("call")
    call.add_argument("tool")
    call.add_argument("arguments", nargs="?", default="{}", type=json.loads)
    call.add_argument("--out")
    args = parser.parse_args(argv)
    if args.command == "tap" and (len(args.point), bool(args.id)) not in ((2, False), (0, True)):
        parser.error("tap takes X Y or --id TESTID")
    if args.command == "type" and (args.text is None) == (args.env is None):
        parser.error("type takes TEXT or --env NAME")
    return args


def main(argv):
    args = parse(argv)
    serial = os.environ.get("QA_ANDROID_SERIAL")
    if args.command == "type":
        text = os.environ.get(args.env, "") if args.env else args.text
        if not text:
            raise Failure(f"{args.env or 'TEXT'} is empty; nothing was typed")
        if serial is not None:
            type_on_android(serial, text, args.clear)
            print(f"{serial}\ntyped")
            return
    if args.command == "read":
        read_android(serial or "")
        return
    if args.command == "tools":
        with ExpoMcp() as mcp:
            for tool in mcp.request("tools/list", {})["tools"]:
                print(tool["name"], json.dumps(tool["inputSchema"].get("properties", {})))
        return
    if args.command in ("unlocked", "type", "key"):
        require_keyboard()
    if args.command == "unlocked":
        print("unlocked")
        return
    device = booted_device()
    print(f"{device['name']} {device['udid']}")
    if args.command == "screenshot":
        width, height = screenshot(device, args.full, args.out)
        print(f"{args.out} ({width}x{height} points)")
    elif args.command == "tap" and args.id:
        app = json.loads((MOBILE / "app.json").read_text())["expo"]["ios"]["bundleIdentifier"]
        touch(device, APP=app, ID=args.id)
        print("tapped")
    elif args.command == "tap":
        touch(device, X1=args.point[0], Y1=args.point[1])
        print("tapped")
    elif args.command == "drag":
        touch(device, X1=args.x1, Y1=args.y1, X2=args.x2, Y2=args.y2)
        print("dragged")
    elif args.command == "turn":
        touch(device, TURN=TURNS[args.to])
        print("turned")
    elif args.command == "type":
        post_events(device, key_events(text, args.clear))
        print("typed")
    elif args.command == "key":
        post_events(device, [[KEYS[args.name], False, False]])
        print("pressed")
    else:
        with ExpoMcp() as mcp:
            mcp.call(args.tool, args.arguments, args.out)


if __name__ == "__main__":
    try:
        main(sys.argv[1:])
    except (Failure, subprocess.TimeoutExpired) as failure:
        # A timeout's message would quote osascript's command, never its input.
        print(f"error: {failure if isinstance(failure, Failure) else 'timed out'}", file=sys.stderr)
        sys.exit(1)
