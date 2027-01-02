// Launches the real app layout, session manager, OAuth transport and Apollo
// client over a fake network that answers in waves: every request in flight is
// answered together, so the number of waves is the number of waits in a row.
// What a test changes lives on `world`, which every test starts fresh, as
// ../harness.js does the rest.
const assert = require("node:assert/strict");
const { createHash, randomBytes } = require("node:crypto");
const fs = require("node:fs");
const path = require("node:path");
const ts = require("typescript");
const React = require("react");
// Before `loadApp`, whose "./config" would also replace rxjs's own.
require("@apollo/client/react");
const { expoFetch } = require("../expo-fetch");
const {
  boldText,
  focusEffect,
  nativeText,
  nativeTextInput,
} = require("../load-app");
const {
  clearTimers,
  createRoot,
  loadApp,
  onReset,
  resetToLoaded,
  timeFormatsOf,
} = require("../harness");
const world = {};
const h = React.createElement;
const ISSUER = "https://oauth.test";
const SESSION_KEY = "bex.mobile.oauth.v1";
const PENDING_KEY = "bex.mobile.oauth.pending.v1";
const DISCOVERY_KEY = "bex.mobile.oauth.discovery.v1";
const OPENING = "Opening bex Restoring your secure session.";
const DISCOVER = "/.well-known/openid-configuration";
const secure = new Map();
const keychain = async (operation, key, use) => {
  if (world.storeRefuses?.(operation, key))
    throw new Error("keychain unavailable");
  return use();
};
const preferences = new Map();
const appListeners = new Set();
const networkListeners = new Set();
const languageListeners = new Set();
const tokenListeners = new Set();
const backListeners = [];
const AppState = {
  currentState: "active",
  addEventListener: (_, listener) => {
    appListeners.add(listener);
    return { remove: () => appListeners.delete(listener) };
  },
};
const iconFont = { asked: false };
const Platform = {
  OS: "ios",
  select: (values) => values[Platform.OS] ?? values.default,
};
/** ExpoPresentationDelegate.kt: names an alert that Expo did not show. */
const FOREIGN = "expo-notifications://foreign_notifications";
/** The native modules behind push, with the argument types they declare. */
const nativeModules = {
  BexBoldText: boldText,
  NotificationsServerRegistrationModule: {
    getInstallationIdAsync: async () => "installation",
    getRegistrationInfoAsync: async () => world.push.info,
    setRegistrationInfoAsync: async (info) => {
      // `String` in Swift, `String?` in Kotlin.
      if (Platform.OS === "ios" && typeof info !== "string")
        throw new Error("The 1st argument cannot be cast to type String");
      world.server.setting?.(info);
      world.push.info = info;
      world.native.push(
        `upload ${Boolean(info && JSON.parse(info).isEnabled)}`,
      );
    },
  },
  ExpoPushTokenManager: {
    addListener: (_, listener) => {
      tokenListeners.add(listener);
      return { remove: () => tokenListeners.delete(listener) };
    },
    getDevicePushTokenAsync: async () => {
      world.push.registered = true;
      world.native.push("register");
      // As on both systems, a token that was asked for is an event too.
      setImmediate(() => {
        for (const listener of [...tokenListeners])
          listener({ devicePushToken: "device-token" });
      });
      return "device-token";
    },
    unregisterForNotificationsAsync: async () => {
      await world.server.unregister?.();
      if (Platform.OS === "android" && world.connectivity === "offline")
        throw new Error("no network");
      world.push.registered = false;
      world.native.push("unregister");
    },
  },
  ExpoBadgeModule: {
    setBadgeCountAsync: async (count) => {
      // BadgeHelper.kt: NotificationManager.cancelAll().
      if (Platform.OS === "android" && count === 0) world.shade.clear();
      return true;
    },
  },
  ExpoNotificationPresenter: {
    getPresentedNotificationsAsync: async () =>
      [...world.shade].map(([key, data]) => ({
        date: 0,
        request: {
          identifier: data ? key : `${FOREIGN}?tag=${key}&id=0`,
          content: data ? { dataString: JSON.stringify(data) } : { data: {} },
          trigger: null,
        },
      })),
    dismissNotificationAsync: async (identifier) =>
      void world.shade.delete(identifier),
    dismissAllNotificationsAsync: () => {
      world.shade.clear();
      return world.server.dismissed ?? Promise.resolve();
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
    world.server.nonce = config.extraParams.nonce;
    world.server.screenHint = config.extraParams.screen_hint;
    world.server.request = config;
  }
  makeAuthUrlAsync = async (discovery) => {
    world.server.authorizedAt = discovery.authorizationEndpoint;
    return discovery.authorizationEndpoint;
  };
  promptAsync = async (_, { createTask }) => {
    world.server.browserTask = createTask;
    const answer = world.server.refusal ?? "code=c";
    world.server.callback = `co.bex.mobile:/oauth2redirect?${answer}&state=${this.state}`;
    // How the browser was left: "cancel" on iOS; "dismiss" on Android.
    const left = await world.server.prompt?.();
    if (left) return { type: left };
    const {
      AuthRequest: Real,
    } = require("expo-auth-session/build/AuthRequest");
    return Real.prototype.parseReturnUrl.call(this, world.server.callback);
  };
}
const router = { push: () => undefined };
/** Whether the page around this is the one in front: see `openPages`. */
const InFront = React.createContext(true);
const useIsFocused = () => React.useContext(InFront);
const urlListeners = new Set();
const linkingReaders = new Set();
const WINDOW = { width: 390, height: 844 };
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
    useWindowDimensions: () => WINDOW,
    Dimensions: { get: () => WINDOW },
    AppState,
    AccessibilityInfo: { announceForAccessibility: () => undefined },
    PanResponder: { create: () => ({ panHandlers: {} }) },
    Modal: "Modal",
    TextInput: nativeTextInput(world),
    BackHandler: {
      // As on the phone, the newest listener that answers true is the last.
      addEventListener: (_, listener) => {
        backListeners.unshift(listener);
        return {
          remove: () =>
            void backListeners.splice(backListeners.indexOf(listener), 1),
        };
      },
      exitApp: () => world.native.push("left the app"),
    },
  },
  "react-native-safe-area-context": {
    SafeAreaView: "SafeAreaView",
    SafeAreaProvider: "SafeAreaProvider",
    useSafeAreaInsets: () => ({ top: 0, right: 0, bottom: 0, left: 0 }),
  },
  // Around everything: their work has no part in what these tests check.
  "react-native-gesture-handler": {
    GestureHandlerRootView: passThrough,
  },
  "./theme-provider": { ThemeProvider: passThrough },
  "./language-provider": { LanguageProvider: passThrough },
  "@expo/vector-icons/Ionicons": {
    __esModule: true,
    default: Object.assign((props) => h("Ionicons", props), {
      loadFont: async () => void (iconFont.asked = true),
    }),
  },
  "expo-router": {
    router: {
      replace: () => undefined,
      navigate: () => undefined,
      canDismiss: () => false,
    },
    useRouter: () => router,
    useNavigation: () => ({ getState: () => undefined }),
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
    getLinkingURL: () => world.linkingURL,
    clearInitialURL: () => void (world.linkingURL = null),
    addEventListener: (_, listener) => {
      urlListeners.add(listener);
      return { remove: () => urlListeners.delete(listener) };
    },
    useLinkingURL: () => {
      const [url, setUrl] = React.useState(world.linkingURL);
      React.useEffect(() => {
        linkingReaders.add(setUrl);
        return () => linkingReaders.delete(setUrl);
      }, []);
      return url;
    },
  },
  "expo-secure-store": {
    isAvailableAsync: async () => true,
    getItemAsync: (key) => keychain("get", key, () => secure.get(key) ?? null),
    setItemAsync: (key, value) =>
      keychain("set", key, () => void secure.set(key, value)),
    deleteItemAsync: (key) =>
      keychain("delete", key, () => void secure.delete(key)),
  },
  "expo-crypto": {
    randomUUID: () =>
      `00000000-0000-4000-8000-${String(++world.uuids).padStart(12, "0")}`,
    CryptoDigestAlgorithm: { SHA256: "SHA-256" },
    digestStringAsync: async (_, value) =>
      createHash("sha256").update(value).digest("hex"),
    getRandomBytes: randomBytes,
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
  expo: {
    isRunningInExpoGo: () => false,
    requireNativeModule,
    // The one it asks for is a `View` (modules/bex-covered).
    requireNativeView: () => "View",
  },
  "expo-constants": { __esModule: true, default: {} },
  "expo-application": {
    applicationId: "co.bex.mobile",
    getIosPushNotificationServiceEnvironmentAsync: async () => "production",
  },
  // The real network code of the package, without its native browser parts.
  get "expo-auth-session"() {
    return (world.authSession ??= {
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
      useLastNotificationResponse: () => null,
      addNotificationReceivedListener: () => ({ remove: () => undefined }),
      addNotificationResponseReceivedListener: () => ({
        remove: () => undefined,
      }),
      getPermissionsAsync: async () => ({ status: world.push.permission }),
      requestPermissionsAsync: async () => {
        await world.server.permissionRequest?.();
        return { status: world.push.permission };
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
    useTranslations: () => {
      const language = React.useSyncExternalStore(
        (listener) => {
          languageListeners.add(listener);
          return () => languageListeners.delete(listener);
        },
        () => world.language,
      );
      return { t: translate, language, ...timeFormatsOf(language) };
    },
  },
  "@/common/apollo/network-state": {
    useNetworkState: () =>
      React.useSyncExternalStore(
        (listener) => {
          networkListeners.add(listener);
          return () => networkListeners.delete(listener);
        },
        () => world.connectivity,
      ),
    NetworkStateProvider: passThrough,
  },
  // It moves the real router, over which screens/sign-in-tests.js tests it.
  "@/features/auth/sign-in-redirect": {
    SignInRedirect: () => h("Text", null, "redirect /sign-in"),
  },
  // Beside the way to the first screen, with requests of their own.
  "@/components/app-drawer": { AppDrawerProvider: passThrough },
  "@/components/app-drawer/workspace-list": { WorkspaceList: () => null },
  "@/features/invites/received-invites": {
    ReceivedInvites: () =>
      world.withReceivedInvites && h(world.app.ReceivedInvites),
  },
  "@/features/notifications/notifications-provider": {
    NotificationsProvider: ({ children }) =>
      h(
        world.withNotifications
          ? world.app.NotificationsProvider
          : React.Fragment,
        {
          children: world.withNotifications
            ? h(Alerts, null, children)
            : children,
        },
      ),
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
loadApp(adapters);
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
translations = require("../../src/translations/en").en;
function Alerts({ children }) {
  world.alerts = world.app.useNotifications();
  return children;
}
/** Mounting it again loses the deep link that opened the app. */
function Screens() {
  React.useEffect(() => {
    world.stackMounts += 1;
  }, []);
  return h(StatusScreen);
}
/** What the Status tab does: read the workspace's resources behind the gate. */
function StatusScreen() {
  return h(
    world.app.AccessBoundary,
    null,
    h(Resources),
    world.Page && h(world.Page),
  );
}
function Resources() {
  world.workspace = world.app.useWorkspace();
  const { selected } = world.workspace;
  world.resources = world.app.useQuery(world.app.MobileResourceStatusDocument, {
    variables: { ownerId: selected.id },
    fetchPolicy: "no-cache",
  });
  const { data, error, refetch } = world.resources;
  world.app.useRecovery({ attempt: async () => void (await refetch()) });
  const outcome = data ? " loaded" : error ? " unavailable" : "";
  return h("Text", null, `status of ${selected.id}${outcome}`);
}
function Shell() {
  world.auth = world.app.useAuth();
  return h(world.Screen ?? world.app.AppLayout);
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
/** What Android says of a connection that the server ended. */
const lost = () => {
  throw new Error("java.io.IOException: unexpected end of stream");
};
const idToken = (changes) =>
  [
    "{}",
    {
      iss: ISSUER,
      aud: "bex-mobile",
      exp: 4e9,
      nonce: world.server.nonce,
      sub: world.server.subject,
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
    "/userinfo": () => json({ sub: world.server.subject }),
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
globalThis.fetch = expoFetch((input, init) => {
  const url = new URL(input);
  // Expo's own server: the Expo token, and uploads of the phone's token. Its
  // answer comes after the event for the token that was sent.
  if (url.host === "exp.host") {
    const asked = url.pathname.endsWith("/getExpoPushToken");
    if (!asked) world.native.push("send token");
    const hold = asked ? world.server.expoToken : undefined;
    return new Promise((resolve) => setImmediate(resolve, hold)).then(() =>
      json({ data: { expoPushToken: "ExponentPushToken[synthetic]" } }),
    );
  }
  const body = url.pathname === "/graphql" ? JSON.parse(init.body) : null;
  // As Hydra does, read a form only from a request that says it carries one.
  const type = new Headers(init.headers).get("content-type");
  return new Promise((resolve, reject) => {
    world.inFlight.push({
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
    // As the phone does: an aborted request answers nobody.
    init.signal.addEventListener("abort", () =>
      reject(new Error("Fetch request has been canceled")),
    );
  });
});
const settle = () =>
  React.act(async () => {
    for (let i = 0; i < 12; i += 1)
      await new Promise((resolve) => setImmediate(resolve));
  });
/** Starts the app as a new process: only what is stored survives. */
async function launch() {
  const source = path.resolve(__dirname, "../../src") + path.sep;
  const routes = path.resolve(__dirname, "../../app") + path.sep;
  for (const file of Object.keys(require.cache))
    if (
      file.startsWith(source) ||
      file.startsWith(routes) ||
      file.includes(notificationsBuild)
    )
      delete require.cache[file];
  world.inFlight = [];
  tokenListeners.clear();
  AppState.currentState = "active";
  const { useAuth } = require("../../src/features/auth/auth-provider");
  world.app = {
    useAuth,
    Modal: require("../../src/components/modal").Modal,
    ...require("../../src/components/text-input"),
    useForegroundPollInterval: require("../../src/common/hooks/use-recovery")
      .useForegroundPollInterval,
    AppLayout: require("../../app/(app)/_layout").default,
    InviteScreen: require("../../app/invite").default,
    ...require("../../src/features/invites/received-invites"),
    ...require("../../src/features/capabilities/access-required-screen"),
    ...require("../../src/features/workspaces/workspace-provider"),
    useRecovery: require("../../src/common/hooks/use-recovery").useRecovery,
    MobileResourceStatusDocument: require("../../src/generated-graphql")
      .MobileResourceStatusDocument,
    useQuery: require("@apollo/client/react").useQuery,
    ...require("../../src/features/notifications/notifications-provider"),
  };
  const { Providers } = require("../../src/common/providers/providers");
  const { apolloClient } = require("../../src/common/apollo/apollo-client");
  let root;
  const waves = [];
  const requests = [];
  const screens = [];
  /** What a person or a screen reader gets: nothing of what is covered. */
  const text = (node) =>
    typeof node === "string"
      ? node
      : node.props?.behind || node.props?.accessibilityElementsHidden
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
          h(Providers, null, h(Shell)),
        ),
      ),
    );
    await settle();
  };
  await mount();
  const answer = async () => {
    const wave = world.inFlight;
    world.inFlight = [];
    waves.push(wave.map(({ name }) => name).sort());
    requests.push(...wave);
    await React.act(async () => {
      for (const { name, resolve, reject, ...request } of wave)
        try {
          resolve(world.server[name](request));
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
    /** Every view that is mounted, covered ones included. */
    views: (match) => root.container.queryAll(match),
    count: (name) => requests.filter((request) => request.name === name).length,
    /** Answers until the app asks nothing more. */
    finish: async () => {
      while (world.inFlight.length > 0) {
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
      assert.ok(!button.props.disabled, `${label} waits on: ${look()}`);
      await React.act(async () => void button.props.onPress());
      await settle();
    },
    /**
     * As Android does after a change that the app does not handle itself: the
     * activity ends and another one starts in the same process, which keeps its
     * modules and its timers.
     */
    rebuild: async () => {
      await React.act(async () => root.unmount());
      await mount();
    },
    // A closed app is a process that ended, so its timers go with it. Left
    // running, the time limit of a request it still waited for passes 20
    // seconds later, on a busy machine in the middle of another test, and
    // drops that test's token.
    close: async () => {
      await React.act(async () => root.unmount());
      apolloClient.stop();
      clearTimers();
    },
  };
}
const storedSession = () => JSON.parse(secure.get(SESSION_KEY) ?? "null");
function seed({ workspace = "tea-b", document = storedDiscovery() } = {}) {
  world.server = newServer();
  world.connectivity = "online";
  secure.clear();
  world.storeRefuses = undefined;
  preferences.clear();
  world.native = [];
  world.push = { info: null, registered: false, permission: "granted" };
  world.shade = new Map();
  Platform.OS = "ios";
  world.withNotifications = false;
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
/** Android's Back, or the gesture for it. */
async function pressBack() {
  await React.act(async () => {
    for (const listener of [...backListeners]) if (listener()) break;
  });
}
async function network(state) {
  await React.act(async () => {
    world.connectivity = state;
    for (const listener of [...networkListeners]) listener();
  });
  await settle();
}
/** The person picks a language in the app's settings. */
async function chooseLanguage(language) {
  await React.act(async () => {
    world.language = language;
    for (const listener of [...languageListeners]) listener();
  });
  await settle();
}
const signedIn = [
  [DISCOVER, "/token"],
  ["/userinfo"],
  ["MobileWorkspaceAccess"],
  ["MobileResourceStatus"],
];
const INSTALLATION_KEY = "bex.notification.installation.v2";
const PENDING_DROP = "bex.notifications.release.v1";
const PHONE = "11111111-1111-4111-8111-111111111111";
const ended = (a) =>
  a.requests
    .filter(({ name }) => /revoke/i.test(name))
    .map(({ name, bearer }) => `${name} ${bearer}`);
async function signOut() {
  await React.act(async () => void world.auth.signOut());
  await settle();
}
async function signInAs(a, subject) {
  world.server.subject = subject;
  world.server["/userinfo"] = newServer()["/userinfo"];
  a.waves.length = 0;
  await React.act(async () => void world.auth.signIn());
  await settle();
  await a.finish();
  assert.equal(world.auth.state.status, "signedIn");
}
const REGISTER = "MobileRegisterNotificationDeviceSubscription";
const receives = () => ({
  now: world.push.registered,
  // What Expo's own code reads at a launch.
  next: Boolean(world.push.info && JSON.parse(world.push.info).isEnabled),
});
const nothing = { now: false, next: false };
async function tapEnable(a) {
  await React.act(async () => void world.alerts.enable());
  await settle();
  await a?.finish();
}
/** Turns alerts on and signs out; the server hears only of the first. */
async function leaveUnheard(a) {
  await a.finish();
  await tapEnable(a);
  assert.equal(world.alerts.state, "enabled");
  world.server.MobileRevokeNotificationDeviceSession = lost;
  await signOut();
  await a.finish();
  assert.deepEqual(receives(), nothing);
}
/** Answers until the app asks `name`, which then waits for an answer. */
async function until(a, name) {
  while (!world.inFlight.some((request) => request.name === name)) {
    assert.ok(world.inFlight.length > 0, `no ${name}`);
    await a.answer();
  }
}
/**
 * Taps Enable, for which the system pauses the app: to show its dialog, and on
 * Android 13 also when `before` is granted.
 */
async function pausedByEnable(a, before) {
  let end;
  let requests = 0;
  world.server.permissionRequest = () => {
    requests += 1;
    return new Promise((resolve) => (end = resolve));
  };
  world.push.permission = before;
  await tapEnable(a);
  await appState(Platform.OS === "android" ? "background" : "inactive");
  return {
    answer: async (permission) => {
      world.push.permission = permission;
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
/** Every request that ends a grant, with what it sent. */
const revocations = (a) =>
  a.requests
    .filter(({ name }) => name.endsWith("/revoke"))
    .map(({ name, bearer, form }) => `${name} ${form ?? bearer}`);
const atBexApi = (token) => `/v1/oauth/revoke Bearer ${token}`;
function resetRoute() {
  world.Screen = undefined;
  world.linkingURL = null;
  world.inviteOpen = false;
  delete router.replace;
  delete router.canGoBack;
  delete router.back;
}
const isRefresh = ({ form }) => form?.get("grant_type") === "refresh_token";
const refusing = (token) => (request) =>
  isRefresh(request) ? json({ error: "invalid_grant" }, 400) : token(request);
/** `result` is how a sign-in, or the completion of a callback, ended. */
async function outcomeOf(begin) {
  const { authFailureCode } = require("../../src/features/auth/errors");
  let result;
  await React.act(async () => {
    result = begin().then(() => "signed in", authFailureCode);
  });
  await settle();
  return { result };
}
const beginSignIn = () => outcomeOf(() => world.auth.signIn());
const { redirectSystemPath } = require("../../app/+native-intent");
const opensInvite = (url) =>
  !!url && redirectSystemPath({ path: url }) === "/invite";
/** The invite screen opens over the app, which stays mounted behind it. */
function AppBehindInvite() {
  [, world.redraw] = React.useReducer((count) => count + 1, 0);
  return h(
    React.Fragment,
    null,
    h(world.app.AppLayout),
    world.inviteOpen && h(world.app.InviteScreen),
  );
}
const inviteLink = (digit) =>
  `https://dashboard.bex.co/team-invite/${digit.repeat(32)}`;
/** The buttons under an invite that a signed-in person can accept. */
const OFFER = `${translations.invite.accept} ${translations.common.backToStatus}`;
const redeemed = (a) =>
  a.requests
    .filter(({ name }) => name === "MobileAcceptWorkspaceInvite")
    .map(({ variables }) => variables.token);
/** A link opens in the running app, or null goes back to the app. */
async function openLink(url) {
  await React.act(async () => {
    if (url) {
      // As expo-linking's LinkingAppDelegateSubscriber.swift: an https link does
      // not replace the address that is kept.
      if (world.linkingURL === null || !url.startsWith("https:"))
        world.linkingURL = url;
      for (const read of linkingReaders) read(url);
      for (const listener of urlListeners) listener({ url });
    }
    world.inviteOpen = opensInvite(url);
    world.redraw();
  });
  await settle();
}
/** What the server says an invite gives, before anyone accepts it. */
const invitePreview = (changes) => () =>
  json({
    data: {
      workspaceInvitePreview: {
        __typename: "WorkspaceInvitePreview",
        workspaceId: "tea-new",
        workspaceName: "New",
        inviterEmail: "ann@example.com",
        inviterName: "Ann",
        alreadyMember: false,
        ...changes,
      },
    },
  });
/** Accepting adds the workspace to every list the server is asked for later. */
function joinable(before) {
  let ids = before;
  Object.assign(world.server, {
    MobileWorkspaceInvitePreview: invitePreview(),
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
/** Launches with these workspaces, and offers the first link over the app. */
async function acceptOverApp(before, run) {
  world.Screen = AppBehindInvite;
  seed();
  joinable(before);
  await launched(async (a) => {
    await a.finish();
    await openLink(inviteLink("1"));
    await a.finish();
    await run(a, () => a.press(translations.invite.accept));
  });
}
/** Takes the one request in flight, to answer it later. */
const hold = (name) => {
  const held = world.inFlight.splice(0);
  assert.deepEqual(
    held.map((request) => request.name),
    [name],
  );
  return held[0];
};
// --- A network that is connected and passes nothing (requests stay in flight) ---
const LIMIT = 20_000;
async function pass(t, ms) {
  await React.act(async () => t.mock.timers.tick(ms));
  await settle();
}
/** What is in flight will never be answered. */
const silence = () => world.inFlight.splice(0);
/** Lets the time go on, second by second, and says when `asked` was asked for. */
async function watch(t, a, seconds, asked = "/token") {
  const began = Date.now();
  const at = [];
  for (let second = 0; second < seconds; second += 1) {
    await pass(t, 1_000);
    if (world.inFlight.some(({ name }) => name === asked))
      at.push((Date.now() - began) / 1_000);
    a.waves.length = 0;
    await a.finish();
  }
  return at;
}
// --- A request that waits for a token when what it was for ends ---
/** Has `name` refused once: it waits until the returned UserInfo is answered. */
async function waitsForToken(a, name) {
  await until(a, name);
  const accept = world.server[name];
  world.server[name] = () => html(401);
  await a.answer();
  world.server[name] = accept;
  await until(a, "/userinfo");
  a.requests.length = 0;
  return hold("/userinfo");
}

/** What a test may change: every test starts with these values. */
const fresh = () => ({
  language: "en",
  /** Whether the phone's secure store refuses an operation on a key. */
  storeRefuses: undefined,
  connectivity: "online",
  auth: undefined,
  uuids: 0,
  native: undefined,
  push: undefined,
  shade: undefined,
  withNotifications: false,
  withReceivedInvites: false,
  authSession: undefined,
  linkingURL: null,
  app: undefined,
  workspace: undefined,
  resources: undefined,
  alerts: undefined,
  stackMounts: 0,
  Screen: undefined,
  Page: undefined,
  type: undefined,
  /** The field that has the keyboard: see `nativeTextInput`. */
  focusedField: null,
  server: undefined,
  inFlight: [],
  redraw: undefined,
  inviteOpen: false,
});
Object.assign(world, fresh());
onReset(() => {
  Object.assign(world, fresh());
  AppState.currentState = "active";
  Platform.OS = "ios";
});
resetToLoaded(
  secure,
  preferences,
  appListeners,
  networkListeners,
  languageListeners,
  tokenListeners,
  backListeners,
  urlListeners,
  linkingReaders,
);

module.exports = {
  world,
  iconFont,
  AppBehindInvite,
  DISCOVER,
  DISCOVERY_KEY,
  INSTALLATION_KEY,
  ISSUER,
  InFront,
  LIMIT,
  OFFER,
  OPENING,
  PENDING_DROP,
  PENDING_KEY,
  PHONE,
  Platform,
  REGISTER,
  SESSION_KEY,
  acceptOverApp,
  access,
  adapters,
  appState,
  atBexApi,
  beginSignIn,
  chooseLanguage,
  discovery,
  ended,
  h,
  hold,
  html,
  idToken,
  inviteLink,
  invitePreview,
  isRefresh,
  joinable,
  json,
  launched,
  leaveUnheard,
  lost,
  network,
  newServer,
  nothing,
  openLink,
  opensInvite,
  outcomeOf,
  pass,
  pausedByEnable,
  preferences,
  pressBack,
  receives,
  redeemed,
  refused,
  refusing,
  resetRoute,
  revocations,
  router,
  secure,
  seed,
  settle,
  signInAs,
  signOut,
  signedIn,
  silence,
  storedDiscovery,
  storedSession,
  tapEnable,
  tokenListeners,
  translations,
  until,
  waitsForToken,
  watch,
  workspaces,
};
