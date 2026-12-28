// The phone as a person has it: what is on the screen, and a finger. Every wait
// ends with what was on the screen instead.
const { execFile } = require("node:child_process");
const { writeFileSync } = require("node:fs");
const path = require("node:path");
const { setTimeout: sleep } = require("node:timers/promises");
const { promisify } = require("node:util");

const PACKAGE = "co.bex.mobile";
// A debug build's own notice of a console warning or error, over the tab bar.
const CONSOLE_NOTICE = /^Open debugger to view warnings\.$|^!, /;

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
          x: Math.round((left + right) / 2),
          y: Math.round((top + bottom) / 2),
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
  const nodes = parseNodes(lastXml);
  const notice = nodes.find(matches(CONSOLE_NOTICE));
  if (!notice) return nodes;
  console.log(`note ${notice.labels.join(" ")}`);
  const { width } = await screen();
  await tapAt({ x: Math.round(width * 0.92), y: notice.y });
  return null;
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

async function tap(wanted, seconds) {
  await tapAt(await see(wanted, seconds));
}

/** A tab is the lowest of the nodes with its name. */
async function tapTab(name) {
  const lowest = (nodes) =>
    nodes
      .filter(matches(name))
      .sort((a, b) => b.y - a.y)
      .at(0);
  await tapAt(await until(`tab ${name}`, lowest, 30));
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

async function back() {
  await shell("input", "keyevent", "KEYCODE_BACK");
}

async function restartApp() {
  await shell("am", "force-stop", PACKAGE);
  await shell("am", "start", "-n", `${PACKAGE}/.MainActivity`);
}

/** The app comes to the front as it is, unless Android has ended it. */
async function openFromIcon() {
  const main = "-a android.intent.action.MAIN";
  const launcher = "-c android.intent.category.LAUNCHER";
  await shell(`am start ${main} ${launcher} -n ${PACKAGE}/.MainActivity`);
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

/** Android builds the app again in its process, and React mounts once more. */
async function rebuildWith(change) {
  await adb("logcat", "-c");
  await change();
  for (let second = 0; second < 30; second++) {
    if (
      /Running "main"/.test(await adb("logcat", "-d", "-s", "ReactNativeJS:*"))
    )
      return;
    await sleep(1000);
  }
  throw new Error("Android did not build the app again");
}

const setFontScale = (scale) =>
  shell("settings", "put", "system", "font_scale", String(scale));
const setRotation = (quarter) =>
  shell("settings", "put", "system", "user_rotation", String(quarter));

module.exports = {
  adb,
  back,
  endApp,
  keepEvidence,
  openFromIcon,
  prepare,
  reach,
  rebuildWith,
  restartApp,
  see,
  setFontScale,
  setRotation,
  tap,
  tapAt,
  tapTab,
  waitForMetro,
};
