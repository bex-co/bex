// A debug build asks Metro for React Native DevTools, a window on the computer
// Metro runs on. Asks as a phone does, over Expo's own middleware, with a
// stand-in for the program that opens the window.
const assert = require("node:assert/strict");
const { once } = require("node:events");
const http = require("node:http");
const { beforeEach } = require("node:test");
const {
  unstable_DefaultToolLauncher: launcher,
} = require("@react-native/dev-middleware");
const {
  createDebugMiddleware,
} = require("@expo/cli/build/src/start/server/metro/debugging/createDebugMiddleware");

const VARIABLE = "EXPO_PUBLIC_BEX_NO_DEVTOOLS";
const PAGE = {
  id: "1",
  title: "React Native Bridgeless",
  app: "co.bex.mobile",
  vm: "Hermes",
  capabilities: { nativePageReloads: true },
};

/** What was started on the computer, and what Metro logged. */
let started;
let logged;

beforeEach(() => {
  started = [];
  logged = [];
  Object.assign(launcher, {
    prepareDebuggerShell: async () => {
      started.push("prepare");
      return { code: "success" };
    },
    launchDebuggerShell: async () => void started.push("window"),
    launchDebuggerAppWindow: async () => void started.push("browser window"),
  });
});

/** Metro as `yarn start` sets it up, with a phone's app connected to it. */
async function metroWithApp(t) {
  delete require.cache[require.resolve("../metro.config")];
  require("../metro.config");
  const server = http.createServer();
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  const host = `127.0.0.1:${server.address().port}`;
  const { debugMiddleware, debugWebsocketEndpoints } = createDebugMiddleware({
    serverBaseUrl: `http://${host}`,
    reporter: { update: ({ data }) => logged.push(data.join(" ")) },
  });
  server.on("request", (request, response) =>
    debugMiddleware(request, response, () => response.writeHead(404).end()),
  );
  server.on("upgrade", (request, socket, head) => {
    const endpoint =
      debugWebsocketEndpoints[new URL(request.url, "http://metro").pathname];
    endpoint.handleUpgrade(request, socket, head, (client) =>
      endpoint.emit("connection", client, request),
    );
  });
  const phone = new WebSocket(
    `ws://${host}/inspector/device?device=phone&name=Pixel&app=co.bex.mobile`,
  );
  t.after(async () => {
    phone.close();
    await once(phone, "close");
    server.closeAllConnections();
    server.close();
  });
  await once(phone, "open");
  phone.send(JSON.stringify({ event: "getPages", payload: [PAGE] }));
  const pages = async () => (await fetch(`http://${host}/json/list`)).json();
  while ((await pages()).length === 0);
  return () =>
    fetch(`http://${host}/open-debugger?device=phone`, { method: "POST" });
}

test("a debug build opens React Native DevTools", async (t) => {
  delete process.env[VARIABLE];
  const askForDevTools = await metroWithApp(t);
  assert.equal((await askForDevTools()).status, 200);
  assert.deepEqual(started, ["prepare", "window"]);
});

test("in a test run it starts nothing, and Metro's log says why", async (t) => {
  process.env[VARIABLE] = "1";
  const askForDevTools = await metroWithApp(t);
  assert.equal((await askForDevTools()).status, 500);
  assert.deepEqual(started, []);
  assert.match(logged.at(-1), new RegExp(`${VARIABLE}=1 keeps the window`));
});
