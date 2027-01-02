// The serving contract of the production build (w4/m348), checked against the
// built server itself rather than a header map: run `yarn build`, then
// `yarn test:built-server`. The ship gate runs both for a push that changes
// more than tests, CI runs it after its production build step, and the image
// build after its own (Dockerfile), since that context differs. The sizes it
// measures are the image's only when the build had the image's settings, as
// theirs do: `python3 -B ../scripts/dashboard_image_env.py yarn build`.
//
// A miss under an asset directory must answer 404 `no-store` and never the
// HTML shell, or Cloudflare and the browser keep HTML under a script URL for a
// year and every page importing that chunk fails until site data is cleared.

import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { readFileSync, readdirSync } from "node:fs";
import { get } from "node:http";
import { createServer } from "node:net";
import { after, before, test } from "node:test";
import { fileURLToPath } from "node:url";
import { gzipSync } from "node:zlib";

const OUTPUT = fileURLToPath(new URL("../.output/", import.meta.url));
const SCHEDULE_WORDS = new URL(
  "../src/features/services/lib/cron-schedule-words.ts",
  import.meta.url,
);
const AUTH_ZH = new URL("../src/features/auth/locales/zh.ts", import.meta.url);
// `ASSETS_DIR` in server/assets-paths.ts; a drift fails `builtFile`.
const ASSETS = "_assets";
const IMMUTABLE = "public, max-age=31536000, immutable";
const NEVER_STORED = "private, no-store";
const PUBLIC_ORIGIN = "https://dashboard.example.test";
const SECURITY_HEADERS = [
  "content-security-policy",
  "strict-transport-security",
  "x-content-type-options",
  "x-frame-options",
];

function freePort() {
  return new Promise((resolve, reject) => {
    const probe = createServer().listen(0, () => {
      const { port } = probe.address();
      probe.close(() => resolve(port));
    });
    probe.on("error", reject);
  });
}

// The build holds the addresses of Kratos and bex-api (`VITE_*`), so the server
// starts with a `fetch` of the check's own: Kratos knows one session, and
// nothing else answers.
const VISITOR_EMAIL = "visitor@example.test";
const VISITOR_COOKIE = "__Host-ory_kratos_session=qa";

function stubFetch(email) {
  globalThis.fetch = async (input) => {
    if (!String(input?.url ?? input).endsWith("/sessions/whoami")) {
      throw new TypeError("fetch failed");
    }
    return Response.json({
      id: "qa-session",
      active: true,
      identity: {
        id: "qa-identity",
        traits: { email },
        verifiable_addresses: [{ value: email, via: "email", verified: true }],
      },
    });
  };
}

const STUB_MODULE = `data:text/javascript,${encodeURIComponent(
  `(${stubFetch})(${JSON.stringify(VISITOR_EMAIL)})`,
)}`;

let server;
let origin;

before(async () => {
  const port = await freePort();
  origin = `http://127.0.0.1:${port}`;
  const args = ["--import", STUB_MODULE, `${OUTPUT}server/index.mjs`];
  server = spawn("node", args, {
    env: {
      ...process.env,
      NODE_ENV: "production",
      PORT: String(port),
      BEX_DASHBOARD_URL: PUBLIC_ORIGIN,
      // Set, so that /auth/device redirects; nothing here calls either.
      HYDRA_ADMIN_URL: "http://127.0.0.1:9",
      HYDRA_PUBLIC_URL: "https://oauth.example.test",
    },
    stdio: ["ignore", "ignore", "inherit"],
  });
  for (let i = 0; i < 100; i++) {
    try {
      await fetch(`${origin}/health`);
      return;
    } catch {
      await new Promise((resolve) => setTimeout(resolve, 100));
    }
  }
  throw new Error("the built server did not start");
});

after(() => server?.kill());

async function head(path) {
  // HEAD, as `curl -I` and a CDN revalidation send it; GET answers the same.
  const res = await fetch(origin + path, {
    method: "HEAD",
    redirect: "manual",
  });
  for (const name of SECURITY_HEADERS) {
    assert.ok(res.headers.get(name), `${path} lacks ${name}`);
  }
  return res;
}

function builtFile(extension, prefix = "") {
  const name = readdirSync(`${OUTPUT}public/${ASSETS}`).find(
    (file) => file.startsWith(prefix) && file.endsWith(extension),
  );
  assert.ok(name, `the build has no ${prefix}*${extension} asset`);
  return `/${ASSETS}/${name}`;
}

test("agent UI chunks stay split and the server excludes the editor and stream", () => {
  const serverFiles = readdirSync(`${OUTPUT}server/_ssr`);
  for (const name of [
    "inline-mention-editor",
    "session-conversation-impl",
    "agent-sessions-nav-section",
  ]) {
    const file = builtFile(".js", name + "-");
    if (name === "session-conversation-impl") {
      const code = readFileSync(`${OUTPUT}public${file}`, "utf8");
      assert.doesNotMatch(code, /\$Zod|ZodUnknown|ZodError/);
    }
    if (name !== "agent-sessions-nav-section") {
      assert.equal(
        serverFiles.some((f) => f.startsWith(name + "-")),
        false,
        name,
      );
    }
  }
});

test("a built chunk and stylesheet are immutable", async () => {
  for (const [path, type] of [
    [builtFile(".js"), "text/javascript"],
    [builtFile(".css"), "text/css"],
  ]) {
    const res = await head(path);
    assert.equal(res.status, 200, path);
    assert.match(res.headers.get("content-type"), new RegExp(`^${type}`));
    assert.equal(res.headers.get("cache-control"), IMMUTABLE, path);
    assert.doesNotMatch(res.headers.get("vary") ?? "", /cookie/i, path);
    // A 304's policy replaces the stored copy's.
    const fresh = await fetch(origin + path, {
      headers: {
        "Accept-Encoding": "identity",
        "If-None-Match": res.headers.get("etag"),
      },
    });
    assert.equal(fresh.status, 304, path);
    assert.equal(fresh.headers.get("cache-control"), IMMUTABLE, path);
  }
});

test("a missing asset answers 404 no-store, never the HTML shell", async () => {
  const chunk = builtFile(".js").split("/").pop();
  for (const path of [
    `/${ASSETS}/qa-missing-chunk-Xy12Ab.js`,
    `/${ASSETS}/qa-missing.css`,
    `/${ASSETS}/nope/qa.js`,
    `/${ASSETS}`,
    // The retired directory: browsers may hold HTML under these URLs.
    `/assets/${chunk}`,
    "/assets/qa-missing.css",
  ]) {
    const res = await head(path);
    assert.equal(res.status, 404, path);
    assert.equal(res.headers.get("cache-control"), "no-store", path);
    assert.doesNotMatch(res.headers.get("content-type") ?? "", /html/, path);
    const body = await (await fetch(origin + path)).text();
    assert.equal(body, "Not found", path);
  }
});

// `fetch` would send the Host of its URL and encode the target.
async function getAs(host, path) {
  const { hostname, port } = new URL(origin);
  const res = await new Promise((resolve, reject) => {
    get(
      {
        hostname,
        port,
        path,
        headers: { Host: host },
        signal: AbortSignal.timeout(10_000),
      },
      (answer) => resolve(answer.resume()),
    ).on("error", reject);
  });
  for (const name of SECURITY_HEADERS) {
    assert.ok(res.headers[name], `${host} ${path} lacks ${name}`);
  }
  return res;
}

test("a missing asset keeps the security headers whatever Host the request names", async () => {
  const res = await getAs("x:99999", `/${ASSETS}/qa-missing.js`);
  assert.equal(res.statusCode, 404);
  assert.equal(res.headers["cache-control"], "no-store");
});

// srvx (1.0.9 and later) reads a Host that is none as an unknown one, so the
// pages answer whatever the request names.
test("every request is answered, whatever its Host and its target hold", async () => {
  for (const host of ["x", "x:99999", "x:port", "999.999.999.999"]) {
    for (const path of ["/auth/error?a='", "/auth/error?a=1"]) {
      const res = await getAs(host, path);
      assert.equal(res.statusCode, 200, `${host} ${path}`);
    }
  }
});

test("a page stays private, revalidated and tied to its cookies", async () => {
  const res = await head("/auth/error");
  assert.equal(res.status, 200);
  assert.equal(res.headers.get("cache-control"), "private, no-cache");
  assert.match(res.headers.get("vary") ?? "", /\bcookie\b/i);
});

// An error page holds the visitor's session as any page does, and h3 leaves the
// route rule's headers off it, its cache policy included.
test("a signed-in visitor's error page stays private", async () => {
  for (const [path, status] of [
    // An id of a kind bex has no page for.
    ["/resource/wfl-00000000000000000000/qa.css", 404],
    // Its guard asks bex-api, which does not answer.
    ["/agents", 500],
  ]) {
    const res = await fetch(origin + path, {
      headers: { Cookie: VISITOR_COOKIE },
      redirect: "manual",
    });
    assert.equal(res.status, status, path);
    assert.match(res.headers.get("content-type") ?? "", /^text\/html/, path);
    assert.ok(
      (await res.text()).includes(VISITOR_EMAIL),
      `${path}: signed out`,
    );
    assert.match(
      res.headers.get("cache-control") ?? "",
      /^private, no-(store|cache)$/,
      path,
    );
  }
});

// h3 writes the matched route rule's headers over an ok Response's own, so only
// the built server shows which cache policy a server route's answer leaves with.
// In any case, as the router matches a path.
test("no cache stores an answer of the server routes under /api, in any case", async () => {
  for (const path of [
    "/api/sessions",
    "/api/connected-agents",
    "/API/sessions",
    "/API/connected-agents",
  ]) {
    const res = await fetch(origin + path);
    assert.equal(res.status, 200, path);
    assert.deepEqual(await res.json(), [], path);
    assert.equal(res.headers.get("cache-control"), NEVER_STORED, path);
    // h3 leaves the rule's headers off a refusal.
    const refused = await fetch(origin + path, {
      method: "POST",
      headers: { Origin: "https://other.example" },
    });
    assert.equal(refused.status, 403, path);
    assert.equal(refused.headers.get("cache-control"), NEVER_STORED, path);
  }
});

test("a server route takes a post from its own host's https page only", async () => {
  const post = (scheme) =>
    fetch(`${origin}/api/sessions`, {
      method: "POST",
      headers: { Origin: origin.replace("http:", scheme) },
    });
  assert.equal((await post("http:")).status, 403);
  // Past the check, refused only for having no session.
  assert.equal((await post("https:")).status, 401);
});

// Each document's scripts carry a nonce of its own, and its policy names it
// (src/start.ts, server/plugins/security-headers-on-every-response.ts): the
// policy runs no other inline script.
test("every script of a page carries the nonce its policy names, new per request", async () => {
  const nonces = [];
  for (let i = 0; i < 2; i++) {
    const res = await fetch(`${origin}/auth/error`);
    assert.equal(res.status, 200);
    assert.equal(res.headers.get("x-bex-csp-nonce"), null);
    assert.equal(res.headers.get("content-security-policy-report-only"), null);
    const policy = res.headers.get("content-security-policy") ?? "";
    const scriptSrc = (
      policy.match(/(?:^|; )script-src ([^;]*)/)?.[1] ?? ""
    ).split(" ");
    assert.ok(scriptSrc.includes("'strict-dynamic'"), policy);
    assert.ok(!scriptSrc.includes("'unsafe-inline'"), policy);
    const named = scriptSrc.filter((source) => source.startsWith("'nonce-"));
    assert.equal(named.length, 1, policy);
    const nonce = named[0].slice("'nonce-".length, -1);
    const scripts = (await res.text()).match(/<script\b[^>]*>/g) ?? [];
    assert.ok(scripts.length > 1, "the page renders scripts");
    for (const tag of scripts) {
      assert.ok(tag.includes(` nonce="${nonce}"`), `${tag} lacks the nonce`);
    }
    nonces.push(nonce);
  }
  assert.notEqual(nonces[0], nonces[1]);
});

test("an unrouted path opens the home fallback (redirecting unauthenticated visitors to login)", async () => {
  const res = await head("/does-not-exist-page");
  assert.equal(res.status, 307);
  assert.match(res.headers.get("location") ?? "", /^\/auth\/login\?/);
});

test("the association documents keep their public lifetime", async () => {
  for (const path of [
    "/.well-known/apple-app-site-association",
    "/.well-known/%61pple-app-site-association",
    "/.well-known/assetlinks.json",
  ]) {
    const res = await head(path);
    assert.equal(res.status, 200, path);
    assert.equal(res.headers.get("cache-control"), "public, max-age=300");
    assert.match(res.headers.get("content-type"), /^application\/json/);
  }
});

test("every redirect and refusal carries the security headers and no http: address, and is never stored", async () => {
  for (const [path, status, location, cachePolicy = NEVER_STORED] of [
    ["/auth/consent", 302, /^\/$/, "no-store"],
    [
      "/auth/device?user_code=ABCD",
      302,
      /^https:\/\/oauth\.example\.test\/oauth2\/device\/verify\?/,
    ],
    ["/team-invite/qa-token", 307, /^\/invite#/],
    ["/org-invite/qa-token", 307, /^\/invite#/],
    ["//auth/login", 308, /^\/auth\/login$/],
    ["/%ZZ", 400, null],
  ]) {
    const res = await head(path);
    assert.equal(res.status, status, path);
    if (location) assert.match(res.headers.get("location"), location, path);
    assert.equal(res.headers.get("cache-control"), cachePolicy, path);
  }
});

test("a page's preview tags name the configured public origin", async () => {
  const html = await (await fetch(`${origin}/auth/error`)).text();
  for (const [tag, content] of [
    ['property="og:url"', PUBLIC_ORIGIN],
    ['property="og:image"', `${PUBLIC_ORIGIN}/logo.webp`],
    ['name="twitter:image"', `${PUBLIC_ORIGIN}/logo.webp`],
  ]) {
    assert.ok(html.includes(`<meta ${tag} content="${content}"`), tag);
  }
});

test("the association documents answer no other method, and never with a page", async () => {
  for (const path of [
    "/.well-known/apple-app-site-association",
    "/.well-known/assetlinks.json",
    "/.well-known/assetlinks.json/",
    "/.well-known/%61ssetlinks.json",
  ]) {
    const read = await fetch(origin + path);
    assert.equal(read.status, 200, path);
    JSON.parse(await read.text());
    for (const method of ["POST", "PUT", "DELETE", "OPTIONS"]) {
      const res = await fetch(origin + path, { method });
      assert.equal(res.status, 405, `${method} ${path}`);
      assert.equal(res.headers.get("allow"), "GET, HEAD");
      assert.equal(res.headers.get("cache-control"), "no-store");
      assert.match(res.headers.get("content-type"), /^text\/plain/);
      assert.equal(await res.text(), "Method not allowed");
    }
  }
});

// A cron job's header words its schedule with cronstrue on the server and in
// the browser alike (w3/m643). Nitro's build treats every module as free of
// side effects, so a locale a side-effect import alone registered was missing
// from the server: it worded every language in English, and every cron job
// page outside English hydrated into React #418.
test("the server words a cron schedule in every dashboard language", async () => {
  const lib = readdirSync(`${OUTPUT}server/_libs`).find((file) =>
    /^cronstrue\b.*\.mjs$/.test(file),
  );
  assert.ok(lib, "the server build has no cronstrue chunk");
  // Rolldown exports a CommonJS module as its lazy `require_*` wrapper, which
  // takes no argument and returns the module; Rollup exported the module.
  const exported = Object.values(await import(`${OUTPUT}server/_libs/${lib}`));
  const cronstrue = exported
    .flatMap((value) =>
      typeof value === "function" && value.length === 0 && !value.locales
        ? [value, value()]
        : [value],
    )
    .flatMap((value) => [value, value?.default])
    .find((value) => value?.locales && typeof value.initialize === "function");
  assert.ok(cronstrue, `${lib} exports no cronstrue`);
  // Each language's cronstrue locale, as CRONSTRUE_LOCALE names it.
  const table = readFileSync(SCHEDULE_WORDS, "utf8").match(
    /CRONSTRUE_LOCALE[^{]*\{([^}]*)\}/,
  );
  assert.ok(table, "cron-schedule-words.ts has no CRONSTRUE_LOCALE table");
  const locales = [...table[1].matchAll(/:\s*"([^"]+)"/g)].map((m) => m[1]);
  assert.ok(locales.length > 1, "CRONSTRUE_LOCALE names no locale");
  const english = cronstrue.toString("*/40 * * * *", { locale: "en" });
  for (const locale of locales.filter((name) => name !== "en")) {
    assert.ok(
      cronstrue.locales[locale],
      `the server's cronstrue lacks ${locale}`,
    );
    assert.notEqual(
      cronstrue.toString("*/40 * * * *", { locale }),
      english,
      `the server words ${locale} in English`,
    );
  }
});

// Browser crashes and policy refusals land in the pod's log: the policy names an
// endpoint that takes them, signed out too, and refuses a body past its cap.
test("the script policy reports to an endpoint that answers", async () => {
  const page = await head("/auth/error");
  assert.match(
    page.headers.get("content-security-policy"),
    /; report-uri \/api\/client-errors$/,
  );
  const post = (body, type) =>
    fetch(`${origin}/api/client-errors`, {
      method: "POST",
      headers: { "Content-Type": type },
      body: JSON.stringify(body),
    });
  const refusal = {
    "csp-report": {
      "effective-directive": "script-src",
      "blocked-uri": "eval",
    },
  };
  assert.equal((await post(refusal, "application/csp-report")).status, 204);
  const big = { kind: "route", name: "x".repeat(9_000), route: "/" };
  assert.equal((await post(big, "application/json")).status, 413);
});

// The client's initial download (w36/m1146): the entry chunk and its static
// imports stay within gzip-6 budgets, Ory's locale catalog stays behind the
// Ory routes, and lazy-only libraries, stylesheets and most GraphQL documents
// stay out of the entry chunk. Every page downloads the entry before it can
// hydrate, so a page's own code belongs in its route's lazy chunk. An English
// page also waits for the English catalog, a chunk of its own (w39/m5).
const CLIENT_ENTRY_GZ6_BUDGET_BYTES = 375 * 1024;
const CLIENT_EAGER_TOTAL_GZ6_BUDGET_BYTES = 570 * 1024;
const CLIENT_EAGER_WITH_ENGLISH_GZ6_BUDGET_BYTES = 700 * 1024;
const CLIENT_ENTRY_MAX_GRAPHQL_OPS = 60;
const PUBLIC_DIR = `${OUTPUT}public/`;
const ASSETS_DIR = `${PUBLIC_DIR}${ASSETS}/`;
const APP_CSS_SIGNATURE = /--popover-foreground:/;
const ORY_CSS_SIGNATURE = /@layer ory-elements|--ory-theme-/;
const ORY_LOCALES_SIGNATURE = /"identities\.messages\.1010001"/;

// The routes that render Ory flow components, the only ones whose chunks may
// reach `@ory/elements-react` (ory-theme-style-scoping.test.ts lists the same),
// and the sign-up's password step, which draws Kratos's messages from Ory's
// catalog (OryIntl) without Ory's theme. Sign-up's previous step, an Ory
// route, has already loaded that chunk.
const ORY_ROUTE_FILES = new Set([
  "src/routes/auth.forgot-password.tsx",
  "src/routes/auth.login.tsx",
  "src/routes/auth.reset-password.tsx",
  "src/routes/auth.sign-up.tsx",
  "src/routes/auth.verification.tsx",
  "src/routes/settings.tsx",
  "src/routes/setup.password.tsx",
]);

// What an Ory route's chunks load beyond the eager ones (w22/139): Ory's text
// in the dashboard's languages, its components and the page's own code. With
// the package's 83 languages a sign-in page loaded 876 KiB; with 8, 171 to 195.
const ORY_ROUTE_GZ6_BUDGET_BYTES = 200 * 1024;

// The route files whose page code once sat in the entry because they exported
// it; each must keep emitting its lazy `?tsr-split` chunk.
const EXPECTED_SPLIT_ROUTES = [
  "src/routes/env-groups.tsx",
  "src/routes/env-groups_.$groupId.tsx",
  "src/routes/webhooks_.new.tsx",
  "src/routes/agents.tsx",
  "src/routes/services.$serviceId.disk.tsx",
  "src/routes/services.$serviceId.env.tsx",
  "src/routes/services.$serviceId.events.tsx",
  "src/routes/services.$serviceId.headers.tsx",
  "src/routes/services.$serviceId.logs.tsx",
  "src/routes/services.$serviceId.metrics.tsx",
  "src/routes/services.$serviceId.redirects.tsx",
  "src/routes/services.$serviceId.settings.tsx",
  "src/routes/services.$serviceId.shell.tsx",
];

const assetText = new Map();
function readAsset(relPath) {
  let text = assetText.get(relPath);
  if (text === undefined) {
    text = readFileSync(`${PUBLIC_DIR}${relPath}`, "utf8");
    assetText.set(relPath, text);
  }
  return text;
}

function gzip6Length(relPath) {
  return gzipSync(readAsset(relPath), { level: 6 }).length;
}

function assetsWith(extension) {
  return readdirSync(ASSETS_DIR)
    .filter((name) => name.endsWith(extension))
    .map((name) => `${ASSETS}/${name}`);
}

let clientManifest;
function readClientManifest() {
  if (!clientManifest) {
    const manifest = JSON.parse(
      readFileSync(`${PUBLIC_DIR}.vite/manifest.json`, "utf8"),
    );
    const entryKey = Object.keys(manifest).find((key) => manifest[key].isEntry);
    assert.ok(entryKey, "client manifest has no isEntry chunk");
    clientManifest = { manifest, entryKey, entry: manifest[entryKey] };
  }
  return clientManifest;
}

/** Each language's catalog chunk, `{ zh: "_assets/resources-zh-<hash>.js" }`. */
function catalogChunks() {
  return Object.fromEntries(
    assetsWith(".js").flatMap((file) => {
      const language = file.match(/\/resources-([a-z]{2})-[^/]+\.js$/)?.[1];
      return language ? [[language, file]] : [];
    }),
  );
}

const kib = (bytes) => (bytes / 1024).toFixed(1);

// Prints the room left under a budget on every run, so one that is nearly spent
// is seen before it fails a deploy, then holds the size to it.
function assertWithinBudget(t, what, bytes, budget, detail = "") {
  t.diagnostic(
    `${what}: ${kib(bytes)} of ${kib(budget)} KiB gz6, ${kib(budget - bytes)} KiB left`,
  );
  assert.ok(
    bytes <= budget,
    `${what} is ${kib(bytes)} KiB gz6, exceeding ${kib(budget)} KiB${detail}`,
  );
}

/** The JS files of the manifest records `keys` and every chunk they statically import. */
function staticJsFiles(manifest, keys) {
  const visited = new Set();
  const files = new Set();
  const walk = (key) => {
    if (visited.has(key)) return;
    visited.add(key);
    const rec = manifest[key];
    if (!rec) return;
    if (rec.file?.endsWith(".js")) files.add(rec.file);
    for (const imp of rec.imports ?? []) walk(imp);
  };
  keys.forEach(walk);
  return files;
}

test("client entry and eager JS stay within gzip-6 budgets", (t) => {
  const { manifest, entryKey, entry } = readClientManifest();

  // The entry chunk and every chunk it statically imports (the vendor-*
  // chunks) load before hydration.
  const eagerFiles = [...staticJsFiles(manifest, [entryKey])];

  const sizes = new Map(eagerFiles.map((file) => [file, gzip6Length(file)]));
  assertWithinBudget(
    t,
    `client entry ${entry.file}`,
    sizes.get(entry.file),
    CLIENT_ENTRY_GZ6_BUDGET_BYTES,
  );
  const totalGz = [...sizes.values()].reduce((sum, size) => sum + size, 0);
  assertWithinBudget(
    t,
    "total eager client JS",
    totalGz,
    CLIENT_EAGER_TOTAL_GZ6_BUDGET_BYTES,
    ` (${eagerFiles.join(", ")})`,
  );
  const englishGz = gzip6Length(catalogChunks().en);
  assertWithinBudget(
    t,
    `eager client JS plus the ${kib(englishGz)} KiB English catalog`,
    totalGz + englishGz,
    CLIENT_EAGER_WITH_ENGLISH_GZ6_BUDGET_BYTES,
  );
});

test("OryLocales / @ory/elements-react is unreachable from entry and non-Ory routes", () => {
  const { manifest, entryKey } = readClientManifest();

  const oryKeys = Object.entries(manifest)
    .filter(
      ([, rec]) =>
        rec.file?.endsWith(".js") &&
        ORY_LOCALES_SIGNATURE.test(readAsset(rec.file)),
    )
    .map(([key]) => key);
  assert.ok(
    oryKeys.length > 0,
    "expected at least one built client chunk to contain OryLocales (guard cannot be vacuous)",
  );

  // Walk importers (static and dynamic) back from every Ory-bearing chunk.
  // The walk may only reach the entry or a route through one of the Ory
  // routes' own chunks.
  const importers = new Map();
  for (const [key, rec] of Object.entries(manifest)) {
    const dynamic = new Set(rec.dynamicImports ?? []);
    for (const target of [...(rec.imports ?? []), ...dynamic]) {
      if (!importers.has(target)) importers.set(target, []);
      importers.get(target).push({ from: key, isDynamic: dynamic.has(target) });
    }
  }

  const seen = new Set(oryKeys);
  const queue = [...oryKeys];
  while (queue.length > 0) {
    const current = queue.shift();
    for (const { from, isDynamic } of importers.get(current) ?? []) {
      if (ORY_ROUTE_FILES.has(from.split("?")[0])) continue;
      assert.notEqual(
        from,
        entryKey,
        `client entry chunk ${isDynamic ? "dynamically" : "statically"} reaches Ory chunk ${current} without going through an Ory route`,
      );
      if (from.startsWith("src/routes/")) {
        assert.fail(
          `non-Ory route ${from} reaches OryLocales chunk ${current}`,
        );
      }
      if (!seen.has(from)) {
        seen.add(from);
        queue.push(from);
      }
    }
  }
});

test("each Ory route loads at most 200 KiB gz6 of JS beyond the eager chunks", (t) => {
  const { manifest, entryKey } = readClientManifest();
  const eager = staticJsFiles(manifest, [entryKey]);
  for (const route of ORY_ROUTE_FILES) {
    const keys = Object.keys(manifest).filter((key) =>
      key.startsWith(`${route}?`),
    );
    assert.ok(keys.length > 0, `${route} has no chunk in the client manifest`);
    const sizes = [...staticJsFiles(manifest, keys)]
      .filter((file) => !eager.has(file))
      .map((file) => [file, gzip6Length(file)])
      .sort((a, b) => b[1] - a[1]);
    const total = sizes.reduce((sum, [, size]) => sum + size, 0);
    assertWithinBudget(
      t,
      `JS ${route} loads beyond the eager chunks`,
      total,
      ORY_ROUTE_GZ6_BUDGET_BYTES,
      `; largest: ${sizes
        .slice(0, 3)
        .map(([file, size]) => `${file} ${kib(size)} KiB`)
        .join(
          ", ",
        )}. Ory's catalogs ship in SUPPORTED_LANGUAGES only (server/ory-locales.ts)`,
    );
  }
});

test("client entry excludes lazy libraries, inlined CSS, and excess GraphQL operations", (t) => {
  const { manifest, entryKey, entry } = readClientManifest();
  const entryCode = readAsset(entry.file);
  const eagerFiles = staticJsFiles(manifest, [entryKey]);
  const jsFiles = assetsWith(".js");
  const cssFiles = assetsWith(".css");

  // Each signature must match some lazy chunk (so the probe matches minified
  // output) and never the entry chunk or a vendor chunk it loads.
  const lazyOnlySignatures = [
    ["cronstrue", /Every second|Every minute|At %s/],
    ["@tanstack/react-virtual", /estimateSize|measureElement|getTotalSize/],
    ["react-hook-form", /shouldUseNativeValidation|reValidateMode/],
    ["cmdk", /cmdk-root|cmdk-input|cmdk-list/],
    ["@radix-ui/react-slider", /SliderThumb/],
  ];
  for (const [label, pattern] of lazyOnlySignatures) {
    assert.ok(
      jsFiles.some((file) => pattern.test(readAsset(file))),
      `expected at least one built JS chunk to match ${label} signature (non-vacuous check)`,
    );
    for (const file of eagerFiles) {
      assert.doesNotMatch(
        readAsset(file),
        pattern,
        `eager chunk ${file} must not contain ${label}`,
      );
    }
  }

  // Stylesheets are emitted .css assets, never strings inside the entry.
  for (const [label, pattern] of [
    ["style.css", APP_CSS_SIGNATURE],
    ["oryElementsCss", ORY_CSS_SIGNATURE],
  ]) {
    assert.ok(
      cssFiles.some((file) => pattern.test(readAsset(file))),
      `expected emitted .css asset to match ${label} signature`,
    );
    assert.doesNotMatch(
      entryCode,
      pattern,
      `client entry ${entry.file} must not inline ${label}`,
    );
  }

  // The minifier picks the quotes, so the probe takes any, and the operations
  // in the lazy chunks prove it still matches.
  const operationsIn = (file) =>
    readAsset(file).match(/kind:["'`]OperationDefinition["'`]/g)?.length ?? 0;
  assert.ok(
    jsFiles.some((file) => file !== entry.file && operationsIn(file) > 0),
    "expected at least one lazy JS chunk to hold a GraphQL operation (non-vacuous check)",
  );
  const opCount = operationsIn(entry.file);
  const opRoom = CLIENT_ENTRY_MAX_GRAPHQL_OPS - 1 - opCount;
  t.diagnostic(
    `GraphQL operations in the client entry: ${opCount} (budget: < ${CLIENT_ENTRY_MAX_GRAPHQL_OPS}), ${opRoom} left`,
  );
  assert.ok(
    opCount < CLIENT_ENTRY_MAX_GRAPHQL_OPS,
    `client entry ${entry.file} contains ${opCount} GraphQL OperationDefinitions (budget: < ${CLIENT_ENTRY_MAX_GRAPHQL_OPS})`,
  );

  for (const routeFile of EXPECTED_SPLIT_ROUTES) {
    assert.ok(
      Object.keys(manifest).some((key) =>
        key.startsWith(`${routeFile}?tsr-split`),
      ),
      `${routeFile} has no ?tsr-split chunk in client manifest`,
    );
  }
});

// Every stylesheet a document links is one the build emitted. A server bundle
// that hashed style.css differently from the client build links a sheet that
// 404s: the page paints unstyled, and the client appends its own sheet after
// Ory's, inverting the @layer order (w3-routine/255).
async function assertLinkedStylesheetsServe(path, html) {
  const hrefs = [...html.matchAll(/<link\b[^>]*\brel="stylesheet"[^>]*>/g)].map(
    ([tag]) => tag.match(/\bhref="([^"]+)"/)?.[1],
  );
  assert.ok(hrefs.length > 0, `${path} HTML links no stylesheet`);
  for (const href of hrefs) {
    assert.ok(href, `${path} HTML links a stylesheet without an href`);
    const res = await head(href);
    assert.equal(
      res.status,
      200,
      `${path} HTML links ${href}, which answers ${res.status}`,
    );
    assert.match(
      res.headers.get("content-type") ?? "",
      /^text\/css/,
      `${path} HTML links ${href}, which is not served as text/css`,
    );
  }
}

test("SSR HTML links external stylesheets with appCss before oryElementsCss and zero inline theme CSS", async () => {
  const cssFiles = assetsWith(".css");
  const appCssFile = cssFiles.find((file) =>
    APP_CSS_SIGNATURE.test(readAsset(file)),
  );
  const oryCssFile = cssFiles.find((file) =>
    ORY_CSS_SIGNATURE.test(readAsset(file)),
  );
  assert.ok(appCssFile, "missing built app stylesheet (.css)");
  assert.ok(oryCssFile, "missing built Ory stylesheet (.css)");
  const appHref = `href="/${appCssFile}"`;
  const oryHref = `href="/${oryCssFile}"`;
  const inlineCss = new RegExp(
    `${APP_CSS_SIGNATURE.source}|${ORY_CSS_SIGNATURE.source}`,
  );

  // A non-Ory page links the app sheet only.
  const nonOryRes = await fetch(`${origin}/auth/error`);
  assert.equal(nonOryRes.status, 200);
  const nonOryHtml = await nonOryRes.text();
  await assertLinkedStylesheetsServe("/auth/error", nonOryHtml);
  assert.ok(nonOryHtml.includes(appHref), `/auth/error HTML lacks ${appHref}`);
  assert.ok(
    !nonOryHtml.includes(oryHref),
    `/auth/error HTML must not link ${oryHref}`,
  );
  assert.doesNotMatch(
    nonOryHtml,
    inlineCss,
    "/auth/error HTML must not inline appCss or oryElementsCss",
  );

  // An Ory page links the app sheet strictly ahead of Ory's: both declare
  // @layer, and declaration order sets layer precedence.
  const oryRes = await fetch(`${origin}/auth/login`);
  assert.equal(oryRes.status, 200);
  const oryHtml = await oryRes.text();
  await assertLinkedStylesheetsServe("/auth/login", oryHtml);
  const appIndex = oryHtml.indexOf(appHref);
  const oryIndex = oryHtml.indexOf(oryHref);
  assert.ok(appIndex >= 0, `/auth/login HTML lacks ${appHref}`);
  assert.ok(oryIndex >= 0, `/auth/login HTML lacks ${oryHref}`);
  assert.ok(
    appIndex < oryIndex,
    `/auth/login HTML must link appCss (${appHref}) before oryElementsCss (${oryHref})`,
  );
  assert.doesNotMatch(
    oryHtml,
    inlineCss,
    "/auth/login HTML must not inline appCss or oryElementsCss",
  );
});

// A language's catalog (w36/m1147, English too since w39/m5): the document
// names its immutable chunk for the browser to fetch beside the entry, which hydration
// waits for, instead of inlining the catalog into every uncacheable response;
// and every built catalog ships bare message strings, without the translator
// descriptions and `{ message }` wrappers English's sources carry.
test("a zh document preloads its catalog chunk instead of inlining it", async () => {
  const res = await fetch(`${origin}/auth/error?lang=zh`);
  assert.equal(res.status, 200);
  const html = await res.text();
  assert.match(html, /<html lang="zh"/);
  assert.doesNotMatch(html, /__BEX_I18N__/);
  // The page's own copy renders through the request's zh instance, which the
  // document shell provides to the whole tree.
  const heading = readFileSync(AUTH_ZH, "utf8").match(
    /"auth\.errorTitle":\s*"([^"]+)"/,
  );
  assert.ok(heading, `${AUTH_ZH.pathname} has no auth.errorTitle message`);
  assert.ok(
    html.includes(`>${heading[1]}</h1>`),
    "zh HTML lacks its zh heading",
  );
  const preload = html.match(
    /<link rel="modulepreload" href="(\/_assets\/resources-zh-[^"]+\.js)"/,
  );
  assert.ok(preload, "zh HTML lacks the zh catalog's modulepreload");
  assert.ok(
    html.indexOf(preload[0]) < html.indexOf("</head>"),
    "the catalog modulepreload is outside <head>",
  );
  const chunk = await head(preload[1]);
  assert.equal(chunk.status, 200, preload[1]);
  assert.equal(chunk.headers.get("cache-control"), IMMUTABLE, preload[1]);
});

test("every document preloads its own language's catalog once and no other", async () => {
  for (const [language, file] of Object.entries(catalogChunks())) {
    const res = await fetch(`${origin}/auth/error?lang=${language}`);
    const html = await res.text();
    assert.match(html, new RegExp(`<html lang="${language}"`));
    assert.deepEqual(
      html.match(/<link [^>]*\/resources-[a-z]{2}-[^>]*>/g),
      [`<link rel="modulepreload" href="/${file}"/>`],
      `${language} HTML`,
    );
  }
});

test("built catalogs ship bare message strings and import nothing", () => {
  const { manifest, entry } = readClientManifest();
  const catalogs = catalogChunks();
  assert.equal(
    Object.keys(catalogs).length,
    8,
    "expected a chunk per language",
  );
  for (const [language, file] of Object.entries(catalogs)) {
    const code = readAsset(file);
    assert.doesNotMatch(code, /description:/, `${file} keeps a description`);
    assert.doesNotMatch(code, /\{message:/, `${file} keeps a { message }`);
    // Hydration would wait for a static import that no document preloads.
    assert.deepEqual(
      manifest[`src/i18n/resources-${language}.ts`]?.imports ?? [],
      [],
      `${file} has static imports`,
    );
  }
  // The minifier writes a message as a string or a template literal.
  const message = (key, text) =>
    new RegExp(`"${key.replaceAll(".", "\\.")}":(["\`])${text}\\1`);
  assert.match(
    readAsset(catalogs.zh),
    message("common.notFoundTitle", "页面未找到"),
  );
  const english = message("common.notFoundTitle", "Page not found");
  assert.match(readAsset(catalogs.en), english);
  assert.doesNotMatch(
    readAsset(entry.file),
    english,
    `${entry.file} contains the English catalog`,
  );
});
