// A connection that breaks: the app asks again for what it reads, sends a change
// once, and takes no silence for a refusal. All over Expo's own fetch
// (../expo-fetch.js); e2e/android/run.js breaks a connection on a real phone.
const {
  world,
  acceptOverApp,
  json,
  launched,
  lost,
  pass,
  redeemed,
  resetRoute,
  secure,
  seed,
  settle,
  translations,
} = require("./harness");
const { mockClock, test } = require("../harness");
const { expoFetch } = require("../expo-fetch");
const assert = require("node:assert/strict");
const React = require("react");
const { FetchError } = require("expo/src/winter/fetch/FetchErrors");

const JSON_TYPE = { "content-type": "application/json" };
const WHOLE = JSON.stringify({ data: { items: ["one", "two"] } });
const HALF = WHOLE.slice(0, 20);
const IPHONE =
  "UnexpectedException: The network connection was lost. (at ExpoModulesCore/Promise.swift:56)";
const fails = (message) => () => {
  throw new Error(message);
};
/** iOS fails the read of a body that breaks off. */
const halfOnIPhone = () =>
  new Response(
    new ReadableStream({ pull: (to) => to.error(new Error(IPHONE)) }),
    { headers: JSON_TYPE },
  );
/** Android hands over the part that came, and nothing says so. */
const halfOnAndroid = () => new Response(HALF, { headers: JSON_TYPE });

/** `request`, on a phone that answers with `answer()`. */
function ask(t, answer, init) {
  const phone = expoFetch(async (_, { signal }) => answer(signal));
  const { mock } = t.mock.method(globalThis, "fetch", phone);
  const { request } = require("../../src/common/request");
  const asked = request("https://api.test/graphql", {
    method: "POST",
    ...init,
  });
  mock.restore();
  return asked;
}
const nameOf = (promise) =>
  promise.then(
    () => "answered",
    (error) => error.name,
  );

test("whatever ends a connection, the app hears the same error", async (t) => {
  // Seen on Android 16 and iOS 26.5 with Expo 57.0.34, 2026-12-29.
  for (const message of [
    "java.net.ConnectException: Failed to connect to /10.0.2.2:4020",
    'java.net.UnknownHostException: Unable to resolve host "api.test": No address associated with hostname',
    "java.net.SocketException: Software caused connection abort",
    "java.io.IOException: unexpected end of stream on http://localhost:4020/...",
    "UnexpectedException: Could not connect to the server. (at ExpoModulesCore/Promise.swift:56)",
    IPHONE,
  ])
    await assert.rejects(ask(t, fails(message)), (error) => {
      assert.equal(error.name, "LostConnectionError");
      // What Expo threw. When this fails after an upgrade, look at a phone again:
      // `request` says what it stands on, and the app may count on more.
      assert.ok(error.cause instanceof FetchError);
      assert.ok(!(error.cause instanceof TypeError));
      assert.equal(error.cause.message, `fetch failed: ${message}`);
      return true;
    });
  for (const half of [halfOnIPhone, halfOnAndroid])
    for (const read of ["text", "json"]) {
      const answer = await ask(t, half);
      assert.equal(await nameOf(answer[read]()), "LostConnectionError", read);
    }
});
test("an answer that came whole is handed on as it is", async (t) => {
  const whole = () => new Response(WHOLE, { headers: JSON_TYPE });
  assert.equal(await (await ask(t, whole)).text(), WHOLE);
  assert.deepEqual(await (await ask(t, whole)).json(), JSON.parse(WHOLE));
  // A status is an answer, also when its body is not worth reading.
  for (const [status, body, headers] of [
    [403, HALF, JSON_TYPE],
    [401, "", JSON_TYPE],
    [502, "<html>", { "content-type": "text/html" }],
    [200, "<html>", { "content-type": "text/html" }],
    [204, "", {}],
  ]) {
    const answer = await ask(
      t,
      () => new Response(body || null, { status, headers }),
    );
    assert.equal(answer.status, status);
    assert.equal(await answer.text(), body);
  }
});
test("a request that the app ended is no lost connection", async (t) => {
  const canceled = (signal) =>
    new Promise((_, reject) =>
      signal.addEventListener("abort", () =>
        reject(new Error("Fetch request has been canceled")),
      ),
    );
  const caller = new AbortController();
  const { signal } = caller;
  const waiting = nameOf(ask(t, canceled, { signal }));
  const reads = [];
  for (const half of [halfOnIPhone, halfOnAndroid])
    reads.push(await ask(t, half, { signal }));
  await settle();
  caller.abort();
  assert.equal(await waiting, "AbortError");
  for (const answer of reads)
    assert.equal(await nameOf(answer.text()), "AbortError");
  assert.equal(await nameOf(ask(t, halfOnAndroid, { signal })), "AbortError");
});

/** `name` loses its connection `times` times, and is answered after that. */
function loses(name, answer, times = 1) {
  const answered = world.server[name];
  world.server[name] = (request) =>
    times-- > 0 ? answer() : answered(request);
}
const WAYS = Object.entries({ lost, halfOnIPhone, halfOnAndroid });
/** Answers everything, also what is asked again after a wait. */
async function finish(t, a) {
  for (let i = 0; i < 4; i += 1) {
    await a.finish();
    await pass(t, 1_200);
  }
  return a.finish();
}

test("a start whose reads are cut off twice opens by itself", async (t) => {
  mockClock(t);
  for (const [way, answer] of WAYS) {
    seed();
    for (const name of ["MobileWorkspaceAccess", "MobileResourceStatus"])
      loses(name, answer, 2);
    await launched(async (a) => {
      assert.equal(await finish(t, a), "status of tea-b loaded", way);
      assert.equal(a.count("MobileWorkspaceAccess"), 3, way);
      assert.equal(a.count("MobileResourceStatus"), 3, way);
      const { errorTitle } = translations.workspace;
      assert.ok(!a.screens.some((screen) => screen.includes(errorTitle)), way);
    });
  }
});
test("a change whose answer is lost is sent once, and its outcome is unknown", async (t) => {
  mockClock(t);
  for (const [way, answer] of WAYS) {
    seed();
    loses("MobileMarkPushNotificationRead", answer);
    await launched(async (a) => {
      await a.finish();
      const { apolloClient } = require("../../src/common/apollo/apollo-client");
      const {
        SafeActionExecutor,
      } = require("../../src/components/safe-action/executor");
      const {
        MobileMarkPushNotificationReadDocument: mutation,
      } = require("../../src/generated-graphql");
      const variables = { id: "ntf-a", ownerId: "tea-b" };
      let outcome;
      void new SafeActionExecutor()
        .execute(
          {
            actionId: "restart-service",
            target: { kind: "service", id: "srv-a", label: "a" },
            retryIdentity: "once",
            confirmed: true,
          },
          async () => ({
            data: await apolloClient.mutate({ mutation, variables }),
          }),
        )
        .then((result) => (outcome = result));
      await settle();
      await finish(t, a);
      assert.equal(outcome.feedback, "timeout-unknown", way);
      assert.equal(a.count("MobileMarkPushNotificationRead"), 1, way);
    });
  }
});
test("an invitation whose acceptance got no answer is kept, and can be accepted again", async (t) => {
  mockClock(t);
  t.after(resetRoute);
  const { acceptedTitle, retry, retryable, retryTitle } = translations.invite;
  const kept = () => JSON.parse(secure.get("bex.mobile.invite.v1"))?.token;
  const token = "1".repeat(32);
  for (const [way, answer] of [...WAYS, ["no token", null]])
    await acceptOverApp(["tea-b"], async (a, accept) => {
      if (answer) loses("MobileAcceptWorkspaceInvite", answer);
      else {
        // The access token has run out, and the connection is gone before a new
        // one has come: the acceptance never left the phone.
        t.mock.timers.setTime(Date.now() + 900_000);
        loses("/token", lost, 2);
        loses("/.well-known/openid-configuration", lost, 2);
      }
      a.requests.length = 0;
      await accept();
      const shown = await finish(t, a);
      assert.ok(shown.includes(retryTitle), `${way}: ${shown}`);
      assert.ok(shown.includes(retryable.transport), `${way}: ${shown}`);
      assert.equal(kept(), token, way);
      assert.equal(redeemed(a).length, answer ? 1 : 0, way);

      await a.press(retry);
      assert.ok((await finish(t, a)).includes(acceptedTitle), way);
      assert.equal(redeemed(a).length, answer ? 2 : 1, way);
    });
});
