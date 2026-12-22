// Launches the real app layout, session manager, OAuth transport and Apollo
// client over a fake network that answers in waves: every request in flight is
// answered together, so the number of waves is the number of waits in a row.
const assert = require("node:assert/strict");
const { test } = require("node:test");
const fs = require("node:fs");
const path = require("node:path");
const ts = require("typescript");
const React = require("react");
const { createRoot } = require("test-renderer");
const { ApolloProvider } = require("@apollo/client/react");
const { loadAppWith } = require("./load-app");
globalThis.IS_REACT_ACT_ENVIRONMENT = true;
const h = React.createElement;

const ISSUER = "https://oauth.test";
const SESSION_KEY = "bex.mobile.oauth.v1";
const DISCOVERY_KEY = "bex.mobile.oauth.discovery.v1";
const OPENING = "Opening bex Restoring your secure session.";
const DISCOVER = "/.well-known/openid-configuration";

const secure = new Map();
const preferences = new Map();
const appListeners = new Set();
const networkListeners = new Set();
let connectivity = "online";
let auth;
const AppState = {
  currentState: "active",
  addEventListener: (_, listener) => {
    appListeners.add(listener);
    return { remove: () => appListeners.delete(listener) };
  },
};
const passThrough = ({ children }) => children;
let translations;
const translate = (key) =>
  key.split(".").reduce((value, part) => value?.[part], translations) ?? key;

/** The person approves in the browser; the code comes back to the app. */
class AuthRequest {
  codeVerifier = "v".repeat(43);
  constructor(config) {
    this.state = config.state;
    server.nonce = config.extraParams.nonce;
  }
  makeAuthUrlAsync = async (discovery) => {
    server.authorizedAt = discovery.authorizationEndpoint;
    return discovery.authorizationEndpoint;
  };
  promptAsync = async () => ({
    type: "success",
    url: `co.bex.mobile:/oauth2redirect?code=c&state=${this.state}`,
  });
}

let authSession;
const adapters = {
  "react-native": {
    Platform: { OS: "ios", select: (values) => values.ios ?? values.default },
    Appearance: { getColorScheme: () => "light" },
    StyleSheet: {
      create: (styles) => styles,
      flatten: (style) =>
        Object.assign({}, ...[style].flat(Infinity).filter(Boolean)),
      hairlineWidth: 1,
    },
    View: "View",
    Text: "Text",
    Pressable: "Pressable",
    TouchableOpacity: "TouchableOpacity",
    ActivityIndicator: "ActivityIndicator",
    ScrollView: "ScrollView",
    RefreshControl: "RefreshControl",
    useWindowDimensions: () => ({ width: 390, height: 844 }),
    AppState,
    AccessibilityInfo: { announceForAccessibility: () => undefined },
  },
  "react-native-safe-area-context": { SafeAreaView: "SafeAreaView" },
  "@expo/vector-icons/Ionicons": { __esModule: true, default: "Ionicons" },
  "expo-router": {
    router: { replace: () => undefined },
    Redirect: ({ href }) => h("Text", null, `redirect ${href}`),
    Stack: Object.assign(Screens, { Screen: () => null }),
  },
  "expo-router/build/react-navigation/bottom-tabs": {
    BottomTabBarHeightContext: React.createContext(undefined),
  },
  "expo-secure-store": {
    isAvailableAsync: async () => true,
    getItemAsync: async (key) => secure.get(key) ?? null,
    setItemAsync: async (key, value) => void secure.set(key, value),
    deleteItemAsync: async (key) => void secure.delete(key),
  },
  "expo-crypto": {
    randomUUID: () => "session-0000000002",
    getRandomBytes: (length) => new Uint8Array(length),
  },
  "expo-web-browser": { maybeCompleteAuthSession: () => undefined },
  "expo-modules-core": {
    CodedError: class extends Error {
      constructor(code, message) {
        super(message);
        this.code = code;
      }
    },
  },
  // The real network code of the package, without its native browser parts.
  get "expo-auth-session"() {
    return (authSession ??= {
      ...require("expo-auth-session/build/Discovery"),
      ...require("expo-auth-session/build/TokenRequest"),
      ResponseType: { Code: "code" },
      CodeChallengeMethod: { S256: "S256" },
      AuthRequest,
    });
  },
  "@react-native-async-storage/async-storage": {
    getItem: async (key) => preferences.get(key) ?? null,
    setItem: async (key, value) => void preferences.set(key, value),
    removeItem: async (key) => void preferences.delete(key),
  },
  "@/common/hooks/use-translations": {
    useTranslations: () => ({ t: translate }),
  },
  "@/common/apollo/network-state": {
    useNetworkState: () =>
      React.useSyncExternalStore(
        (listener) => {
          networkListeners.add(listener);
          return () => networkListeners.delete(listener);
        },
        () => connectivity,
      ),
  },
  // Beside the way to the first screen, with requests of their own.
  "@/components/app-drawer": { AppDrawerProvider: passThrough },
  "@/components/app-drawer/workspace-list": { WorkspaceList: () => null },
  "@/features/invites/received-invites": { ReceivedInvites: () => null },
  "@/features/notifications/notifications-provider": {
    NotificationsProvider: passThrough,
  },
};
adapters["@/features/auth/config"] = adapters["./config"] = {
  mobileConfig: {
    apiOrigin: "https://api.test",
    graphqlUrl: "https://api.test/graphql",
    oauthIssuer: ISSUER,
    oauthClientId: "bex-mobile",
    oauthRedirectUri: "co.bex.mobile:/oauth2redirect",
    oauthAudience: "https://api.test/mcp",
  },
};
loadAppWith(adapters);
// The package ships ES modules with extensionless imports.
const loadJs = require.extensions[".js"];
require.extensions[".js"] = (module, filename) => {
  if (!filename.includes(path.join("expo-auth-session", "build")))
    return loadJs(module, filename);
  const { outputText } = ts.transpileModule(fs.readFileSync(filename, "utf8"), {
    compilerOptions: {
      module: ts.ModuleKind.CommonJS,
      esModuleInterop: true,
      target: ts.ScriptTarget.ES2022,
    },
  });
  module._compile(outputText, filename);
};
translations = require("../src/translations/en").en;

let app;
let workspace;
let stackMounts = 0;
/** Mounting it again loses the deep link that opened the app. */
function Screens() {
  React.useEffect(() => {
    stackMounts += 1;
  }, []);
  return h(StatusScreen);
}
/** What the Status tab does: read the workspace's resources behind the gate. */
function StatusScreen() {
  return h(app.AccessBoundary, null, h(Resources));
}
function Resources() {
  workspace = app.useWorkspace();
  const { selected } = workspace;
  const { data, refetch } = app.useQuery(app.MobileResourceStatusDocument, {
    variables: { ownerId: selected.id },
    fetchPolicy: "no-cache",
  });
  app.useRecovery({ attempt: async () => void (await refetch()) });
  return h("Text", null, `status of ${selected.id}${data ? " loaded" : ""}`);
}
function Shell() {
  auth = app.useAuth();
  return h(app.AppLayout);
}

const discovery = (changes = {}) => ({
  issuer: ISSUER,
  authorization_endpoint: `${ISSUER}/authorize`,
  token_endpoint: `${ISSUER}/token`,
  userinfo_endpoint: `${ISSUER}/userinfo`,
  code_challenge_methods_supported: ["S256"],
  ...changes,
});
const storedDiscovery = (changes = {}) =>
  JSON.stringify({
    discoveryDocument: {
      issuer: ISSUER,
      code_challenge_methods_supported: ["S256"],
    },
    authorizationEndpoint: `${ISSUER}/authorize`,
    tokenEndpoint: `${ISSUER}/token`,
    userInfoEndpoint: `${ISSUER}/userinfo`,
    ...changes,
  });
const workspaces = (...ids) => ({
  workspaces: ids.map((id) => ({
    __typename: "Workspace",
    id,
    name: id,
    plan: "free",
    role: "Admin",
    createdAt: "2026-09-07T00:00:00Z",
  })),
});
const access = (outcome = "allowed") => ({
  viewerCapabilities: {
    __typename: "ViewerCapabilities",
    fresh: true,
    grants: [
      { __typename: "Grant", action: "can_view", outcome, reason: null },
    ],
  },
});
const refused = (errorCode) => ({
  message: "refused",
  path: ["viewerCapabilities"],
  extensions: { errorCode, code: 403 },
});
const json = (body, status = 200) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { "content-type": "application/json" },
  });
const html = (status) => new Response("<html></html>", { status });
const lost = () => {
  throw new TypeError("Network request failed");
};
const idToken = () =>
  ["{}", { iss: ISSUER, aud: "bex-mobile", exp: 4e9, nonce: server.nonce }, ""]
    .map((part) =>
      Buffer.from(
        typeof part === "string" ? part : JSON.stringify(part),
      ).toString("base64url"),
    )
    .join(".");

/** Answers by operation name or path. A test replaces the ones it is about. */
let server;
function newServer() {
  let rotation = 1;
  return {
    [DISCOVER]: () => json(discovery()),
    "/token": () => {
      rotation += 1;
      return json({
        access_token: `access-${rotation}`,
        refresh_token: `refresh-${rotation}`,
        expires_in: 900,
        token_type: "bearer",
        id_token: idToken(),
      });
    },
    "/userinfo": () => json({ sub: "user" }),
    MobileWorkspaces: () => json({ data: workspaces("tea-a", "tea-b") }),
    MobileViewerCapabilities: () => json({ data: access() }),
    MobileWorkspaceAccess: () =>
      json({ data: { ...workspaces("tea-a", "tea-b"), ...access() } }),
    MobileResourceStatus: () =>
      json({
        data: { services: [], databases: [], keyValues: [], projects: [] },
      }),
  };
}
let inFlight = [];
globalThis.fetch = (input, init = {}) => {
  const url = new URL(input);
  const body = url.pathname === "/graphql" ? JSON.parse(init.body) : null;
  return new Promise((resolve, reject) => {
    inFlight.push({
      // A request to any other host has no answer here.
      name:
        url.origin === (body ? "https://api.test" : ISSUER) ||
        url.pathname === "/v1/oauth/revoke"
          ? (body?.operationName ?? url.pathname)
          : url.href,
      variables: body?.variables,
      form: body ? null : new URLSearchParams(init.body),
      resolve,
      reject,
    });
  });
};
const settle = () =>
  React.act(async () => {
    for (let i = 0; i < 12; i += 1)
      await new Promise((resolve) => setImmediate(resolve));
  });

/** Starts the app as a new process: only what is stored survives. */
async function launch() {
  const source = path.resolve(__dirname, "../src") + path.sep;
  const routes = path.resolve(__dirname, "../app") + path.sep;
  for (const file of Object.keys(require.cache))
    if (file.startsWith(source) || file.startsWith(routes))
      delete require.cache[file];
  inFlight = [];
  AppState.currentState = "active";
  const {
    AuthProvider,
    useAuth,
  } = require("../src/features/auth/auth-provider");
  app = {
    useAuth,
    AppLayout: require("../app/(app)/_layout").default,
    ...require("../src/features/capabilities/access-required-screen"),
    ...require("../src/features/workspaces/workspace-provider"),
    useRecovery: require("../src/common/hooks/use-recovery").useRecovery,
    MobileResourceStatusDocument: require("../src/generated-graphql")
      .MobileResourceStatusDocument,
    useQuery: require("@apollo/client/react").useQuery,
  };
  const { apolloClient } = require("../src/common/apollo/apollo-client");
  const root = createRoot();
  const waves = [];
  const requests = [];
  const screens = [];
  const text = (node) =>
    typeof node === "string" ? node : (node.children ?? []).map(text).join(" ");
  const look = () => {
    const now = text(root.container).trim();
    if (screens.at(-1) !== now) screens.push(now);
    return now;
  };
  // Every commit is recorded, not only what is left after a wave.
  const onRender = () => queueMicrotask(look);
  await React.act(async () =>
    root.render(
      h(
        React.Profiler,
        { id: "app", onRender },
        h(
          ApolloProvider,
          { client: apolloClient },
          h(AuthProvider, null, h(Shell)),
        ),
      ),
    ),
  );
  await settle();
  const answer = async () => {
    const wave = inFlight;
    inFlight = [];
    waves.push(wave.map(({ name }) => name).sort());
    requests.push(...wave);
    await React.act(async () => {
      for (const { name, resolve, reject, ...request } of wave)
        try {
          resolve(server[name](request));
        } catch (error) {
          reject(error);
        }
    });
    await settle();
    look();
  };
  return {
    waves,
    requests,
    screens,
    answer,
    screen: look,
    count: (name) => requests.filter((request) => request.name === name).length,
    /** Answers until the app asks nothing more. */
    finish: async () => {
      while (inFlight.length > 0) {
        assert.ok(waves.length < 20, `endless requests: ${waves}`);
        await answer();
      }
      return look();
    },
    press: async (label) => {
      const [button] = root.container.queryAll(
        (node) => node.props.onPress && text(node).trim() === label,
      );
      assert.ok(button, `no ${label} on: ${look()}`);
      await React.act(async () => void button.props.onPress());
      await settle();
    },
    close: async () => {
      await React.act(async () => root.unmount());
      apolloClient.stop();
    },
  };
}

const storedSession = () => JSON.parse(secure.get(SESSION_KEY) ?? "null");
function seed({ workspace = "tea-b", document = storedDiscovery() } = {}) {
  server = newServer();
  connectivity = "online";
  secure.clear();
  preferences.clear();
  secure.set(
    SESSION_KEY,
    JSON.stringify({
      version: 1,
      sessionId: "session-0000000001",
      subject: "user",
      issuer: ISSUER,
      clientId: "bex-mobile",
      accessToken: "access-1",
      refreshToken: "refresh-1",
      // Still valid: a cold start must rotate it all the same.
      expiresAt: Date.now() + 800_000,
      scope: "",
    }),
  );
  if (document) secure.set(DISCOVERY_KEY, document);
  if (workspace)
    preferences.set("bex.mobile.workspace.session-0000000001", workspace);
}
async function launched(run) {
  const running = await launch();
  try {
    return await run(running);
  } finally {
    await running.close();
  }
}
async function appState(...states) {
  for (const state of states)
    await React.act(async () => {
      AppState.currentState = state;
      for (const listener of [...appListeners]) listener(state);
    });
  await settle();
}
async function network(state) {
  await React.act(async () => {
    connectivity = state;
    for (const listener of [...networkListeners]) listener();
  });
  await settle();
}
const signedIn = [
  [DISCOVER, "/token"],
  ["/userinfo"],
  ["MobileWorkspaceAccess"],
  ["MobileResourceStatus"],
];

test("a cold start waits four times in a row and a return twice", async () => {
  seed();
  await launched(async (a) => {
    assert.equal(await a.finish(), "status of tea-b loaded");
    assert.deepEqual(a.waves, signedIn);
    assert.equal(a.requests[2].variables, undefined);
    assert.equal(
      a.requests.find(({ name }) => name === "MobileWorkspaceAccess").variables
        .ownerId,
      "tea-b",
    );
    assert.equal(storedSession().refreshToken, "refresh-2");
    // One loading screen the whole way, and never "Restricted".
    assert.deepEqual(a.screens, [
      OPENING,
      "status of tea-b",
      "status of tea-b loaded",
    ]);
    a.waves.length = 0;
    a.screens.length = 0;
    await appState("inactive", "background", "active");
    await a.finish();
    assert.deepEqual(a.waves, [
      ["MobileWorkspaceAccess"],
      ["MobileResourceStatus"],
    ]);
    assert.ok(!a.screens.some((s) => s.includes("Restricted")), a.screens);
  });
});

test("a launch keeps the discovery document for the next one", async () => {
  seed({ document: null });
  await launched(async (a) => {
    await a.finish();
    assert.deepEqual(a.waves, [[DISCOVER], ["/token"], ...signedIn.slice(1)]);
  });
  assert.equal(secure.get(DISCOVERY_KEY), storedDiscovery());
  await launched(async (a) => {
    assert.equal(await a.finish(), "status of tea-b loaded");
    assert.deepEqual(a.waves, signedIn);
  });
});

test("a first sign-in reads a fresh document, then workspaces and access apart", async () => {
  seed({
    workspace: null,
    document: storedDiscovery({ authorizationEndpoint: `${ISSUER}/old` }),
  });
  secure.delete(SESSION_KEY);
  await launched(async (a) => {
    assert.equal(a.screen(), "redirect /sign-in");
    await React.act(async () => void auth.signIn());
    await settle();
    assert.equal(await a.finish(), "status of tea-a loaded");
    assert.equal(server.authorizedAt, `${ISSUER}/authorize`);
    assert.deepEqual(a.waves, [
      [DISCOVER],
      ["/token"],
      ["/userinfo"],
      ["MobileWorkspaces"],
      ["MobileViewerCapabilities"],
      ["MobileResourceStatus"],
    ]);
  });
});

test("a saved workspace the person was removed from never shows, and another opens", async () => {
  seed();
  server.MobileWorkspaceAccess = () =>
    json({
      data: { ...workspaces("tea-a"), viewerCapabilities: null },
      errors: [refused("FORBIDDEN")],
    });
  await launched(async (a) => {
    assert.equal(await a.finish(), "status of tea-a loaded");
    assert.deepEqual(a.waves.slice(2), [
      ["MobileWorkspaceAccess"],
      ["MobileViewerCapabilities"],
      ["MobileResourceStatus"],
    ]);
    assert.ok(!a.screens.some((s) => s.includes("tea-b")), a.screens);
    assert.ok(!a.screens.some((s) => s.includes("Restricted")), a.screens);
  });
  // A grant for a workspace that is not in the list is worth nothing.
  seed();
  server.MobileWorkspaceAccess = () =>
    json({ data: { ...workspaces("tea-a"), ...access() } });
  server.MobileViewerCapabilities = () => json({ data: access("denied") });
  await launched(async (a) => {
    assert.match(await a.finish(), /isn't available with your current access/);
    assert.equal(a.count("MobileResourceStatus"), 0);
  });
});

test("a cold start still reaches the unavailable, denied and offline states", async () => {
  seed();
  server.MobileWorkspaceAccess = () =>
    json({
      data: { ...workspaces("tea-b"), viewerCapabilities: null },
      errors: [refused("TWO_FACTOR_REQUIRED")],
    });
  await launched(async (a) => {
    assert.match(await a.finish(), /We couldn't check your access/);
    assert.equal(a.count("MobileViewerCapabilities"), 0);
    assert.equal(a.count("MobileResourceStatus"), 0);
    server.MobileWorkspaceAccess = newServer().MobileWorkspaceAccess;
    await a.press("Try again");
    assert.equal(await a.finish(), "status of tea-b loaded");
  });

  seed();
  server.MobileWorkspaceAccess = () =>
    json({ data: { ...workspaces("tea-b"), ...access("denied") } });
  await launched(async (a) => {
    assert.match(await a.finish(), /isn't available with your current access/);
    assert.equal(a.count("MobileResourceStatus"), 0);
  });

  seed();
  await launched(async (a) => {
    await a.answer();
    await a.answer();
    await network("offline");
    await a.finish();
    assert.match(a.screen(), /Reconnect to check access/);
    assert.equal(a.count("MobileResourceStatus"), 0);
    a.screens.length = 0;
    const mounted = stackMounts;
    await network("online");
    assert.equal(a.screen(), OPENING, "the first check, not a restriction");
    assert.equal(await a.finish(), "status of tea-b loaded");
    assert.equal(stackMounts, mounted, "the screens stay mounted");
    assert.ok(!a.screens.some((s) => s.includes("Restricted")), a.screens);
  });

  seed();
  server.MobileWorkspaceAccess = () => json({ errors: [{ message: "down" }] });
  await launched(async (a) => {
    const screen = await a.finish();
    assert.match(screen, /Try again/);
    assert.match(screen, /Sign out/);
  });
});

test("a workspace switch keeps its own loading screen until access is known", async () => {
  seed();
  await launched(async (a) => {
    await a.finish();
    a.screens.length = 0;
    await React.act(async () => void workspace.switchWorkspace("tea-a"));
    await settle();
    assert.equal(await a.finish(), "status of tea-a loaded");
    assert.deepEqual(
      a.screens.map((s) => s.split(" ").slice(0, 2).join(" ")),
      ["Switching workspace", "status of", "status of"],
    );
  });
});

test("signing out during the combined read discards its answer", async () => {
  seed();
  await launched(async (a) => {
    await a.answer();
    await a.answer();
    const [late] = inFlight.splice(0);
    assert.equal(late.name, "MobileWorkspaceAccess");
    await React.act(async () => void auth.signOut());
    await settle();
    late.resolve(server.MobileWorkspaceAccess());
    await settle();
    assert.equal(a.screen(), "redirect /sign-in");
    assert.ok(!inFlight.some(({ name }) => name.startsWith("Mobile")));
    assert.equal(storedSession(), null);
  });
});

test("a stored discovery document that is wrong costs a wait, never the session", async () => {
  const moved = { "/old": () => json({ message: "not found" }, 404) };
  const cases = {
    "not JSON": ["{", {}],
    "not a document": ["[]", {}],
    "another issuer": [
      storedDiscovery({ discoveryDocument: { issuer: "https://evil.test" } }),
      {},
    ],
    "another origin": [
      storedDiscovery({ tokenEndpoint: "https://evil.test/token" }),
      {},
    ],
    "moved token endpoint, JSON 404": [
      storedDiscovery({ tokenEndpoint: `${ISSUER}/old` }),
      moved,
    ],
    "moved token endpoint, HTML 404": [
      storedDiscovery({ tokenEndpoint: `${ISSUER}/old` }),
      { "/old": () => html(404) },
    ],
    "moved token endpoint, no answer": [
      storedDiscovery({ tokenEndpoint: `${ISSUER}/old` }),
      { "/old": lost },
    ],
    "moved UserInfo endpoint, JSON 404": [
      storedDiscovery({ userInfoEndpoint: `${ISSUER}/old` }),
      moved,
    ],
    "moved UserInfo endpoint, HTML 404": [
      storedDiscovery({ userInfoEndpoint: `${ISSUER}/old` }),
      { "/old": () => html(404) },
    ],
  };
  for (const [name, [document, answers]] of Object.entries(cases)) {
    seed({ document });
    Object.assign(server, answers);
    await launched(async (a) => {
      assert.equal(await a.finish(), "status of tea-b loaded", name);
      assert.ok(!a.requests.some((r) => r.name.includes("evil")), name);
      assert.equal(a.count("/token"), 1, name);
      assert.equal(storedSession().refreshToken, "refresh-2", name);
      assert.equal(secure.get(DISCOVERY_KEY), storedDiscovery(), name);
    });
  }
});

test("a refused refresh token signs out at once; any other error keeps the session", async () => {
  seed();
  server["/token"] = () => json({ error: "invalid_grant" }, 400);
  await launched(async (a) => {
    assert.equal(await a.finish(), "redirect /sign-in");
    assert.deepEqual(a.waves, [[DISCOVER, "/token"]]);
    assert.equal(storedSession(), null);
  });
  // The endpoint moved, but the old one gave a real answer: no second try.
  seed({ document: storedDiscovery({ tokenEndpoint: `${ISSUER}/old` }) });
  server["/old"] = () => json({ error: "invalid_grant" }, 400);
  await launched(async (a) => {
    await a.finish();
    assert.equal(a.count("/token"), 0);
    assert.equal(storedSession(), null);
  });
  for (const answer of [
    () => json({ message: "not found" }, 404),
    () => json({ error: "Not Found" }, 404),
    () => html(503),
    lost,
  ]) {
    seed();
    server["/token"] = answer;
    await launched(async (a) => {
      await a.finish();
      assert.equal(auth.state.status, "expired");
      assert.equal(a.count("/token"), 1, "the endpoint did not change");
      assert.equal(storedSession().refreshToken, "refresh-1");
      server["/token"] = newServer()["/token"];
      await React.act(async () => void auth.retryRestore());
      await settle();
      assert.equal(await a.finish(), "status of tea-b loaded");
    });
  }
});

test("a rotated token waits for UserInfo and is not rotated again", async () => {
  for (const answer of [
    () => json({ message: "not found" }, 404),
    () => html(503),
    lost,
  ]) {
    seed();
    server["/userinfo"] = answer;
    await launched(async (a) => {
      await a.finish();
      assert.equal(auth.state.status, "expired");
      assert.equal(a.count("/token"), 1);
      assert.ok(!a.requests.some(({ name }) => name.startsWith("Mobile")));
      assert.ok(storedSession(), "the session stays");
      server["/userinfo"] = newServer()["/userinfo"];
      await React.act(async () => void auth.retryRestore());
      await settle();
      assert.equal(await a.finish(), "status of tea-b loaded");
      assert.equal(a.count("/token"), 1);
      assert.equal(storedSession().refreshToken, "refresh-2");
    });
  }
});

test("a rotated token that expired unconfirmed is replaced with its own refresh token", async (t) => {
  t.mock.timers.enable({ apis: ["Date"], now: Date.now() });
  seed();
  server["/userinfo"] = () => html(503);
  await launched(async (a) => {
    await a.finish();
    t.mock.timers.setTime(Date.now() + 900_000);
    server["/userinfo"] = newServer()["/userinfo"];
    await React.act(async () => void auth.retryRestore());
    await settle();
    assert.equal(await a.finish(), "status of tea-b loaded");
    assert.deepEqual(
      a.requests
        .filter(({ name }) => name === "/token")
        .map(({ form }) => form.get("refresh_token")),
      ["refresh-1", "refresh-2"],
    );
    assert.equal(storedSession().refreshToken, "refresh-3");
  });
});

test("another subject from UserInfo ends the session before anything protected", async () => {
  seed();
  server["/userinfo"] = () => json({ sub: "someone-else" });
  await launched(async (a) => {
    assert.equal(await a.finish(), "redirect /sign-in");
    assert.ok(!a.requests.some(({ name }) => name.startsWith("Mobile")));
    assert.equal(storedSession(), null);
  });
});
