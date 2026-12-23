#!/usr/bin/env python3
"""Drive the bex mobile app in the iOS simulator as the QA user.

    python3 scripts/qa-mobile.py COMMAND ...

The /qa-find-bugs-mobile hunt (.claude/skills/qa-find-bugs-mobile/SKILL.md)
drives the app through this script. Every command acts on the only booted iOS
simulator and names it; none or several booted is an error, as in expo-mcp.

  screenshot OUT.png [--full]   the screen, one image pixel per iOS point, so a
                                position read off the image is a `tap` position
                                (--full: device pixels, for a finding's evidence)
  tap X Y | tap --id TESTID     a touch at a point, or on a React Native testID
  tap X Y --alert               a touch on a system alert's own button; without
                                --alert, XCTest first accepts any alert that is
                                up, wherever the point is
  drag X1 Y1 X2 Y2              a finger drag between two points: scroll, pull
                                to refresh, close a sheet
  type TEXT [--clear]           text into the focused field (US keyboard)
  type --env NAME [--clear]     environment variable NAME's value, never
                                printed: `scripts/qa-login.sh --type-field`
                                calls this with the QA credentials
  key return|tab|delete|escape
  unlocked                      exit 1 when the Mac's screen is locked, which
                                stops type and key; needs no simulator
  tools                         expo-mcp's own tools and arguments
  call TOOL [JSON] [--out FILE] one of them; projectRoot and platform are filled
                                in, and an image answer is written to FILE

tap, tools and call run the expo-mcp locked in tools/expo-mcp
(`npm ci --prefix tools/expo-mcp --ignore-scripts`). drag runs a UI test of our
own, built once per Xcode version into ~/Library/Caches/bex-qa-mobile. type and
key post events through macOS, which needs the terminal's Accessibility
permission. They bring Simulator.app to the front and stop as soon as another
app takes it. Keys go to the Simulator process alone, so a password can never
land in another window. On a locked Mac they exit 1: unlocking it is the user's
to do.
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
import shutil
import subprocess
import sys
import tempfile

ROOT = pathlib.Path(__file__).resolve().parent.parent
MOBILE = ROOT / "mobile"
EXPO_MCP = ROOT / "tools/expo-mcp/node_modules/expo-mcp/bin/expo-mcp.mjs"
XCTESTRUN = EXPO_MCP.parent.parent / "assets/ios-automation-driver/main.xctestrun"
CACHE = pathlib.Path.home() / "Library/Caches/bex-qa-mobile"
KEYS = {"return": 36, "tab": 48, "delete": 51, "escape": 53}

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
# reaches argv. The simulator is checked before every event.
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
  Application(HOST).activate();
  delay(0.6);
  const requireFront = () => {
    // System Events, because NSWorkspace's answer is cached without a run loop.
    const front = Application("System Events").processes.whose({ frontmost: true })[0].bundleIdentifier();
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
      delay(0.012);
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

# expo-mcp's driver has no drag. This one works from inside the simulator, so a
# locked Mac does not stop it. SpringBoard covers the whole screen, and a touch
# sent through it lands on whatever is in front without accepting an alert.
DRAG = r"""
import XCTest

final class Drag: XCTestCase {
  func testDrag() {
    let screen = XCUIApplication(bundleIdentifier: "com.apple.springboard")
    let size = screen.frame.size
    func point(_ nameX: String, _ nameY: String) -> XCUICoordinate {
      let sent = ProcessInfo.processInfo.environment
      let x = Double(sent[nameX]!)!, y = Double(sent[nameY]!)!
      // A screenshot stays portrait when the device turns; XCTest's coordinates turn with it.
      let offset = switch XCUIDevice.shared.orientation {
      case .landscapeLeft: CGVector(dx: y, dy: size.width - x)
      case .landscapeRight: CGVector(dx: size.height - y, dy: x)
      default: CGVector(dx: x, dy: y)
      }
      return screen.coordinate(withNormalizedOffset: .zero).withOffset(offset)
    }
    // XCTest slows the finger down over the hold; at 0.1 s the content still glided on.
    point("X1", "Y1").press(
      forDuration: 0, thenDragTo: point("X2", "Y2"), withVelocity: .default, thenHoldForDuration: 0.5)
  }
}
"""


class Failure(Exception):
    pass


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


def require_unlocked():
    """A locked Mac shows its lock screen in front of every app, so no event can reach the simulator."""
    result = run("ioreg", "-a", "-n", "Root", "-d", "1")
    if result.returncode:
        raise Failure("ioreg could not say whether the Mac's screen is locked")
    if plistlib.loads(result.stdout).get("IOConsoleLocked"):
        raise Failure("the Mac's screen is locked and must be unlocked by the user before type or key can work")


def post_events(job):
    # -e carries the script and stdin the events, so argv holds no typed text.
    result = run("osascript", "-l", "JavaScript", "-e", JXA, input=json.dumps(job).encode())
    if result.returncode:
        require_unlocked()  # it may have locked since main() checked
        # Only the script's own reasons are shown; an osascript error could quote its input.
        reason = result.stderr.decode(errors="replace").partition("QA: ")[2].splitlines()
        raise Failure(reason[0] if reason else "osascript could not post the events")


def require_expo_mcp():
    if not EXPO_MCP.exists():
        raise Failure("expo-mcp is not installed; run: npm ci --prefix tools/expo-mcp --ignore-scripts")


def ui_test(device, xctestrun, *options, **sent):
    """Run a built UI test on the simulator, with sent as its environment."""
    with tempfile.TemporaryDirectory() as scratch:
        return run(
            "xcodebuild", "test-without-building", "-xctestrun", str(xctestrun),
            "-destination", f"platform=iOS Simulator,id={device['udid']}", "-derivedDataPath", scratch,
            "-parallel-testing-enabled", "NO", *options, timeout=180,
            env={**os.environ, **{f"TEST_RUNNER_{name}": str(value) for name, value in sent.items()}})


def tap_alert(device, x, y):
    """Tap a system alert as part of SpringBoard, which owns it.

    expo-mcp can only target the app. XCTest then sees the alert as an
    interruption and dismisses it by its default button before the tap, so
    Cancel would accept. This runs expo-mcp's own driver on SpringBoard instead.
    """
    require_expo_mcp()
    app = json.loads((MOBILE / "app.json").read_text())["expo"]["ios"]["bundleIdentifier"]
    result = ui_test(device, XCTESTRUN, "-only-testing:AutomationUITests/AutomationUITests/testAutomationActions",
                     TARGET_BUNDLE_ID="com.apple.springboard", ACTION="tapByCoordinates", X=x, Y=y)
    # Targeting SpringBoard goes to the home screen; the app is still running behind it.
    simctl("launch", device["udid"], app)
    # The driver reports a tap it could not make in its answer, not its exit code.
    if result.returncode or b'"success":true' not in b"".join(result.stdout.split()):
        raise Failure("the tap on the alert failed")


def drag_test():
    """The .xctestrun of DRAG, built on first use of this script with this Xcode."""
    version = run("xcodebuild", "-version")
    if version.returncode:
        raise Failure("xcodebuild is not available")
    built = CACHE / hashlib.sha256(pathlib.Path(__file__).read_bytes() + version.stdout).hexdigest()[:16]
    if built.exists():
        return built / "drag.xctestrun"
    CACHE.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=CACHE) as scratch:
        scratch = pathlib.Path(scratch)
        sdk = ("xcrun", "--sdk", "iphonesimulator")
        developer = pathlib.Path(run(*sdk, "--show-sdk-platform-path").stdout.decode().strip()) / "Developer"
        # Xcode's own host app for UI tests, with its build settings filled in.
        host = scratch / "build/Runner.app"
        shutil.copytree(developer / "Library/Xcode/Agents/XCTRunner.app", host)
        info = plistlib.loads((host / "Info.plist").read_bytes())
        name, bundle = "XCTRunner", "co.bex.qa-mobile"
        info |= {"CFBundleExecutable": name, "CFBundleName": name, "CFBundleIdentifier": f"{bundle}.xctrunner"}
        (host / "Info.plist").write_bytes(plistlib.dumps(info))
        test = host / "PlugIns/Drag.xctest"
        test.mkdir(parents=True)
        (test / "Info.plist").write_bytes(plistlib.dumps(
            {"CFBundleExecutable": "Drag", "CFBundleIdentifier": bundle, "CFBundlePackageType": "BNDL"}))
        source = scratch / "Drag.swift"
        source.write_text(DRAG)
        result = run(
            *sdk, "swiftc", "-module-name", "Drag", "-target", f"{platform.machine()}-apple-ios16.0-simulator",
            "-emit-library", "-Xlinker", "-bundle", "-F", str(developer / "Library/Frameworks"),
            "-I", str(developer / "usr/lib"), "-L", str(developer / "usr/lib"), str(source), "-o", str(test / "Drag"),
            timeout=180)
        if result.returncode:
            raise Failure(f"could not build the drag test: {result.stderr.decode(errors='replace').strip()[:300]}")
        libraries = "__PLATFORMS__/iPhoneSimulator.platform/Developer"
        (scratch / "build/drag.xctestrun").write_bytes(plistlib.dumps({
            "__xctestrun_metadata__": {"FormatVersion": 1},
            "Drag": {
                "IsUITestBundle": True,
                "IsXCTRunnerHostedTestBundle": True,
                "ProductModuleName": "Drag",
                "TestBundlePath": "__TESTHOST__/PlugIns/Drag.xctest",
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
    return built / "drag.xctestrun"


def drag(device, x1, y1, x2, y2):
    result = ui_test(device, drag_test(), X1=x1, Y1=y1, X2=x2, Y2=y2)
    if result.returncode:
        output = (result.stdout + result.stderr).decode(errors="replace")
        raise Failure("the drag failed: " + next((line for line in output.splitlines() if "error:" in line), "")[:300])


class ExpoMcp:
    """One expo-mcp stdio server, for one command."""

    def __enter__(self):
        require_expo_mcp()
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
    tap.add_argument("--alert", action="store_true")
    dragging = commands.add_parser("drag")
    for name in ("x1", "y1", "x2", "y2"):
        dragging.add_argument(name, type=float)
    typing = commands.add_parser("type")
    typing.add_argument("text", nargs="?")
    typing.add_argument("--env")
    typing.add_argument("--clear", action="store_true")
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
    if args.command == "tap" and args.alert and args.id:
        parser.error("tap --alert takes X Y")
    if args.command == "type" and (args.text is None) == (args.env is None):
        parser.error("type takes TEXT or --env NAME")
    return args


def main(argv):
    args = parse(argv)
    if args.command == "tools":
        with ExpoMcp() as mcp:
            for tool in mcp.request("tools/list", {})["tools"]:
                print(tool["name"], json.dumps(tool["inputSchema"].get("properties", {})))
        return
    if args.command in ("unlocked", "type", "key"):
        require_unlocked()
    if args.command == "unlocked":
        print("unlocked")
        return
    device = booted_device()
    print(f"{device['name']} {device['udid']}")
    if args.command == "screenshot":
        width, height = screenshot(device, args.full, args.out)
        print(f"{args.out} ({width}x{height} points)")
    elif args.command == "tap" and args.alert:
        tap_alert(device, *args.point)
        print("tapped")
    elif args.command == "tap":
        with ExpoMcp() as mcp:
            mcp.call("automation_tap", {"testID": args.id} if args.id else {"x": args.point[0], "y": args.point[1]})
    elif args.command == "drag":
        drag(device, args.x1, args.y1, args.x2, args.y2)
        print("dragged")
    elif args.command == "type":
        text = os.environ.get(args.env, "") if args.env else args.text
        if not text:
            raise Failure(f"{args.env or 'TEXT'} is empty; nothing was typed")
        post_events({"keys": key_events(text, args.clear)})
        print("typed")
    elif args.command == "key":
        post_events({"keys": [[KEYS[args.name], False, False]]})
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
