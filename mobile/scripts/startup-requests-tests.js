// Launches the real app layout, session manager, OAuth transport and Apollo
// client over a fake network that answers in waves: every request in flight is
// answered together, so the number of waves is the number of waits in a row.
const assert = require("node:assert/strict");
const { test } = require("node:test");
const { createHash } = require("node:crypto");
const fs = require("node:fs");
const path = require("node:path");
const ts = require("typescript");
const React = require("react");
const { createRoot } = require("test-renderer");
const { ApolloProvider } = require("@apollo/client/react");
const { focusEffect, loadAppWith, nativeText } = require("./load-app");
const { enableMockTimers } = require("./mock-timers");
const authorizeRequest = require("../src/features/auth/authorize-request.json");
globalThis.IS_REACT_ACT_ENVIRONMENT = true;
const h = React.createElement;

const ISSUER = "https://oauth.test";
const SESSION_KEY = "bex.mobile.oauth.v1";
const DISCOVERY_KEY = "bex.mobile.oauth.discovery.v1";
const OPENING = "Opening bex Restoring your secure session.";
const DISCOVER = "/.well-known/openid-configuration";

const secure = new Map();
/** A key the keychain refuses, as it does all of them on a locked phone. */
let refusedKey;
const keychain = async (key, use) => {
  if (key === refusedKey) throw new Error("keychain unavailable");
  return use();
};
const preferences = new Map();
const appListeners = new Set();
const networkListeners = new Set();
const tokenListeners = new Set();
let connectivity = "online";
let auth;
let uuids = 0;
/** What the phone itself was told about push. */
let native;
/** What the phone keeps about push, through a relaunch too. */
let push;
/**
 * The alerts the phone shows: what each is kept under, and its data. An alert
 * that Android itself showed, while the app was closed, has none (`null`).
 */
let shade;
let withNotifications = false;
let withReceivedInvites = false;
const AppState = {
  currentState: "active",
  addEventListener: (_, listener) => {
    appListeners.add(listener);
    return { remove: () => appListeners.delete(listener) };
  },
};
const Platform = {
  OS: "ios",
  select: (values) => values[Platform.OS] ?? values.default,
};
/** ExpoPresentationDelegate.kt: names an alert that Expo did not show. */
const FOREIGN = "expo-notifications://foreign_notifications";
/** The native modules behind push, with the argument types they declare. */
const nativeModules = {
  NotificationsServerRegistrationModule: {
    getInstallationIdAsync: async () => "installation",
    getRegistrationInfoAsync: async () => push.info,
    setRegistrationInfoAsync: async (info) => {
      // `String` in Swift, `String?` in Kotlin.
      if (Platform.OS === "ios" && typeof info !== "string")
        throw new Error("The 1st argument cannot be cast to type String");
      server.setting?.(info);
      push.info = info;
      native.push(`upload ${Boolean(info && JSON.parse(info).isEnabled)}`);
    },
  },
  ExpoPushTokenManager: {
    addListener: (_, listener) => {
      tokenListeners.add(listener);
      return { remove: () => tokenListeners.delete(listener) };
    },
    getDevicePushTokenAsync: async () => {
      push.registered = true;
      native.push("register");
      // As on both systems, a token that was asked for is an event too.
      setImmediate(() => {
        for (const listener of [...tokenListeners])
          listener({ devicePushToken: "device-token" });
      });
      return "device-token";
    },
    unregisterForNotificationsAsync: async () => {
      await server.unregister?.();
      if (Platform.OS === "android" && connectivity === "offline")
        throw new Error("no network");
      push.registered = false;
      native.push("unregister");
    },
  },
  ExpoBadgeModule: {
    setBadgeCountAsync: async (count) => {
      // BadgeHelper.kt: NotificationManager.cancelAll().
      if (Platform.OS === "android" && count === 0) shade.clear();
      return true;
    },
  },
  ExpoNotificationPresenter: {
    getPresentedNotificationsAsync: async () =>
      [...shade].map(([key, data]) => ({
        date: 0,
        request: {
          identifier: data ? key : `${FOREIGN}?tag=${key}&id=0`,
          content: data ? { dataString: JSON.stringify(data) } : { data: {} },
          trigger: null,
        },
      })),
    dismissNotificationAsync: async (identifier) =>
      void shade.delete(identifier),
    dismissAllNotificationsAsync: () => {
      shade.clear();
      return server.dismissed ?? Promise.resolve();
    },
  },
};
const requireNativeModule = (name) => {
  assert.ok(nativeModules[name], `no native module ${name}`);
  return nativeModules[name];
};
const expoNotifications = (file) =>
  require(`expo-notifications/build/${file}.js`);
const passThrough = ({ children }) => children;
let translations;
const translate = (key) =>
  key.split(".").reduce((value, part) => value?.[part], translations) ?? key;

/**
 * The person approves in the browser and the code comes back to the app, or
 * `server.refusal` does. The package itself reads the address.
 */
class AuthRequest {
  codeVerifier = "v".repeat(43);
  constructor(config) {
    this.state = config.state;
    server.nonce = config.extraParams.nonce;
    server.screenHint = config.extraParams.screen_hint;
    server.request = config;
  }
  makeAuthUrlAsync = async (discovery) => {
    server.authorizedAt = discovery.authorizationEndpoint;
    return discovery.authorizationEndpoint;
  };
  promptAsync = async () => {
    const answer = server.refusal ?? "code=c";
    server.callback = `co.bex.mobile:/oauth2redirect?${answer}&state=${this.state}`;
    await server.prompt?.();
    const {
      AuthRequest: Real,
    } = require("expo-auth-session/build/AuthRequest");
    return Real.prototype.parseReturnUrl.call(this, server.callback);
  };
}

let authSession;
const router = { push: () => undefined };
/** Whether the page around this is the one in front: see `openPages`. */
const InFront = React.createContext(true);
const useIsFocused = () => React.useContext(InFront);
/** The address iOS keeps: see `openLink` for what replaces it. */
let linkingURL = null;
const urlListeners = new Set();
const linkingReaders = new Set();
const adapters = {
  "react-native": {
    Platform,
    Appearance: { getColorScheme: () => "light" },
    StyleSheet: {
      create: (styles) => styles,
      flatten: (style) =>
        Object.assign({}, ...[style].flat(Infinity).filter(Boolean)),
      hairlineWidth: 1,
    },
    View: "View",
    ...nativeText,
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
    router: {
      replace: () => undefined,
      navigate: () => undefined,
      canDismiss: () => false,
    },
    useRouter: () => router,
    useLocalSearchParams: () => ({}),
    useIsFocused,
    useFocusEffect: focusEffect(useIsFocused),
    Redirect: ({ href }) => h("Text", null, `redirect ${href}`),
    Stack: Object.assign(Screens, { Screen: () => null }),
  },
  "expo-router/build/react-navigation/bottom-tabs": {
    BottomTabBarHeightContext: React.createContext(undefined),
  },
  "expo-linking": {
    getLinkingURL: () => linkingURL,
    clearInitialURL: () => void (linkingURL = null),
    addEventListener: (_, listener) => {
      urlListeners.add(listener);
      return { remove: () => urlListeners.delete(listener) };
    },
    useLinkingURL: () => {
      const [url, setUrl] = React.useState(linkingURL);
      React.useEffect(() => {
        linkingReaders.add(setUrl);
        return () => linkingReaders.delete(setUrl);
      }, []);
      return url;
    },
  },
  "expo-secure-store": {
    isAvailableAsync: async () => true,
    getItemAsync: (key) => keychain(key, () => secure.get(key) ?? null),
    setItemAsync: (key, value) =>
      keychain(key, () => void secure.set(key, value)),
    deleteItemAsync: (key) => keychain(key, () => void secure.delete(key)),
  },
  "expo-crypto": {
    randomUUID: () =>
      `00000000-0000-4000-8000-${String(++uuids).padStart(12, "0")}`,
    CryptoDigestAlgorithm: { SHA256: "SHA-256" },
    digestStringAsync: async (_, value) =>
      createHash("sha256").update(value).digest("hex"),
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
    UnavailabilityError: Error,
    Platform,
    requireNativeModule,
  },
  expo: { isRunningInExpoGo: () => false, requireNativeModule },
  "expo-constants": { __esModule: true, default: {} },
  "expo-application": {
    applicationId: "co.bex.mobile",
    getIosPushNotificationServiceEnvironmentAsync: async () => "production",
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
  // The package's own code decides at every launch whether the phone registers.
  get "expo-notifications"() {
    const automatic = expoNotifications("DevicePushTokenAutoRegistration.fx");
    return {
      ...automatic,
      ...expoNotifications("unregisterForNotificationsAsync"),
      ...expoNotifications("getExpoPushTokenAsync"),
      ...expoNotifications("TokenEmitter"),
      ...expoNotifications("setBadgeCountAsync"),
      ...expoNotifications("getPresentedNotificationsAsync"),
      ...expoNotifications("dismissNotificationAsync"),
      ...expoNotifications("dismissAllNotificationsAsync"),
      AndroidImportance: { HIGH: 4 },
      setNotificationHandler: () => undefined,
      setNotificationChannelAsync: async () => undefined,
      getLastNotificationResponse: () => null,
      addNotificationReceivedListener: () => ({ remove: () => undefined }),
      addNotificationResponseReceivedListener: () => ({
        remove: () => undefined,
      }),
      getPermissionsAsync: async () => ({ status: push.permission }),
      requestPermissionsAsync: async () => {
        await server.permissionRequest?.();
        return { status: push.permission };
      },
    };
  },
  "@react-native-async-storage/async-storage": {
    getAllKeys: async () => [...preferences.keys()],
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
  "@/features/invites/received-invites": {
    ReceivedInvites: () => withReceivedInvites && h(app.ReceivedInvites),
  },
  "@/features/notifications/notifications-provider": {
    NotificationsProvider: ({ children }) =>
      h(withNotifications ? app.NotificationsProvider : React.Fragment, {
        children: withNotifications ? h(Alerts, null, children) : children,
      }),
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
    dashboardOrigin: "https://dashboard.test",
    easProjectId: "project",
  },
};
loadAppWith(adapters);
// The packages ship ES modules with extensionless imports.
const loadJs = require.extensions[".js"];
const notificationsBuild = path.join("expo-notifications", "build");
require.extensions[".js"] = (module, filename) => {
  if (
    !filename.includes(path.join("expo-auth-session", "build")) &&
    !filename.includes(notificationsBuild)
  )
    return loadJs(module, filename);
  // As Metro does, take a phone's own version of a file first.
  const forPhone = filename.replace(/\.js$/, ".native.js");
  const source = fs.existsSync(forPhone) ? forPhone : filename;
  const { outputText } = ts.transpileModule(fs.readFileSync(source, "utf8"), {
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
let resources;
let alerts;
function Alerts({ children }) {
  alerts = app.useNotifications();
  return children;
}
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
  resources = app.useQuery(app.MobileResourceStatusDocument, {
    variables: { ownerId: selected.id },
    fetchPolicy: "no-cache",
  });
  const { data, error, refetch } = resources;
  app.useRecovery({ attempt: async () => void (await refetch()) });
  const outcome = data ? " loaded" : error ? " unavailable" : "";
  return h("Text", null, `status of ${selected.id}${outcome}`);
}
let Screen;
function Shell() {
  auth = app.useAuth();
  return h(Screen ?? app.AppLayout);
}

const discovery = (changes = {}) => ({
  issuer: ISSUER,
  authorization_endpoint: `${ISSUER}/authorize`,
  token_endpoint: `${ISSUER}/token`,
  userinfo_endpoint: `${ISSUER}/userinfo`,
  revocation_endpoint: `${ISSUER}/revoke`,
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
    revocationEndpoint: `${ISSUER}/revoke`,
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
const idToken = (changes) =>
  [
    "{}",
    {
      iss: ISSUER,
      aud: "bex-mobile",
      exp: 4e9,
      nonce: server.nonce,
      sub: server.subject,
      ...changes,
    },
    "",
  ]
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
    /** Who signs in, as the ID token and UserInfo both name them. */
    subject: "user",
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
    "/userinfo": () => json({ sub: server.subject }),
    MobileWorkspaces: () => json({ data: workspaces("tea-a", "tea-b") }),
    MobileViewerCapabilities: () => json({ data: access() }),
    MobileWorkspaceAccess: () =>
      json({ data: { ...workspaces("tea-a", "tea-b"), ...access() } }),
    "/v1/oauth/revoke": () => new Response(null, { status: 204 }),
    "/revoke": () => new Response(null, { status: 200 }),
    "/oauth2/revoke": () => new Response(null, { status: 200 }),
    MobileRevokeNotificationDeviceSession: () =>
      json({ data: { revokeNotificationDeviceSession: 2 } }),
    MobileNotificationDeviceSubscriptions: () =>
      json({
        data: {
          pushNotificationsAvailable: true,
          notificationDeviceSubscriptions: [],
        },
      }),
    MobileRegisterNotificationDeviceSubscription: ({ variables }) =>
      json({
        data: {
          registerNotificationDeviceSubscription: {
            __typename: "NotificationDeviceSubscription",
            deviceId: variables.deviceId,
            provider: "expo",
            platform: "ios",
            preferenceRef: "",
            createdAt: "2026-09-07T00:00:00Z",
            updatedAt: "2026-09-07T00:00:00Z",
            lastRegisteredAt: "2026-09-07T00:00:00Z",
          },
        },
      }),
    MobileNotificationInbox: () =>
      json({ data: { notificationInbox: [], unreadPushNotificationCount: 0 } }),
    MobileMarkPushNotificationRead: () =>
      json({ data: { markPushNotificationRead: true } }),
    MobileResourceStatus: () =>
      json({
        data: { services: [], databases: [], keyValues: [], projects: [] },
      }),
  };
}
let inFlight = [];
globalThis.fetch = (input, init = {}) => {
  const url = new URL(input);
  // Expo's own server: the Expo token, and uploads of the phone's token. Its
  // answer comes after the event for the token that was sent.
  if (url.host === "exp.host") {
    const asked = url.pathname.endsWith("/getExpoPushToken");
    if (!asked) native.push("send token");
    const hold = asked ? server.expoToken : undefined;
    return new Promise((resolve) => setImmediate(resolve, hold)).then(() =>
      json({ data: { expoPushToken: "ExponentPushToken[synthetic]" } }),
    );
  }
  const body = url.pathname === "/graphql" ? JSON.parse(init.body) : null;
  // As Hydra does, read a form only from a request that says it carries one.
  const type = new Headers(init.headers).get("content-type");
  return new Promise((resolve, reject) => {
    inFlight.push({
      // A request to any other host has no answer here.
      name:
        url.origin === (body ? "https://api.test" : ISSUER) ||
        url.pathname === "/v1/oauth/revoke"
          ? (body?.operationName ?? url.pathname)
          : url.href,
      variables: body?.variables,
      form: type?.startsWith("application/x-www-form-urlencoded")
        ? new URLSearchParams(init.body)
        : null,
      bearer: init.headers?.Authorization ?? init.headers?.authorization,
      signal: init.signal,
      resolve,
      reject,
    });
    // As fetch does: an aborted request answers nobody.
    init.signal?.addEventListener("abort", () =>
      reject(new DOMException("Aborted", "AbortError")),
    );
  });
};
const settle = () =>
  React.act(async () => {
    for (let i = 0; i < 12; i += 1)
      await new Promise((resolve) => setImmediate(resolve));
  });

/**
 * A closed app is a process that ended, so its timers go with it. Left running,
 * the time limit of a request it still waited for passes 20 seconds later, on a
 * busy machine in the middle of another test, and drops that test's token.
 */
const timers = new Set();
function endTimersWithTheApp() {
  for (const name of ["setTimeout", "setInterval"]) {
    const start = globalThis[name];
    globalThis[name] = (...args) => {
      const timer = start(...args);
      timers.add(timer);
      return timer;
    };
  }
}
endTimersWithTheApp();

/** Starts the app as a new process: only what is stored survives. */
async function launch() {
  const source = path.resolve(__dirname, "../src") + path.sep;
  const routes = path.resolve(__dirname, "../app") + path.sep;
  for (const file of Object.keys(require.cache))
    if (
      file.startsWith(source) ||
      file.startsWith(routes) ||
      file.includes(notificationsBuild)
    )
      delete require.cache[file];
  inFlight = [];
  tokenListeners.clear();
  AppState.currentState = "active";
  const {
    AuthProvider,
    useAuth,
  } = require("../src/features/auth/auth-provider");
  app = {
    useAuth,
    AppLayout: require("../app/(app)/_layout").default,
    InviteScreen: require("../app/invite").default,
    ...require("../src/features/invites/received-invites"),
    ...require("../src/features/capabilities/access-required-screen"),
    ...require("../src/features/workspaces/workspace-provider"),
    useRecovery: require("../src/common/hooks/use-recovery").useRecovery,
    MobileResourceStatusDocument: require("../src/generated-graphql")
      .MobileResourceStatusDocument,
    useQuery: require("@apollo/client/react").useQuery,
    ...require("../src/features/notifications/notifications-provider"),
  };
  const { InviteProvider } = require("../src/features/invites/invite-provider");
  const { apolloClient } = require("../src/common/apollo/apollo-client");
  let root;
  const waves = [];
  const requests = [];
  const screens = [];
  const text = (node) =>
    typeof node === "string"
      ? node
      : node.props?.behind
        ? ""
        : (node.children ?? []).map(text).join(" ");
  const look = () => {
    const now = text(root.container).trim();
    if (screens.at(-1) !== now) screens.push(now);
    return now;
  };
  // Every commit is recorded, not only what is left after a wave.
  const onRender = () => queueMicrotask(look);
  const mount = async () => {
    root = createRoot();
    await React.act(async () =>
      root.render(
        h(
          React.Profiler,
          { id: "app", onRender },
          h(
            ApolloProvider,
            { client: apolloClient },
            h(AuthProvider, null, h(InviteProvider, null, h(Shell))),
          ),
        ),
      ),
    );
    await settle();
  };
  await mount();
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
    /**
     * As Android does after a new font size: the activity ends and another one
     * starts in the same process, which keeps its modules and its timers.
     */
    rebuild: async () => {
      await React.act(async () => root.unmount());
      await mount();
    },
    close: async () => {
      await React.act(async () => root.unmount());
      apolloClient.stop();
      for (const timer of timers) clearTimeout(timer);
      timers.clear();
    },
  };
}

const storedSession = () => JSON.parse(secure.get(SESSION_KEY) ?? "null");
function seed({ workspace = "tea-b", document = storedDiscovery() } = {}) {
  server = newServer();
  connectivity = "online";
  secure.clear();
  refusedKey = undefined;
  preferences.clear();
  native = [];
  push = { info: null, registered: false, permission: "granted" };
  shade = new Map();
  Platform.OS = "ios";
  withNotifications = false;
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

test("an app that Android builds again in its process opens where it was", async () => {
  seed();
  await launched(async (a) => {
    await a.finish();
    a.waves.length = 0;
    a.screens.length = 0;
    await a.rebuild();
    assert.equal(await a.finish(), "status of tea-b loaded");
    // The session is the one the process holds: no token is asked for.
    assert.deepEqual(a.waves, signedIn.slice(2));
    assert.deepEqual(a.screens, [
      OPENING,
      "status of tea-b",
      "status of tea-b loaded",
    ]);
  });
  // The first start was still waiting for its token: that one is taken up.
  seed();
  await launched(async (a) => {
    await a.rebuild();
    assert.equal(await a.finish(), "status of tea-b loaded");
    assert.deepEqual(a.waves, signedIn);
  });
});

test("an app built again still looks for a session it lost, and still ends a refused one", async (t) => {
  t.mock.timers.enable({ apis: ["Date"], now: Date.now() });
  seed();
  server["/token"] = lost;
  await launched(async (a) => {
    await a.finish();
    assert.equal(auth.state.status, "expired");
    server["/token"] = newServer()["/token"];
    await a.rebuild();
    assert.equal(await a.finish(), "status of tea-b loaded");
    // The token runs out, and the server takes no refresh token any more.
    t.mock.timers.setTime(Date.now() + 900_000);
    server["/token"] = () => json({ error: "invalid_grant" }, 400);
    a.requests.length = 0;
    await a.rebuild();
    assert.equal(await a.finish(), "redirect /sign-in");
    assert.ok(!a.requests.some(({ name }) => name.startsWith("Mobile")));
    assert.equal(storedSession(), null);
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

const INSTALLATION_KEY = "bex.notification.installation.v2";
const PENDING_DROP = "bex.notifications.release.v1";
const EARLIER_INSTALLATION_KEY = "bex.notification.installation.v1";
const PHONE = "11111111-1111-4111-8111-111111111111";
const names = (a) => a.requests.map(({ name }) => name);
const ended = (a) =>
  a.requests
    .filter(({ name }) => /revoke/i.test(name))
    .map(({ name, bearer }) => `${name} ${bearer}`);
async function signOut() {
  await React.act(async () => void auth.signOut());
  await settle();
}
async function signInAs(a, subject) {
  server.subject = subject;
  server["/userinfo"] = newServer()["/userinfo"];
  a.waves.length = 0;
  await React.act(async () => void auth.signIn());
  await settle();
  await a.finish();
  assert.equal(auth.state.status, "signedIn");
}

test("sign-out ends the phone's alerts in every workspace before it revokes the token", async () => {
  for (const key of [INSTALLATION_KEY, EARLIER_INSTALLATION_KEY]) {
    seed();
    secure.set(key, PHONE);
    await launched(async (a) => {
      await a.finish();
      a.requests.length = 0;
      await signOut();
      // Sign-in is there before the network answered anything.
      assert.equal(a.screen(), "redirect /sign-in");
      assert.equal(storedSession(), null);
      assert.deepEqual(
        inFlight.map(({ name }) => name),
        ["MobileRevokeNotificationDeviceSession"],
      );
      await a.finish();
      assert.deepEqual(ended(a), [
        "MobileRevokeNotificationDeviceSession Bearer access-2",
        "/v1/oauth/revoke Bearer access-2",
      ]);
      assert.deepEqual(a.requests[0].variables, {
        deviceId: PHONE,
        sessionId: "session-0000000001",
      });
      assert.deepEqual(native, [], "the server's answer is enough");
    });
  }
});

test("the first sign-in after a sign-out asks which account to use, after a restart too", async () => {
  seed({ workspace: null });
  secure.delete(SESSION_KEY);
  const signIn = async (a) => {
    await React.act(async () => void auth.signIn());
    assert.equal(await a.finish(), "status of tea-a loaded");
    return server.screenHint;
  };
  await launched(async (a) => {
    await a.finish();
    assert.equal(await signIn(a), undefined, "a first sign-in");
    await signOut();
    await a.finish();
  });
  await launched(async (a) => {
    await a.finish();
    assert.equal(await signIn(a), "select_account");
    await signOut();
    await a.finish();
    assert.equal(await signIn(a), "select_account");
  });
});

test("a sign-in asks Hydra for what authorize-request.json lists and nothing else", async () => {
  // scripts/auth-oauth21-e2e.sh sends that file's request to a real Hydra.
  seed({ workspace: null });
  secure.delete(SESSION_KEY);
  await launched(async (a) => {
    await a.finish();
    for (const chosen of [{}, authorizeRequest.chooseAccount]) {
      await React.act(async () => void auth.signIn());
      await a.finish();
      const { state, extraParams, ...request } = server.request;
      const { nonce, audience, ...extra } = extraParams;
      assert.ok(state && nonce && audience);
      assert.deepEqual(extra, chosen);
      assert.deepEqual(request, {
        clientId: "bex-mobile",
        redirectUri: "co.bex.mobile:/oauth2redirect",
        responseType: "code",
        scopes: authorizeRequest.scopes,
        usePKCE: true,
        codeChallengeMethod: "S256",
      });
      await signOut();
      await a.finish();
    }
  });
});

test("a phone that cannot keep the choice of account still signs out and in", async () => {
  seed({ workspace: null });
  refusedKey = "bex.mobile.oauth.choose-account.v1";
  await launched(async (a) => {
    await a.finish();
    const failures = [];
    const press = async (action) => {
      await React.act(
        async () => void action().catch((error) => failures.push(error)),
      );
      return a.finish();
    };
    assert.equal(await press(auth.signOut), "redirect /sign-in");
    assert.equal(await press(auth.signIn), "status of tea-a loaded");
    assert.deepEqual(failures, []);
    assert.equal(server.screenHint, undefined);
  });
});

test("sign-out from the workspace error screen ends alerts too", async () => {
  seed();
  secure.set(INSTALLATION_KEY, PHONE);
  server.MobileWorkspaceAccess = () => json({ errors: [{ message: "down" }] });
  await launched(async (a) => {
    await a.finish();
    a.requests.length = 0;
    await a.press("Sign out");
    await a.finish();
    assert.deepEqual(names(a), [
      "MobileRevokeNotificationDeviceSession",
      "/v1/oauth/revoke",
    ]);
    assert.ok(!JSON.stringify(a.requests).includes("no-workspace"));
  });
});

test("signed out without a network, the phone stops receiving and a relaunch does not undo it", async () => {
  for (const os of ["ios", "android"]) {
    seed();
    Platform.OS = os;
    withNotifications = true;
    await launched(async (a) => {
      await a.finish();
      await React.act(async () => void alerts.enable());
      await settle();
      await a.finish();
      assert.equal(alerts.state, "enabled");
      assert.ok(push.registered);
    });
    // Android has to reach Firebase.
    const waits = os === "android";
    await launched(async (a) => {
      await a.finish();
      assert.ok(native.includes("register"), "registers at its start");
      a.requests.length = 0;
      server.MobileRevokeNotificationDeviceSession = lost;
      server["/v1/oauth/revoke"] = lost;
      await network("offline");
      await signOut();
      assert.equal(a.screen(), "redirect /sign-in");
      await a.finish();
      assert.deepEqual(names(a), [
        "MobileRevokeNotificationDeviceSession",
        "/v1/oauth/revoke",
      ]);
      assert.equal(push.registered, waits, os);
    });
    native.length = 0;
    await launched(async (a) => {
      await a.finish();
      assert.ok(!native.includes("register"), os);
      assert.equal(push.registered, waits, os);
      await network("online");
      assert.equal(push.registered, false, os);
      native.length = 0;
      await network("offline");
      await network("online");
      assert.deepEqual(native, [], "once is enough");
    });
    await launched(async (a) => {
      await a.finish();
      assert.deepEqual(native, [], os);
      await signInAs(a, "user");
      assert.equal(alerts.state, "enabled", os);
      assert.ok(push.registered, os);
    });
    native.length = 0;
    await launched((a) => a.finish());
    assert.ok(native.includes("register"), `${os}: on again at a launch`);
  }
});

/** The phone shows an alert of each workspace, one by itself and one by the app. */
const showAlerts = () => {
  shade = new Map([
    ["ntf-a", null],
    ["ntf-b", envelope("ntf-b")],
  ]);
};
const envelope = (notificationId) => ({
  schema: "bex.notification.v1",
  notificationId,
  event: "deploy_failed",
  route: "/services/srv-b",
  subject: "user",
  workspaceId: "tea-b",
  sessionId: "session-0000000001",
});
for (const [when, happens] of Object.entries({
  "a launch": async () => undefined,
  "a workspace switch": async (a) => {
    showAlerts();
    await React.act(async () => void workspace.switchWorkspace("tea-a"));
    await settle();
    assert.equal(await a.finish(), "status of tea-a loaded");
  },
  "an unconfirmed access": async (a) => {
    showAlerts();
    server.MobileWorkspaceAccess = () =>
      json({ errors: [{ message: "down" }] });
    await appState("inactive", "background", "active");
    assert.match(await a.finish(), /Try again/);
  },
}))
  test(`${when} leaves the alerts the phone shows`, async () => {
    for (const os of ["ios", "android"]) {
      seed();
      Platform.OS = os;
      withNotifications = true;
      showAlerts();
      await launched(async (a) => {
        await a.finish();
        await happens(a);
        assert.deepEqual([...shade.keys()], ["ntf-a", "ntf-b"], os);
      });
    }
  });

test("shown alerts go when a session ends, and a sign-in leaves them", async () => {
  // The phone never answers: nothing waits for it.
  const dismissed = new Promise(() => undefined);
  for (const os of ["ios", "android"]) {
    seed();
    Platform.OS = os;
    server.dismissed = dismissed;
    withNotifications = true;
    await launched(async (a) => {
      await a.finish();
      showAlerts();
      await signOut();
      assert.equal(a.screen(), "redirect /sign-in");
      assert.equal(shade.size, 0, os);
      await a.finish();
      showAlerts();
      await signInAs(a, "user");
      assert.equal(shade.size, 2, os);
    });
    seed();
    Platform.OS = os;
    server.dismissed = dismissed;
    server["/token"] = () => json({ error: "invalid_grant" }, 400);
    withNotifications = true;
    showAlerts();
    await launched(async (a) => {
      assert.equal(await a.finish(), "redirect /sign-in");
      assert.equal(shade.size, 0, os);
      server["/token"] = newServer()["/token"];
      await signInAs(a, "user");
    });
  }
});

test("on Android, reading an item in the app removes its alert and no other", async () => {
  seed();
  Platform.OS = "android";
  withNotifications = true;
  server.MobileNotificationInbox = () =>
    json({
      data: {
        notificationInbox: ["ntf-1", "ntf-2", "ntf-3", "ntf-4"].map((id) => ({
          __typename: "PushNotification",
          id,
          event: "deploy_failed",
          title: "Deploy failed",
          body: "web",
          deepLink: "/services/srv-b",
          occurredAt: "2026-12-25T00:00:00Z",
          readAt: null,
        })),
        unreadPushNotificationCount: 4,
      },
    });
  await launched(async (a) => {
    await a.finish();
    shade = new Map([
      ["ntf-1", null],
      ["ntf-2", null],
      // Shown while the app was open, under the id Firebase gave the message.
      ["0:1735~1", envelope("ntf-3")],
      ["0:1735~2", envelope("ntf-4")],
      ["ntf-a", null],
      ["0:1735~3", envelope("ntf-b")],
    ]);
    const read = async (id) => {
      await React.act(
        async () =>
          void alerts.open(alerts.items.find((item) => item.id === id)),
      );
      await settle();
    };
    await read("ntf-1");
    await read("ntf-3");
    assert.deepEqual(
      [...shade.keys()],
      ["ntf-2", "0:1735~2", "ntf-a", "0:1735~3"],
    );
    await React.act(async () => void alerts.markAllRead());
    await settle();
    assert.equal(alerts.unread, 0);
    assert.deepEqual([...shade.keys()], ["ntf-a", "0:1735~3"]);
    await a.finish();
  });
});

test("an answer that is not a revoke drops the phone's token", async () => {
  for (const answer of [
    () => json({ errors: [{ message: "Cannot query field" }] }, 400),
    () => html(502),
    () => json({}, 401),
    () => json({ data: { revokeNotificationDeviceSession: 0 } }),
  ]) {
    seed();
    secure.set(INSTALLATION_KEY, PHONE);
    server.MobileRevokeNotificationDeviceSession = answer;
    await launched(async (a) => {
      await a.finish();
      await signOut();
      await a.finish();
      assert.deepEqual(native, ["upload false", "unregister"]);
      assert.equal(a.count("/v1/oauth/revoke"), 1);
    });
  }
});

test("a session refused at start-up stops alerts on the phone and leaves nothing cached", async () => {
  seed();
  secure.set(INSTALLATION_KEY, PHONE);
  for (const key of [
    "bex.notifications.inbox.v1:session-0000000001:tea-b",
    "agent-repo-frequency:tea-b",
    "bex.theme-mode",
  ])
    preferences.set(key, "{}");
  server["/token"] = () => json({ error: "invalid_grant" }, 400);
  await launched(async (a) => {
    assert.equal(await a.finish(), "redirect /sign-in");
    assert.deepEqual(names(a).sort(), [DISCOVER, "/token"].sort());
    assert.deepEqual(native, ["upload false", "unregister"]);
    assert.deepEqual(
      [...preferences.keys()].sort(),
      // The server was not told, which the next registration has to know.
      ["bex.notifications.unclaimed.v1", "bex.theme-mode"],
    );
  });
});

test("alerts come back with the same account and stay off for another", async () => {
  seed();
  withNotifications = true;
  // The flag of the version before, one for the whole phone, and its id.
  preferences.set("bex.notifications.enabled.v1", "1");
  secure.set(EARLIER_INSTALLATION_KEY, PHONE);
  await launched(async (a) => {
    await a.finish();
    assert.equal(alerts.state, "enabled", "the upgrade keeps them on");
    assert.ok(!preferences.has("bex.notifications.enabled.v1"));
    const [registered, ...more] = a.requests.filter(
      ({ name }) => name === "MobileRegisterNotificationDeviceSubscription",
    );
    assert.deepEqual(more, []);
    assert.notEqual(registered.variables.deviceId, PHONE);
    assert.equal(secure.get(INSTALLATION_KEY), registered.variables.deviceId);
    assert.ok(!secure.has(EARLIER_INSTALLATION_KEY));
    await React.act(async () => void workspace.switchWorkspace("tea-a"));
    await settle();
    await a.finish();
    preferences.set("agent-repo-frequency:tea-a", "{}");
    preferences.set("agent-repo-frequency:tea-b", "{}");
    preferences.set("bex.theme-mode", "dark");

    await signOut();
    await a.finish();
    const left = [...preferences.keys()];
    assert.equal(left.length, 2, left);
    assert.ok(left.includes("bex.theme-mode"));
    assert.match(left.join(), /bex\.notifications\.enabled\.v2:[0-9a-f]{64}/);

    a.requests.length = 0;
    await signInAs(a, "someone-else");
    assert.equal(alerts.state, "disabled");
    assert.equal(a.count("MobileRegisterNotificationDeviceSubscription"), 0);
    await signOut();
    await a.finish();

    await signInAs(a, "user");
    assert.equal(alerts.state, "enabled", "without a tap");
    assert.equal(a.count("MobileRegisterNotificationDeviceSubscription"), 1);
  });
});

test("a sign-in during the cleanup registers after it and keeps its alerts", async () => {
  seed();
  withNotifications = true;
  preferences.set("bex.notifications.enabled.v1", "1");
  await launched(async (a) => {
    await a.finish();
    native.length = 0;
    await signOut();
    const [revoke] = inFlight.splice(0);
    assert.equal(revoke.name, "MobileRevokeNotificationDeviceSession");
    await signInAs(a, "user");
    assert.deepEqual(native, [], "the new session waits its turn");
    await React.act(async () => revoke.reject(new TypeError("lost")));
    await settle();
    await a.finish();
    assert.deepEqual(native, [
      "upload false",
      "unregister",
      "register",
      "upload true",
      "upload false",
    ]);
    assert.equal(alerts.state, "enabled");
  });
});

test("opting in again after a refused start obtains a token and registers", async () => {
  seed();
  secure.set(INSTALLATION_KEY, PHONE);
  withNotifications = true;
  server["/token"] = () => json({ error: "invalid_grant" }, 400);
  await launched(async (a) => {
    await a.finish();
    server["/token"] = newServer()["/token"];
    await signInAs(a, "user");
    assert.equal(alerts.state, "disabled");
    await React.act(async () => void alerts.enable());
    await settle();
    await a.finish();
    assert.equal(alerts.state, "enabled");
    assert.deepEqual(native, [
      "upload false",
      "unregister",
      "register",
      "upload true",
      "upload false",
    ]);
    assert.equal(a.count("MobileRegisterNotificationDeviceSubscription"), 1);
  });
});

const REGISTER = "MobileRegisterNotificationDeviceSubscription";
const receives = () => ({
  now: push.registered,
  // What Expo's own code reads at a launch.
  next: Boolean(push.info && JSON.parse(push.info).isEnabled),
});
const nothing = { now: false, next: false };
/** The app registers at each start by itself, and Expo's code never does. */
const registered = { now: true, next: false };
async function tapEnable(a) {
  await React.act(async () => void alerts.enable());
  await settle();
  await a?.finish();
}
/** Turns alerts on and signs out; the server hears only of the first. */
async function leaveUnheard(a) {
  await a.finish();
  await tapEnable(a);
  assert.equal(alerts.state, "enabled");
  server.MobileRevokeNotificationDeviceSession = lost;
  await signOut();
  await a.finish();
  assert.deepEqual(receives(), nothing);
}

test("alerts that could not be turned on stay off, on the phone and for the account", async () => {
  for (const os of ["ios", "android"])
    for (const refusal of [
      () => json({ errors: [refused("PUSH_DEVICE_SUBJECT_LIMIT")] }),
      () => html(502),
      lost,
    ]) {
      seed();
      Platform.OS = os;
      withNotifications = true;
      const accept = server[REGISTER];
      await launched(async (a) => {
        await leaveUnheard(a);
        await signInAs(a, "someone-else");
        server[REGISTER] = refusal;
        await tapEnable(a);
        assert.equal(alerts.state, "error");
        assert.deepEqual(receives(), nothing, os);
      });
      native.length = 0;
      await launched(async (a) => {
        await a.finish();
        assert.equal(alerts.state, "disabled");
        assert.equal(a.count(REGISTER), 0);
        assert.deepEqual(native, []);

        server[REGISTER] = accept;
        await tapEnable(a);
        assert.equal(alerts.state, "enabled");
        assert.deepEqual(receives(), registered);
      });
    }
});

test("a phone that is registered keeps its alerts through a failed repair", async () => {
  seed();
  withNotifications = true;
  await launched(async (a) => {
    await leaveUnheard(a);
    await signInAs(a, "someone-else");
    await tapEnable(a);
    assert.equal(alerts.state, "enabled");
    const accept = server[REGISTER];
    server[REGISTER] = () => html(502);
    native.length = 0;
    await network("offline");
    await network("online");
    await a.finish();
    assert.equal(alerts.state, "error");
    await React.act(async () => void workspace.switchWorkspace("tea-a"));
    await settle();
    await a.finish();
    assert.equal(alerts.state, "error");
    // Also when the person answers the error with Enable.
    await tapEnable(a);
    assert.equal(alerts.state, "error");
    assert.ok(!native.includes("unregister"));
    assert.deepEqual(receives(), registered);
    server[REGISTER] = accept;
    await tapEnable(a);
    assert.equal(alerts.state, "enabled");
  });
});

test("an account that had alerts on gets none until its registration is accepted", async () => {
  seed();
  withNotifications = true;
  await launched(async (a) => {
    await leaveUnheard(a);
    const accept = server[REGISTER];
    server[REGISTER] = () => html(502);
    a.requests.length = 0;
    await signInAs(a, "user");
    assert.equal(alerts.state, "error");
    assert.deepEqual(receives(), nothing);
    assert.equal(a.count(REGISTER), 1);

    server[REGISTER] = accept;
    await network("offline");
    await network("online");
    await a.finish();
    assert.equal(alerts.state, "enabled", "without a tap");
    assert.deepEqual(receives(), registered);
  });
});

test("a registration that a workspace switch cuts off is undone before the next one", async () => {
  for (const subject of ["user", "someone-else"]) {
    seed();
    withNotifications = true;
    await launched(async (a) => {
      await leaveUnheard(a);
      let answerToken;
      server.expoToken = new Promise((resolve) => (answerToken = resolve));
      await signInAs(a, subject);
      const before = workspace.selected.id;
      if (subject !== "user") await tapEnable(a);
      a.requests.length = 0;
      native.length = 0;
      await React.act(
        async () =>
          void workspace.switchWorkspace(
            before === "tea-a" ? "tea-b" : "tea-a",
          ),
      );
      await settle();
      await a.finish();
      assert.equal(a.count(REGISTER), 0);
      answerToken();
      await settle();
      await a.finish();
      const read = ["upload true", "upload false"];
      const undone = [...read, "upload false", "unregister"];
      if (subject === "user") {
        // On for this account: the next workspace registers.
        assert.deepEqual(native, [...undone, "register", ...read]);
        assert.equal(alerts.state, "enabled");
        assert.equal(a.count(REGISTER), 1);
      } else {
        assert.deepEqual(native, undone);
        assert.equal(alerts.state, "disabled");
        assert.equal(a.count(REGISTER), 0);
      }
    });
  }
});

test("an app closed while it registers stops the phone at its next start", async (t) => {
  mockClock(t);
  seed();
  withNotifications = true;
  await launched(async (a) => {
    await leaveUnheard(a);
    await signInAs(a, "someone-else");
    await tapEnable();
    await a.answer();
    assert.deepEqual(
      inFlight.map(({ name }) => name),
      [REGISTER],
    );
    assert.deepEqual(receives(), registered);
  });
  native.length = 0;
  await pass(t, LIMIT);
  assert.deepEqual(native, [], "a closed app does nothing");
  await launched(async (a) => {
    await a.finish();
    assert.deepEqual(native, DROP);
    assert.deepEqual(receives(), nothing);
    assert.equal(alerts.state, "disabled");
  });
});

/** A phone that registered once, whose app holds no session at its start. */
function leftRegistered({ os = "ios", stored } = {}) {
  // As after a reinstall on iOS: the keychain stays, and nothing else does.
  seed({ workspace: null });
  Platform.OS = os;
  withNotifications = true;
  secure.set(INSTALLATION_KEY, PHONE);
  push.registered = true;
  if (stored === undefined) secure.delete(SESSION_KEY);
  else secure.set(SESSION_KEY, stored);
}
const DROP = ["upload false", "unregister"];
const tokenReplaced = async (a) => {
  await React.act(async () => {
    for (const listener of [...tokenListeners])
      listener({ devicePushToken: "another-token" });
  });
  await settle();
  await a.finish();
};

test("only the app registers the phone: a start whose session is refused leaves that alone", async () => {
  for (const os of ["ios", "android"]) {
    seed();
    Platform.OS = os;
    withNotifications = true;
    await launched(async (a) => {
      await a.finish();
      await tapEnable(a);
      assert.equal(alerts.state, "enabled");
      assert.deepEqual(receives(), registered, os);
    });
    native.length = 0;
    await launched(async (a) => {
      await a.finish();
      assert.equal(a.count(REGISTER), 1, "a start");
      await React.act(async () => void workspace.switchWorkspace("tea-a"));
      await settle();
      await a.finish();
      assert.equal(a.count(REGISTER), 2, "a workspace switch");
      await tokenReplaced(a);
      assert.equal(a.count(REGISTER), 3, "another token");
      assert.equal(alerts.state, "enabled");
      assert.deepEqual(receives(), registered, os);
      assert.ok(!native.includes("unregister"), os);
      assert.ok(!native.includes("send token"), os);
    });
    native.length = 0;
    server["/token"] = () => json({ error: "invalid_grant" }, 400);
    await launched(async (a) => {
      assert.equal(await a.finish(), "redirect /sign-in");
      assert.deepEqual(native, DROP, os);
      assert.deepEqual(receives(), nothing);
    });
  }
});

test("a phone that keeps Expo's own registration on is registered all the same", async () => {
  seed();
  withNotifications = true;
  server.setting = (info) => {
    if (!info || !JSON.parse(info).isEnabled) throw new Error("keychain");
  };
  await launched(async (a) => {
    await a.finish();
    await tapEnable(a);
    assert.equal(alerts.state, "enabled");
    assert.deepEqual(receives(), { now: true, next: true });

    // A read turns it off as soon as it can, also one that fails.
    server.setting = undefined;
    server.expoToken = Promise.reject(new TypeError("lost"));
    server.expoToken.catch(() => undefined);
    await network("offline");
    await network("online");
    await a.finish();
    assert.equal(alerts.state, "error");
    assert.deepEqual(receives(), registered);
  });
});

test("a pending drop is tried at a start without a network and at each return to the app", async () => {
  // Pending beside a session: the app was closed during a registration.
  seed();
  secure.set(INSTALLATION_KEY, PHONE);
  preferences.set(PENDING_DROP, "1");
  push.registered = true;
  connectivity = "offline";
  for (const name of [DISCOVER, "/token"]) server[name] = lost;
  await launched(async (a) => {
    await a.finish();
    assert.equal(auth.state.status, "expired");
    assert.deepEqual(native, DROP);
    assert.ok(!preferences.has(PENDING_DROP));
    await appState("inactive", "background", "active");
    assert.deepEqual(native, DROP, "once is enough");
  });

  for (const os of ["ios", "android"]) {
    leftRegistered({ os });
    server.unregister = lost;
    await launched(async (a) => {
      await a.finish();
      assert.equal(preferences.get(PENDING_DROP), "1");
      server.unregister = undefined;
      native.length = 0;
      await appState("inactive", "background", "active");
      assert.deepEqual(native, DROP, os);
      assert.equal(push.registered, false);
      assert.ok(!preferences.has(PENDING_DROP));
    });
  }
});

test("a start that finds no session stops the phone, whatever became of the session", async () => {
  for (const [os, state] of [
    ["ios", "online"],
    ["ios", "offline"],
    ["android", "online"],
    ["android", "offline"],
  ])
    for (const [stored, pending] of [
      [undefined, false],
      [undefined, true],
      ["{}", false],
    ]) {
      const when = `${os} ${state} ${stored} ${pending}`;
      leftRegistered({ os, stored });
      if (pending) preferences.set(PENDING_DROP, "1");
      connectivity = state;
      await launched(async (a) => {
        assert.equal(await a.finish(), "redirect /sign-in");
        if (os === "android" && state === "offline") {
          // Firebase has to be reached.
          assert.equal(push.registered, true);
          native.length = 0;
          await network("online");
        }
        assert.deepEqual(native, DROP, when);
        assert.deepEqual(receives(), nothing);
      });
      native.length = 0;
      await launched(async (a) => {
        await a.finish();
        await appState("inactive", "background", "active");
        assert.deepEqual(native, [], when);
      });
    }
});

test("a session the phone could not read stops the phone when it is looked for again", async () => {
  for (const again of ["in the app", "at the next start"]) {
    leftRegistered({ stored: "{" });
    await launched(async (a) => {
      await a.finish();
      assert.equal(auth.state.status, "expired");
      if (again === "in the app")
        await React.act(async () => void auth.retryRestore());
      await a.finish();
    });
    await launched((a) => a.finish());
    assert.equal(auth.state.status, "signedOut");
    assert.deepEqual(native, DROP, again);
    assert.deepEqual(receives(), nothing);
  }
});

test("a phone that never registered hears nothing of push at a signed-out start", async () => {
  for (const state of ["online", "offline"]) {
    leftRegistered();
    secure.delete(INSTALLATION_KEY);
    connectivity = state;
    await launched(async (a) => {
      await a.finish();
      await appState("inactive", "background", "active");
      assert.deepEqual(native, [], state);
    });
  }
});

test("an Enable right after a start without a session is not undone by it", async () => {
  leftRegistered();
  let answer;
  server.unregister = () => new Promise((resolve) => (answer = resolve));
  await launched(async (a) => {
    await a.finish();
    await signInAs(a, "user");
    await tapEnable(a);
    assert.equal(a.count(REGISTER), 0, "it waits for the drop");
    answer();
    await settle();
    await a.finish();
    assert.equal(alerts.state, "enabled");
    assert.equal(a.count(REGISTER), 1);
    assert.deepEqual(receives(), registered);
  });
});

const LIST = "MobileNotificationDeviceSubscriptions";
const UNREGISTER = "MobileUnregisterNotificationDeviceSubscription";
/** Answers until the app asks `name`, which then waits for an answer. */
async function until(a, name) {
  while (!inFlight.some((request) => request.name === name)) {
    assert.ok(inFlight.length > 0, `no ${name}`);
    await a.answer();
  }
}
/** The workspaces where bex-api has this phone registered. */
function registrations() {
  const active = new Set();
  const accept = server[REGISTER];
  server[REGISTER] = (request) => {
    // A token has one active registration.
    active.clear();
    active.add(request.variables.ownerId);
    return accept(request);
  };
  server[UNREGISTER] = ({ variables: { ownerId } }) => {
    const held = ownerId ?? [...active][0];
    return json({
      data: { unregisterNotificationDeviceSubscription: active.delete(held) },
    });
  };
  return active;
}
async function tapDisable() {
  await React.act(async () => void alerts.disable());
  await settle();
}

test("alerts are not said to be on before this workspace has registered, and Disable ends them wherever they are", async () => {
  for (const [when, happens] of Object.entries({
    "a workspace switch": () =>
      React.act(async () => void workspace.switchWorkspace("tea-a")),
    "a reconnect": async () => {
      await network("offline");
      await network("online");
    },
  })) {
    seed();
    withNotifications = true;
    await launched(async (a) => {
      const active = registrations();
      await a.finish();
      await tapEnable(a);
      assert.equal(alerts.state, "enabled");
      assert.deepEqual([...active], ["tea-b"]);

      await happens();
      await settle();
      await until(a, LIST);
      assert.equal(alerts.state, "checking", when);

      a.requests.length = 0;
      await tapDisable();
      await a.finish();
      assert.deepEqual([...active], [], when);
      assert.equal(alerts.state, "disabled", when);
      assert.equal(a.count(REGISTER), 0);
    });
    await launched(async (a) => {
      await a.finish();
      assert.equal(alerts.state, "disabled", when);
      assert.equal(a.count(REGISTER), 0);
    });
  }
});

test("a Disable that a lost connection meets half-way holds if bex-api took it", async () => {
  for (const taken of [true, false]) {
    seed();
    withNotifications = true;
    await launched(async (a) => {
      const active = registrations();
      await a.finish();
      await tapEnable(a);
      a.requests.length = 0;
      await tapDisable();
      const [unregister] = inFlight.splice(0);
      assert.equal(unregister.name, UNREGISTER);
      await network("offline");
      await network("online");
      await a.finish();
      assert.equal(alerts.state, "checking", "the reconnect waits for it");
      await React.act(async () =>
        taken
          ? unregister.resolve(server[UNREGISTER](unregister))
          : unregister.reject(new TypeError("lost")),
      );
      await settle();
      await a.finish();
      assert.deepEqual([...active], taken ? [] : ["tea-b"]);
      assert.equal(alerts.state, taken ? "disabled" : "enabled");
      assert.equal(a.count(REGISTER), taken ? 0 : 1);
    });
  }
});

test("a registration from before a reconnect that fails late changes nothing", async () => {
  seed();
  withNotifications = true;
  await launched(async (a) => {
    await a.finish();
    await tapEnable(a);
    await network("offline");
    await network("online");
    await until(a, REGISTER);
    const [late] = inFlight.splice(0);
    assert.equal(late.name, REGISTER);
    server[LIST] = () => json({ errors: [{ message: "down" }] });
    await network("offline");
    await network("online");
    await a.finish();
    assert.equal(alerts.state, "error");
    await React.act(async () => late.reject(new TypeError("lost")));
    await settle();
    assert.equal(alerts.state, "error");
  });
});

/**
 * Taps Enable, for which the system pauses the app: to show its dialog, and on
 * Android 13 also when `before` is granted.
 */
async function pausedByEnable(a, before) {
  let end;
  let requests = 0;
  server.permissionRequest = () => {
    requests += 1;
    return new Promise((resolve) => (end = resolve));
  };
  push.permission = before;
  await tapEnable(a);
  await appState(Platform.OS === "android" ? "background" : "inactive");
  return {
    answer: async (permission) => {
      push.permission = permission;
      await React.act(async () => end());
      await settle();
    },
    back: async () => {
      await appState("active");
      await a.finish();
      assert.equal(requests, 1, "asked once");
    },
  };
}

test("the first Enable turns alerts on, though the system pauses the app for it", async () => {
  for (const [os, before, answered] of [
    ["ios", "undetermined", "paused"],
    ["ios", "undetermined", "offline"],
    ["ios", "undetermined", "back"],
    // React Native on Android gives the answer after the return, and
    // expo-notifications says denied before anybody was asked.
    ["android", "denied", "back"],
    ["android", "granted", "back"],
  ]) {
    const when = `${os} ${before} ${answered}`;
    seed();
    Platform.OS = os;
    withNotifications = true;
    await launched(async (a) => {
      await a.finish();
      const { answer, back } = await pausedByEnable(a, before);
      if (answered === "offline") await network("offline");
      if (answered !== "back") await answer("granted");
      await back();
      if (answered === "offline") {
        assert.equal(a.count(REGISTER), 0);
        await network("online");
        await a.finish();
      }
      if (answered === "back") {
        assert.equal(alerts.state, "enabling", when);
        // Left once more before the answer.
        await appState("background", "active");
        await a.finish();
        await answer("granted");
        await a.finish();
      }
      assert.equal(alerts.state, "enabled", when);
      assert.equal(a.count(REGISTER), 1, when);
      assert.deepEqual(receives(), registered);
    });
    await launched(async (a) => {
      await a.finish();
      assert.equal(alerts.state, "enabled", when);
    });
  }
});

test("an Enable that the person or bex-api refused after the pause is over", async () => {
  for (const [os, before] of [
    ["ios", "undetermined"],
    ["android", "denied"],
  ])
    for (const [permission, state] of [
      ["denied", "denied"],
      ["granted", "error"],
    ]) {
      seed();
      Platform.OS = os;
      withNotifications = true;
      const accept = server[REGISTER];
      server[REGISTER] = () => html(502);
      await launched(async (a) => {
        await a.finish();
        const { answer, back } = await pausedByEnable(a, before);
        await answer(permission);
        await back();
        assert.equal(alerts.state, state, os);
        assert.deepEqual(receives(), nothing);

        // Allowed in the system's settings, and back in the app.
        server[REGISTER] = accept;
        push.permission = "granted";
        a.requests.length = 0;
        await appState("inactive", "background", "active");
        await a.finish();
        assert.equal(alerts.state, "disabled", os);
        assert.equal(a.count(REGISTER), 0);
      });
    }
});

test("an Enable the app is paused for ends with its workspace and its session", async () => {
  const switchTo = async (a, id) => {
    await React.act(async () => void workspace.switchWorkspace(id));
    await settle();
    await a.finish();
  };
  for (const [how, leave] of Object.entries({
    "a switch": (a) => switchTo(a, "tea-a"),
    "a switch and back": async (a) => {
      await switchTo(a, "tea-a");
      await switchTo(a, "tea-b");
    },
    "a sign-out": async (a) => {
      await signOut();
      await a.finish();
    },
  }))
    for (const answeredFirst of [true, false]) {
      seed();
      withNotifications = true;
      await launched(async (a) => {
        await a.finish();
        const { answer, back } = await pausedByEnable(a, "undetermined");
        if (answeredFirst) await answer("granted");
        await leave(a);
        if (!answeredFirst) await answer("granted");
        await back();
        if (how === "a sign-out") await signInAs(a, "user");
        const there = how === "a switch and back" ? "tea-b" : "tea-a";
        assert.equal(workspace.selected.id, there);
        assert.equal(alerts.state, "disabled", how);
        assert.equal(a.count(REGISTER), 0, how);
        assert.deepEqual(receives(), nothing);
      });
    }
});

test("one registration reads one token, which the phone reports as a new one", async () => {
  seed();
  withNotifications = true;
  await launched(async (a) => {
    await a.finish();
    await tapEnable(a);
  });
  await launched(async (a) => {
    await a.finish();
    a.requests.length = 0;
    await network("offline");
    await network("online");
    await a.finish();
    assert.equal(a.count(REGISTER), 1);
    // The system replaces the token while the app runs.
    await tokenReplaced(a);
    assert.equal(a.count(REGISTER), 2);
  });
});

test("signing out during a refresh revokes the new token and keeps none", async () => {
  const confirmed = newServer()["/userinfo"];
  for (const [point, userInfo] of [
    ["/token", confirmed],
    ["/userinfo", confirmed],
    // Unconfirmed, the token never leaves the transport by itself.
    ["/token", lost],
    ["/userinfo", lost],
  ]) {
    seed();
    await launched(async (a) => {
      await a.finish();
      a.requests.length = 0;
      server["/userinfo"] = userInfo;
      await React.act(async () => void auth.retryRestore());
      await settle();
      if (point === "/userinfo") await a.answer();
      assert.ok(inFlight.some(({ name }) => name === point));
      await signOut();
      await a.finish();
      const revoked = ended(a).map((line) => line.split(" ").at(-1));
      assert.ok(revoked.includes("access-3"), `${point}: ${revoked}`);
      assert.equal(a.screen(), "redirect /sign-in");
      assert.equal(storedSession(), null);
      // Nothing held: the next refresh starts from the new session's token.
      a.requests.length = 0;
      await signInAs(a, "user");
      await React.act(async () => void auth.retryRestore());
      await settle();
      await a.finish();
      const rotated = a.requests.filter(({ name }) => name === "/token").at(-1);
      assert.equal(rotated.form.get("refresh_token"), "refresh-4");
    });
  }
});

/** Every request that ends a grant, with what it sent. */
const revocations = (a) =>
  a.requests
    .filter(({ name }) => name.endsWith("/revoke"))
    .map(({ name, bearer, form }) => `${name} ${form ?? bearer}`);
const atBexApi = (token) => `/v1/oauth/revoke Bearer ${token}`;
const atIssuer = (token, path = "/revoke") =>
  `${path} token=${token}&token_type_hint=refresh_token&client_id=bex-mobile`;
const status = (code) => () => new Response(null, { status: code });

test("a sign-out ends the grant, whether or not bex-api takes the access token", async (t) => {
  t.mock.timers.enable({ apis: ["Date"], now: Date.now() });
  for (const [answer, expected] of [
    [204, [atBexApi("access-2")]],
    [401, [atBexApi("access-2"), atIssuer("refresh-2")]],
    [403, [atBexApi("access-2"), atIssuer("refresh-2")]],
    [503, [atBexApi("access-2"), atIssuer("refresh-2")]],
    // The access token ended 15 minutes after the screen that polls nothing.
    ["expired", [atIssuer("refresh-2")]],
  ]) {
    seed();
    server.MobileWorkspaceAccess = () =>
      json({ errors: [{ message: "down" }] });
    if (answer !== "expired") server["/v1/oauth/revoke"] = status(answer);
    await launched(async (a) => {
      await a.finish();
      if (answer === "expired") t.mock.timers.setTime(Date.now() + 900_000);
      await a.press("Sign out");
      assert.equal(await a.finish(), "redirect /sign-in");
      assert.deepEqual(revocations(a), expected, `${answer}`);
      assert.ok(!auth.state.unrevoked, `${answer}`);
    });
  }
});

test("a sign-in over a session whose tokens expired ends that one's grant", async (t) => {
  t.mock.timers.enable({ apis: ["Date"], now: Date.now() });
  for (const [point, expected] of [
    ["/token", [atIssuer("refresh-1")]],
    // Its rotation was answered, and UserInfo never confirmed it.
    ["/userinfo", [atIssuer("refresh-1"), atIssuer("refresh-2")]],
  ]) {
    seed({ workspace: null });
    server[point] = lost;
    await launched(async (a) => {
      await a.finish();
      assert.equal(auth.state.status, "expired");
      server[point] = newServer()[point];
      t.mock.timers.setTime(Date.now() + 900_000);
      await signInAs(a, "user");
      assert.deepEqual(revocations(a).sort(), expected, point);
    });
  }
});

test("a token answered after the sign-out ends with its refresh token too", async () => {
  seed();
  server["/v1/oauth/revoke"] = status(401);
  await launched(async (a) => {
    await a.finish();
    await React.act(async () => void auth.retryRestore());
    await settle();
    const [rotation] = inFlight.splice(0);
    await signOut();
    await a.finish();
    a.requests.length = 0;
    await React.act(async () => rotation.resolve(server["/token"]()));
    await settle();
    await a.finish();
    assert.deepEqual(revocations(a), [
      atBexApi("access-3"),
      atIssuer("refresh-3"),
    ]);
  });
});

test("the revocation endpoint is the issuer's: another origin is refused, none is the usual path", async () => {
  // Stored by an earlier version, and an issuer that does not name it.
  seed({ document: storedDiscovery({ revocationEndpoint: undefined }) });
  server[DISCOVER] = () => json(discovery({ revocation_endpoint: undefined }));
  server["/v1/oauth/revoke"] = status(401);
  await launched(async (a) => {
    assert.equal(await a.finish(), "status of tea-b loaded");
    assert.deepEqual(a.waves, signedIn);
    await signOut();
    await a.finish();
    assert.deepEqual(revocations(a), [
      atBexApi("access-2"),
      atIssuer("refresh-2", "/oauth2/revoke"),
    ]);
  });
  const elsewhere = "https://evil.test/revoke";
  seed({ document: storedDiscovery({ revocationEndpoint: elsewhere }) });
  server[DISCOVER] = () => json(discovery({ revocation_endpoint: elsewhere }));
  await launched(async (a) => {
    await a.finish();
    assert.equal(auth.state.status, "expired");
    assert.equal(a.count("/token"), 0, "neither document is used");
    const refused = auth.signIn().catch((error) => error.code);
    await settle();
    await a.finish();
    assert.equal(await refused, "discovery");
    server["/v1/oauth/revoke"] = status(401);
    await signOut();
    await a.finish();
    assert.deepEqual(revocations(a), [
      atBexApi("access-1"),
      atIssuer("refresh-1", "/oauth2/revoke"),
    ]);
  });
});

test("a sign-out the server missed is sent again online, and the sign-in screen says so until then", async (t) => {
  t.after(resetRoute);
  const { signInTitle, signInBody, signInAction, signOutUnconfirmed } =
    translations.auth;
  const plain = `${signInTitle} ${signInBody} ${signInAction}`;
  const noticed = `${signInTitle} ${signInBody} ${signOutUnconfirmed} ${signInAction}`;
  for (const answer of [lost, status(503)]) {
    seed();
    await launched(async (a) => {
      await a.finish();
      Screen = require("../app/sign-in").default;
      await network("offline");
      server["/v1/oauth/revoke"] = answer;
      server["/revoke"] = answer;
      await signOut();
      assert.equal(a.screen(), plain, "nothing waits for the network");
      const kept = [...secure.values(), ...preferences.values()].join();
      assert.ok(!/access-|refresh-/.test(kept), kept);
      assert.equal(await a.finish(), noticed);

      // Online, and the issuer still does not answer.
      a.requests.length = 0;
      await network("online");
      assert.equal(await a.finish(), noticed);
      await network("offline");
      server["/revoke"] = newServer()["/revoke"];
      await network("online");
      assert.equal(await a.finish(), plain);
      const again = atIssuer("refresh-2");
      assert.deepEqual(revocations(a), [again, again]);
      await network("offline");
      await network("online");
      assert.deepEqual(inFlight, [], "once is enough");
    });
    resetRoute();
  }
});

test("a revocation the issuer refuses is not sent again, and counts as missed", async () => {
  seed();
  server["/v1/oauth/revoke"] = status(401);
  server["/revoke"] = status(400);
  await launched(async (a) => {
    await a.finish();
    await signOut();
    await a.finish();
    assert.equal(auth.state.unrevoked, true);
    await network("offline");
    await network("online");
    assert.deepEqual(inFlight, []);
    assert.equal(auth.state.unrevoked, true);
    await a.rebuild();
    assert.equal(auth.state.unrevoked, true, "a new activity knows it too");
  });
});

test("a revocation nobody answers gives up after 8 s, and says so", async (t) => {
  mockClock(t);
  seed();
  await launched(async (a) => {
    await a.finish();
    await signOut();
    silence();
    await pass(t, 7_999);
    assert.ok(!auth.state.unrevoked);
    await pass(t, 1);
    assert.equal(auth.state.status, "signedOut");
    assert.equal(auth.state.unrevoked, true);
  });
});

test("a 401 and a lost refresh keep the session, which opens again online", async () => {
  const unauthorized = () =>
    json({ errors: [{ message: "unauthorized" }] }, 401);
  seed();
  await launched(async (a) => {
    await a.finish();
    server.MobileWorkspaceAccess = unauthorized;
    server["/token"] = lost;
    server[DISCOVER] = lost;
    await appState("background", "active");
    await a.finish();
    assert.equal(auth.state.status, "expired");
    assert.equal(storedSession().refreshToken, "refresh-2");
    assert.equal(a.count("/v1/oauth/revoke"), 0);
    await network("offline");
    Object.assign(server, newServer());
    await network("online");
    assert.equal(await a.finish(), "status of tea-b loaded");
  });
  seed();
  await launched(async (a) => {
    await a.finish();
    server.MobileWorkspaceAccess = unauthorized;
    server["/token"] = () => json({ error: "invalid_grant" }, 400);
    await appState("background", "active");
    await a.finish();
    assert.equal(auth.state.status, "signedOut");
    assert.equal(storedSession(), null);
  });
});

const repoUses = () =>
  [...preferences.keys()]
    .filter((key) => key.startsWith("agent-repo-frequency:"))
    .sort();
const repoFrequency = () =>
  require("../src/features/agent-sessions/composer/repo-frequency");
const usesOf = (workspaceId, sessionId = "session-0000000001") =>
  `agent-repo-frequency:${sessionId}:${workspaceId}`;

test("no repository use outlives a sign-out, wherever its recording was", async (t) => {
  const storage = adapters["@react-native-async-storage/async-storage"];
  const start = async (a) => {
    await a.finish();
    await repoFrequency().recordRepoUse(usesOf("tea-b"), "org/one");
    assert.deepEqual(repoUses(), [usesOf("tea-b")]);
  };
  seed();
  await launched(async (a) => {
    await start(a);
    await React.act(async () => {
      const recording = repoFrequency().recordRepoUse(
        usesOf("tea-b"),
        "org/two",
      );
      void auth.signOut();
      await recording;
    });
    await settle();
    await a.finish();
    assert.deepEqual([...preferences.keys()], []);
    await repoFrequency().recordRepoUse(usesOf("tea-b"), "org/late");
    assert.deepEqual(repoUses(), [], "recorded after the sign-out");
  });
  seed();
  await launched(async (a) => {
    await start(a);
    const write = storage.setItem;
    let land;
    const slow = t.mock.method(storage, "setItem", async (key, value) => {
      await new Promise((resolve) => (land = resolve));
      return write(key, value);
    });
    const recording = repoFrequency().recordRepoUse(usesOf("tea-a"), "org/two");
    await settle();
    assert.ok(land, "the write is running");
    slow.mock.restore();
    await signOut();
    land();
    await recording;
    await settle();
    await a.finish();
    assert.equal(auth.state.status, "signedOut");
    assert.deepEqual([...preferences.keys()], []);
  });
});

test("repository uses last through a workspace switch, and go with the membership or the permission", async () => {
  const mayCreate = (outcome) => {
    const { viewerCapabilities } = access();
    const [view] = viewerCapabilities.grants;
    return {
      viewerCapabilities: {
        ...viewerCapabilities,
        grants: [view, { ...view, action: "can_create", outcome }],
      },
    };
  };
  const answers = (outcome, ...ids) => {
    server.MobileViewerCapabilities = () => json({ data: mayCreate(outcome) });
    server.MobileWorkspaceAccess = () =>
      json({ data: { ...workspaces(...ids), ...mayCreate(outcome) } });
  };
  const both = [usesOf("tea-a"), usesOf("tea-b")];
  const start = async (a) => {
    answers("allowed", "tea-a", "tea-b");
    await a.finish();
    for (const key of both) await repoFrequency().recordRepoUse(key, "org/one");
    assert.deepEqual(repoUses(), both);
  };
  const comeBack = async (a) => {
    await appState("background", "active");
    await a.finish();
  };
  seed();
  // From the version before, from a session that ended without a cleanup, and
  // from this one before the app was closed.
  preferences.set("agent-repo-frequency:tea-b", "{}");
  preferences.set(usesOf("tea-b", "session-of-another"), "{}");
  preferences.set(usesOf("tea-b"), "{}");
  await launched(async (a) => {
    await a.finish();
    assert.deepEqual(repoUses(), [usesOf("tea-b")]);
    await start(a);
    for (const id of ["tea-a", "tea-b"]) {
      await React.act(async () => void workspace.switchWorkspace(id));
      await settle();
      assert.equal(await a.finish(), `status of ${id} loaded`);
      assert.deepEqual(repoUses(), both);
    }
    // A check that gets no answer is not a denial.
    answers("unavailable", "tea-a", "tea-b");
    await comeBack(a);
    server.MobileWorkspaceAccess = () =>
      json({ errors: [{ message: "down" }] });
    await comeBack(a);
    assert.deepEqual(repoUses(), both);

    answers("denied", "tea-a", "tea-b");
    await comeBack(a);
    assert.deepEqual(repoUses(), [usesOf("tea-a")]);
    await repoFrequency().recordRepoUse(usesOf("tea-b"), "org/late");
    assert.deepEqual(repoUses(), [usesOf("tea-a")]);
  });
  seed();
  await launched(async (a) => {
    await start(a);
    answers("allowed", "tea-b");
    await comeBack(a);
    assert.deepEqual(repoUses(), [usesOf("tea-b")]);
    await repoFrequency().recordRepoUse(usesOf("tea-a"), "org/late");
    assert.deepEqual(repoUses(), [usesOf("tea-b")]);
  });
});

test("one callback seen by two observers redeems its code once, whatever else it carries", async () => {
  for (const second of [
    (callback) => `${callback}&scope=openid`,
    (callback) => {
      const [address, query] = callback.split("?");
      return `${address}?iss=x&${query.split("&").reverse().join("&")}`;
    },
  ]) {
    seed({ workspace: null });
    secure.delete(SESSION_KEY);
    await launched(async (a) => {
      const failures = [];
      const observe = (callback) =>
        React.act(async () => {
          void auth
            .completeSignIn(callback)
            .catch((error) => failures.push(error.code));
        });
      await React.act(async () => void auth.signIn());
      await settle();
      await a.answer();
      // The exchange is in progress. Neither of these is that callback.
      await observe("co.bex.mobile:/oauth2redirect?code=c&state=other");
      await observe(server.callback.replace("co.bex.mobile:/", "bex://"));
      await observe(second(server.callback));
      await settle();
      assert.deepEqual(failures.sort(), ["invalid_redirect", "replay"]);
      assert.equal(await a.finish(), "status of tea-a loaded");
      await observe(second(server.callback));
      await settle();
      assert.equal(a.count("/token"), 1);
      assert.equal(failures.length, 2);
    });
  }
});

function resetRoute() {
  Screen = undefined;
  linkingURL = null;
  inviteOpen = false;
  delete router.replace;
  delete router.canGoBack;
  delete router.back;
}

test("Deny returns to the plain sign-in screen, and every other refusal still says that sign-in failed", async (t) => {
  t.after(resetRoute);
  const refusal = (error, description) =>
    `${new URLSearchParams({ error, error_description: description })}`;
  const deny = refusal("access_denied", "The user denied the request");
  const { signInTitle, signInBody, signInError, signInAction, retry } =
    translations.auth;
  const plain = `${signInTitle} ${signInBody} ${signInAction}`;
  const failed = `${signInTitle} ${signInError} ${signInAction}`;
  const cases = [
    [deny, plain],
    [
      refusal(
        "access_denied",
        "Verify your email address before signing in to other apps",
      ),
      failed,
    ],
    ["error=access_denied", failed],
    [refusal("server_error", "The user denied the request"), failed],
  ];

  // The sheet hands the answer to the screen that asked.
  seed({ workspace: null });
  secure.delete(SESSION_KEY);
  await launched(async (a) => {
    Screen = require("../app/sign-in").default;
    await React.act(async () => auth.retryRestore());
    for (const [answer, screen] of cases) {
      server.refusal = answer;
      await a.press(signInAction);
      assert.equal(await a.finish(), screen, answer);
      assert.equal(secure.size, 1, "only the discovery document is kept");
    }
    // The same Deny with the state of another sign-in is not this person's.
    server.prompt = () =>
      void (server.callback = server.callback.replace(/state=.*/, "state=x"));
    server.refusal = deny;
    await a.press(signInAction);
    assert.equal(await a.finish(), failed);
    assert.equal(a.count("/token"), 0);
  });

  // On Android the address also opens the callback's own screen, before or
  // after the sheet's answer, or in a new process.
  const routes = [];
  router.replace = (to) => routes.push(to);
  router.back = () => routes.push("back");
  for (const [answer, screen] of cases)
    for (const order of ["sheet first", "link first", "new process"]) {
      const name = `${answer}, ${order}`;
      Screen = undefined;
      seed({ workspace: null });
      secure.delete(SESSION_KEY);
      server.refusal = answer;
      router.canGoBack = () => order !== "new process";
      let asked;
      const ask = async (a) => {
        await React.act(async () => {
          asked = auth.signIn().catch((error) => error.code);
        });
        await a.finish();
      };
      const open = async (a) => {
        linkingURL = server.callback;
        Screen = require("../app/oauth2redirect").default;
        await React.act(async () => auth.retryRestore());
        await a.finish();
      };
      let closeSheet = () => undefined;
      if (order !== "sheet first")
        server.prompt = () => new Promise((resolve) => (closeSheet = resolve));
      if (order === "new process") await launched(ask);
      await launched(async (a) => {
        if (order !== "new process") await ask(a);
        await open(a);
        closeSheet();
        await settle();
        const denied = screen === plain;
        if (order !== "new process")
          assert.equal((await asked) === "cancelled", denied, name);
        assert.equal(a.screen().includes(signInError), !denied, name);
        assert.deepEqual(
          routes.splice(0),
          !denied ? [] : order === "new process" ? ["/sign-in"] : ["back"],
          name,
        );
        if (!denied) assert.ok(a.screen().endsWith(retry), name);
        assert.equal(a.count("/token"), 0);
      });
    }
});

/**
 * Draws these routes as the root stack does: the last one is in front, the ones
 * behind it stay mounted, and the router moves between them.
 */
function openPages(...names) {
  const screens = {
    "/(app)": () => app.AppLayout,
    "/sign-in": () => require("../app/sign-in").default,
    "/invite": () => app.InviteScreen,
    "/oauth2redirect": () => require("../app/oauth2redirect").default,
  };
  let pages = [];
  let draw = () => undefined;
  const open = (name) => {
    pages = [...pages, { name, key: `${name} ${++uuids}` }];
    draw();
  };
  names.forEach(open);
  router.canGoBack = () => pages.length > 1;
  router.back = () => {
    assert.ok(pages.length > 1, "nothing to go back to");
    pages = pages.slice(0, -1);
    draw();
  };
  router.replace = (name) => {
    pages = pages.slice(0, -1);
    open(name);
  };
  Screen = () => {
    [, draw] = React.useReducer((count) => count + 1, 0);
    return pages.map(({ name, key }, i) => {
      const behind = i < pages.length - 1;
      return h(
        InFront.Provider,
        { key, value: !behind },
        h("Page", { behind }, h(screens[name]())),
      );
    });
  };
  return { open, names: () => pages.map(({ name }) => name) };
}

test("on Android, a sign-in ends on the screen that asked, and on Status when its answer starts the app", async (t) => {
  t.after(resetRoute);
  const signedOut = () => {
    seed({ workspace: null });
    secure.delete(SESSION_KEY);
  };
  /** The browser's answer opens its own page, `late` once the app has it too. */
  const answerOpensPage = async (a, pages, late) => {
    if (late) await a.finish();
    linkingURL = server.callback;
    await React.act(async () => pages.open("/oauth2redirect"));
    await settle();
  };
  const { signInAction, retry } = translations.auth;
  const { signIn } = translations.invite;
  for (const [asks, label, ends] of [
    ["/invite", signIn, OFFER],
    ["/sign-in", signInAction, "redirect /(app)"],
  ])
    for (const late of [false, true]) {
      const name = `${asks}, ${late}`;
      signedOut();
      const pages = openPages("/sign-in", asks);
      linkingURL = asks === "/invite" ? inviteLink("1") : null;
      await launched(async (a) => {
        await a.finish();
        // The first answer is lost, and Try again leaves nothing on the way.
        const token = server["/token"];
        server["/token"] = lost;
        await a.press(label);
        await answerOpensPage(a, pages, late);
        await a.finish();
        assert.equal(pages.names().at(-1), "/oauth2redirect", name);
        await a.press(retry);
        assert.deepEqual(pages.names(), ["/sign-in", asks], name);
        server["/token"] = token;
        a.requests.length = 0;
        await a.press(label);
        await answerOpensPage(a, pages, late);
        const shown = await a.finish();
        assert.equal(auth.state.status, "signedIn", name);
        assert.deepEqual(pages.names(), ["/sign-in", asks], name);
        assert.ok(shown.endsWith(ends), `${name}: ${shown}`);
        assert.equal(a.count("/token"), 1, name);
        assert.deepEqual(redeemed(a), [], name);
      });
    }

  // The system ended the app while the browser was open.
  linkingURL = await killedInTheBrowser();
  const started = openPages("/oauth2redirect");
  await launched(async (a) => {
    assert.equal(await a.finish(), "status of tea-a loaded");
    assert.deepEqual(started.names(), ["/(app)"]);
  });

  // An invitation opens on top before the sign-in is done, and stays there.
  signedOut();
  const pages = openPages("/sign-in");
  await launched(async (a) => {
    await a.finish();
    await a.press(signInAction);
    await answerOpensPage(a, pages, false);
    await React.act(async () => pages.open("/invite"));
    await a.finish();
    assert.equal(auth.state.status, "signedIn");
    assert.equal(pages.names().at(-1), "/invite");
    await React.act(async () => router.back());
    assert.deepEqual(pages.names(), ["/sign-in"]);
    assert.equal(a.screen(), "redirect /(app)");
  });
});

test("a callback at another address is refused unredeemed, and one that failed can be tried again", async () => {
  seed({ workspace: null });
  secure.delete(SESSION_KEY);
  await launched(async (a) => {
    // The browser is open when the system ends the app.
    server.prompt = () => new Promise(() => undefined);
    await React.act(async () => void auth.signIn());
    await settle();
    await a.finish();
  });
  const { callback } = server;
  await launched(async (a) => {
    const complete = async (address) => {
      const done = auth.completeSignIn(address).then(
        () => "signed in",
        (error) => error.code,
      );
      await settle();
      await a.finish();
      return done;
    };
    for (const address of [
      callback.replace("co.bex.mobile:/", "bex://"),
      callback.replace("co.bex.mobile:/", "https://dashboard.bex.co/"),
      callback.replace("oauth2redirect", "oauth2redirect/x"),
    ])
      assert.equal(await complete(address), "invalid_redirect", address);
    assert.deepEqual(a.requests, []);
    server[DISCOVER] = lost;
    assert.equal(await complete(callback), "offline");
    server[DISCOVER] = () => json(discovery());
    assert.equal(await complete(callback), "signed in");
    assert.equal(a.count("/token"), 1);
  });
});

const PENDING_KEY = "bex.mobile.oauth.pending.v1";
const isExchange = ({ form }) =>
  form?.get("grant_type") === "authorization_code";
const isRefresh = ({ form }) => form?.get("grant_type") === "refresh_token";
const refusing = (token) => (request) =>
  isRefresh(request) ? json({ error: "invalid_grant" }, 400) : token(request);
/** A stored session that could not open, and a sign-in the app died under. */
async function killedInTheBrowser() {
  seed({ workspace: null });
  server["/token"] = lost;
  server[DISCOVER] = lost;
  await launched(async (a) => {
    await a.finish();
    assert.equal(auth.state.status, "expired");
    Object.assign(server, newServer());
    server.prompt = () => new Promise(() => undefined);
    await React.act(async () => void auth.signIn());
    await a.finish();
  });
  server.prompt = undefined;
  assert.ok(secure.has(PENDING_KEY));
  return server.callback;
}
/** `result` is how a sign-in, or the completion of a callback, ended. */
async function outcomeOf(begin) {
  const { authFailureCode } = require("../src/features/auth/errors");
  let result;
  await React.act(async () => {
    result = begin().then(() => "signed in", authFailureCode);
  });
  await settle();
  return { result };
}
const complete = (callback) => outcomeOf(() => auth.completeSignIn(callback));
const beginSignIn = () => outcomeOf(() => auth.signIn());

test("signing out while a callback is being completed stays signed out", async (t) => {
  t.after(resetRoute);
  const routes = [];
  router.replace = (to) => routes.push(to);
  router.back = () => routes.push("back");
  router.canGoBack = () => true;
  linkingURL = await killedInTheBrowser();
  server["/userinfo"] = lost;
  await launched(async (a) => {
    Screen = require("../app/oauth2redirect").default;
    while (!inFlight.some(isExchange)) await a.answer();
    assert.ok(!secure.has(PENDING_KEY), "spent before it is sent");
    const [exchange] = inFlight.splice(inFlight.findIndex(isExchange), 1);
    // The stored session opens first, and its screens replace the callback's.
    Screen = undefined;
    server["/userinfo"] = newServer()["/userinfo"];
    await network("offline");
    await network("online");
    assert.equal(await a.finish(), "status of tea-a loaded");
    await signOut();
    await a.finish();
    a.requests.length = 0;
    const answer = server["/token"]();
    const { access_token: token } = await answer.clone().json();
    await React.act(async () => exchange.resolve(answer));
    await settle();
    assert.equal(await a.finish(), "redirect /sign-in");
    assert.equal(storedSession(), null);
    assert.deepEqual(ended(a), [`/v1/oauth/revoke Bearer ${token}`]);
    assert.deepEqual(routes, [], "nobody is moved");
    // The next sign-in still asks which account.
    await signInAs(a, "user");
    assert.equal(server.screenHint, "select_account");
  });
});

test("one callback is redeemed once, also when the old session is refused meanwhile", async () => {
  // The first observer still waits for the endpoints, or has sent the code.
  for (const point of [DISCOVER, "/token"]) {
    const callback = await killedInTheBrowser();
    server["/token"] = lost;
    if (point === DISCOVER) server[DISCOVER] = lost;
    await launched(async (a) => {
      await a.finish();
      assert.equal(auth.state.status, "expired");
      Object.assign(server, newServer());
      server["/token"] = refusing(server["/token"]);
      // The restore first: a sign-in waits for the document it fetches.
      await React.act(async () => void auth.retryRestore());
      await settle();
      const first = await complete(callback);
      const held = inFlight.filter(
        (request) => request.name === point && !isRefresh(request),
      );
      assert.equal(held.length, 1, point);
      inFlight = inFlight.filter((request) => !held.includes(request));
      await a.finish();
      assert.equal(auth.state.status, "signedOut");
      const second = await complete(callback);
      inFlight.push(...held);
      assert.equal(await a.finish(), "status of tea-a loaded");
      assert.equal(await first.result, "signed in");
      assert.equal(await second.result, "replay");
      assert.equal(a.requests.filter(isExchange).length, 1, point);
    });
  }
});

test("a sign-in that fails after its code was exchanged ends the grant it got", async () => {
  const token = (changes) => async () => {
    const answer = await newServer()["/token"]().json();
    return json({ ...answer, ...changes() });
  };
  const idTokenWith = (changes) =>
    token(() => ({ id_token: idToken(changes) }));
  for (const [point, answer, code] of [
    ["/userinfo", () => html(503), "unavailable"],
    ["/userinfo", lost, "unavailable"],
    ["/userinfo", () => json({}), "invalid_response"],
    // Not the person the ID token names.
    ["/userinfo", () => json({ sub: "someone-else" }), "invalid_response"],
    ["/token", token(() => ({ id_token: undefined })), "invalid_response"],
    ["/token", token(() => ({ refresh_token: undefined })), "invalid_response"],
    ["/token", idTokenWith({ nonce: "another" }), "invalid_response"],
    ["/token", idTokenWith({ sub: undefined }), "invalid_response"],
  ]) {
    seed({ workspace: null });
    secure.delete(SESSION_KEY);
    server[point] = answer;
    await launched(async (a) => {
      await a.finish();
      const { result } = await beginSignIn();
      await a.finish();
      const name = `${point} ${answer}`;
      assert.equal(await result, code, name);
      assert.equal(auth.state.status, "signedOut");
      assert.equal(storedSession(), null);
      assert.deepEqual(revocations(a), [atBexApi("access-2")], name);
    });
  }
});

test("a sign-in the phone cannot store ends, and so does the session it was to replace", async () => {
  for (const before of ["expired", "signedOut"]) {
    seed({ workspace: null });
    if (before === "signedOut") secure.delete(SESSION_KEY);
    server["/token"] = lost;
    await launched(async (a) => {
      await a.finish();
      assert.equal(auth.state.status, before);
      Object.assign(server, newServer());
      a.requests.length = 0;
      refusedKey = SESSION_KEY;
      const { result } = await beginSignIn();
      assert.equal(await a.finish(), "redirect /sign-in");
      assert.equal(await result, "storage");
      assert.deepEqual(
        revocations(a).sort(),
        before === "expired"
          ? [atBexApi("access-1"), atBexApi("access-2")]
          : [atBexApi("access-2")],
      );
      // The other observer of the callback does not open the ended grant.
      refusedKey = undefined;
      assert.equal(await (await complete(server.callback)).result, "replay");
      assert.equal(await a.finish(), "redirect /sign-in");
      await signInAs(a, "user");
    });
  }
});

test("a finished callback is answered for 30 s, and not once its session was refreshed", async (t) => {
  t.mock.timers.enable({ apis: ["Date"], now: Date.now() });
  const after = (ms) => t.mock.timers.setTime(Date.now() + ms);
  /** A session its own callback has just opened. */
  const signedInBy = async (a) => {
    await React.act(async () => void auth.signIn());
    while (!inFlight.some(({ name }) => name === "/userinfo")) await a.answer();
    // However long the exchange takes, its second observer shares it.
    after(31_000);
    const second = await complete(server.callback);
    assert.equal(await a.finish(), "status of tea-a loaded");
    assert.equal(await second.result, "signed in");
    after(29_000);
    assert.equal(await (await complete(server.callback)).result, "signed in");
    assert.equal(a.requests.filter(isExchange).length, 1);
  };
  const restore = async (a) => {
    await React.act(async () => void auth.retryRestore());
    await settle();
    await a.finish();
  };
  for (const [name, refreshToken, expire] of [
    [
      "refreshed, then the network went",
      "refresh-3",
      async (a) => {
        await restore(a);
        assert.equal(auth.state.status, "signedIn");
        server["/token"] = lost;
        await restore(a);
      },
    ],
    [
      "not refreshed, and the time is up",
      "refresh-2",
      async (a) => {
        refusedKey = SESSION_KEY;
        await restore(a);
        refusedKey = undefined;
        after(1_000);
      },
    ],
  ]) {
    seed({ workspace: null });
    secure.delete(SESSION_KEY);
    await launched(async (a) => {
      await a.finish();
      await signedInBy(a);
      await expire(a);
      assert.equal(auth.state.status, "expired", name);
      a.requests.length = 0;
      assert.equal(await (await complete(server.callback)).result, "replay");
      await a.finish();
      assert.equal(auth.state.status, "expired", name);
      assert.equal(storedSession().refreshToken, refreshToken, name);
      assert.deepEqual(a.requests, [], name);
    });
  }
});

test("a refresh of the old session leaves the sign-in that replaces it to both its observers", async () => {
  const callback = await killedInTheBrowser();
  server["/token"] = lost;
  await launched(async (a) => {
    await a.finish();
    assert.equal(auth.state.status, "expired");
    const { "/token": token } = newServer();
    server["/token"] = (request) =>
      isRefresh(request) ? lost() : token(request);
    const first = await complete(callback);
    while (!inFlight.some(isExchange)) await a.answer();
    await React.act(async () => void auth.retryRestore());
    await settle();
    assert.ok(inFlight.some(isRefresh));
    const second = await complete(callback);
    assert.equal(await a.finish(), "status of tea-a loaded");
    assert.equal(await first.result, "signed in");
    assert.equal(await second.result, "signed in");
    assert.equal(a.requests.filter(isExchange).length, 1);
  });
});

test("a sign-out forgets a sign-in left open in the browser, and a refused session does not", async () => {
  let callback = await killedInTheBrowser();
  await launched(async (a) => {
    assert.equal(await a.finish(), "status of tea-a loaded");
    await signOut();
    assert.ok(!secure.has(PENDING_KEY));
    await a.finish();
    a.requests.length = 0;
    assert.equal(await (await complete(callback)).result, "replay");
    assert.equal(await a.finish(), "redirect /sign-in");
    assert.deepEqual(a.requests, []);
  });
  callback = await killedInTheBrowser();
  server["/token"] = refusing(server["/token"]);
  await launched(async (a) => {
    assert.equal(await a.finish(), "redirect /sign-in");
    const { result } = await complete(callback);
    assert.equal(await a.finish(), "status of tea-a loaded");
    assert.equal(await result, "signed in");
  });
});

test("a sign-out before the browser opens keeps it closed", async () => {
  seed({ workspace: null });
  await launched(async (a) => {
    await a.finish();
    server.prompt = () => assert.fail("the browser opened");
    let result;
    await React.act(async () => {
      result = auth.signIn().catch((error) => error.code);
    });
    await settle();
    assert.deepEqual(
      inFlight.map(({ name }) => name),
      [DISCOVER],
    );
    await signOut();
    assert.equal(await a.finish(), "redirect /sign-in");
    assert.equal(await result, "cancelled");
    assert.ok(!secure.has(PENDING_KEY));
  });
});

test("a sign-in over a session with an unconfirmed rotation revokes that too", async () => {
  // The rotation waits for UserInfo, or its answer is still on the way.
  for (const point of ["held", "/token"]) {
    seed({ workspace: null });
    server[point === "held" ? "/userinfo" : "/token"] = lost;
    await launched(async (a) => {
      await a.finish();
      assert.equal(auth.state.status, "expired");
      Object.assign(server, newServer());
      let rotation;
      if (point === "/token") {
        await React.act(async () => void auth.retryRestore());
        await settle();
        [rotation] = inFlight.splice(0);
        assert.equal(rotation.name, "/token");
      }
      a.requests.length = 0;
      await signInAs(a, "user");
      if (rotation) {
        const answer = { access_token: "access-late", expires_in: 900 };
        server["/userinfo"] = lost;
        await React.act(async () => rotation.resolve(json(answer)));
        await settle();
        await a.finish();
      }
      const revoked = ended(a).map((line) => line.split(" ").at(-1));
      const other = rotation ? "access-late" : "access-2";
      assert.deepEqual(revoked.sort(), ["access-1", other].sort(), point);
      assert.equal(auth.state.status, "signedIn");
      // The callback of this sign-in still converges for a late observer.
      const late = await complete(server.callback);
      assert.equal(await late.result, "signed in");
    });
  }
});

const { redirectSystemPath } = require("../app/+native-intent");
const opensInvite = (url) =>
  !!url && redirectSystemPath({ path: url }) === "/invite";
let redraw;
let inviteOpen = false;
/** The invite screen opens over the app, which stays mounted behind it. */
function AppBehindInvite() {
  [, redraw] = React.useReducer((count) => count + 1, 0);
  return h(
    React.Fragment,
    null,
    h(app.AppLayout),
    inviteOpen && h(app.InviteScreen),
  );
}
/** The buttons under an invite that a signed-in person can accept. */
const OFFER = `${translations.invite.accept} ${translations.common.backToStatus}`;
const inviteLink = (digit) =>
  `https://dashboard.bex.co/team-invite/${digit.repeat(32)}`;
/** A link opens in the running app, or null goes back to the app. */
async function openLink(url) {
  await React.act(async () => {
    if (url) {
      // As expo-linking's LinkingAppDelegateSubscriber.swift: an https link does
      // not replace the address that is kept.
      if (linkingURL === null || !url.startsWith("https:")) linkingURL = url;
      for (const read of linkingReaders) read(url);
      for (const listener of urlListeners) listener({ url });
    }
    inviteOpen = opensInvite(url);
    redraw();
  });
  await settle();
}
/** Accepting adds the workspace to every list the server is asked for later. */
function joinable(before) {
  let ids = before;
  Object.assign(server, {
    MobileAcceptWorkspaceInvite: () => {
      ids = [...before, "tea-new"];
      return json({
        data: {
          acceptWorkspaceInvite: {
            __typename: "AcceptWorkspaceInviteResult",
            workspaceId: "tea-new",
            workspaceName: "New",
            role: "Member",
          },
        },
      });
    },
    MobileWorkspaces: () => json({ data: workspaces(...ids) }),
    MobileWorkspaceAccess: () =>
      json({ data: { ...workspaces(...ids), ...access() } }),
  });
}
const listed = () => workspace.workspaces.map(({ id }) => id);

/** Launches with these workspaces, and accepts the first link over the app. */
async function acceptOverApp(before, run) {
  Screen = AppBehindInvite;
  seed();
  joinable(before);
  await launched(async (a) => {
    await a.finish();
    await openLink(inviteLink("1"));
    await run(a, () => a.press(translations.invite.accept));
  });
}
/** Takes the one request in flight, to answer it later. */
const hold = (name) => {
  const held = inFlight.splice(0);
  assert.deepEqual(
    held.map((request) => request.name),
    [name],
  );
  return held[0];
};

test("a workspace joined from a link is in the app behind the invite screen", async (t) => {
  t.after(resetRoute);
  await acceptOverApp(["tea-a", "tea-b"], async (a, accept) => {
    await accept();
    const { acceptedTitle, refreshFailed } = translations.invite;
    const shown = await a.finish();
    assert.ok(shown.includes(acceptedTitle));
    assert.ok(!shown.includes(refreshFailed));
    await openLink(null);
    assert.equal(a.screen(), "status of tea-b loaded");
    assert.deepEqual(listed(), ["tea-a", "tea-b", "tea-new"]);
  });
});

test("the first workspace, joined from a link, opens in the app behind the invite screen", async (t) => {
  t.after(resetRoute);
  await acceptOverApp([], async (a, accept) => {
    assert.ok(a.screen().startsWith(translations.workspace.emptyTitle));
    await accept();
    await a.finish();
    await openLink(null);
    assert.equal(a.screen(), "status of tea-new loaded");
  });
});

test("a joined workspace is listed when a newer link has replaced its invite", async (t) => {
  t.after(resetRoute);
  await acceptOverApp(["tea-b"], async (a, accept) => {
    await accept();
    await openLink(inviteLink("2"));
    const shown = await a.finish();
    assert.ok(shown.endsWith(OFFER), shown);
    assert.equal(a.count("MobileAcceptWorkspaceInvite"), 1);
    assert.deepEqual(listed(), ["tea-b", "tea-new"]);
  });
});

test("a list that cannot be read after a join says so and keeps what it had", async (t) => {
  t.after(resetRoute);
  await acceptOverApp(["tea-b"], async (a, accept) => {
    server.MobileWorkspaceAccess = () =>
      json({ data: null, errors: [{ message: "down" }] });
    await accept();
    assert.ok((await a.finish()).includes(translations.invite.refreshFailed));
    await openLink(null);
    assert.equal(a.screen(), "status of tea-b loaded");
    assert.deepEqual(listed(), ["tea-b"]);
  });
});

test("a list read that began before the join is not taken for one after it", async (t) => {
  t.after(resetRoute);
  await acceptOverApp(["tea-b"], async (a, accept) => {
    await appState("inactive", "background", "active");
    const early = hold("MobileWorkspaceAccess");
    const before = server.MobileWorkspaceAccess();
    await accept();
    await a.answer();
    early.resolve(before);
    await settle();
    await a.finish();
    assert.deepEqual(listed(), ["tea-b", "tea-new"]);
  });
});

test("a workspace switch during the read after a join does not lose the joined one", async (t) => {
  t.after(resetRoute);
  await acceptOverApp(["tea-a", "tea-b"], async (a, accept) => {
    await accept();
    await a.answer();
    assert.deepEqual(
      inFlight.map(({ name }) => name),
      ["MobileWorkspaceAccess"],
    );
    await React.act(async () => void workspace.switchWorkspace("tea-a"));
    await settle();
    const shown = await a.finish();
    assert.ok(!shown.includes(translations.invite.refreshFailed), shown);
    await openLink(null);
    assert.equal(a.screen(), "status of tea-a loaded");
    assert.deepEqual(listed(), ["tea-a", "tea-b", "tea-new"]);
  });
});

test("signing out during the read after a join asks for no list again", async (t) => {
  t.after(resetRoute);
  await acceptOverApp(["tea-b"], async (a, accept) => {
    await accept();
    await a.answer();
    hold("MobileWorkspaceAccess");
    const { apolloClient } = require("../src/common/apollo/apollo-client");
    // Without a token no request leaves the phone, whoever asks.
    const query = t.mock.method(apolloClient, "query");
    await signOut();
    await a.finish();
    assert.equal(query.mock.callCount(), 0);
  });
});

const INVITE_KEY = "bex.mobile.invite.v1";
const storedInvite = () => JSON.parse(secure.get(INVITE_KEY) ?? "null");
const redeemed = (a) =>
  a.requests
    .filter(({ name }) => name === "MobileAcceptWorkspaceInvite")
    .map(({ variables }) => variables.token);
/** Launches with the app behind the invite screen, by `link` if there is one. */
async function launchedBy(link, run) {
  Screen = AppBehindInvite;
  seed();
  joinable(["tea-b"]);
  linkingURL = link;
  inviteOpen = opensInvite(link);
  await launched(run);
}

test("accepting takes the invite link opened last, whatever link came before it", async (t) => {
  t.after(resetRoute);
  const { accept } = translations.invite;
  for (const [cold, warm] of [
    [inviteLink("1"), null],
    [null, inviteLink("1")],
    [`https://dashboard.bex.co/invite?invite=${"1".repeat(32)}`, null],
    // Not an invite: it stays for the screen it opened.
    ["bex://services/srv-1", null],
    ["https://dashboard.bex.co/invite", null],
  ])
    await launchedBy(cold, async (a) => {
      const name = `${cold}, ${warm}`;
      const isInvite = cold?.includes("1".repeat(32));
      assert.equal(linkingURL, isInvite ? null : cold, name);
      await a.finish();
      if (warm) await openLink(warm);
      assert.equal(
        storedInvite()?.token,
        isInvite || warm ? "1".repeat(32) : undefined,
        name,
      );
      // Declined: the person goes back, and the invite screen is gone.
      await openLink(null);
      for (const [mark, digit] of [
        ["#invite=", "2"],
        ["?invite=", "3"],
      ]) {
        const token = digit.repeat(32);
        await openLink(`https://dashboard.bex.co/invite${mark}${token}`);
        assert.equal(storedInvite().token, token, name);
        await openLink(null);
      }
      await openLink(inviteLink("4"));
      assert.equal(linkingURL, null, name);
      await a.press(accept);
      const shown = await a.finish();
      assert.ok(shown.includes(translations.invite.acceptedTitle), shown);
      assert.deepEqual(redeemed(a), ["4".repeat(32)], name);
    });
});

test("leaving an invite sends nothing, and its link offers it again", async (t) => {
  const { router: pages } = adapters["expo-router"];
  const { replace } = pages;
  t.after(() => {
    pages.replace = replace;
    resetRoute();
  });
  const { accept, retry, signIn, notNow } = translations.invite;
  const { backToStatus } = translations.common;
  const token = "1".repeat(32);
  const leave = async (a, label) => {
    const sent = redeemed(a).length;
    const opened = [];
    pages.replace = (href) => opened.push(href);
    await a.press(label);
    assert.deepEqual(opened, ["/"]);
    await openLink(null);
    const shown = await a.finish();
    assert.equal(redeemed(a).length, sent);
    assert.equal(storedInvite().token, token);
    // The link that opened the app is not kept, so nothing opens it again.
    assert.equal(linkingURL, null);
    return shown;
  };
  const again = async (a) => {
    await openLink(inviteLink("1"));
    return a.screen();
  };

  await launchedBy(inviteLink("1"), async (a) => {
    assert.ok((await a.finish()).endsWith(OFFER));
    assert.equal(await leave(a, backToStatus), "status of tea-b loaded");
    assert.ok((await again(a)).endsWith(OFFER));
    const accepts = server.MobileAcceptWorkspaceInvite;
    server.MobileAcceptWorkspaceInvite = lost;
    await a.press(accept);
    assert.ok((await a.finish()).endsWith(`${retry} ${backToStatus}`));
    assert.equal(await leave(a, backToStatus), "status of tea-b loaded");
    server.MobileAcceptWorkspaceInvite = accepts;
    await again(a);
    await a.press(accept);
    await a.finish();
    assert.deepEqual(redeemed(a), [token, token]);
    assert.equal(storedInvite(), null);
  });

  // The stored session is refused after the link has opened the app.
  await launchedBy(inviteLink("1"), async (a) => {
    server["/token"] = refusing(server["/token"]);
    assert.ok((await a.finish()).endsWith(`${signIn} ${notNow}`));
    assert.equal(await leave(a, notNow), "redirect /sign-in");
    server["/token"] = newServer()["/token"];
    await signInAs(a, "user");
    assert.equal(a.screen(), "status of tea-b loaded");
    assert.ok((await again(a)).endsWith(OFFER));
    assert.deepEqual(redeemed(a), []);
  });
});

test("signing out leaves no opened link for the next person", async (t) => {
  t.after(resetRoute);
  await launchedBy(inviteLink("1"), async (a) => {
    await a.finish();
    await openLink(null);
    await openLink("bex://services/srv-1");
    await signOut();
    assert.equal(linkingURL, null);
    assert.equal(storedInvite(), null);
    await a.finish();
    await signInAs(a, "someone-else");
    await openLink(inviteLink("2"));
    const { token, subject } = storedInvite();
    assert.deepEqual([token, subject], ["2".repeat(32), "someone-else"]);
    await a.press(translations.invite.accept);
    await a.finish();
    assert.deepEqual(redeemed(a), ["2".repeat(32)]);
  });
});

test("a bad invite link says so once, and the waiting invite is one step away", async (t) => {
  t.after(resetRoute);
  const { accept, accepting, showWaiting, failures, empty } =
    translations.invite;
  const { backToStatus } = translations.common;
  const token = "1".repeat(32);
  const bad = `bex://invite?invite=${token}`;
  await launchedBy(bad, async (a) => {
    await a.finish();
    assert.ok(a.screen().endsWith(`${failures.invalid} ${backToStatus}`));
    assert.equal(linkingURL, null);
    assert.equal(storedInvite(), null, "a bad link is never captured");
    await openLink(null);
    await openLink("https://dashboard.bex.co/invite");
    assert.ok(a.screen().endsWith(`${empty} ${backToStatus}`), a.screen());

    await openLink(inviteLink("1"));
    assert.ok(a.screen().endsWith(OFFER));
    const waits = async (link, next) => {
      await openLink(link);
      assert.equal(linkingURL, null);
      assert.ok(a.screen().endsWith(`${failures.invalid} ${showWaiting}`));
      await a.press(showWaiting);
      assert.ok(a.screen().endsWith(next), a.screen());
      assert.ok(!a.screen().includes(failures.invalid));
    };
    await waits(bad, OFFER);
    await a.press(accept);
    await waits(
      `https://dashboard.bex.co/invite?a=b#invite=${token}`,
      accepting,
    );
    // A genuine link after a bad one is taken as before.
    await openLink(bad);
    await openLink(inviteLink("2"));
    assert.ok(a.screen().endsWith(OFFER));
    await a.finish();
  });
});

test("a bad invite link belongs to the session it was opened in", async (t) => {
  t.after(resetRoute);
  const { failures, empty } = translations.invite;
  const bad = inviteLink("x");
  // The stored session is refused after the link has opened the app.
  await launchedBy(bad, async (a) => {
    server["/token"] = refusing(server["/token"]);
    await a.finish();
    assert.equal(auth.state.status, "signedOut");
    assert.ok(a.screen().includes(failures.invalid), a.screen());
    server["/token"] = newServer()["/token"];
    await signInAs(a, "user");
    await openLink(bad);
    assert.ok(a.screen().includes(failures.invalid), a.screen());
    await signOut();
    assert.ok(a.screen().includes(empty), a.screen());
    await a.finish();
  });
});

test("a sign-in callback keeps its address until its screen is left", async (t) => {
  t.after(resetRoute);
  const callback = await killedInTheBrowser();
  // Everything but the address is right, and a parameter names an invite.
  const elsewhere = `${callback.replace("co.bex.mobile:/", "bex://")}&invite=${"1".repeat(32)}`;
  server["/token"] = refusing(server["/token"]);
  linkingURL = elsewhere;
  await launched(async (a) => {
    // On Android the screen may open after the stored session was refused.
    await a.finish();
    assert.equal(auth.state.status, "signedOut");
    assert.equal(linkingURL, elsewhere);
    const show = async (screen) => {
      Screen = screen;
      await React.act(async () => auth.retryRestore());
      return a.finish();
    };
    const { default: OAuthRedirect } = require("../app/oauth2redirect");
    const shown = await show(OAuthRedirect);
    assert.ok(shown.includes(translations.auth.signInError), shown);
    assert.ok(!a.requests.some(isExchange));
    assert.equal(linkingURL, elsewhere);
    await show(undefined);
    assert.equal(linkingURL, null);
  });
});

test("an invite accepted in the app does not settle for a read that began before it", async (t) => {
  t.after(() => (withReceivedInvites = false));
  withReceivedInvites = true;
  seed({ workspace: null });
  joinable([]);
  server.MobileReceivedInvites = () =>
    json({
      data: {
        viewerWorkspaceInvites: [
          {
            __typename: "ViewerWorkspaceInvite",
            id: "inv-a",
            workspaceId: "tea-new",
            workspaceName: "New",
            inviterEmail: null,
            inviterName: null,
          },
        ],
        viewerOrganizationInvites: [],
      },
    });
  await launched(async (a) => {
    await a.finish();
    await appState("inactive", "background", "active");
    const at = inFlight.findIndex(({ name }) => name === "MobileWorkspaces");
    const [early] = inFlight.splice(at, 1);
    const before = server.MobileWorkspaces();
    await a.press(translations.invite.accept);
    await a.answer();
    early.resolve(before);
    await settle();
    assert.equal(await a.finish(), "status of tea-new loaded");
  });
});

// --- A network that is connected and passes nothing (requests stay in flight) ---
const LIMIT = 20_000;
function mockClock(t) {
  enableMockTimers(t, {
    apis: ["Date", "setTimeout", "setInterval"],
    now: Date.now(),
  });
  // Without a delay a timeout never fires, and keeps others from firing.
  const mockedTimeout = globalThis.setTimeout;
  globalThis.setTimeout = (callback, delay = 1, ...args) =>
    mockedTimeout(callback, delay, ...args);
  endTimersWithTheApp();
}
async function pass(t, ms) {
  await React.act(async () => t.mock.timers.tick(ms));
  await settle();
}
/** What is in flight will never be answered. */
const silence = () => inFlight.splice(0);

test("a query nobody answers ends as a lost connection, sent once, and can be tried again", async (t) => {
  mockClock(t);
  seed();
  const {
    isRetryableNetworkError,
  } = require("../src/common/apollo/error-policy");
  await launched(async (a) => {
    for (let i = 0; i < 3; i += 1) await a.answer();
    const read = hold("MobileResourceStatus");
    await pass(t, LIMIT - 1);
    assert.equal(a.screen(), "status of tea-b");
    assert.equal(read.signal.aborted, false);
    await pass(t, 1);
    assert.equal(a.screen(), "status of tea-b unavailable");
    assert.ok(isRetryableNetworkError(resources.error), resources.error);
    assert.equal(read.signal.aborted, true);
    assert.deepEqual(inFlight, [], "nothing was sent again by itself");

    // A slow answer counts up to the last moment, and nothing is left behind.
    await React.act(async () => void resources.refetch());
    await settle();
    await pass(t, LIMIT - 1);
    assert.equal(await a.finish(), "status of tea-b loaded");
    await pass(t, LIMIT);
    assert.equal(resources.error, undefined);
    assert.equal(a.screen(), "status of tea-b loaded");
  });
});

test("the limit covers the retries of a lost connection, and leaves the caller's abort alone", async (t) => {
  mockClock(t);
  seed();
  await launched(async (a) => {
    await a.finish();
    const { apolloClient } = require("../src/common/apollo/apollo-client");
    const { MobileWorkspacesDocument } = require("../src/generated-graphql");
    const ask = (signal) => {
      const asked = { result: undefined };
      void apolloClient
        .query({
          query: MobileWorkspacesDocument,
          context: { fetchOptions: { signal } },
        })
        .then(
          () => (asked.result = "answered"),
          (error) => (asked.result = error.name),
        );
      return asked;
    };
    // Not at the same time as an access check, every 25 s.
    await pass(t, 25_000);
    await a.finish();
    const retried = ask();
    await settle();
    await pass(t, LIMIT - 1_000);
    hold("MobileWorkspaces").reject(new TypeError("Network request failed"));
    await settle();
    await pass(t, 999);
    hold("MobileWorkspaces");
    assert.equal(retried.result, undefined);
    await pass(t, 1);
    assert.equal(retried.result, "TimeoutError");
    await pass(t, 2_000);
    assert.deepEqual(inFlight, [], "no retry after the end");

    const caller = new AbortController();
    const aborted = ask(caller.signal);
    await settle();
    const request = hold("MobileWorkspaces");
    caller.abort();
    await settle();
    assert.equal(request.signal.aborted, true);
    assert.equal(aborted.result, "AbortError");
  });
});

test("a change nobody answers may have been committed: its outcome is unknown, and it is sent once", async (t) => {
  mockClock(t);
  seed();
  const {
    SafeActionExecutor,
  } = require("../src/components/safe-action/executor");
  await launched(async (a) => {
    await a.finish();
    const { apolloClient } = require("../src/common/apollo/apollo-client");
    const {
      MobileMarkPushNotificationReadDocument: mutation,
    } = require("../src/generated-graphql");
    const send = async () => {
      let outcome;
      void new SafeActionExecutor()
        .execute(
          {
            actionId: "restart-service",
            target: { kind: "service", id: "srv-a", label: "a" },
            retryIdentity: "once",
            confirmed: true,
          },
          async () => {
            const variables = { id: "ntf-a", ownerId: "tea-b" };
            return { data: await apolloClient.mutate({ mutation, variables }) };
          },
        )
        .then((result) => (outcome = result));
      await settle();
      return () => outcome;
    };
    const outcome = await send();
    const request = hold("MobileMarkPushNotificationRead");
    await pass(t, LIMIT - 1);
    assert.equal(outcome(), undefined);
    await pass(t, 1);
    assert.equal(outcome().feedback, "timeout-unknown");
    assert.equal(request.signal.aborted, true);

    // The same while it waits for a token: it does not leave the phone later.
    t.mock.timers.setTime(Date.now() + 900_000);
    const waiting = await send();
    const token = silence().find(({ name }) => name === "/token");
    assert.ok(token, "the token had expired");
    await pass(t, LIMIT);
    assert.equal(waiting().feedback, "timeout-unknown");
    token.resolve(server["/token"]());
    await settle();
    assert.ok(
      !inFlight.some(({ name }) => name === "MobileMarkPushNotificationRead"),
    );
  });
});

test("a launch nobody answers offers to try again, and keeps the session", async (t) => {
  mockClock(t);
  seed();
  await launched(async (a) => {
    assert.deepEqual(
      silence()
        .map(({ name }) => name)
        .sort(),
      [DISCOVER, "/token"],
    );
    await pass(t, LIMIT - 1);
    assert.equal(a.screen(), OPENING);
    await pass(t, 1);
    assert.equal(auth.state.status, "expired");
    assert.equal(a.screen(), "redirect /sign-in");
    assert.equal(storedSession().refreshToken, "refresh-1");
    assert.deepEqual(
      inFlight,
      [],
      "one wait, not one more for a newer document",
    );
    await React.act(async () => void auth.retryRestore());
    await settle();
    assert.equal(await a.finish(), "status of tea-b loaded");
  });
  // UserInfo is asked again with the token it did not answer for.
  seed();
  await launched(async (a) => {
    await a.answer();
    hold("/userinfo");
    await pass(t, LIMIT);
    assert.equal(auth.state.status, "expired");
    assert.deepEqual(inFlight, []);
    await React.act(async () => void auth.retryRestore());
    await settle();
    assert.equal(await a.finish(), "status of tea-b loaded");
    assert.equal(a.count("/token"), 1);
  });
});

test("a rotation answered after the limit is taken up, dropped or revoked, by what happened since", async (t) => {
  mockClock(t);
  const retry = async () => {
    await React.act(async () => void auth.retryRestore());
    await settle();
  };
  /** Which tokens the late answer and then a sign-out revoke. */
  const outcome = async (before, after = async () => undefined) => {
    seed();
    return launched(async (a) => {
      const rotation = silence().find(({ name }) => name === "/token");
      const answer = server["/token"]();
      await pass(t, LIMIT);
      await before(a);
      a.requests.length = 0;
      await React.act(async () => rotation.resolve(answer));
      await settle();
      await a.finish();
      const late = ended(a);
      await after(a);
      const stored = storedSession()?.refreshToken;
      a.requests.length = 0;
      await signOut();
      await a.finish();
      return { late, stored, signOut: ended(a) };
    });
  };
  const revoke = (token) => `/v1/oauth/revoke Bearer ${token}`;
  // It has spent the refresh token: a second try must not present it again.
  const takenUp = await outcome(
    async () => undefined,
    async (a) => {
      await retry();
      assert.equal(await a.finish(), "status of tea-b loaded");
      assert.ok(!a.requests.some(isRefresh));
    },
  );
  assert.deepEqual(takenUp, {
    late: [],
    stored: "refresh-2",
    signOut: [revoke("access-2")],
  });
  // Another try was answered, and maybe confirmed too. To revoke the late token
  // would end that one as well: it is let go.
  for (const confirmed of [true, false]) {
    const letGo = await outcome(async (a) => {
      await retry();
      while (inFlight.some(isRefresh)) await a.answer();
      if (confirmed) await a.finish();
      else assert.ok(inFlight.some(({ name }) => name === "/userinfo"));
    });
    assert.deepEqual(
      letGo,
      { late: [], stored: "refresh-3", signOut: [revoke("access-3")] },
      `confirmed: ${confirmed}`,
    );
  }
  // Nobody is signed in any more.
  const revoked = await outcome(async (a) => {
    await signOut();
    await a.finish();
  });
  assert.deepEqual(revoked, {
    late: [revoke("access-2")],
    stored: undefined,
    signOut: [],
  });
});

test("a sign-in nobody answers fails, and tokens that come after it are revoked", async (t) => {
  mockClock(t);
  for (const [point, code] of [
    [DISCOVER, "offline"],
    ["/token", "unavailable"],
    ["/userinfo", "unavailable"],
  ]) {
    seed({ workspace: null });
    secure.delete(SESSION_KEY);
    await launched(async (a) => {
      const { result } = await beginSignIn();
      while (!inFlight.some(({ name }) => name === point)) await a.answer();
      const request = hold(point);
      await pass(t, LIMIT);
      assert.equal(await result, code, point);
      assert.equal(auth.state.status, "signedOut");
      if (point === "/token")
        await React.act(async () => request.resolve(server["/token"]()));
      await settle();
      await a.finish();
      assert.deepEqual(
        ended(a),
        point === DISCOVER ? [] : ["/v1/oauth/revoke Bearer access-2"],
      );
      const again = await beginSignIn();
      assert.equal(await a.finish(), "status of tea-a loaded");
      assert.equal(await again.result, "signed in");
    });
  }
});

test("an accepted invite ends its wait for the list, and says that the list is old", async (t) => {
  mockClock(t);
  t.after(resetRoute);
  await acceptOverApp(["tea-b"], async (a, accept) => {
    await accept();
    await a.answer();
    hold("MobileWorkspaceAccess");
    await pass(t, LIMIT - 1);
    assert.ok(a.screen().includes(translations.invite.accepting));
    await pass(t, 1);
    const shown = a.screen();
    assert.ok(!shown.includes(translations.invite.accepting), shown);
    assert.ok(shown.includes(translations.invite.acceptedTitle), shown);
    assert.ok(shown.includes(translations.invite.refreshFailed), shown);
  });
});

test("a workspace list nobody answers can be tried again, and shows that it is", async (t) => {
  mockClock(t);
  seed();
  await launched(async (a) => {
    for (let i = 0; i < 2; i += 1) await a.answer();
    hold("MobileWorkspaceAccess");
    await pass(t, LIMIT);
    assert.ok(a.screen().startsWith(translations.workspace.errorTitle));
    await a.press("Try again");
    assert.equal(a.screen(), OPENING);
    assert.equal(await a.finish(), "status of tea-b loaded");
  });
});

test("an access check nobody answers leaves its Try again on screen while it repeats", async (t) => {
  mockClock(t);
  seed({ workspace: null });
  await launched(async (a) => {
    for (let i = 0; i < 3; i += 1) await a.answer();
    hold("MobileViewerCapabilities");
    await pass(t, LIMIT);
    const failed = a.screen();
    assert.match(failed, /We couldn't check your access.*Try again/);
    a.screens.length = 0;
    for (let i = 0; i < 60; i += 1) {
      await pass(t, 1_000);
      silence();
      a.screen();
    }
    assert.deepEqual(a.screens, [failed]);
    await a.press("Try again");
    assert.equal(a.screen(), OPENING);
    await a.finish();
    // The press may have met a check that is never answered.
    while (!inFlight.length) await pass(t, 1_000);
    assert.equal(await a.finish(), "status of tea-a loaded");
  });
});

test("alerts nobody answers for say so, and a sign-out still stops the phone", async (t) => {
  mockClock(t);
  seed();
  withNotifications = true;
  preferences.set("bex.notifications.enabled.v1", "1");
  await launched(async (a) => {
    await a.finish();
    assert.equal(alerts.state, "enabled");
    let answerToken;
    server.expoToken = new Promise((resolve) => (answerToken = resolve));
    await network("offline");
    await network("online");
    await a.finish();
    a.requests.length = 0;
    native.length = 0;
    await pass(t, LIMIT);
    assert.equal(alerts.state, "error");

    // The read ends after the sign-out: the phone is told to stop after it.
    server.MobileRevokeNotificationDeviceSession = lost;
    await signOut();
    await a.finish();
    assert.deepEqual(native, []);
    answerToken();
    await settle();
    assert.deepEqual(native, [
      "upload true",
      "upload false",
      "upload false",
      "unregister",
    ]);
    assert.equal(push.registered, false);
    assert.equal(a.count("MobileRegisterNotificationDeviceSubscription"), 0);
  });
});

test("alerts nobody answers for while they are turned on stay off", async (t) => {
  mockClock(t);
  for (const waited of [0, 2 * LIMIT]) {
    seed();
    withNotifications = true;
    await launched(async (a) => {
      await leaveUnheard(a);
      await signInAs(a, "someone-else");
      let answerToken;
      server.expoToken = new Promise((resolve) => (answerToken = resolve));
      await tapEnable(a);
      assert.equal(alerts.state, "enabling");
      await pass(t, LIMIT);
      assert.equal(alerts.state, "error", "the drop is not waited for");
      await pass(t, waited);
      answerToken();
      await settle();
      if (waited) {
        // Too late for that drop, which stays pending for the next try.
        assert.equal(preferences.get(PENDING_DROP), "1");
        await network("offline");
        await network("online");
        await a.finish();
      }
      assert.deepEqual(receives(), nothing);
      assert.equal(a.count(REGISTER), 1, "the first account's");
      assert.equal(alerts.state, waited ? "disabled" : "error");
    });
  }
});

test("an Enable goes by the phone's settings when Android loses the answer", async (t) => {
  mockClock(t);
  for (const [permission, state] of [
    ["granted", "enabled"],
    ["denied", "denied"],
  ]) {
    seed();
    Platform.OS = "android";
    withNotifications = true;
    await launched(async (a) => {
      await a.finish();
      const { back } = await pausedByEnable(a, "denied");
      push.permission = permission;
      await back();
      assert.equal(alerts.state, "enabling");
      await pass(t, LIMIT);
      await a.finish();
      assert.equal(alerts.state, state);
    });
  }
});

test("a registration waits until a slow one before it is undone", async (t) => {
  mockClock(t);
  seed();
  withNotifications = true;
  await launched(async (a) => {
    await leaveUnheard(a);
    let answerToken;
    server.expoToken = new Promise((resolve) => (answerToken = resolve));
    await signInAs(a, "user");
    server.expoToken = undefined;
    await React.act(async () => void workspace.switchWorkspace("tea-b"));
    await settle();
    await a.finish();
    native.length = 0;
    await pass(t, LIMIT);
    await pass(t, LIMIT / 2);
    assert.deepEqual(native, []);
    answerToken();
    await settle();
    await a.finish();
    assert.deepEqual(native, [
      "upload true",
      "upload false",
      "upload false",
      "unregister",
      "register",
      "upload true",
      "upload false",
    ]);
    assert.deepEqual(receives(), registered);
    assert.equal(alerts.state, "enabled");
  });
});

// --- A request that waits for a token when what it was for ends ---
/** Has `name` refused once: it waits until the returned UserInfo is answered. */
async function waitsForToken(a, name) {
  await until(a, name);
  const accept = server[name];
  server[name] = () => html(401);
  await a.answer();
  server[name] = accept;
  await until(a, "/userinfo");
  a.requests.length = 0;
  return hold("/userinfo");
}

test("a registration that waits for a token is sent only while its session and workspace are open", async () => {
  const sent = {};
  for (const [meanwhile, happens] of Object.entries({
    nothing: async () => undefined,
    "another account": async (a) => {
      await signOut();
      await a.finish();
      await signInAs(a, "someone-else");
    },
    "another workspace": () =>
      React.act(async () => void workspace.switchWorkspace("tea-a")),
  })) {
    seed();
    withNotifications = true;
    await launched(async (a) => {
      await a.finish();
      await tapEnable(a);
      await network("offline");
      await network("online");
      const userInfo = await waitsForToken(a, REGISTER);
      await happens(a);
      await settle();
      await a.finish();
      userInfo.resolve(json({ sub: "user" }));
      await settle();
      await a.finish();
      sent[meanwhile] = a.requests
        .filter(({ name }) => name === REGISTER)
        .map(({ variables }) => variables.ownerId);
    });
  }
  assert.deepEqual(sent, {
    nothing: ["tea-b"],
    "another account": [],
    "another workspace": ["tea-a"],
  });
});

test("a cron run that waits for a token is not sent once its caller gave up", async () => {
  for (const givesUp of [false, true]) {
    seed();
    const grants = access();
    const [view] = grants.viewerCapabilities.grants;
    grants.viewerCapabilities.grants.push({ ...view, action: "can_operate" });
    server.MobileWorkspaceAccess = () =>
      json({ data: { ...workspaces("tea-a", "tea-b"), ...grants } });
    server.MobileRunCronJob = () => json({ data: { runCronJob: null } });
    await launched(async (a) => {
      await a.finish();
      const { apolloClient } = require("../src/common/apollo/apollo-client");
      const {
        MobileRunCronJobDocument: mutation,
      } = require("../src/generated-graphql");
      const caller = new AbortController();
      let result;
      void apolloClient
        .mutate({
          mutation,
          variables: { id: "crn-a" },
          context: { fetchOptions: { signal: caller.signal } },
        })
        .then(
          () => (result = "answered"),
          (error) => (result = error.name),
        );
      await settle();
      const userInfo = await waitsForToken(a, "MobileRunCronJob");
      if (givesUp) caller.abort();
      userInfo.resolve(json({ sub: "user" }));
      await settle();
      await a.finish();
      assert.equal(a.count("MobileRunCronJob"), givesUp ? 0 : 1);
      assert.equal(result, givesUp ? "AbortError" : "answered");
    });
  }
});
