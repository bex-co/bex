// The phone as a person has it: what is on the screen, and a finger. Every wait
// ends with what was on the screen instead.
const { execFile } = require("node:child_process");
const { writeFileSync } = require("node:fs");
const path = require("node:path");
const { setTimeout: sleep } = require("node:timers/promises");
const { promisify } = require("node:util");
const { gunzipSync } = require("node:zlib");

const PACKAGE = "co.bex.mobile";

// Never the Sync kind: the fixture API answers the app from this same process.
async function run(encoding, args) {
  const { stdout } = await promisify(execFile)("adb", args, {
    encoding,
    timeout: 60_000,
    maxBuffer: 64 * 1024 * 1024,
  });
  return stdout;
}
const adb = (...args) => run("utf8", args);
const shell = (...args) => adb("shell", ...args);

const ENTITIES = { amp: "&", lt: "<", gt: ">", quot: '"', apos: "'" };
const decode = (value) =>
  value.replace(/&(?:#(\d+)|(\w+));/g, (_, code, name) =>
    code ? String.fromCodePoint(Number(code)) : ENTITIES[name],
  );

/** The nodes of a uiautomator dump that take up room on the screen. */
function parseNodes(xml) {
  return [...xml.matchAll(/<node((?: [\w-]+="[^"]*")*)/g)].flatMap(
    ([, raw]) => {
      const attributes = Object.fromEntries(
        [...raw.matchAll(/([\w-]+)="([^"]*)"/g)].map(([, name, value]) => [
          name,
          decode(value),
        ]),
      );
      const [left, top, right, bottom] = (attributes.bounds ?? "")
        .match(/-?\d+/g)
        ?.map(Number) ?? [0, 0, 0, 0];
      if (right <= left || bottom <= top) return [];
      return [
        {
          labels: [attributes.text, attributes["content-desc"]].filter(Boolean),
          focused: attributes.focused === "true",
          x: Math.round((left + right) / 2),
          y: Math.round((top + bottom) / 2),
          width: right - left,
          height: bottom - top,
        },
      ];
    },
  );
}

const matches = (wanted) => (node) =>
  node.labels.some((label) =>
    wanted instanceof RegExp ? wanted.test(label) : label === wanted,
  );

async function tapAt({ x, y }) {
  await shell("input", "tap", String(x), String(y));
}

let lastXml = "";

/** What is on the screen now; null while uiautomator cannot tell. */
async function look() {
  try {
    await shell("rm", "-f", "/sdcard/bex-ui.xml");
    await shell("uiautomator", "dump", "/sdcard/bex-ui.xml");
    lastXml = await shell("cat", "/sdcard/bex-ui.xml");
  } catch {
    return null;
  }
  return parseNodes(lastXml);
}

async function screen() {
  const rotated = /mCurrentRotation=ROTATION_(90|270)/.test(
    await shell("dumpsys", "window", "displays"),
  );
  const sides = (await shell("wm", "size")).match(/\d+/g).slice(-2).map(Number);
  const [width, height] = rotated ? sides.reverse() : sides;
  return { width, height };
}

const shown = (nodes) =>
  [...new Set((nodes ?? []).flatMap(({ labels }) => labels))].join(" | ");

async function until(what, find, seconds) {
  const deadline = Date.now() + seconds * 1000;
  let nodes = null;
  do {
    const seen = await look();
    nodes = seen ?? nodes;
    const found = seen && find(seen);
    if (found) return found;
    await sleep(300);
  } while (Date.now() < deadline);
  throw new Error(`no ${what} in ${seconds}s. On screen: ${shown(nodes)}`);
}

const see = (wanted, seconds = 30) =>
  until(wanted, (nodes) => nodes.find(matches(wanted)), seconds);

/** Until `lower` is below `upper`, or is beside it in one row. */
const stacked = (upper, lower, wanted) =>
  until(
    `${lower} ${wanted ? "below" : "beside"} ${upper}`,
    (nodes) => {
      const [above, below] = [upper, lower].map((text) =>
        nodes.find(matches(text)),
      );
      return above && below && below.y - above.y > 20 === wanted;
    },
    30,
  );

/** Until what is drawn of `wanted` is as wide as `fits` asks. */
const seeWidth = (wanted, fits) =>
  until(
    `${wanted} with a width of ${fits}`,
    (nodes) => nodes.some((node) => matches(wanted)(node) && fits(node.width)),
    30,
  );

/**
 * How high the letters in the middle of `wanted` are, and how many pixels they
 * take. The screen's text says a text that is cut as if it were whole.
 */
async function lettersOf(wanted) {
  const { x, y, width, height } = await see(wanted);
  // As it is, 10 MB, it once broke adb's connection, and the app lost the fixture.
  const raw = gunzipSync(
    await run("buffer", ["exec-out", "screencap | gzip -1"]),
  );
  const row = raw.readUInt32LE(0);
  // Four bytes for each pixel, after a header.
  const start = raw.length - 4 * row * raw.readUInt32LE(4);
  const colorAt = (right, down) => {
    const at = start + 4 * ((y + down) * row + x + right);
    return raw.subarray(at, at + 3);
  };
  const [side, half] = [width, height].map((all) => Math.floor(all * 0.35));
  const paper = colorAt(-side, -half);
  const rows = [];
  for (let down = -half; down <= half; down++)
    for (let right = -side; right <= side; right++)
      if (colorAt(right, down).some((it, i) => Math.abs(it - paper[i]) > 60))
        rows.push(down);
  return {
    high: rows.length && rows.at(-1) - rows[0] + 1,
    pixels: rows.length,
  };
}

/** Until the letters of `wanted` are as `fits` asks. */
async function seeLetters(wanted, fits) {
  const deadline = Date.now() + 30_000;
  let letters;
  do {
    letters = await lettersOf(wanted);
    if (fits(letters)) return;
  } while (Date.now() < deadline);
  throw new Error(`${wanted} has letters of ${JSON.stringify(letters)}`);
}

async function tap(wanted, seconds) {
  await tapAt(await see(wanted, seconds));
}

/** A tab is the lowest of the nodes with its name. */
async function tapTab(name, seconds = 30) {
  const lowest = (nodes) =>
    nodes
      .filter(matches(name))
      .sort((a, b) => b.y - a.y)
      .at(0);
  await tapAt(await until(`tab ${name}`, lowest, seconds));
}

/**
 * Scrolls down, then up, until it is clear of the header and the tab bar. The
 * last row of a page without a tab bar comes no higher than the page's end.
 */
async function reach(wanted) {
  const { width, height } = await screen();
  const x = String(Math.round(width / 2));
  const at = (part) => String(Math.round(height * part));
  const underHeader = (node) => node.y < height * 0.15;
  const overTabBar = (node) => node.y > height * 0.82;
  let nodes = [];
  for (const [from, to, behind] of [
    [0.7, 0.4, underHeader],
    [0.4, 0.7, overTabBar],
  ]) {
    let before = "";
    for (let swipe = 0; swipe < 20; swipe++) {
      nodes = await until("screen", (seen) => seen, 30);
      const found = nodes.filter(matches(wanted));
      const ended = lastXml === before;
      const node = found.find((one) =>
        ended ? !behind(one) : !underHeader(one) && !overTabBar(one),
      );
      if (node) return node;
      if (ended) break;
      before = lastXml;
      await shell("input", "swipe", x, at(from), x, at(to), "400");
      await sleep(500);
    }
  }
  throw new Error(`cannot scroll to ${wanted}. On screen: ${shown(nodes)}`);
}

const pressKey = (name) => shell("input", "keyevent", `KEYCODE_${name}`);
const back = () => pressKey("BACK");
/** As a hardware keyboard does. */
const type = (text) => shell("input", "text", text);

/** Until the keyboard on the screen is open, or no longer is. */
async function keyboardOpen(wanted) {
  for (let second = 0; second < 30; second++) {
    const state = await shell("dumpsys", "input_method");
    if (/mInputShown=true/.test(state) === wanted) return;
    await sleep(1000);
  }
  throw new Error(`the keyboard ${wanted ? "did not open" : "stayed open"}`);
}

/** The key at the lower right of the keyboard on the screen: Done, or Search. */
async function pressDone() {
  const { width, height } = await screen();
  await tapAt({ x: Math.round(width * 0.92), y: Math.round(height * 0.91) });
}

/** What Enter would press, or "nothing" when the screen does not show it. */
async function focused() {
  const nodes = await until("screen", (seen) => seen, 30);
  return nodes.find((node) => node.focused)?.labels[0] ?? "nothing";
}

/** Until Enter would press it. */
const focusOn = (wanted) =>
  until(
    `focus on ${wanted}`,
    (nodes) => nodes.find((node) => node.focused && matches(wanted)(node)),
    30,
  );

/** Until the home screen is in front, or no longer is. */
async function homeInFront(wanted) {
  for (let second = 0; second < 30; second++) {
    const activities = await shell("dumpsys", "activity", "activities");
    const home = /topResumedActivity=.*\.(nexuslauncher|launcher3)\//;
    if (home.test(activities) === wanted) return;
    await sleep(1000);
  }
  throw new Error(`the home screen ${wanted ? "did not open" : "stayed"}`);
}

/** A start of what is behind the app's icon. */
const launcherStart = (flags, extras = "") =>
  "am start -a android.intent.action.MAIN -c android.intent.category.LAUNCHER" +
  ` -f ${flags} -n ${PACKAGE}/co.bex.launcher.LauncherActivity ${extras}`;

async function home() {
  await pressKey("HOME");
  await homeInFront(true);
}

/**
 * To the home screen, and back into the app by its icon. The store's Open button
 * asks without the flag of a home screen (FLAG_ACTIVITY_RESET_TASK_IF_NEEDED),
 * and Android then starts what is behind the icon also when the app is open.
 */
async function reopen({ store = false } = {}) {
  await home();
  await shell(launcherStart(store ? "0x10000000" : "0x10200000"));
  await homeInFront(false);
}

const stopApp = () => shell("am", "force-stop", PACKAGE);

async function restartApp() {
  await stopApp();
  await reopen();
}

/** The signed-in session. Only the app knows it, and names its inbox after it. */
async function sessionId() {
  const names = await shell(
    `run-as ${PACKAGE} grep -aoE 'inbox.v1:[0-9a-f-]{36}' databases/RKStorage`,
  );
  return names.trim().slice(-36);
}

const openLink = (url) =>
  shell("am", "start", "-a", "android.intent.action.VIEW", "-d", url, PACKAGE);

/** What Firebase starts when a person taps an alert that it showed. */
const alertStart = (data) =>
  launcherStart(
    "0x14000000",
    `--es google.message_id ${data.notificationId} --es title 'An alert'` +
      ` --es message 'Its text' --es body '${JSON.stringify(data)}'`,
  );

const tapAlert = (data) => shell(alertStart(data));

/** The second one while the first starts the app, whose script does not run yet. */
async function tapTwoAlerts(first, second) {
  await adb("logcat", "-c");
  const starting = `logcat -s ActivityTaskManager -m 1 -e '${PACKAGE}/.MainActivity'`;
  await shell(`${alertStart(first)}; ${starting}; ${alertStart(second)}`);
}

/** As Android does to an app behind another one when memory is short. */
async function endApp() {
  for (let second = 0; second < 30; second++) {
    await shell("am", "kill", PACKAGE);
    if (!(await shell(`pidof ${PACKAGE} || true`)).trim()) return;
    await sleep(1000);
  }
  throw new Error("Android did not end the app");
}

async function prepare(apk) {
  for (const scale of ["window", "transition"])
    await shell("settings", "put", "global", `${scale}_animation_scale`, "0");
  await shell("settings", "put", "global", "animator_duration_scale", "0");
  await shell("settings", "put", "global", "hide_error_dialogs", "1");
  // Some emulators have a hardware keyboard, and then open none on the screen.
  await shell("settings", "put", "secure", "show_ime_with_hard_keyboard", "1");
  await shell("settings", "put", "system", "accelerometer_rotation", "0");
  // Chrome asks about accounts and defaults before its first page.
  await shell(
    "echo 'chrome --disable-fre --no-first-run --no-default-browser-check' > /data/local/tmp/chrome-command-line",
  );
  await shell("am", "set-debug-app", "--persistent", "com.android.chrome");
  // Every look at the screen logs a line for each view that is not in it.
  await adb("logcat", "-G", "16M");
  await adb("install", "-r", apk);
}

/**
 * Until the phone itself gets an answer. An app that opens before Metro
 * listens, or before the emulator's network is up, finds no script and stops.
 * An emulator's app asks for Metro at 10.0.2.2, not through `adb reverse`.
 */
async function waitForMetro(port) {
  // The image has no curl.
  const ask =
    `printf 'GET /status HTTP/1.0\\r\\nHost: 10.0.2.2:${port}\\r\\n\\r\\n'` +
    ` | nc -w 5 10.0.2.2 ${port} 2>&1`;
  const started = Date.now();
  let before = "at once";
  while (Date.now() - started < 120_000) {
    const answer = await shell(ask).catch((error) => error.stdout);
    if (answer.includes("packager-status:running")) {
      const waited = Math.round((Date.now() - started) / 1000);
      return console.log(`note Metro answers after ${waited}s: ${before}`);
    }
    before = answer.trim() || "no answer";
    await sleep(1000);
  }
  throw new Error(`the emulator does not reach Metro: ${before}`);
}

/** What a person needs to see why a journey failed. */
async function keepEvidence(directory, name) {
  const save = async (file, read) => {
    try {
      writeFileSync(path.join(directory, `${name}${file}`), await read());
    } catch (error) {
      console.error(`could not save ${name}${file}: ${error.message}`);
    }
  };
  await save(".png", () => run("buffer", ["exec-out", "screencap", "-p"]));
  await save(".xml", () => lastXml);
  await save(".log", () =>
    adb("logcat", "-d", "AccessibilityNodeInfoDumper:S", "*:V"),
  );
}

/** Whether Android built the app's screens since the log was emptied. */
const built = async () =>
  /Running "main"/.test(await adb("logcat", "-d", "-s", "ReactNativeJS:*"));

/** Android builds the app again in its process, and React mounts once more. */
async function rebuild() {
  await adb("logcat", "-c");
  // FLAG_ACTIVITY_NEW_TASK and FLAG_ACTIVITY_CLEAR_TASK.
  await shell(`am start -f 0x10008000 -n ${PACKAGE}/.MainActivity`);
  for (let second = 0; second < 30; second++) {
    if (await built()) return;
    await sleep(1000);
  }
  throw new Error("Android did not build the app again");
}

async function keepWith(change) {
  await adb("logcat", "-c");
  await change();
  if (await built()) throw new Error("Android built the app again");
}

const setFontScale = (scale) =>
  shell("settings", "put", "system", "font_scale", String(scale));
/** What the phone calls display size. Without a value, its own. */
const setDensity = (density = "reset") =>
  shell("wm", "density", String(density));
const setBoldText = (on) =>
  shell(
    "settings",
    "put",
    "secure",
    "font_weight_adjustment",
    on ? "300" : "0",
  );
const setRotation = (quarter) =>
  shell("settings", "put", "system", "user_rotation", String(quarter));

module.exports = {
  adb,
  back,
  endApp,
  focused,
  focusOn,
  home,
  homeInFront,
  keepEvidence,
  keepWith,
  keyboardOpen,
  lettersOf,
  openLink,
  prepare,
  pressDone,
  pressKey,
  reach,
  rebuild,
  reopen,
  restartApp,
  see,
  seeLetters,
  seeWidth,
  stacked,
  sessionId,
  setBoldText,
  setDensity,
  setFontScale,
  setRotation,
  stopApp,
  tap,
  tapAlert,
  tapAt,
  tapTab,
  tapTwoAlerts,
  type,
  waitForMetro,
};
