#!/usr/bin/env node
// The Android run's fixture API answers every query of the app with what the
// backend's schema allows, and its issuer refuses what Hydra would refuse.
const assert = require("node:assert/strict");
const { createHash } = require("node:crypto");
const { readdirSync, readFileSync } = require("node:fs");
const path = require("node:path");
const test = require("node:test");
const { parse } = require("graphql");
const authorizeRequest = require("../../src/features/auth/authorize-request.json");
const { createApi, startServer, NEWEST_LOG, SCHEMA } = require("./server");

const src = path.join(__dirname, "../../src");
const queries = readdirSync(src, { recursive: true })
  .filter((name) => name.endsWith(".graphql"))
  .map((name) => readFileSync(path.join(src, name), "utf8"))
  .flatMap((query) =>
    parse(query)
      .definitions.filter(({ operation }) => operation === "query")
      .map(({ name }) => ({ query, operationName: name.value })),
  );

const ids = {
  MobilePostgresLifecycle: "dpg-fixture",
  MobileKeyValueLifecycle: "red-fixture",
  MobileAgentSession: "ags-fixture",
};
const variablesOf = (operationName) => ({
  id: ids[operationName] ?? "srv-fixture",
  serviceId: "srv-fixture",
  resourceId: "srv-fixture",
  ownerId: "tea-fixture",
  name: "CPU",
  limit: 20,
  token: "0".repeat(32),
});

test("every query of the app gets an answer that fits the schema", async () => {
  assert.ok(queries.length > 20, `only ${queries.length} queries found`);
  const api = createApi();
  for (const { query, operationName } of queries) {
    const { data, errors } = await api.execute({
      query,
      operationName,
      variables: variablesOf(operationName),
    });
    assert.deepEqual(errors ?? [], [], operationName);
    for (const [field, value] of Object.entries(data))
      assert.notEqual(value, null, `${operationName}: ${field} is null`);
  }
});

test("an answer that no longer fits the schema fails", async () => {
  const sdl = readFileSync(SCHEMA, "utf8");
  const query = "{ services { name } }";
  const changed = sdl.replace(
    /(\ntype Service \{[\s\S]*?\n {2}name): \w+/,
    "$1: Int",
  );
  assert.notEqual(changed, sdl);
  const { errors } = await createApi(changed).execute({ query });
  assert.match(errors[0].message, /Int cannot represent/);

  const added = await createApi().execute({ query: "{ services { slug } }" });
  assert.match(added.errors[0].message, /fixture has no Service\.slug/);
});

test("the fixture listens on this machine alone", async () => {
  const server = await startServer(0, { origin: "http://localhost:4010" });
  const { address } = server.address();
  server.close();
  assert.equal(address, "127.0.0.1");
});

async function withServer(run) {
  const problems = [];
  const server = await startServer(0, {
    origin: "http://localhost:4010",
    onProblem: (problem) => problems.push(problem),
  });
  try {
    await run(`http://127.0.0.1:${server.address().port}`, problems, server);
  } finally {
    server.closeAllConnections();
    server.close();
  }
}

const verifier = "v".repeat(43);
const authorization = {
  client_id: "bex-mobile",
  redirect_uri: "co.bex.mobile:/oauth2redirect",
  response_type: "code",
  scope: authorizeRequest.scopes.join(" "),
  audience: "http://localhost:4010/mcp",
  code_challenge_method: "S256",
  code_challenge: createHash("sha256").update(verifier).digest("base64url"),
  state: "state",
  nonce: "nonce",
};

async function codeFrom(base) {
  const response = await fetch(
    `${base}/oauth2/auth?${new URLSearchParams(authorization)}`,
    { method: "POST", redirect: "manual" },
  );
  const callback = new URL(response.headers.get("location"));
  assert.equal(callback.searchParams.get("state"), "state");
  return callback.searchParams.get("code");
}

const redeem = (base, params) =>
  fetch(`${base}/oauth2/token`, {
    method: "POST",
    body: new URLSearchParams({
      client_id: "bex-mobile",
      grant_type: "authorization_code",
      redirect_uri: "co.bex.mobile:/oauth2redirect",
      code_verifier: verifier,
      ...params,
    }),
  });

test("a code is redeemed once, by the app that asked for it", () =>
  withServer(async (base) => {
    const stolen = await redeem(base, {
      code: await codeFrom(base),
      code_verifier: "w".repeat(43),
    });
    assert.equal(stolen.status, 400);

    const code = await codeFrom(base);
    const tokens = await (await redeem(base, { code })).json();
    const claims = JSON.parse(
      Buffer.from(tokens.id_token.split(".")[1], "base64url"),
    );
    assert.equal(claims.nonce, "nonce");
    assert.equal((await redeem(base, { code })).status, 400);

    const refresh = { grant_type: "refresh_token" };
    refresh.refresh_token = tokens.refresh_token;
    assert.equal((await redeem(base, refresh)).status, 200);
    assert.equal((await redeem(base, refresh)).status, 400);
  }));

test("data needs a token of this issuer, and a missing answer is told", () =>
  withServer(async (base, problems) => {
    assert.equal((await fetch(`${base}/v1/logs`)).status, 401);
    assert.equal(problems.length, 1);

    const code = await codeFrom(base);
    const { access_token } = await (await redeem(base, { code })).json();
    const headers = { authorization: `Bearer ${access_token}` };
    const { logs } = await (await fetch(`${base}/v1/logs`, { headers })).json();
    assert.equal(logs[0].message, NEWEST_LOG);
    const revoke = { method: "POST", headers };
    assert.equal((await fetch(`${base}/v1/oauth/revoke`, revoke)).status, 204);
    assert.equal((await fetch(`${base}/v1/new`, { headers })).status, 404);
    assert.match(problems[1], /GET \/v1\/new is not in the fixture/);
  }));

test("an answer breaks off as often as it is told to, once it is carried out", () =>
  withServer(async (base, problems, server) => {
    const code = await codeFrom(base);
    const { access_token } = await (await redeem(base, { code })).json();
    const restart = () =>
      fetch(`${base}/graphql`, {
        method: "POST",
        headers: { authorization: `Bearer ${access_token}` },
        body: JSON.stringify({
          operationName: "Restart",
          query:
            'mutation Restart { restartServer(serviceId: "srv-fixture") { serviceId } }',
        }),
      }).then((response) => response.text());
    server.breakOff("Restart", 1);
    await assert.rejects(restart(), /terminated/);
    server.breakOff("Restart", 1, { unanswered: true });
    await assert.rejects(restart(), /fetch failed/);
    assert.match(await restart(), /srv-fixture/);
    assert.equal(server.asked("Restart"), 3);
    assert.equal(server.asked("Suspend"), 0);
    assert.deepEqual(problems, []);
  }));

test("an authorization that Hydra would refuse is refused", () =>
  withServer(async (base, problems) => {
    const asked = new URLSearchParams(authorization);
    asked.delete("code_challenge");
    const response = await fetch(`${base}/oauth2/auth?${asked}`);
    assert.equal(response.status, 400);
    assert.match(problems[0], /code_challenge is missing/);
  }));
