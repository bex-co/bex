// What a rollout does to a browser (w4/m348, w4/651, w39/m4), and what the
// content security policy refuses of the dashboard's own pages, in a real one:
// run `yarn build`, then `yarn test:rollout`, as dashboard-test.yml does. It
// needs Chrome or Chromium (CHROME_BIN overrides the search) and takes about a
// minute.
//
// A proxy stands in for Traefik while an old and a new dashboard pod serve side
// by side. The new build is a copy of `.output` with every hashed asset renamed
// and a build id of its own: every chunk URL differs, the worst case, without
// building twice. A miss answers what the built server answers it with.

import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import {
  cpSync,
  existsSync,
  mkdtempSync,
  openSync,
  readFileSync,
  readdirSync,
  renameSync,
  rmSync,
  statSync,
  writeFileSync,
} from "node:fs";
import { createServer, request } from "node:http";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { after, before, test } from "node:test";
import { fileURLToPath } from "node:url";

const OUTPUT = fileURLToPath(new URL("../.output", import.meta.url));
const ASSETS = "_assets";
const LOADS = 12;
/** How often a page reloads for its entry script or its stylesheet, or for a
 * build's chunks (`RELOAD_WAITS` in preload-error-reload.ts). */
const RELOADS = 6;
/** The waits before those reloads add up to 31 seconds: here, to 1.5. */
const HURRIED = `{ const { setTimeout } = window; window.setTimeout = (run, ms) => setTimeout(run, ms / 20); }`;
// A public page that reads no backend, and a link to another route's chunk.
const PAGE = "/auth/error";
const PAGE_CHUNK = new RegExp(`^/${ASSETS}/auth\\.error-[\\w-]{8}\\.js$`);
// The app's own stylesheet: every page's first.
const STYLESHEET = new RegExp(`^/${ASSETS}/style-[\\w-]{8}\\.css$`);

const delay = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

async function until(what, check, ms = 15_000) {
  const deadline = Date.now() + ms;
  for (;;) {
    const value = await check().catch(() => undefined);
    if (value) return value;
    if (Date.now() > deadline) throw new Error(`timed out: ${what}`);
    await delay(50);
  }
}

function* files(dir) {
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    if (entry.name === "node_modules") continue;
    const path = join(dir, entry.name);
    if (entry.isDirectory()) yield* files(path);
    else yield path;
  }
}

/** Renames every hashed asset of the build at `dir`, and moves its build id. */
function makeNextBuild(dir) {
  const assets = join(dir, "public", ASSETS);
  const renamed = new Map(
    readdirSync(assets)
      .filter((name) => /-[\w-]{8}\.(js|css)$/.test(name))
      // Same length: the server's asset manifest holds each file's size.
      .map((name) => [
        name,
        name.replace(/(.)(?=\.\w+$)/, (last) => (last === "Z" ? "Y" : "Z")),
      ]),
  );
  assert.equal(new Set(renamed.values()).size, renamed.size, "names collide");
  assert.ok(renamed.size > 50, "the build has no hashed assets to rename");
  // `VITE_BEX_BUILD_ID` is the build's Date.now() in base 36.
  const built = statSync(join(dir, "nitro.json")).mtimeMs;
  let buildIds = 0;
  for (const path of files(dir)) {
    if (!/\.(m?js|css|json|html)$/.test(path)) continue;
    const text = readFileSync(path, "utf8");
    const next = text
      .replace(/[\w.$-]+-[\w-]{8}\.(?:js|css)\b/g, (name) => {
        return renamed.get(name) ?? name;
      })
      .replace(/(?<=["'`:])[0-9a-z]{8}(?=["'`])/g, (id) => {
        if (Math.abs(parseInt(id, 36) - built) > 3_600_000) return id;
        buildIds++;
        return (parseInt(id, 36) + 1).toString(36);
      });
    if (next !== text) writeFileSync(path, next);
  }
  assert.ok(buildIds > 0, "found no build id to move");
  for (const [from, to] of renamed) {
    renameSync(join(assets, from), join(assets, to));
  }
}

const cleanups = [];
let scratch;
let cdp;
let origin;
/** Which build answers a request. */
let route = (_req) => 0;
let misses = 0;
/** Assets already served once, as Cloudflare keeps them: a 200 is immutable, a
 * 404 is `no-store`. */
const edge = new Map();
/** The documents browsers asked for, in order. */
const documents = [];
/** What the policy refused, as the pages reported it (`report-uri`). */
const refusals = [];
/** What happened in each tab, by its session: printed for a load that fails. */
const histories = new Map();
const HISTORY = {
  "Network.responseReceived": ({ response }) =>
    `${response.status} ${response.url.replace(origin, "")}`,
  "Network.loadingFailed": ({ canceled, errorText }) => !canceled && errorText,
  "Runtime.exceptionThrown": ({ exceptionDetails }) =>
    exceptionDetails.exception?.description ?? exceptionDetails.text,
};

function freePort() {
  return new Promise((resolve) => {
    const probe = createServer().listen(0, "127.0.0.1", () => {
      const { port } = probe.address();
      probe.close(() => resolve(port));
    });
  });
}

async function serve(output) {
  const port = await freePort();
  const child = spawn("node", [join(output, "server/index.mjs")], {
    env: { ...process.env, NODE_ENV: "production", PORT: String(port) },
    stdio: "ignore",
  });
  cleanups.push(() => child.kill());
  await until("the built server starts", () =>
    fetch(`http://127.0.0.1:${port}/health`),
  );
  return port;
}

async function startBrowser() {
  const chrome = [
    process.env.CHROME_BIN,
    "/usr/bin/google-chrome",
    "/usr/bin/chromium",
    "/usr/bin/chromium-browser",
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
    "/Applications/Chromium.app/Contents/MacOS/Chromium",
  ].find((path) => path && existsSync(path));
  assert.ok(chrome, "Chrome/Chromium not found; set CHROME_BIN");
  const profile = join(scratch, "profile");
  const log = join(scratch, "chrome.log");
  const child = spawn(
    chrome,
    [
      "--headless=new",
      // Whatever this machine's: a probe below misses the English catalog.
      "--accept-lang=en-US",
      "--disable-background-networking",
      "--disable-extensions",
      "--disable-gpu",
      "--no-first-run",
      "--no-proxy-server",
      "--no-sandbox",
      "--remote-debugging-port=0",
      // Nothing leaves this machine: the page's Kratos and API hosts, and
      // analytics, resolve to nothing.
      "--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1",
      `--user-data-dir=${profile}`,
      "about:blank",
    ],
    { stdio: ["ignore", "ignore", openSync(log, "w")] },
  );
  cleanups.push(() => child.kill());
  const active = join(profile, "DevToolsActivePort");
  // A hosted runner's first Chrome start takes from under 3 to over 15 seconds.
  const started = await until(
    "Chrome starts",
    async () => readFileSync(active, "utf8"),
    60_000,
  ).catch((error) => {
    const state = child.exitCode ?? child.signalCode ?? "still running";
    throw new Error(
      `${error.message} (exit: ${state})\n${readFileSync(log, "utf8")}`,
    );
  });
  const [port, path] = started.trim().split("\n");
  const socket = new WebSocket(`ws://127.0.0.1:${port}${path}`);
  await new Promise((resolve, reject) => {
    socket.onopen = resolve;
    socket.onerror = reject;
  });
  let id = 0;
  const pending = new Map();
  socket.onmessage = ({ data }) => {
    const message = JSON.parse(data);
    const line = HISTORY[message.method]?.(message.params);
    if (line) histories.get(message.sessionId)?.push(line);
    const waiting = pending.get(message.id);
    pending.delete(message.id);
    if (message.error) waiting?.reject(new Error(message.error.message));
    else waiting?.resolve(message.result);
  };
  return (method, params = {}, sessionId) =>
    new Promise((resolve, reject) => {
      pending.set(++id, { resolve, reject });
      socket.send(JSON.stringify({ id, method, params, sessionId }));
    });
}

/** A tab with storage and cache of its own. `setup` runs before each page's own
 * scripts. */
async function openTab(path, setup = "") {
  const { browserContextId } = await cdp("Target.createBrowserContext");
  const { targetId } = await cdp("Target.createTarget", {
    url: "about:blank",
    browserContextId,
  });
  const { sessionId } = await cdp("Target.attachToTarget", {
    targetId,
    flatten: true,
  });
  const history = [];
  histories.set(sessionId, history);
  await cdp("Page.enable", {}, sessionId);
  await cdp("Network.enable", {}, sessionId);
  await cdp("Runtime.enable", {}, sessionId);
  await cdp(
    "Page.addScriptToEvaluateOnNewDocument",
    { source: setup },
    sessionId,
  );
  await cdp("Page.navigate", { url: origin + path }, sessionId);
  return {
    history,
    async run(expression) {
      const { result, exceptionDetails } = await cdp(
        "Runtime.evaluate",
        { expression, awaitPromise: true, returnByValue: true },
        sessionId,
      );
      if (exceptionDetails) throw new Error(exceptionDetails.text);
      return result.value;
    },
    async mouse(type, { x, y }) {
      await cdp(
        "Input.dispatchMouseEvent",
        { type, x, y, button: "left", clickCount: 1 },
        sessionId,
      );
    },
    // On a busy machine Chrome may never answer for a tab that is just leaving
    // for another site. It has nothing more to ask of the proxy.
    close: () =>
      Promise.race([
        cdp("Target.disposeBrowserContext", { browserContextId }),
        delay(2_000),
      ]),
  };
}

// PAGE and the error screen have the same heading, but not the same links.
const SHOWN = `[...document.querySelectorAll("h1, a")].map((node) => node.textContent).join(" | ")`;
const LOST = `document.querySelector('[data-testid="error-page"]') !== null`;
// React has attached to the document: what a reload of a stale page restores.
const HYDRATED = `[...document.querySelectorAll("body *")].some((node) => Object.keys(node).some((key) => key.startsWith("__reactFiber")))`;

// The app's stylesheet applies: it names the page's colors.
const STYLED = `getComputedStyle(document.documentElement).getPropertyValue("--background") !== ""`;

/** What the load in `tab` ends on, or what it shows after 45 seconds. */
async function endOf(tab) {
  const state = async () => {
    const { loaded, ...end } = await tab.run(
      `({ shown: ${SHOWN}, lost: ${LOST}, hydrated: ${HYDRATED}, styled: ${STYLED}, loaded: performance.timeOrigin })`,
    );
    return { loaded, end };
  };
  // A page already reloading for a missing chunk can still hydrate before the
  // next document arrives: the end is one still there a second on. One that
  // waits for its next reload shows a spinner, and no heading or link. One that
  // waits to ask for its stylesheet again has no style.
  const settled = async () => {
    const seen = await state();
    const { hydrated, shown, styled } = seen.end;
    if (!hydrated || !shown || !styled) return undefined;
    await delay(1_000);
    const now = await state();
    const still = now.end.hydrated && now.end.shown && now.end.styled;
    return still && now.loaded === seen.loaded && now;
  };
  // Its reloads may take 31 seconds.
  return (await until("the load ends", settled, 45_000).catch(state)).end;
}

before(async () => {
  assert.ok(existsSync(OUTPUT), "no .output: run `yarn build` first");
  scratch = mkdtempSync(join(tmpdir(), "bex-rollout-"));
  const next = join(scratch, "next");
  cpSync(OUTPUT, next, { recursive: true, preserveTimestamps: true });
  makeNextBuild(next);
  const ports = await Promise.all([serve(OUTPUT), serve(next)]);
  const proxy = createServer((req, res) => {
    if (req.headers["sec-fetch-dest"] === "document") documents.push(req.url);
    if (req.url === "/api/client-errors") {
      let body = "";
      req.on("data", (chunk) => (body += chunk));
      req.on("end", () => {
        const report = JSON.parse(body)["csp-report"];
        if (!report) return;
        const { pathname } = new URL(report["document-uri"]);
        refusals.push(
          `${pathname}: ${report["effective-directive"]} ${report["blocked-uri"]}`,
        );
      });
    }
    const kept = edge.get(req.url);
    if (kept) return res.writeHead(200, kept.headers).end(kept.body);
    const upstream = request(
      {
        host: "127.0.0.1",
        port: ports[route(req)],
        path: req.url,
        method: req.method,
        headers: req.headers,
      },
      (answer) => {
        if (answer.statusCode === 404) misses++;
        res.writeHead(answer.statusCode, answer.headers);
        if (answer.statusCode === 200 && req.url.startsWith(`/${ASSETS}/`)) {
          const chunks = [];
          answer.on("data", (chunk) => chunks.push(chunk));
          answer.on("end", () =>
            edge.set(req.url, {
              headers: answer.headers,
              body: Buffer.concat(chunks),
            }),
          );
        }
        answer.pipe(res);
      },
    );
    upstream.on("error", () => res.destroy());
    req.pipe(upstream);
  });
  await new Promise((resolve) => proxy.listen(0, "127.0.0.1", resolve));
  cleanups.push(() => proxy.closeAllConnections());
  cleanups.push(() => proxy.close());
  origin = `http://127.0.0.1:${proxy.address().port}`;
  cdp = await startBrowser();
});

after(async () => {
  for (const cleanup of cleanups.reverse()) cleanup();
  await delay(300);
  rmSync(scratch, { recursive: true, force: true, maxRetries: 5 });
});

test("an undisturbed load of either build hydrates (the probes below are not vacuous)", async () => {
  for (const build of [0, 1]) {
    route = () => build;
    const tab = await openTab(PAGE);
    await until(`build ${build} hydrates`, () => tab.run(HYDRATED));
    assert.equal(misses, 0);
    await tab.close();
  }
  edge.clear();
});

// These pages read no backend to draw. The signed-in ones report to the pod's
// log in production (README, Errors in production).
test("the policy refuses nothing the public pages ask for", async () => {
  route = () => 0;
  const pages = [
    PAGE,
    "/auth/login",
    "/auth/sign-up",
    "/auth/forgot-password",
    "/auth/account-deleted",
    "/auth/device/success",
    "/invite",
    "/no-such-page",
  ];
  const tabs = await Promise.all(pages.map((path) => openTab(path)));
  // Without a Kratos to reach, the sign-in pages soon leave for its address.
  await Promise.all(
    tabs.map((tab, i) =>
      until(`${pages[i]} hydrates or leaves`, () =>
        tab.run(`${HYDRATED} || location.origin !== ${JSON.stringify(origin)}`),
      ),
    ),
  );
  await delay(1_000);
  assert.deepEqual(refusals, []);
  // And a handler written into the page's HTML is refused, and heard of.
  await tabs[0].run(
    `document.body.insertAdjacentHTML("beforeend", '<img src="data:," onerror="window.__injected = true">')`,
  );
  await until("a refusal is reported", async () => refusals.length > 0);
  assert.deepEqual(refusals, [`${PAGE}: script-src-attr inline`]);
  assert.equal(await tabs[0].run(`window.__injected`), undefined);
  await Promise.all(tabs.map((tab) => tab.close()));
});

test("a tab left open across a deploy: a hover never reloads it, a click arrives", async () => {
  route = () => 0;
  const tab = await openTab(PAGE);
  await until("the page hydrates", () => tab.run(HYDRATED));
  await tab.run(`window.__sameDocument = true`);
  route = () => 1;
  edge.clear();
  const before = misses;
  const loaded = documents.length;
  const link = await tab.run(`(() => {
    const a = [...document.querySelectorAll("a[href^='/']")]
      .find((a) => new URL(a.href).pathname !== location.pathname && a.offsetParent);
    if (!a) return null;
    a.scrollIntoView({ block: "center" });
    const r = a.getBoundingClientRect();
    return { path: new URL(a.href).pathname, x: r.x + r.width / 2, y: r.y + r.height / 2 };
  })()`);
  assert.ok(link, `${PAGE} has no link to another page`);
  await tab.mouse("mouseMoved", link);
  await until("the hover asks for a chunk that is gone", async () => {
    return misses > before;
  });
  await delay(1_000);
  assert.deepEqual(documents.slice(loaded), [], "the hover reloaded the page");
  assert.ok(await tab.run(`window.__sameDocument === true`));
  await tab.mouse("mousePressed", link);
  await tab.mouse("mouseReleased", link);
  // The new document itself: with no Kratos here, /auth/login soon leaves.
  await until(`the click loads ${link.path} from the new build`, async () =>
    documents.slice(loaded).includes(link.path),
  );
  await tab.close();
});

for (let meets = 1; meets <= RELOADS; meets++) {
  test(`a page whose entry script came from the other pod ${meets} time(s) running reloads and hydrates`, async () => {
    edge.clear();
    const loaded = documents.length;
    // The document is the old pod's until it has been asked for once more.
    route = (req) =>
      req.headers["sec-fetch-dest"] === "document" &&
      documents.length <= loaded + meets
        ? 0
        : 1;
    const tab = await openTab(PAGE, HURRIED);
    await until("the page hydrates", () => tab.run(HYDRATED));
    assert.deepEqual(documents.slice(loaded), Array(meets + 1).fill(PAGE));
    await tab.close();
  });
}

test("a page whose language catalog came from the other pod twice running reloads and hydrates", async () => {
  edge.clear();
  const loaded = documents.length;
  route = (req) =>
    req.url.startsWith(`/${ASSETS}/resources-en-`) &&
    documents.length <= loaded + 2
      ? 1
      : 0;
  const tab = await openTab(PAGE);
  await until("the page hydrates", () => tab.run(HYDRATED));
  assert.deepEqual(documents.slice(loaded), Array(3).fill(PAGE));
  await tab.close();
});

test(`an entry script neither pod has reloads the page ${RELOADS} times, not forever`, async () => {
  edge.clear();
  const loaded = documents.length;
  route = (req) => (req.headers["sec-fetch-dest"] === "document" ? 0 : 1);
  const tab = await openTab(PAGE, HURRIED);
  await until(
    "the page reloads",
    async () => documents.length > loaded + RELOADS,
  );
  // Longer than the longest wait before a reload.
  await delay(2_000);
  assert.deepEqual(documents.slice(loaded), Array(RELOADS + 1).fill(PAGE));
  await tab.close();
});

test("a page whose stylesheet came from the other pod twice running asks for it again, and does not reload", async () => {
  edge.clear();
  const loaded = documents.length;
  let asked = 0;
  route = (req) => (STYLESHEET.test(req.url) && ++asked <= 2 ? 1 : 0);
  const tab = await openTab(PAGE, HURRIED);
  const { hydrated, styled } = await endOf(tab);
  assert.deepEqual({ hydrated, styled }, { hydrated: true, styled: true });
  assert.equal(asked, 3);
  assert.deepEqual(documents.slice(loaded), [PAGE]);
  await tab.close();
});

test("a page whose stylesheet went away with its pod reloads, and ends styled", async () => {
  edge.clear();
  const loaded = documents.length;
  // The old pod's last answers are the document and its scripts.
  route = (req) =>
    documents.length <= loaded + 1 && !STYLESHEET.test(req.url) ? 0 : 1;
  const tab = await openTab(PAGE, HURRIED);
  const { hydrated, styled } = await endOf(tab);
  assert.deepEqual({ hydrated, styled }, { hydrated: true, styled: true });
  assert.deepEqual(documents.slice(loaded), [PAGE, PAGE]);
  await tab.close();
});

/** The build that has this file. */
const owner = (req) => (existsSync(join(OUTPUT, "public", req.url)) ? 0 : 1);

/** Documents of both builds in turn, neither with its stylesheet. */
const inTurnUnstyled = (req) => {
  if (req.headers["sec-fetch-dest"] === "document") return documents.length % 2;
  return STYLESHEET.test(req.url) ? 1 - owner(req) : owner(req);
};

test(`two builds in turn, each without the other's stylesheet, reload the page ${RELOADS} times each, not forever`, async () => {
  edge.clear();
  const loaded = documents.length;
  route = inTurnUnstyled;
  const tab = await openTab(PAGE, HURRIED);
  const all = 2 * RELOADS + 1;
  await until(
    "the page reloads",
    async () => documents.length >= loaded + all,
    45_000,
  );
  // Longer than all the waits before it asks for the stylesheet again.
  await delay(3_000);
  assert.deepEqual(documents.slice(loaded), Array(all).fill(PAGE));
  await until("the page hydrates", () => tab.run(HYDRATED));
  await tab.close();
});

test("a page someone has clicked on never reloads for its stylesheet", async () => {
  edge.clear();
  const loaded = documents.length;
  route = inTurnUnstyled;
  const tab = await openTab(
    PAGE,
    `${HURRIED}
    new MutationObserver((_, body) => {
      if (!document.body) return;
      body.disconnect();
      document.body.click();
    }).observe(document, { childList: true, subtree: true });`,
  );
  await until("the page hydrates", () => tab.run(HYDRATED));
  // Longer than all the waits before it asks for the stylesheet again.
  await delay(3_000);
  assert.deepEqual(documents.slice(loaded), [PAGE]);
  await tab.close();
});

/** How often each build has reloaded the tab for a chunk. The router's own
 * reload, one for each chunk, is not counted here. */
const CHUNK_RELOADS = `Object.entries(sessionStorage)
  .filter(([key]) => key.startsWith("bex:preload-error-reload:"))
  .map(([, reloads]) => Number(reloads))`;

for (const meets of [2, RELOADS]) {
  test(`a page whose own chunk came from the other pod ${meets} times running reloads and opens`, async () => {
    edge.clear();
    const before = misses;
    const loaded = documents.length;
    route = (req) =>
      PAGE_CHUNK.test(req.url) && documents.length <= loaded + meets ? 1 : 0;
    const tab = await openTab(PAGE, HURRIED);
    const { lost, hydrated } = await endOf(tab);
    assert.deepEqual({ lost, hydrated }, { lost: false, hydrated: true });
    assert.ok(misses > before, "no load missed the page's chunk");
    assert.ok(documents.length > loaded + meets, "the page did not reload");
    await tab.close();
  });
}

test("a page whose own chunk neither pod has uses its reloads up, then stays on the error page", async () => {
  edge.clear();
  route = (req) => (PAGE_CHUNK.test(req.url) ? 1 : 0);
  const tab = await openTab(PAGE, HURRIED);
  const { lost } = await endOf(tab);
  assert.equal(lost, true);
  assert.deepEqual(await tab.run(CHUNK_RELOADS), [RELOADS]);
  const loaded = documents.length;
  // Longer than the longest wait before a reload.
  await delay(2_000);
  assert.deepEqual(documents.slice(loaded), [], "it reloads for ever");
  assert.equal(await tab.run(LOST), true);
  await tab.close();
});

test(`${LOADS} loads while both builds answer: each ends styled, and none on the error screen`, async () => {
  const want = await (async () => {
    route = () => 0;
    const tab = await openTab(PAGE);
    await until("the page hydrates", () => tab.run(HYDRATED));
    const shown = await tab.run(SHOWN);
    await tab.close();
    return shown;
  })();
  edge.clear();
  const before = misses;
  let turn = 0;
  route = () => turn++ % 2;
  const ends = await Promise.all(
    Array.from({ length: LOADS }, async (_, i) => {
      const tab = await openTab(`${PAGE}?id=${i}`);
      // A load that never ends fails below, with the others' ends beside it.
      const end = await endOf(tab);
      await tab.close();
      if (end.lost || end.shown !== want || !end.hydrated || !end.styled) {
        console.log(`# load ${i}:\n${tab.history.join("\n")}`);
      }
      return end;
    }),
  );
  assert.ok(misses > before, "no load met a chunk from the other build");
  console.log(
    `# ${misses - before} misses; ${ends.filter((e) => e.hydrated).length}/${LOADS} loads hydrated`,
  );
  for (const end of ends) {
    assert.deepEqual(end, {
      shown: want,
      lost: false,
      hydrated: true,
      styled: true,
    });
  }
});
