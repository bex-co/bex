// Drive bex Key Value with the unmodified Render TypeScript SDK's provider
// (w22/m985). Walks `render.experimental.keyValue` as @renderinc/sdk's README
// documents it, from outside bex: `newClient` provisions a store by name with
// `autoProvision` (the README's `maxmemoryPolicy: "allkeys-lru"`) and waits
// for `available`, a second call finds it by name, a changed `maxmemoryPolicy`
// syncs and waits for `available` again, `connectionInfo` parses the external
// URL, and node-redis SETs and GETs a key over `rediss://` with the
// certificate and host name verified. A missing name with
// `autoProvision: false` must throw. The store asks for `0.0.0.0/0` in its
// `ipAllowList`, as a store created with none admits no external client, on
// Render as on bex (ADR021, Render create default).
//
// The SDK parses a connection string with a password class that has no `-`
// (dist/experimental/keyValue/provider.js:7), so a store whose password holds
// one throws "The Key Value connection string returned from the server was in
// an unexpected format" here; bex mints letters and digits since w22/078.
//
// Prints `PASS <step>` / `FAIL <step>: <error>`; exits with the failure count.
// A failure names the provider call and the HTTP exchanges it made (method,
// path, status), never a password. The store it provisions is deleted at the
// end. Reads RENDER_API_KEY, RENDER_WORKSPACE_ID and BEX_API_URL (bare
// origin). RENDER_USE_LOCAL_DEV must be unset: it points the provider at
// localhost.
import { randomBytes } from "node:crypto";
import { Render, RenderError } from "@renderinc/sdk";

if (process.env.RENDER_USE_LOCAL_DEV) {
  console.error("unset RENDER_USE_LOCAL_DEV: it points the provider at localhost");
  process.exit(2);
}
delete process.env.RENDER; // outside bex: the provider reads the external URL

// openapi-fetch takes globalThis.fetch when the client is made, so wrap it
// first. The path and status only: no header (the token) and no body (the
// connection strings carry the password).
const exchanges = [];
const realFetch = globalThis.fetch;
globalThis.fetch = async (input, init) => {
  const request = input instanceof Request ? input : new Request(input, init);
  const response = await realFetch(input, init);
  exchanges.push(`${request.method} ${new URL(request.url).pathname} -> ${response.status}`);
  return response;
};

const run = randomBytes(3).toString("hex");
const storeName = `sdk-compat-kv-ts-${run}`;
const owner = process.env.RENDER_WORKSPACE_ID;
const render = new Render({ baseUrl: process.env.BEX_API_URL });
const keyValue = render.experimental.keyValue;
const everywhere = [{ cidrBlock: "0.0.0.0/0", description: "sdk-compat" }];
const state = {};
let failures = 0;

async function step(name, fn) {
  exchanges.length = 0;
  try {
    const detail = await fn();
    console.log(`PASS ${name}${detail ? ` (${detail})` : ""}`);
  } catch (err) {
    failures++;
    const said = String(err?.message ?? err).replaceAll(state.password || "\0", "<password>");
    console.log(`FAIL ${name}: ${err?.name ?? "Error"}: ${said} [HTTP: ${exchanges.join("; ") || "none"}]`);
    if (process.env.SDK_COMPAT_TRACE) console.error(err);
  }
}

function assert(cond, detail) {
  if (!cond) throw new Error(`assertion failed: ${JSON.stringify(detail)}`);
}

// Fixture reads and the delete go through bex-api's REST routes: the
// provider has no call for either.
async function api(method, path) {
  const res = await realFetch(`${process.env.BEX_API_URL}/v1${path}`, {
    method,
    headers: { Authorization: `Bearer ${process.env.RENDER_API_KEY}` },
  });
  const text = await res.text();
  if (!res.ok) throw new Error(`${method} ${path}: ${res.status} ${text.slice(0, 200)}`);
  return text ? JSON.parse(text) : undefined;
}

async function storesNamed(name) {
  const query = new URLSearchParams({ name, ownerId: owner });
  return (await api("GET", `/key-value?${query}`)).map((row) => row.keyValue);
}

function options(maxmemoryPolicy) {
  return { name: storeName, autoProvision: { plan: "free", maxmemoryPolicy, ipAllowList: everywhere } };
}

// Passed through newClient's documented redisConfig: a refused connection
// fails the step instead of retrying forever.
const failFast = { socket: { reconnectStrategy: false } };

async function roundTrip(client, value) {
  // node-redis verifies the certificate and the host name of a rediss URL by
  // default (Node's tls.connect, rejectUnauthorized). It emits each socket
  // error as an event, which ends the process unless something listens; the
  // rejected connect() carries it to the step.
  client.on("error", () => {});
  const conn = await client.connect();
  try {
    await conn.set(`sdk-compat-${run}`, value, { EX: 300 });
    const got = await conn.get(`sdk-compat-${run}`);
    assert(got === value, got);
  } finally {
    conn.destroy();
  }
}

await step("newClient(autoProvision) creates and waits for available", async () => {
  const client = await keyValue.newClient(options("allkeys-lru"), failFast);
  const rows = await storesNamed(storeName);
  assert(rows.length === 1, rows.length);
  const [store] = rows;
  state.id = store.id;
  assert(store.status === "available", store.status);
  assert(store.options.maxmemoryPolicy === "allkeys_lru", store.options);
  await roundTrip(client, "provisioned");
  return `${store.id} created available, allkeys_lru, SET/GET over rediss`;
});
if (state.id) {
  await step("connectionInfo(autoProvision) finds it by name again", async () => {
    // The stored spelling, allkeys_lru: the SDK compares strings, so the
    // README's allkeys-lru would send a PATCH that changes nothing.
    const info = await keyValue.connectionInfo(options("allkeys_lru"));
    const calls = [...exchanges];
    assert(info.username === state.id, info.username);
    assert(!calls.some((call) => call.startsWith("POST") || call.startsWith("PATCH")), calls);
    assert((await storesNamed(storeName)).length === 1, "one store");
    return `the same ${info.username}, no create or update: ${calls.join("; ")}`;
  });
  await step("newClient(maxmemoryPolicy changed) syncs and waits for available", async () => {
    const client = await keyValue.newClient(options("noeviction"), failFast);
    assert(
      exchanges.some((call) => call.startsWith(`PATCH /v1/key-value/${state.id}`)),
      exchanges,
    );
    const store = await api("GET", `/key-value/${state.id}`);
    assert(store.status === "available", store.status);
    assert(store.options.maxmemoryPolicy === "noeviction", store.options);
    await roundTrip(client, "synced");
    return "PATCH maxmemoryPolicy noeviction, available again, SET/GET";
  });
  await step("connectionInfo parses the external URL", async () => {
    const info = await keyValue.connectionInfo({ name: storeName, autoProvision: false });
    state.password = info.password;
    assert(info.username === state.id, info.username);
    assert(info.port === 6379, info.port);
    assert(info.host.includes("keyvalue") && info.host.split(".").length >= 3, info.host);
    assert(info.password && info.password.length >= 16, "no password");
    const alnum = /^[A-Za-z0-9]+$/.test(info.password);
    return `${info.username}@${info.host}:${info.port}, password of ${info.password.length} ${alnum ? "letters and digits" : "characters, some not alphanumeric"}`;
  });
  await step("SET/GET over rediss with TLS verified", async () => {
    const client = await keyValue.newClient({ name: storeName, autoProvision: false }, failFast);
    const tls = client.options?.socket?.tls;
    const reject = client.options?.socket?.rejectUnauthorized;
    assert(tls === true && reject !== false, { tls, reject });
    await roundTrip(client, "verified");
    return "rediss, certificate and host name verified by Node's TLS";
  });
}
await step("autoProvision: false on a missing name throws", async () => {
  const missing = `sdk-compat-kv-missing-${run}`;
  try {
    await keyValue.connectionInfo({ name: missing, autoProvision: false });
  } catch (err) {
    assert(err instanceof RenderError, err?.name);
    assert(err.message.includes(`Unable to locate Key Value named '${missing}'`), err.message);
    assert((await storesNamed(missing)).length === 0, "no store created");
    return "RenderError: Unable to locate Key Value named …";
  }
  throw new Error("expected RenderError");
});
if (state.id) {
  await step("delete the store", async () => {
    await api("DELETE", `/key-value/${state.id}`);
    delete state.id;
    assert((await storesNamed(storeName)).length === 0, "a store of that name is left");
    return "204, no store of that name left";
  });
}
for (const row of await storesNamed(storeName).catch(() => [])) {
  await api("DELETE", `/key-value/${row.id}`).catch((err) => console.error(`cleanup: ${row.id}: ${err.message}`));
  console.error(`cleanup: deleted ${row.id}`);
}
process.exit(failures);
