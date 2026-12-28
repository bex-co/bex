// Mount real providers and Apollo. Replace only native adapters.
const assert = require("node:assert/strict");
const { test } = require("node:test");
const fs = require("node:fs");
const path = require("node:path");
const { isDeepStrictEqual } = require("node:util");
const React = require("react");
const { createRoot } = require("test-renderer");
const { ApolloClient, ApolloLink, InMemoryCache } = require("@apollo/client");
const { ApolloProvider } = require("@apollo/client/react");
const { print } = require("graphql");
const { Observable, timer } = require("rxjs");
const {
  compileReactNative,
  focusEffect,
  loadAppWith,
  nativeText,
} = require("./load-app");
const { enableMockTimers } = require("./mock-timers");
globalThis.IS_REACT_ACT_ENVIRONMENT = true;
const listeners = new Set();
const announcements = [];
const routes = [];
const storage = new Map();
const networkListeners = new Set();
let connectivity = "online";
let locale = "en";
let chooseLanguage = () => undefined;
const ADA = { status: "ready", user: { name: "Ada", email: "" } };
let account = ADA;
let fontScale = 1;
/** The window, and how much of its left side a notch covers, or of its foot a bar. */
const UPRIGHT = { width: 390, height: 844, left: 0, bottom: 0 };
const TURNED = { width: 844, height: 390, left: 47, bottom: 0 };
let phone = UPRIGHT;
/** The field that has the focus, as React Native keeps it. */
let focusedField = null;
const phoneListeners = new Set();
const usePhone = () =>
  React.useSyncExternalStore(
    (listener) => {
      phoneListeners.add(listener);
      return () => phoneListeners.delete(listener);
    },
    () => phone,
  );
const turn = (next) =>
  React.act(async () => {
    phone = next;
    for (const listener of phoneListeners) listener();
  });
let auth = {};
const readyInvite = { status: "ready", kind: "workspace" };
let inviteState = readyInvite;
let translations;
const translate = (key, values = {}) => {
  const message = key
    .split(".")
    .reduce((value, part) => value?.[part], translations?.[locale]);
  return typeof message === "string"
    ? message.replace(/%\{(\w+)\}/g, (raw, name) => values[name] ?? raw)
    : (message ?? key);
};
const AppState = {
  currentState: "active",
  addEventListener: (_, listener) => {
    listeners.add(listener);
    return { remove: () => listeners.delete(listener) };
  },
};
let notificationClient;
let initialNotification = null;
const notificationReceived = new Set();
const notificationTapped = new Set();
const notificationBadges = [];
const sessionClearHooks = new Set();
const notificationIdentity = {
  status: "signedIn",
  session: { subject: "test-subject", sessionId: "test-session" },
};
const appRouter = {
  navigate: (route) => routes.push(route),
  replace: (route) => routes.push(route),
  canDismiss: () => false,
};
const noContainer = { getRootState: () => undefined, addListener: () => {} };
let container = noContainer;
/** The app's own hook. Most tests mount a screen without a navigator. */
const useIsFocused = () =>
  React.useContext(navigation.NavigationContext)
    ? navigation.useIsFocused()
    : true;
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
    ...nativeText,
    Pressable: "Pressable",
    TextInput: Object.assign((props) => h("TextInput", props), {
      State: { currentlyFocusedInput: () => focusedField },
    }),
    Keyboard: { addListener: () => ({ remove: () => undefined }) },
    ActivityIndicator: "ActivityIndicator",
    TouchableOpacity: "TouchableOpacity",
    ScrollView: "ScrollView",
    RefreshControl: "RefreshControl",
    KeyboardAvoidingView: "KeyboardAvoidingView",
    Linking: { openURL: async () => undefined },
    useWindowDimensions: () => {
      const { width, height } = usePhone();
      return { width, height, fontScale };
    },
    // React Native's own takes each touch that nothing in it wants.
    Modal: ({ visible = true, ...props }) =>
      visible
        ? React.createElement("Modal", {
            onStartShouldSetResponder: () => true,
            ...props,
          })
        : null,
    // Without its ref: the plain element has none of the list's methods.
    FlatList: ({ data, renderItem, ref: _ref, ...props }) =>
      React.createElement(
        "FlatList",
        props,
        props.ListHeaderComponent,
        data.map((item, index) =>
          React.createElement(
            React.Fragment,
            { key: item.id ?? index },
            renderItem({ item, index }),
          ),
        ),
        data.length === 0 && props.ListEmptyComponent,
        props.ListFooterComponent,
      ),
    AppState,
    AccessibilityInfo: {
      announceForAccessibility: (text) => announcements.push(text),
    },
  },
  "expo-router": {
    useIsFocused,
    useFocusEffect: focusEffect(useIsFocused),
    router: appRouter,
    useRouter: () => appRouter,
    useNavigationContainerRef: () => container,
    useLocalSearchParams: () =>
      React.useContext(navigation.NavigationRouteContext)?.params ?? {},
    Redirect: () => null,
  },
  "expo-router/build/react-navigation/bottom-tabs": {
    BottomTabBarHeightContext: React.createContext(undefined),
  },
  "react-native-safe-area-context": {
    SafeAreaView: "SafeAreaView",
    SafeAreaProvider: "SafeAreaProvider",
    useSafeAreaInsets: () => {
      const { left, bottom } = usePhone();
      return { top: 0, right: 0, bottom, left };
    },
  },
  // Draws with Animated, which has no part in what these tests check.
  "@/components/picker": { Picker: () => null },
  "@/components/app-drawer": {
    AppDrawerButton: "AppDrawerButton",
    AppDrawerProvider: ({ children }) => children,
  },
  "react-native-svg": {
    __esModule: true,
    default: "Svg",
    Circle: "Circle",
    Path: "Path",
  },
  "@expo/vector-icons/Ionicons": { __esModule: true, default: "Ionicons" },
  "expo-secure-store": {
    getItemAsync: async () => null,
    setItemAsync: async () => undefined,
  },
  "expo-linking": {
    useLinkingURL: () => null,
    clearInitialURL: () => undefined,
  },
  "./invite-provider": {
    useInvite: () => ({ state: inviteState }),
  },
  "expo-crypto": {
    randomUUID: () => "11111111-1111-4111-8111-111111111111",
    CryptoDigestAlgorithm: { SHA256: "SHA-256" },
    digestStringAsync: async (_, value) => `digest-of-${value}`,
  },
  expo: { requireOptionalNativeModule: () => null },
  "expo-notifications": {
    setNotificationHandler: () => undefined,
    setBadgeCountAsync: async (count) => {
      notificationBadges.push(count);
    },
    getLastNotificationResponse: () => initialNotification,
    clearLastNotificationResponse: () => {
      initialNotification = null;
    },
    addNotificationReceivedListener: (listener) => {
      notificationReceived.add(listener);
      return { remove: () => notificationReceived.delete(listener) };
    },
    addNotificationResponseReceivedListener: (listener) => {
      notificationTapped.add(listener);
      return { remove: () => notificationTapped.delete(listener) };
    },
    addPushTokenListener: () => ({ remove: () => undefined }),
    getPermissionsAsync: async () => ({ status: "undetermined" }),
  },
  "@/features/auth/config": {
    mobileConfig: {
      easProjectId: null,
      apiOrigin: "https://api.test",
      oauthRedirectUri: "co.bex.mobile:/oauth2redirect",
    },
  },
  "@/common/apollo/apollo-client": {
    get apolloClient() {
      return notificationClient;
    },
  },
  "@react-native-async-storage/async-storage": {
    getAllKeys: async () => [...storage.keys()],
    getItem: async (key) => storage.get(key) ?? null,
    setItem: async (key, value) => {
      storage.set(key, value);
    },
    removeItem: async (key) => {
      storage.delete(key);
    },
  },
  "@/features/auth/auth-provider": {
    useAuth: () => ({ state: notificationIdentity, ...auth }),
    authManager: {
      getAccessToken: async () => "token",
      getState: () => notificationIdentity,
      registerSessionClearHook: (hook) => {
        sessionClearHooks.add(hook);
        return () => sessionClearHooks.delete(hook);
      },
    },
  },
  "@/common/hooks/use-translations": {
    useTranslations: () => ({
      t: translate,
      language: locale,
      setLanguage: (language) => chooseLanguage(language),
    }),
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
};
loadAppWith(adapters);
compileReactNative(/react-native\/Libraries\/Interaction/);
adapters["react-native"].PanResponder =
  require("react-native/Libraries/Interaction/PanResponder").default;
const navigation = require("expo-router/build/react-navigation/core");
const {
  StackRouter,
  TabRouter,
} = require("expo-router/build/react-navigation/routers");
const {
  WorkspaceProvider,
  useWorkspace,
} = require("../src/features/workspaces/workspace-provider");
const {
  CapabilitiesProvider,
  useCapabilities,
} = require("../src/features/capabilities/capabilities-provider");
const { createBoundaryLink } = require("../src/common/apollo/boundary-link");
const { dataBoundary } = require("../src/common/apollo/data-boundary");
const { createAccessLink } = require("../src/common/apollo/access-link");
const { createTimeLimitLink } = require("../src/common/apollo/time-limit-link");
const { MobileResourceStatusDocument } = require("../src/generated-graphql");
translations = {
  en: require("../src/translations/en").en,
  de: require("../src/translations/de").de,
  es: require("../src/translations/es").es,
  ja: require("../src/translations/ja").ja,
  ko: require("../src/translations/ko").ko,
  pt: require("../src/translations/pt").pt,
  ru: require("../src/translations/ru").ru,
  zh: require("../src/translations/zh").zh,
};
const {
  SafeActionPanel,
} = require("../src/components/safe-action/safe-action-panel");
const {
  NotificationsProvider,
  useNotifications,
} = require("../src/features/notifications/notifications-provider");
const {
  retainRepoFrequency,
} = require("../src/features/agent-sessions/composer/repo-frequency");
const { LogSession } = require("../src/features/logs/log-session");
const {
  classifyLogError,
  SSEParser,
} = require("../src/features/logs/sse-parser");
const { LogViewer } = require("../src/features/logs/log-viewer");
const workspaceData = (ids = ["tea-a"]) => ({
  workspaces: ids.map((id) => ({
    id,
    name: id,
    plan: "free",
    role: "Admin",
    createdAt: "2026-09-07T00:00:00Z",
  })),
});
const capabilityData = (outcome = "allowed") => ({
  viewerCapabilities: {
    fresh: true,
    grants: ["can_view", "can_view_logs", "can_operate", "can_create"].map(
      (action) => ({ action, outcome, reason: null }),
    ),
  },
});
/** One answer for the list and the access of the open workspace. */
const accessData = (outcome, ids) => ({
  ...workspaceData(ids),
  ...capabilityData(outcome),
});
const refusal = (field, errorCode) => ({
  message: "refused",
  path: [field],
  extensions: { errorCode },
});
async function appState(next) {
  await React.act(async () => {
    AppState.currentState = next;
    for (const listener of listeners) listener(next);
  });
}
test("mounted recovery serializes membership and distinguishes outage from denial", async () => {
  const f = await fixture();
  const { client, requests, reply } = f;
  try {
    assert.equal(f.observed.access.allows("can_view"), false);
    await assert.rejects(
      client.query({
        query: MobileResourceStatusDocument,
        variables: { ownerId: "tea-a" },
        fetchPolicy: "no-cache",
      }),
      /not currently verified/,
    );
    await reply("MobileWorkspaces", workspaceData());
    assert.equal(f.observed.access.allows("can_view"), false);
    const initial = await reply("MobileViewerCapabilities", capabilityData());
    assert.equal(initial.operation.variables.fresh, true);
    assert.equal(f.observed.access.allows("can_operate"), true);
    const realNow = Date.now;
    try {
      const expiredAt = realNow() + 30_000;
      Date.now = () => expiredAt;
      // Dispatch checks time even before React's expiry timer renders.
      assert.equal(f.observed.access.allows("can_view"), false);
      assert.equal(f.observed.access.shows("can_operate"), true);
      await assert.rejects(
        client.query({
          query: MobileResourceStatusDocument,
          variables: { ownerId: "tea-a" },
          fetchPolicy: "no-cache",
        }),
        /not currently verified/,
      );
    } finally {
      Date.now = realNow;
    }
    await appState("background");
    assert.equal(f.observed.access.allows("can_operate"), false);
    assert.equal(f.observed.access.shows("can_operate"), true);
    await appState("active");
    assert.equal(f.observed.access.allows("can_operate"), false);
    assert.deepEqual(
      requests.map(({ operation }) => operation.operationName),
      ["MobileWorkspaceAccess"],
    );
    await assert.rejects(
      client.query({
        query: MobileResourceStatusDocument,
        variables: { ownerId: "tea-a" },
        fetchPolicy: "no-cache",
      }),
      /not currently verified/,
    );
    const foreground = await reply(
      "MobileWorkspaceAccess",
      { ...workspaceData(), viewerCapabilities: null },
      [refusal("viewerCapabilities", "INTERNAL")],
    );
    assert.equal(foreground.operation.variables.ownerId, "tea-a");
    assert.match(print(foreground.operation.query), /fresh: true/);
    assert.equal(requests.length, 0);
    assert.equal(f.observed.access.allows("can_operate"), false);
    assert.equal(f.observed.access.shows("can_operate"), true);
    assert.equal(f.observed.access.state.status, "unavailable");
    assert.deepEqual(announcements, []);
    await appState("background");
    await appState("active");
    await reply("MobileWorkspaceAccess", accessData("denied"));
    assert.equal(f.observed.access.denied("can_operate"), true);
    assert.equal(f.observed.access.shows("can_operate"), false);
    assert.deepEqual(announcements, [translate("access.changed")]);
    assert.deepEqual(routes, ["/"]);
    assert.ok(dataBoundary.getGeneration() > 0);
    await appState("background");
    await appState("active");
    await reply("MobileWorkspaceAccess", accessData(undefined, []));
    assert.equal(f.observed.workspace.selected, null);
    assert.equal(f.observed.workspace.status, "empty");
    assert.equal(f.observed.access.allows("can_view"), false);
    assert.equal(storage.has("bex.mobile.workspace.test-session"), false);
    assert.equal(requests.length, 0);
  } finally {
    await f.close();
  }
});

/** The app's links over a server that a test answers by hand. */
function newClient() {
  const requests = [];
  const client = new ApolloClient({
    cache: new InMemoryCache(),
    link: ApolloLink.from([
      createBoundaryLink(),
      createTimeLimitLink(),
      createAccessLink(),
      new ApolloLink(
        (operation) =>
          new Observable((observer) => {
            requests.push({ operation, observer });
          }),
      ),
    ]),
  });
  notificationClient = client;
  return { client, requests };
}
async function fixture(
  content,
  notifications = false,
  initialStorage = [],
  network = "online",
) {
  storage.clear();
  for (const [key, value] of initialStorage) storage.set(key, value);
  notificationBadges.length = 0;
  announcements.length = 0;
  routes.length = 0;
  connectivity = network;
  AppState.currentState = "active";
  locale = "en";
  await dataBoundary.reset(null);
  const { client, requests } = newClient();
  let observed;
  let children = content;
  function Probe() {
    observed = {
      access: useCapabilities(),
      workspace: useWorkspace(),
      notifications: notifications ? useNotifications() : null,
    };
    return children?.(observed) ?? null;
  }
  const root = createRoot();
  const render = () =>
    root.render(
      React.createElement(
        ApolloProvider,
        { client },
        React.createElement(
          WorkspaceProvider,
          null,
          React.createElement(
            CapabilitiesProvider,
            null,
            notifications
              ? React.createElement(
                  NotificationsProvider,
                  null,
                  React.createElement(Probe),
                )
              : React.createElement(Probe),
          ),
        ),
      ),
    );
  await React.act(async () => render());
  return {
    root,
    client,
    requests,
    get observed() {
      return observed;
    },
    update: async (next) => {
      children = next;
      await React.act(async () => render());
    },
    reply: async (name, data, errors) => {
      const request = requests.shift();
      assert.equal(request?.operation.operationName, name);
      await React.act(async () => {
        request.observer.next({ data, errors });
        request.observer.complete();
      });
      return request;
    },
    close: async () => {
      await React.act(async () => root.unmount());
      client.stop();
    },
  };
}
const treeText = (root) => {
  const visit = (node) =>
    typeof node === "string"
      ? node
      : (node.children ?? []).map(visit).join(" ");
  return visit(root.container);
};
const button = (root, label) =>
  root.container.queryAll(
    (node) =>
      node.type === "Pressable" && node.props.accessibilityLabel === label,
  )[0];
async function connection(next, state = AppState.currentState) {
  await React.act(async () => {
    connectivity = next;
    AppState.currentState = state;
    for (const listener of networkListeners) listener();
    for (const listener of listeners) listener(state);
  });
}
const restartOption = (run, id = "srv-a") => ({
  key: "restart",
  definition: { id: "restart-service", targetKind: "service" },
  target: { id, kind: "service", label: "Private service" },
  label: "Restart",
  run,
});

test("mounted logs and confirmation stop at recovery, reject late stream data, and never replay", async () => {
  let sends = 0;
  const streams = [];
  const session = new LogSession({
    history: async () => ({
      logs: [
        {
          id: "line-a",
          message: "private log contents",
          timestamp: "2026-09-07T12:00:00Z",
          labels: [],
        },
      ],
      hasMore: false,
    }),
    subscribe: async (_, callbacks, signal) => {
      const stream = { callbacks, signal, closed: false };
      streams.push(stream);
      return {
        close: () => {
          stream.closed = true;
        },
      };
    },
  });
  const options = [
    restartOption(async () => {
      sends++;
      return { status: "success" };
    }),
  ];
  const f = await fixture(({ access }) =>
    React.createElement(
      React.Fragment,
      null,
      access.allows("can_view_logs")
        ? React.createElement(LogViewer, { resource: "srv-a", session })
        : null,
      React.createElement(SafeActionPanel, { options }),
    ),
  );
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    assert.ok(treeText(f.root).includes("private log contents"));
    const oldStream = streams[0];
    await React.act(async () => button(f.root, "Restart").props.onPress());
    const oldConfirm = button(f.root, translate("safeActions.confirm")).props
      .onPress;
    await connection("offline", "background");
    assert.equal(oldStream.closed, true);
    assert.equal(oldStream.signal.aborted, true);
    assert.deepEqual(session.snapshot().lines, []);
    assert.equal(
      f.root.container.queryAll((node) => node.type === "Modal").length,
      0,
    );
    assert.ok(treeText(f.root).includes(translate("access.offline")));
    await React.act(async () => oldConfirm());
    assert.equal(sends, 0);
    await connection("online", "active");
    assert.deepEqual(
      f.requests.map((item) => item.operation.operationName),
      ["MobileWorkspaceAccess"],
    );
    await f.reply("MobileWorkspaceAccess", accessData());
    assert.equal(sends, 0);
    assert.ok(treeText(f.root).includes("private log contents"));
    await React.act(async () => {
      void f.observed.access.retry();
    });
    await f.reply("MobileWorkspaceAccess", accessData("unavailable"));
    assert.equal(f.observed.access.shows("can_operate"), true);
    assert.equal(f.observed.access.allows("can_operate"), false);
    assert.deepEqual(announcements, []);
    assert.ok(treeText(f.root).includes(translate("access.unavailable")));
    await React.act(async () => {
      void f.observed.access.retry();
    });
    await f.reply("MobileWorkspaceAccess", accessData("denied"));
    assert.deepEqual(announcements, [translate("access.changed")]);
    await React.act(async () =>
      oldStream.callbacks.onLine({
        id: "late",
        message: "late private data",
        timestamp: "2026-09-07T12:00:01Z",
        labels: [],
      }),
    );
    assert.deepEqual(session.snapshot().lines, []);
    assert.ok(!treeText(f.root).includes("private log contents"));
    assert.ok(!treeText(f.root).includes("late private data"));
    assert.deepEqual(routes, ["/"]);
    assert.equal(sends, 0);
  } finally {
    await f.close();
  }
});

test("confirmation checks the latest target, submits once, and preserves ambiguous feedback", async () => {
  let sends = 0;
  let finish;
  const run = () => {
    sends++;
    return new Promise((resolve) => {
      finish = resolve;
    });
  };
  let options = [restartOption(run)];
  const content = () => React.createElement(SafeActionPanel, { options });
  const f = await fixture(content);
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    await React.act(async () => button(f.root, "Restart").props.onPress());
    const obsolete = button(f.root, translate("safeActions.confirm")).props
      .onPress;
    options = [restartOption(run, "srv-b")];
    await f.update(content);
    assert.equal(
      f.root.container.queryAll((node) => node.type === "Modal").length,
      0,
    );
    await React.act(async () => obsolete());
    assert.equal(sends, 0);
    await React.act(async () => button(f.root, "Restart").props.onPress());
    const confirm = button(f.root, translate("safeActions.confirm")).props
      .onPress;
    await React.act(async () => {
      confirm();
      confirm();
    });
    assert.equal(sends, 1);
    await React.act(async () => finish({ status: "accepted_unverified" }));
    assert.ok(
      treeText(f.root).includes(
        translate("safeActions.feedback.acceptedUnverified"),
      ),
    );
    locale = "zh";
    await connection("offline");
    assert.ok(treeText(f.root).includes(translations.zh.access.offline));
    await connection("online");
    await f.reply("MobileWorkspaceAccess", accessData());
    assert.equal(sends, 1);
  } finally {
    await f.close();
  }
});

test("creation controls explain a denied operational grant even when creation is allowed", async () => {
  let sends = 0;
  const option = {
    ...restartOption(async () => {
      sends++;
    }),
    definition: { id: "rollback-service", targetKind: "service" },
    label: "Rollback",
  };
  const f = await fixture(() =>
    React.createElement(SafeActionPanel, { options: [option] }),
  );
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    const data = capabilityData();
    data.viewerCapabilities.grants.find(
      (grant) => grant.action === "can_operate",
    ).outcome = "denied";
    await f.reply("MobileViewerCapabilities", data);
    assert.ok(treeText(f.root).includes(translate("access.cannotOpen")));
    assert.equal(button(f.root, "Rollback").props.disabled, true);
    await React.act(async () => button(f.root, "Rollback").props.onPress());
    assert.equal(sends, 0);
    assert.equal(
      f.root.container.queryAll((node) => node.type === "Modal").length,
      0,
    );
  } finally {
    await f.close();
  }
});

test("workspace switch and identity reset invalidate a mounted confirmation callback", async () => {
  for (const boundary of ["workspace", "identity"]) {
    let sends = 0;
    const f = await fixture(() =>
      React.createElement(SafeActionPanel, {
        options: [
          restartOption(async () => {
            sends++;
            return { status: "success" };
          }),
        ],
      }),
    );
    try {
      await f.reply("MobileWorkspaces", workspaceData(["tea-a", "tea-b"]));
      await f.reply("MobileViewerCapabilities", capabilityData());
      await React.act(async () => button(f.root, "Restart").props.onPress());
      const obsolete = button(f.root, translate("safeActions.confirm")).props
        .onPress;
      if (boundary === "workspace") {
        await React.act(async () =>
          f.observed.workspace.switchWorkspace("tea-b"),
        );
        await f.reply("MobileViewerCapabilities", capabilityData());
      } else {
        await React.act(async () => dataBoundary.reset(null));
      }
      assert.equal(
        f.root.container.queryAll((node) => node.type === "Modal").length,
        0,
      );
      await React.act(async () => obsolete());
      assert.equal(sends, 0, boundary);
    } finally {
      await f.close();
    }
  }
});

test("foreground retries failed startup membership before any protected request", async () => {
  const f = await fixture();
  try {
    const startup = f.requests.shift();
    assert.equal(startup.operation.operationName, "MobileWorkspaces");
    await React.act(async () =>
      startup.observer.error(new Error("offline during startup")),
    );
    assert.equal(f.observed.workspace.status, "error");
    assert.equal(f.observed.access.allows("can_view"), false);
    await appState("background");
    await appState("active");
    await f.reply("MobileWorkspaces", workspaceData());
    assert.equal(f.requests[0].operation.variables.fresh, true);
    await f.reply("MobileViewerCapabilities", capabilityData());
    assert.equal(f.observed.workspace.status, "ready");
    assert.equal(f.observed.access.allows("can_view"), true);
  } finally {
    await f.close();
  }
});

test("a network that reports online after the workspaces arrive opens the app once", async (t) => {
  // React only logs an effect that renders without end; make it a failure.
  t.mock.method(console, "error", (message) => {
    throw new Error(String(message));
  });
  const f = await fixture(undefined, false, [], "checking");
  const recheck = async () => {
    assert.deepEqual(
      f.requests.map(({ operation }) => operation.operationName),
      ["MobileWorkspaceAccess"],
    );
    await f.reply("MobileWorkspaceAccess", accessData());
    assert.equal(f.requests.length, 0);
    assert.equal(f.observed.access.allows("can_view"), true);
  };
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    assert.equal(f.observed.workspace.status, "ready");
    assert.equal(f.requests.length, 0);
    await connection("online");
    await recheck();
    await connection("offline");
    assert.equal(f.requests.length, 0);
    await connection("online");
    await recheck();
    await appState("background");
    await appState("active");
    await recheck();
  } finally {
    await f.close();
  }
});

test("identity reset aborts an actual Apollo request and rejects its late protected payload", async () => {
  const f = await fixture();
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    const result = f.client
      .query({
        query: MobileResourceStatusDocument,
        variables: { ownerId: "tea-a" },
        fetchPolicy: "network-only",
      })
      .then(
        (value) => value.data,
        () => null,
      );
    const request = f.requests.shift();
    assert.equal(request.operation.operationName, "MobileResourceStatus");
    const signal = request.operation.getContext().fetchOptions.signal;
    assert.equal(signal.aborted, false);
    await React.act(async () => dataBoundary.reset(null));
    assert.equal(signal.aborted, true);
    await React.act(async () => {
      request.observer.next({
        data: {
          projects: [],
          services: [],
          databases: [],
          keyValues: [],
        },
      });
      request.observer.complete();
    });
    assert.equal(await result, null);
    assert.equal(
      f.client.cache.readQuery({
        query: MobileResourceStatusDocument,
        variables: { ownerId: "tea-a" },
      }),
      null,
    );
    assert.equal(f.observed.access.allows("can_view"), false);
  } finally {
    await f.close();
  }
});

test("a newer boundary supersedes an access upgrade waiting for reset handlers", async () => {
  const f = await fixture();
  const finishes = [];
  let removeHandler = () => {};
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData("denied"));
    removeHandler = dataBoundary.registerResetHandler(
      () => new Promise((resolve) => finishes.push(resolve)),
    );
    await appState("background");
    await appState("active");
    await f.reply("MobileWorkspaceAccess", accessData());
    assert.equal(finishes.length, 1);
    let newerReset;
    await React.act(async () => {
      newerReset = dataBoundary.reset("tea-a");
    });
    assert.equal(finishes.length, 2);
    await React.act(async () => {
      finishes.forEach((finish) => finish());
      await newerReset;
    });
    assert.equal(f.observed.access.allows("can_operate"), false);
    assert.deepEqual(routes, []);
    assert.deepEqual(announcements, []);
  } finally {
    removeHandler();
    finishes.forEach((finish) => finish());
    await f.close();
  }
});

test("membership removal requires explicit selection from verified remaining workspaces", async () => {
  const f = await fixture();
  try {
    await f.reply("MobileWorkspaces", workspaceData(["tea-a", "tea-b"]));
    await f.reply("MobileViewerCapabilities", capabilityData());
    await appState("background");
    await appState("active");
    await f.reply("MobileWorkspaceAccess", accessData(undefined, ["tea-b"]));
    assert.equal(f.observed.workspace.status, "choose");
    assert.equal(f.observed.workspace.selected, null);
    assert.deepEqual(
      f.observed.workspace.workspaces.map((workspace) => workspace.id),
      ["tea-b"],
    );
    assert.equal(f.requests.length, 0);
    await React.act(async () => f.observed.workspace.switchWorkspace("tea-b"));
    assert.equal(f.observed.access.allows("can_view"), false);
    const request = await f.reply("MobileViewerCapabilities", capabilityData());
    assert.equal(request.operation.variables.ownerId, "tea-b");
    assert.equal(f.observed.workspace.selected.id, "tea-b");
    assert.equal(f.observed.access.allows("can_view"), true);
  } finally {
    await f.close();
  }
});

/** Opens tea-a of two workspaces, then returns to the app. */
async function returning() {
  const f = await fixture();
  await f.reply("MobileWorkspaces", workspaceData(["tea-a", "tea-b"]));
  await f.reply("MobileViewerCapabilities", capabilityData());
  await appState("background");
  await appState("active");
  return f;
}
const both = (outcome) => accessData(outcome, ["tea-a", "tea-b"]);

test("switching workspace during a combined read discards its answer", async () => {
  const f = await returning();
  try {
    const late = f.requests.shift();
    assert.equal(late.operation.operationName, "MobileWorkspaceAccess");
    await React.act(async () => f.observed.workspace.switchWorkspace("tea-b"));
    await React.act(async () => {
      late.observer.next({ data: both() });
      late.observer.complete();
    });
    assert.equal(f.observed.workspace.selected.id, "tea-b");
    assert.equal(f.observed.access.allows("can_view"), false);
    const own = await f.reply("MobileViewerCapabilities", capabilityData());
    assert.equal(own.operation.variables.ownerId, "tea-b");
    assert.equal(f.observed.access.allows("can_view"), true);
  } finally {
    await f.close();
  }
});

test("access is handed out once, for its own workspace and data boundary", async () => {
  const f = await fixture();
  const read = async () => {
    await React.act(async () => void f.observed.workspace.retry());
    await f.reply("MobileWorkspaceAccess", both());
  };
  const take = (id) => f.observed.workspace.takeAccess(id);
  try {
    await f.reply("MobileWorkspaces", workspaceData(["tea-a", "tea-b"]));
    await f.reply("MobileViewerCapabilities", capabilityData());
    await read();
    assert.equal(take("tea-a").workspaceId, "tea-a");
    assert.equal(take("tea-a"), null);
    await read();
    assert.equal(take("tea-b"), null);
    await read();
    await React.act(async () => dataBoundary.reset("tea-a"));
    assert.equal(take("tea-a"), null);
  } finally {
    await f.close();
  }
});

test("a grant asked for before the app was left does not count as the check of the return", async (t) => {
  t.mock.timers.enable({ apis: ["Date"], now: 1_800_000_000_000 });
  const f = await fixture(undefined, false, [
    ["bex.mobile.workspace.test-session", "tea-a"],
  ]);
  try {
    t.mock.timers.setTime(1_800_000_001_000);
    await appState("background");
    t.mock.timers.setTime(1_800_000_002_000);
    await appState("active");
    assert.equal(f.requests.length, 1, "the read under way is shared");
    await f.reply("MobileWorkspaceAccess", both());
    assert.equal(f.observed.workspace.selected.id, "tea-a");
    assert.equal(f.observed.access.allows("can_view"), false);
    const asked = await f.reply(
      "MobileViewerCapabilities",
      capabilityData("denied"),
    );
    assert.equal(asked.operation.variables.fresh, true);
    assert.equal(f.observed.access.denied("can_view"), true);
  } finally {
    await f.close();
  }
});

test("an unanswered access check keeps the workspaces and is not a denial", async () => {
  for (const code of ["TWO_FACTOR_REQUIRED", "AUTHZ_UNAVAILABLE"]) {
    const f = await returning();
    try {
      await f.reply(
        "MobileWorkspaceAccess",
        { ...both(), viewerCapabilities: null },
        [refusal("viewerCapabilities", code)],
      );
      assert.equal(f.observed.workspace.status, "ready");
      assert.equal(f.observed.workspace.selected.id, "tea-a");
      assert.equal(f.observed.access.state.status, "unavailable");
      assert.equal(f.observed.access.denied("can_view"), false);
      assert.equal(f.observed.access.allows("can_view"), false);
      assert.equal(f.requests.length, 0);
    } finally {
      await f.close();
    }
  }
});

test("a workspace list with an error is not a lost membership", async () => {
  const f = await returning();
  try {
    await f.reply(
      "MobileWorkspaceAccess",
      { ...capabilityData(), workspaces: null },
      [refusal("workspaces", "INTERNAL")],
    );
    assert.equal(f.observed.workspace.status, "ready");
    assert.equal(f.observed.workspace.selected.id, "tea-a");
    assert.equal(f.observed.access.state.status, "unavailable");
    assert.equal(f.observed.access.allows("can_view"), false);
  } finally {
    await f.close();
  }
});

test("the running poll reads capabilities only", async (t) => {
  enableMockTimers(t, { apis: ["Date", "setInterval", "setTimeout"] });
  const f = await fixture();
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    await React.act(async () => t.mock.timers.tick(25_000));
    const poll = await f.reply("MobileViewerCapabilities", capabilityData());
    assert.equal(poll.operation.variables.fresh, false);
    assert.equal(f.requests.length, 0);
    // Pulling the workspace list to refresh leaves the poll its own question.
    await React.act(async () => void f.observed.workspace.retry());
    await f.reply("MobileWorkspaceAccess", accessData());
    await React.act(async () => t.mock.timers.tick(25_000));
    await f.reply("MobileViewerCapabilities", capabilityData());
    assert.equal(f.observed.access.allows("can_view"), true);
  } finally {
    await f.close();
  }
});

// An rxjs action ends from inside its own timer, as the app's time limit does
// once it fires: a later tick must not run it again, on every Node 22
// (scripts/mock-timers.js).
test("an rxjs action that ran stays done on the mock clock", (t) => {
  enableMockTimers(t, { apis: ["setInterval"] });
  let fired = 0;
  timer(1_000).subscribe(() => fired++);
  t.mock.timers.tick(1_000);
  t.mock.timers.tick(1_000);
  assert.equal(fired, 1);
});

test("equal-grant polling preserves mounted logs and confirmation until actual expiry", async (t) => {
  enableMockTimers(t, {
    apis: ["Date", "setTimeout", "setInterval"],
    now: 1_800_000_000_000,
  });
  let histories = 0;
  let closes = 0;
  const session = new LogSession({
    history: async () => {
      histories++;
      return { logs: [], hasMore: false };
    },
    subscribe: async () => ({
      close: () => {
        closes++;
      },
    }),
  });
  const options = [restartOption(async () => ({ status: "success" }))];
  const f = await fixture(({ access }) =>
    React.createElement(
      React.Fragment,
      null,
      access.allows("can_view_logs")
        ? React.createElement(LogViewer, { resource: "srv-a", session })
        : null,
      React.createElement(SafeActionPanel, { options }),
    ),
  );
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    await React.act(async () => button(f.root, "Restart").props.onPress());
    assert.equal(histories, 1);
    await React.act(async () => t.mock.timers.tick(25_000));
    assert.equal(f.observed.access.allows("can_operate"), true);
    assert.equal(
      f.root.container.queryAll((node) => node.type === "Modal").length,
      1,
    );
    assert.equal(closes, 0);
    await f.reply("MobileViewerCapabilities", capabilityData());
    assert.equal(histories, 1);
    assert.equal(closes, 0);
    assert.equal(
      f.root.container.queryAll((node) => node.type === "Modal").length,
      1,
    );
    await React.act(async () => t.mock.timers.tick(25_000));
    assert.equal(f.requests.length, 1);
    await React.act(async () => t.mock.timers.tick(5_000));
    assert.equal(f.observed.access.allows("can_view"), false);
    assert.equal(f.observed.access.shows("can_operate"), true);
    assert.equal(closes, 1);
    assert.equal(
      f.root.container.queryAll((node) => node.type === "Modal").length,
      0,
    );
    await f.reply("MobileViewerCapabilities", capabilityData());
    assert.equal(histories, 2);
    assert.equal(
      f.root.container.queryAll((node) => node.type === "Modal").length,
      0,
    );
  } finally {
    await f.close();
    t.mock.timers.reset();
  }
});

const pushResponse = (
  workspaceId = "tea-b",
  event = "server_failed",
  route = "/services/srv-one",
) => ({
  notification: {
    date: 1000,
    request: {
      identifier: "response-1",
      content: {
        title: "Private alert",
        body: "Private details",
        data: {
          schema: "bex.notification.v1",
          notificationId: "notification-1",
          subject: "test-subject",
          sessionId: "test-session",
          workspaceId,
          event,
          route,
        },
      },
    },
  },
});
const inboxData = (rows = []) => ({
  notificationInbox: rows,
  unreadPushNotificationCount: rows.length,
});
async function replyNotification(f, name, data) {
  const index = f.requests.findIndex((r) => r.operation.operationName === name);
  assert.ok(
    index >= 0,
    `Missing ${name}: ${f.requests.map((r) => r.operation.operationName)}`,
  );
  const [request] = f.requests.splice(index, 1);
  await React.act(async () => {
    request.observer.next({ data });
    request.observer.complete();
  });
  return request;
}

test("notification cold tap waits for the non-default workspace and access, then opens exactly once", async () => {
  initialNotification = pushResponse();
  const f = await fixture(undefined, true, [
    ["bex.mobile.workspace.test-session", "tea-b"],
  ]);
  try {
    assert.deepEqual(routes, []);
    assert.ok(initialNotification);
    const asked = await f.reply(
      "MobileWorkspaceAccess",
      accessData(undefined, ["tea-a", "tea-b"]),
    );
    assert.equal(asked.operation.variables.ownerId, "tea-b");
    assert.equal(f.observed.workspace.selected.id, "tea-b");
    assert.deepEqual(routes, ["/services/srv-one"]);
    assert.equal(initialNotification, null);
    assert.equal(f.observed.notifications.items.length, 1);
    const inbox = await replyNotification(
      f,
      "MobileNotificationInbox",
      inboxData(),
    );
    assert.equal(inbox.operation.variables.ownerId, "tea-b");
    const mark = await replyNotification(f, "MobileMarkPushNotificationRead", {
      markPushNotificationRead: true,
    });
    assert.equal(mark.operation.variables.ownerId, "tea-b");
    await React.act(async () => {
      for (const listener of notificationTapped) listener(pushResponse());
    });
    assert.deepEqual(routes, ["/services/srv-one"]);
    assert.equal(f.observed.notifications.unread, 0);
  } finally {
    await f.close();
    initialNotification = null;
  }
});

test("notification revocation prunes persisted session content and blocks a retained item callback", async () => {
  initialNotification = null;
  const f = await fixture(undefined, true);
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    await replyNotification(f, "MobileNotificationInbox", inboxData());
    await React.act(async () => {
      for (const listener of notificationReceived)
        listener(
          pushResponse("tea-a", "agent_pr_ready", "/sessions/ags-one")
            .notification,
        );
    });
    assert.equal(f.observed.notifications.unread, 1);
    const oldItem = f.observed.notifications.items[0];
    const oldOpen = f.observed.notifications.open;
    await appState("background");
    await appState("active");
    assert.equal(f.observed.notifications.items.length, 0);
    const denied = accessData();
    for (const grant of denied.viewerCapabilities.grants)
      if (grant.action === "can_operate" || grant.action === "can_create")
        grant.outcome = "denied";
    await f.reply("MobileWorkspaceAccess", denied);
    await replyNotification(f, "MobileNotificationInbox", inboxData());
    assert.equal(f.observed.notifications.items.length, 0);
    assert.equal(notificationBadges.at(-1), 0);
    assert.deepEqual(
      JSON.parse(
        storage.get("bex.notifications.inbox.v1:test-session:tea-a") ?? "[]",
      ),
      [],
    );
    routes.length = 0;
    await React.act(async () => {
      await oldOpen(oldItem);
    });
    assert.deepEqual(routes, []);
  } finally {
    await f.close();
  }
});

test("a delayed receipt and inbox response cannot publish into a switched workspace", async () => {
  initialNotification = null;
  const f = await fixture(undefined, true);
  const adapter = adapters["@react-native-async-storage/async-storage"];
  const originalGet = adapter.getItem;
  let release;
  try {
    await f.reply("MobileWorkspaces", workspaceData(["tea-a", "tea-b"]));
    await f.reply("MobileViewerCapabilities", capabilityData());
    const lateInbox = f.requests.shift();
    assert.equal(lateInbox.operation.operationName, "MobileNotificationInbox");
    let started;
    const reading = new Promise((resolve) => {
      started = resolve;
    });
    const delayed = new Promise((resolve) => {
      release = resolve;
    });
    let once = true;
    adapter.getItem = async (key) => {
      if (once && key === "bex.notifications.inbox.v1:test-session:tea-a") {
        once = false;
        started();
        await delayed;
      }
      return originalGet(key);
    };
    await React.act(async () => {
      for (const listener of notificationReceived)
        listener(pushResponse("tea-a").notification);
    });
    await reading;
    await React.act(async () => {
      await f.observed.workspace.switchWorkspace("tea-b");
    });
    await f.reply("MobileViewerCapabilities", capabilityData());
    await replyNotification(f, "MobileNotificationInbox", inboxData());
    await React.act(async () => {
      release();
      lateInbox.observer.next({
        data: inboxData([
          {
            id: "late-a",
            event: "SERVER_FAILED",
            deepLink: "/services/srv-a",
            title: "Old A",
            body: "Old A",
            occurredAt: "2026-09-07T00:00:00Z",
            readAt: null,
          },
        ]),
      });
      lateInbox.observer.complete();
    });
    assert.deepEqual(f.observed.notifications.items, []);
    assert.equal(notificationBadges.at(-1), 0);
    assert.deepEqual(routes, []);
    assert.deepEqual(
      JSON.parse(
        storage.get("bex.notifications.inbox.v1:test-session:tea-a") ?? "[]",
      ),
      [],
    );
  } finally {
    release?.();
    adapter.getItem = originalGet;
    await f.close();
  }
});

test("a workspace's cached inbox is cleared when it is left, and kept while it is open", async () => {
  initialNotification = null;
  const old = "bex.notifications.inbox.v1:test-session:tea-old";
  const a = "bex.notifications.inbox.v1:test-session:tea-a";
  const f = await fixture(undefined, true, [
    [old, "[]"],
    [a, "[]"],
  ]);
  try {
    assert.ok(storage.has(old), "nothing is left before the first selection");
    await f.reply("MobileWorkspaces", workspaceData(["tea-a", "tea-b"]));
    await f.reply("MobileViewerCapabilities", capabilityData());
    await replyNotification(f, "MobileNotificationInbox", inboxData());
    assert.ok(storage.has(a));
    assert.ok(!storage.has(old), "left by an earlier version of the app");
    await React.act(async () => f.observed.workspace.switchWorkspace("tea-b"));
    assert.ok(!storage.has(a));
  } finally {
    await f.close();
  }
});

test("foreign-workspace and denied initial taps are terminal without routing details", async () => {
  for (const denied of [false, true]) {
    initialNotification = pushResponse(
      denied ? "tea-a" : "tea-b",
      "agent_pr_ready",
      "/sessions/ags-one",
    );
    const f = await fixture(undefined, true);
    try {
      await f.reply("MobileWorkspaces", workspaceData());
      const capabilities = capabilityData();
      if (denied)
        for (const grant of capabilities.viewerCapabilities.grants)
          if (grant.action === "can_operate") grant.outcome = "denied";
      await f.reply("MobileViewerCapabilities", capabilities);
      await replyNotification(f, "MobileNotificationInbox", inboxData());
      assert.deepEqual(routes, []);
      assert.deepEqual(f.observed.notifications.items, []);
      assert.equal(initialNotification, null);
    } finally {
      await f.close();
      initialNotification = null;
    }
  }
});

test("the native subscription transport sends explicit workspace on list, register, and opt-out", async () => {
  const f = await fixture();
  try {
    await f.reply("MobileWorkspaces", workspaceData(["tea-a", "tea-b"]));
    await f.reply("MobileViewerCapabilities", capabilityData());
    const {
      ApolloNotificationSubscriptionClient,
    } = require("../src/features/notifications/graphql-client");
    const api = new ApolloNotificationSubscriptionClient(f.client, "tea-b");
    const listing = api.list();
    const listed = await replyNotification(
      f,
      "MobileNotificationDeviceSubscriptions",
      { pushNotificationsAvailable: true, notificationDeviceSubscriptions: [] },
    );
    assert.deepEqual(listed.operation.variables, { ownerId: "tea-b" });
    assert.deepEqual(await listing, { available: true });
    const input = {
      deviceId: "phone-one",
      sessionId: "test-session",
      provider: "expo",
      platform: "ios",
      token: "ExponentPushToken[synthetic]",
    };
    const registering = api.register(input);
    const registered = await replyNotification(
      f,
      "MobileRegisterNotificationDeviceSubscription",
      {
        registerNotificationDeviceSubscription: {
          deviceId: input.deviceId,
          provider: "expo",
          platform: "ios",
          preferenceRef: "pref",
          createdAt: "2026-09-07T00:00:00Z",
          updatedAt: "2026-09-07T00:00:00Z",
          lastRegisteredAt: "2026-09-07T00:00:00Z",
        },
      },
    );
    assert.deepEqual(registered.operation.variables, {
      ...input,
      ownerId: "tea-b",
    });
    await registering;
    const unregistering = api.unregister(input.deviceId);
    const unregistered = await replyNotification(
      f,
      "MobileUnregisterNotificationDeviceSubscription",
      { unregisterNotificationDeviceSubscription: true },
    );
    // bex-api finds the workspace this phone is registered in.
    assert.deepEqual(unregistered.operation.variables, {
      deviceId: input.deviceId,
    });
    await unregistering;
  } finally {
    await f.close();
  }
});

test("refresh failure preserves authorized local history and reports recovery instead of empty success", async () => {
  initialNotification = null;
  const f = await fixture(undefined, true);
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    await replyNotification(f, "MobileNotificationInbox", inboxData());
    await React.act(async () => {
      for (const listener of notificationReceived)
        listener(pushResponse("tea-a").notification);
    });
    await appState("background");
    await appState("active");
    await f.reply("MobileWorkspaceAccess", accessData());
    const request = f.requests.shift();
    assert.equal(request.operation.operationName, "MobileNotificationInbox");
    await React.act(async () => request.observer.error(new Error("offline")));
    assert.equal(f.observed.notifications.inboxState, "error");
    assert.equal(f.observed.notifications.items.length, 1);
    assert.equal(f.observed.notifications.unread, 1);
    assert.equal(notificationBadges.at(-1), 1);
  } finally {
    await f.close();
  }
});

// bex-api lists alerts for every member, with or without push (ADR052 D3c).
test("an empty Alerts list does not say that alerts need push notifications", async () => {
  const {
    NotificationInboxScreen,
  } = require("../src/features/notifications/notifications-screen");
  const { mobileConfig } = adapters["@/features/auth/config"];
  const words = translations.en.notifications;
  assert.doesNotMatch(words.empty, /push/i);
  initialNotification = null;
  for (const [projectId, state, available] of [
    [null, "unconfigured", false],
    ["project", "unavailable", false],
    ["project", "disabled", true],
  ]) {
    mobileConfig.easProjectId = projectId;
    const f = await fixture(
      () => React.createElement(NotificationInboxScreen),
      true,
    );
    try {
      await f.reply("MobileWorkspaces", workspaceData());
      await f.reply("MobileViewerCapabilities", capabilityData());
      await replyNotification(f, "MobileNotificationInbox", inboxData());
      if (projectId)
        await replyNotification(f, "MobileNotificationDeviceSubscriptions", {
          pushNotificationsAvailable: available,
        });
      const text = treeText(f.root);
      assert.ok(text.includes(words.states[state]), `${state}: ${text}`);
      assert.ok(text.includes(words.empty), `${state}: ${text}`);
    } finally {
      await f.close();
      mobileConfig.easProjectId = null;
    }
  }
});

test("logout hides items immediately and a delayed mark-read cannot navigate or resurrect persistence", async () => {
  initialNotification = null;
  const f = await fixture(undefined, true);
  const adapter = adapters["@react-native-async-storage/async-storage"];
  const originalSet = adapter.setItem;
  let release;
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    await replyNotification(f, "MobileNotificationInbox", inboxData());
    await React.act(async () => {
      for (const listener of notificationReceived)
        listener(pushResponse("tea-a").notification);
    });
    let started;
    const writing = new Promise((resolve) => {
      started = resolve;
    });
    const delayed = new Promise((resolve) => {
      release = resolve;
    });
    adapter.setItem = async (key, value) => {
      if (value.includes('"read":true')) {
        started();
        await delayed;
      }
      await originalSet(key, value);
    };
    let opening;
    await React.act(async () => {
      opening = f.observed.notifications.open(
        f.observed.notifications.items[0],
      );
    });
    await writing;
    let clearing;
    await React.act(async () => {
      clearing = Promise.all(
        [...sessionClearHooks].map((hook) =>
          hook({ accessToken: "synthetic-logout-bearer" }),
        ),
      );
    });
    assert.deepEqual(f.observed.notifications.items, []);
    assert.equal(notificationBadges.at(-1), 0);
    await React.act(async () => {
      release();
      await opening;
    });
    await React.act(async () => {
      await clearing;
    });
    assert.deepEqual(routes, []);
    assert.equal(
      storage.has("bex.notifications.inbox.v1:test-session:tea-a"),
      false,
    );
    assert.equal(notificationBadges.at(-1), 0);
  } finally {
    release?.();
    adapter.setItem = originalSet;
    await f.close();
  }
});

test("a removed tap listener cannot replace the new workspace's pending valid tap", async () => {
  initialNotification = null;
  const f = await fixture(undefined, true);
  try {
    await f.reply("MobileWorkspaces", workspaceData(["tea-a", "tea-b"]));
    await f.reply("MobileViewerCapabilities", capabilityData());
    await replyNotification(f, "MobileNotificationInbox", inboxData());
    const oldListener = [...notificationTapped][0];
    await React.act(async () => {
      await f.observed.workspace.switchWorkspace("tea-b");
    });
    const next = pushResponse("tea-b");
    next.notification.request.identifier = "new-workspace-response";
    await React.act(async () => {
      for (const listener of notificationTapped) listener(next);
      oldListener(pushResponse("tea-a"));
    });
    await f.reply("MobileViewerCapabilities", capabilityData());
    assert.deepEqual(routes, ["/services/srv-one"]);
    await replyNotification(f, "MobileNotificationInbox", inboxData());
    await replyNotification(f, "MobileMarkPushNotificationRead", {
      markPushNotificationRead: true,
    });
  } finally {
    await f.close();
  }
});

test("LogViewer renders ANSI display vectors cleanly, colours Render forms, and searches with textMode=display (w32/094)", async () => {
  const vectorsPath = path.resolve(
    __dirname,
    "../../lego/backend/internal/logs/testdata/display-text-vectors.json",
  );
  const vectors = JSON.parse(fs.readFileSync(vectorsPath, "utf8"));
  const historyCalls = [];
  const subscribeCalls = [];
  const logLines = vectors.map((v, index) => ({
    id: `vec-${index}`,
    message: v.in,
    timestamp: `2026-11-23T12:00:${String(index % 60).padStart(2, "0")}.000Z`,
    labels: [],
  }));
  const session = new LogSession({
    history: async (filters) => {
      historyCalls.push(filters);
      return {
        logs: [...logLines].reverse(),
        hasMore: false,
      };
    },
    subscribe: async (filters) => {
      subscribeCalls.push(filters);
      return { close: () => undefined };
    },
  });
  const exactText = (node) =>
    typeof node === "string"
      ? node
      : (node.children ?? []).map(exactText).join("");

  const f = await fixture(() =>
    React.createElement(LogViewer, { resource: "srv-a", session }),
  );
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());

    const messageNodes = f.root.container.queryAll(
      (node) => node.type === "Text" && node.props.selectable === true,
    );
    assert.equal(messageNodes.length, vectors.length);
    for (let i = 0; i < vectors.length; i++) {
      const rendered = exactText(messageNodes[i]);
      assert.equal(rendered, vectors[i].want, vectors[i].name);
      assert.equal(rendered.includes("\u001b"), false, vectors[i].name);
      assert.equal(/\[[0-9;]*m/.test(rendered), false, vectors[i].name);
      assert.equal(rendered.includes("(B"), false, vectors[i].name);
    }

    const renderForms = [
      {
        name: "Render platform step (w32/m576)",
        color: "#1d4ed8",
        words: "Deploying...",
        wordsColored: false,
      },
      {
        name: "Render platform success (w32/m576)",
        color: "#15803d",
        words: "Your service is live",
        wordsColored: false,
      },
      {
        name: "Render platform failure (w32/m576)",
        color: "#b91c1c",
        words: "Exited with status 1",
        wordsColored: true,
      },
      {
        name: "Render build shell (w32/m576)",
        color: "#1d4ed8",
        words: "Downloading cache...",
        wordsColored: false,
      },
      {
        name: "Render build runtime (w32/m576)",
        color: "#1d4ed8",
        words: "Uploading build...",
        wordsColored: false,
      },
      {
        name: "Render build runtime success (w32/m576)",
        color: "#15803d",
        words: "Build successful",
        wordsColored: false,
      },
      {
        name: "Render instance (w32/m576)",
        color: "#15803d",
        words: "Running 'node main.js'",
        wordsColored: false,
      },
    ];
    for (const form of renderForms) {
      const idx = vectors.findIndex((v) => v.name === form.name);
      assert.ok(idx >= 0, form.name);
      const spans = messageNodes[idx].queryAll(
        (node) => node.type === "Text" && node !== messageNodes[idx],
      );
      const markerSpan = spans.find((n) => exactText(n).includes("==>"));
      const wordsSpan = spans.find((n) => exactText(n).includes(form.words));
      assert.equal(markerSpan.props.style.color, form.color, form.name);
      assert.equal(markerSpan.props.style.fontWeight, "600", form.name);
      assert.equal(wordsSpan.props.style.fontWeight, "600", form.name);
      assert.equal(
        wordsSpan.props.style.color,
        form.wordsColored ? form.color : undefined,
        form.name,
      );
    }

    assert.equal(historyCalls[0].text, undefined);
    assert.equal(historyCalls[0].textMode, undefined);
    assert.equal(subscribeCalls[0].textMode, undefined);

    const searchInput = f.root.container.queryAll(
      (node) => node.type === "TextInput",
    )[0];
    await searchLogs(f, "==> Deploying...");
    assert.equal(historyCalls.at(-1).text, "==> Deploying...");
    assert.equal(historyCalls.at(-1).textMode, "display");
    assert.equal(subscribeCalls.at(-1).text, "==> Deploying...");
    assert.equal(subscribeCalls.at(-1).textMode, "display");

    await React.act(async () => {
      searchInput.props.onChangeText("   ");
    });
    assert.equal(historyCalls.at(-1).text, undefined);
    assert.equal(historyCalls.at(-1).textMode, undefined);
  } finally {
    await f.close();
  }
});

test("a Billing member reads no events, deploys, cron runs or metrics, and still sees the service (w9/m621)", async () => {
  const {
    ServiceDetailScreen,
  } = require("../src/features/services/service-detail-screen");
  const {
    PostgresInsightsCard,
  } = require("../src/features/postgres/postgres-insights-card");
  const {
    KeyValueInsightsCard,
  } = require("../src/features/keyvalue/keyvalue-insights-card");
  const activityReads = [
    "MobileDeployHistory",
    "MobileServiceEvents",
    "MobileCronRuns",
    "MobileMetricSnapshot",
    "MobilePostgresCapacity",
    "MobileKeyValueInsights",
  ];
  // Billing and Viewer on Render: neither reads logs or operates; only
  // Billing reads billing details, and only Viewer reads activity.
  const grants = (canViewActivity, canViewBilling) => ({
    viewerCapabilities: {
      fresh: true,
      grants: [
        ["can_view", "allowed"],
        ["can_view_activity", canViewActivity],
        ["can_view_logs", "denied"],
        ["can_operate", "denied"],
        ["can_create", "denied"],
        ["can_view_billing", canViewBilling],
      ].map(([action, outcome]) => ({ action, outcome, reason: null })),
    },
  });
  const screen = () =>
    React.createElement(
      React.Fragment,
      null,
      React.createElement(ServiceDetailScreen, { serviceId: "srv-a" }),
      React.createElement(PostgresInsightsCard, { databaseId: "dpg-a" }),
      React.createElement(KeyValueInsightsCard, {
        resourceId: "red-a",
        status: "available",
        suspended: "not_suspended",
      }),
    );
  const mount = async (role) => {
    const f = await fixture();
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply(
      "MobileViewerCapabilities",
      role === "billing"
        ? grants("denied", "allowed")
        : grants("allowed", "denied"),
    );
    await f.update(screen);
    const sent = f.requests.map((r) => r.operation.operationName);
    // A cron job's run history mounts once the service has loaded.
    await replyNotification(f, "MobileServiceSupervision", {
      service: {
        __typename: "Service",
        id: "srv-a",
        ownerId: "tea-a",
        name: "nightly-report",
        displayName: "Nightly report",
        type: "cron_job",
        runtime: "image",
        phase: "running",
        suspended: "not_suspended",
        replicas: 1,
        runningInstances: 1,
        runningPlan: "starter",
        revision: "rev-1",
        region: "fsn1",
        latestDeployId: "dep-a",
        updatedAt: "2026-11-24T00:00:00Z",
      },
    });
    sent.push(...f.requests.map((r) => r.operation.operationName));
    return { f, sent };
  };

  const billing = await mount("billing");
  try {
    assert.deepEqual(
      billing.sent.filter((name) => activityReads.includes(name)),
      [],
    );
    // The database's own reads stay: reachability, sizes and tables.
    assert.ok(billing.sent.includes("MobilePostgresSizes"));
    assert.ok(billing.sent.includes("MobilePostgresTableScans"));
    const text = treeText(billing.f.root);
    assert.ok(text.includes("Nightly report"), text);
    assert.ok(text.includes(translate("service.overview")), text);
    assert.ok(text.includes(translate("keyValueInsights.connectionHealth")));
    assert.ok(text.includes(translate("postgresInsights.logicalSize")));
    for (const hidden of [
      "service.loadError",
      "service.partialError",
      "activity.timelineTitle",
      "metrics.title",
      "cron.title",
      "postgresInsights.diskUsed",
      "keyValueInsights.storage",
    ]) {
      assert.equal(text.includes(translate(hidden)), false, hidden);
    }
  } finally {
    await billing.f.close();
  }

  // Every other role, down to a Viewer, holds can_view_activity.
  const viewer = await mount("viewer");
  try {
    for (const name of activityReads) {
      assert.ok(viewer.sent.includes(name), `${name}: ${viewer.sent}`);
    }
  } finally {
    await viewer.f.close();
  }
});

// --- Safe actions on an open page (w42-routine/m1) ---
const {
  ServiceDetailScreen,
} = require("../src/features/services/service-detail-screen");
const {
  PostgresDetailScreen,
} = require("../src/features/postgres/postgres-detail-screen");
const {
  KeyValueDetailScreen,
} = require("../src/features/keyvalue/keyvalue-detail-screen");
const { CombinedGraphQLErrors } = require("@apollo/client/errors");

const actionRows = (blocked) =>
  Object.entries(blocked).map(([id, precondition]) => ({
    __typename: "ActionDecision",
    action: id,
    outcome: "allowed",
    reason: null,
    precondition,
  }));
const lifecycleRows = (suspended) =>
  actionRows({
    restart: suspended ? "suspended" : "",
    suspend: suspended ? "suspended" : "",
    resume: suspended ? "" : "not_suspended",
  });
const deployRows = (active = false, rollback = false) =>
  actionRows({
    deploy: "",
    cancel_deploy: active ? "" : "no_active_deploy",
    rollback: rollback ? "" : "no_eligible_rollback_target",
  });
const serviceRow = (changes = {}) => ({
  service: {
    __typename: "Service",
    id: "srv-a",
    ownerId: "tea-a",
    name: "web",
    displayName: "Web",
    type: "web_service",
    runtime: "image",
    phase: "running",
    suspended: "not_suspended",
    replicas: 1,
    runningInstances: 1,
    runningPlan: "starter",
    revision: "rev-1",
    region: "fsn1",
    updatedAt: "2026-12-21T00:00:00Z",
    autoDeploy: false,
    ...changes,
  },
});
const label = (name) => translate(`safeActions.actions.${name}`);
// A blocked action's label carries its reason after the name.
const action = (f, name) =>
  f.root.container.queryAll(
    (node) =>
      node.type === "Pressable" &&
      (node.props.accessibilityLabel === name ||
        node.props.accessibilityLabel?.startsWith(`${name}. `)),
  )[0];
const press = (f, name) =>
  React.act(async () => action(f, name).props.onPress());
const disabled = (f, name) => action(f, name).props.disabled === true;
const pendingReads = (f, name) =>
  f.requests.filter((r) => r.operation.operationName === name);
const modals = (f) =>
  f.root.container.queryAll((node) => node.type === "Modal").length;
async function refuse(f, name, error) {
  const [request] = pendingReads(f, name);
  assert.ok(request, `Missing ${name}`);
  f.requests.splice(f.requests.indexOf(request), 1);
  await React.act(async () => {
    if (error instanceof Error) request.observer.error(error);
    else {
      request.observer.next({ data: null, errors: [error] });
      request.observer.complete();
    }
  });
}
function mockPollClock(t) {
  enableMockTimers(t, {
    apis: ["Date", "setTimeout", "setInterval"],
    now: 1_800_000_000_000,
  });
  // Apollo arms its poll from a setTimeout without a delay, which the mock
  // clock would never fire.
  const mockedTimeout = globalThis.setTimeout;
  globalThis.setTimeout = (callback, delay = 1, ...args) =>
    mockedTimeout(callback, delay, ...args);
}
/** Answers every outstanding decision read with the state the server is in. */
async function decisions(
  f,
  { suspended = false, deploying = false, rollback = false } = {},
) {
  for (const [name, field, rows] of [
    ["MobileServerActions", "serverActions", lifecycleRows(suspended)],
    ["MobileDeployActions", "deployActions", deployRows(deploying, rollback)],
  ]) {
    while (pendingReads(f, name).length)
      await replyNotification(f, name, { [field]: rows });
  }
}
async function openService(workspaces = ["tea-a"], grants = [], changes = {}) {
  const f = await fixture();
  await f.reply("MobileWorkspaces", workspaceData(workspaces));
  const access = capabilityData();
  for (const action of grants)
    access.viewerCapabilities.grants.push({
      action,
      outcome: "allowed",
      reason: null,
    });
  await f.reply("MobileViewerCapabilities", access);
  await f.update(() =>
    React.createElement(ServiceDetailScreen, { serviceId: "srv-a" }),
  );
  await replyNotification(f, "MobileServiceSupervision", serviceRow(changes));
  return f;
}
async function confirmAction(f, name) {
  await press(f, label(name));
  await press(f, translate("safeActions.confirm"));
}

test("an accepted action closes its dialog, shows progress, and keeps its result through the re-read", async () => {
  const f = await openService();
  try {
    await decisions(f);
    await confirmAction(f, "restartService");
    assert.equal(modals(f), 1);
    await replyNotification(f, "MobileRestartService", {
      restartServer: {
        __typename: "Deploy",
        id: "dep-b",
        serviceId: "srv-a",
        status: "created",
        createdAt: "2026-12-21T00:01:00Z",
      },
    });
    // Accepted, not yet converged.
    assert.equal(modals(f), 0);
    assert.ok(treeText(f.root).includes(translate("safeActions.accepted")));
    assert.equal(disabled(f, label("suspendService")), true);

    await replyNotification(
      f,
      "MobileServiceSupervision",
      serviceRow({ revision: "rev-2", updatedAt: "2026-12-21T00:01:00Z" }),
    );
    const success = translate("safeActions.feedback.success");
    assert.ok(!treeText(f.root).includes(translate("safeActions.accepted")));
    assert.ok(treeText(f.root).includes(success));
    // The refresh that follows the action is still in flight: the decisions
    // stay on screen and none can run.
    assert.ok(pendingReads(f, "MobileServerActions").length > 0);
    assert.equal(disabled(f, label("restartService")), true);
    await press(f, label("restartService"));
    assert.equal(modals(f), 0);
    await decisions(f);
    assert.ok(treeText(f.root).includes(success));
    assert.equal(disabled(f, label("restartService")), false);
    await press(f, translate("safeActions.dismiss"));
    assert.ok(!treeText(f.root).includes(success));
  } finally {
    await f.close();
  }
});

test("a refused action keeps the server's reason, also when the re-read fails", async () => {
  const reason = "service is suspended; resume it first";
  for (const [name, operation] of [
    ["restartService", "MobileRestartService"],
    ["triggerDeploy", "MobileTriggerDeploy"],
  ]) {
    const f = await openService();
    try {
      await decisions(f);
      await confirmAction(f, name);
      await refuse(f, operation, {
        message: reason,
        extensions: { errorCode: "CONFLICT", code: 409 },
      });
      const shown = () => {
        const text = treeText(f.root);
        return (
          text.includes(translate("safeActions.feedback.conflict")) &&
          text.includes(reason)
        );
      };
      assert.equal(modals(f), 0, name);
      assert.equal(shown(), true, name);
      for (const read of ["MobileServerActions", "MobileDeployActions"])
        while (pendingReads(f, read).length)
          await refuse(f, read, new Error("offline"));
      assert.equal(shown(), true, name);
      // Nobody could check, so nothing is offered and the page says so.
      assert.equal(action(f, label("restartService")), undefined);
      assert.ok(
        treeText(f.root).includes(
          translate("resourceActions.blocked.unavailable"),
        ),
      );
    } finally {
      await f.close();
    }
  }
});

test("only a coded server refusal has a reason to show", () => {
  const { serverReason } = require("../src/components/safe-action/executor");
  const refusal = (message, extensions) =>
    new CombinedGraphQLErrors({ errors: [{ message, extensions }] });
  assert.equal(
    serverReason(refusal("plan required", { errorCode: "PAYMENT_REQUIRED" })),
    "plan required",
  );
  assert.equal(
    serverReason(
      Object.assign(new Error("local"), {
        cause: refusal("billing hold", { errorCode: "CONFLICT" }),
      }),
    ),
    "billing hold",
  );
  assert.equal(
    serverReason(refusal("internal error", { errorCode: "INTERNAL" })),
    null,
  );
  assert.equal(serverReason(refusal("uncoded", {})), null);
  assert.equal(serverReason(new Error("Network request failed")), null);
});

test("a service suspended elsewhere offers Resume after one poll or a pull to refresh", async (t) => {
  mockPollClock(t);
  const suspended = serviceRow({
    suspended: "suspended",
    phase: "suspended",
  });
  const f = await openService();
  await React.act(async () => t.mock.timers.tick(1));
  try {
    await decisions(f);
    assert.equal(disabled(f, label("resumeService")), true);
    // Pull to refresh reads the decisions with the rest of the page.
    const pull = async () => {
      const [scroll] = f.root.container.queryAll(
        (node) => node.type === "ScrollView",
      );
      await React.act(async () =>
        scroll.props.refreshControl.props.onRefresh(),
      );
    };
    await pull();
    assert.equal(pendingReads(f, "MobileServerActions").length, 1);
    assert.equal(pendingReads(f, "MobileDeployActions").length, 1);
    // The decisions left before the suspension; the service came back after.
    const stale = pendingReads(f, "MobileServerActions")[0];
    await replyNotification(f, "MobileServiceSupervision", suspended);
    assert.ok(
      pendingReads(f, "MobileServerActions").some((r) => r !== stale),
      "a changed service must be asked about again",
    );
    await React.act(async () => {
      stale.observer.next({ data: { serverActions: lifecycleRows(false) } });
      stale.observer.complete();
    });
    f.requests.splice(f.requests.indexOf(stale), 1);
    assert.equal(disabled(f, label("restartService")), true);
    await decisions(f, { suspended: true });
    assert.equal(disabled(f, label("resumeService")), false);
    assert.equal(disabled(f, label("restartService")), true);
    assert.equal(disabled(f, label("suspendService")), true);

    // Resumed elsewhere: the next poll finds it.
    f.requests.length = 0;
    await React.act(async () => t.mock.timers.tick(25_000));
    await replyNotification(f, "MobileViewerCapabilities", capabilityData());
    await React.act(async () => t.mock.timers.tick(5_000));
    assert.ok(pendingReads(f, "MobileServerActions").length > 0);
    assert.ok(pendingReads(f, "MobileDeployActions").length > 0);
  } finally {
    await f.close();
    t.mock.timers.reset();
  }
});

test("the page asks about its own workspace, and never about its service in another one", async () => {
  const f = await openService(["tea-a", "tea-b"]);
  try {
    for (const name of ["MobileServerActions", "MobileDeployActions"])
      assert.equal(
        pendingReads(f, name)[0].operation.variables.ownerId,
        "tea-a",
      );
    await decisions(f);
    assert.ok(action(f, label("restartService")));
    await React.act(async () => f.observed.workspace.switchWorkspace("tea-b"));
    assert.equal(action(f, label("restartService")), undefined);
    await replyNotification(f, "MobileViewerCapabilities", capabilityData());
    assert.ok(treeText(f.root).includes(translate("service.notFoundTitle")));
    assert.deepEqual(pendingReads(f, "MobileServerActions"), []);
  } finally {
    await f.close();
  }
});

test("a datastore action's result survives the options changing under it", async () => {
  for (const kind of [
    {
      id: "dpg-a",
      screen: PostgresDetailScreen,
      idProp: "databaseId",
      read: ["MobilePostgresLifecycle", "database", "Database"],
      decisions: ["MobileDatabaseActions", "databaseActions"],
      suspend: ["MobileSuspendPostgres", "suspendDatabase"],
      resume: "resumeDatabase",
    },
    {
      id: "red-a",
      screen: KeyValueDetailScreen,
      idProp: "keyValueId",
      read: ["MobileKeyValueLifecycle", "keyValue", "KeyValue"],
      decisions: ["MobileKeyValueActions", "keyValueActions"],
      suspend: ["MobileSuspendKeyValue", "suspendKeyValue"],
      resume: "resumeKeyValue",
    },
  ]) {
    const [readName, readField, typename] = kind.read;
    const [decisionsName, decisionsField] = kind.decisions;
    const [suspendName, suspendField] = kind.suspend;
    const store = (changes = {}) => ({
      __typename: typename,
      id: kind.id,
      ownerId: "tea-a",
      name: "orders",
      status: "available",
      suspended: "not_suspended",
      version: "17",
      plan: "starter",
      region: "fsn1",
      updatedAt: "2026-12-21T00:00:00Z",
      ...changes,
    });
    const f = await fixture();
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    await f.update(() =>
      React.createElement(kind.screen, { [kind.idProp]: kind.id }),
    );
    try {
      await replyNotification(f, readName, { [readField]: store() });
      const [asked] = pendingReads(f, decisionsName);
      assert.equal(asked.operation.variables.ownerId, "tea-a");
      await replyNotification(f, decisionsName, {
        [decisionsField]: lifecycleRows(false),
      });
      await confirmAction(f, suspendField);
      const suspended = store({
        suspended: "suspended",
        status: "suspended",
        updatedAt: "2026-12-21T00:01:00Z",
      });
      await replyNotification(f, suspendName, { [suspendField]: suspended });
      assert.equal(modals(f), 0, typename);
      await replyNotification(f, readName, { [readField]: suspended });
      while (pendingReads(f, decisionsName).length)
        await replyNotification(f, decisionsName, {
          [decisionsField]: lifecycleRows(true),
        });
      assert.ok(
        treeText(f.root).includes(translate("safeActions.feedback.success")),
        typename,
      );
      assert.equal(disabled(f, label(kind.resume)), false, typename);
      assert.equal(disabled(f, label(suspendField)), true, typename);
    } finally {
      await f.close();
    }
  }
});

test("a suspended datastore's suspend row says it already is, in every language", async () => {
  for (const [screen, props, read, field, typename, reads, rows, suffix] of [
    [
      PostgresDetailScreen,
      { databaseId: "dpg-a" },
      "MobilePostgresLifecycle",
      "database",
      "Database",
      "MobileDatabaseActions",
      "databaseActions",
      "Database",
    ],
    [
      KeyValueDetailScreen,
      { keyValueId: "red-a" },
      "MobileKeyValueLifecycle",
      "keyValue",
      "KeyValue",
      "MobileKeyValueActions",
      "keyValueActions",
      "KeyValue",
    ],
  ])
    for (const language of Object.keys(translations)) {
      const f = await fixture();
      try {
        locale = language;
        await f.reply("MobileWorkspaces", workspaceData());
        await f.reply("MobileViewerCapabilities", capabilityData());
        await f.update(() => React.createElement(screen, props));
        await replyNotification(f, read, {
          [field]: {
            __typename: typename,
            id: Object.values(props)[0],
            ownerId: "tea-a",
            name: "orders",
            status: "suspended",
            suspended: "suspended",
            version: "17",
            plan: "free",
            region: "fsn1",
            updatedAt: "2026-12-21T00:00:00Z",
          },
        });
        await replyNotification(f, reads, { [rows]: lifecycleRows(true) });
        const sentence = translate("resourceActions.blocked.alreadySuspended");
        const suspend = action(f, label(`suspend${suffix}`));
        assert.equal(
          suspend.props.accessibilityLabel,
          `${label(`suspend${suffix}`)}. ${sentence}`,
        );
        assert.equal(suspend.props.disabled, true);
        assert.ok(treeText(f.root).includes(sentence), language);
        // A restart does wait for a resume.
        if (typename === "Database")
          assert.equal(
            action(f, label("restartDatabase")).props.accessibilityLabel,
            `${label("restartDatabase")}. ${translate("resourceActions.blocked.suspended")}`,
          );
      } finally {
        await f.close();
      }
    }
});

test("metric numbers on every card follow the chosen language", async () => {
  const {
    MetricSnapshots,
  } = require("../src/features/metrics/metric-snapshots");
  const {
    PostgresInsightsCard,
  } = require("../src/features/postgres/postgres-insights-card");
  const {
    KeyValueInsightsCard,
  } = require("../src/features/keyvalue/keyvalue-insights-card");
  const series = (unit, value) => [
    {
      __typename: "MetricSeries",
      unit,
      labels: [],
      values: [
        { __typename: "MetricValue", time: new Date().toISOString(), value },
      ],
    },
  ];
  const f = await fixture();
  try {
    locale = "de";
    await f.reply("MobileWorkspaces", workspaceData());
    const access = capabilityData();
    access.viewerCapabilities.grants.push({
      action: "can_view_activity",
      outcome: "allowed",
      reason: null,
    });
    await f.reply("MobileViewerCapabilities", access);
    await f.update(() =>
      React.createElement(
        React.Fragment,
        null,
        React.createElement(MetricSnapshots, {
          resourceId: "srv-a",
          instances: true,
        }),
        React.createElement(PostgresInsightsCard, {
          databaseId: "dpg-a",
          status: "available",
          suspended: "not_suspended",
        }),
        React.createElement(KeyValueInsightsCard, {
          resourceId: "red-a",
          status: "available",
          suspended: "not_suspended",
        }),
      ),
    );
    for (const [metric, unit, value] of [
      ["CPU", "cpu", 0.0002],
      ["MEMORY", "bytes", 1.5 * 1024 ** 2],
      ["BANDWIDTH", "MB", 2.5],
    ]) {
      const request = pendingReads(f, "MobileMetricSnapshot").find(
        (candidate) => candidate.operation.variables.name === metric,
      );
      assert.ok(request, metric);
      f.requests.splice(f.requests.indexOf(request), 1);
      await React.act(async () => {
        request.observer.next({
          data: {
            metrics: {
              __typename: "MetricsResult",
              series: series(unit, value),
            },
          },
        });
        request.observer.complete();
      });
    }
    await replyNotification(f, "MobilePostgresCapacity", {
      disk: series("bytes", 3.5 * 1024 ** 2),
      capacity: series("bytes", 4.5 * 1024 ** 3),
      connections: series("count", 1_234),
    });
    await replyNotification(f, "MobilePostgresSizes", {
      databaseSizes: {
        __typename: "DatabaseSizes",
        database: { __typename: "DatabaseSize", sizePretty: "7798 kB" },
        tables: [],
      },
    });
    await replyNotification(f, "MobilePostgresTableScans", {
      databaseTableScans: [
        {
          __typename: "DatabaseTableScan",
          schema: "public",
          name: "orders",
          seqScans: 12_345,
          indexScans: 23_456,
          deadRows: 34_567,
        },
      ],
    });
    await replyNotification(f, "MobileKeyValueInsights", {
      disk: series("bytes", 5.5 * 1024 ** 2),
      diskCapacity: series("bytes", 11 * 1024 ** 2),
      memory: series("bytes", 6.5 * 1024 ** 2),
      connections: series("count", 2_345),
    });
    const text = treeText(f.root);
    for (const shown of [
      "<0,001 Kerne",
      "1,5 MiB",
      "2,5 MiB",
      "3,5 MiB",
      "4,5 GiB",
      "1.234",
      "12.345",
      "23.456",
      "34.567",
      "5,5 MiB / 11,0 MiB (50,0\u00a0%)",
      "6,5 MiB",
      "2.345",
    ])
      assert.ok(text.includes(shown), `${shown} in ${text}`);
  } finally {
    await f.close();
  }
});

test("a deploy started elsewhere offers Cancel, and its result outlives the option", async () => {
  const f = await openService(["tea-a"], ["can_view_activity"]);
  const deploy = (id, status) => ({
    __typename: "Deploy",
    id,
    serviceId: "srv-a",
    status,
    trigger: "api",
    image: null,
    rollbackOf: null,
    commitId: null,
    commitMessage: null,
    commitCreatedAt: null,
    createdAt: "2026-12-21T00:00:00Z",
    updatedAt: "2026-12-21T00:00:00Z",
    startedAt: null,
    finishedAt: null,
    preDeployStatus: null,
    failureReason: null,
    buildAvailable: false,
  });
  const history = async (...deploys) =>
    replyNotification(f, "MobileDeployHistory", { deploys });
  try {
    await history(deploy("dep-a", "live"));
    await decisions(f);
    assert.equal(action(f, label("cancelDeploy")), undefined);
    const [scroll] = f.root.container.queryAll(
      (node) => node.type === "ScrollView",
    );
    await React.act(async () => scroll.props.refreshControl.props.onRefresh());
    await decisions(f);
    // Only the history read says it: that alone re-reads the decisions.
    await history(
      deploy("dep-b", "build_in_progress"),
      deploy("dep-a", "live"),
    );
    assert.ok(pendingReads(f, "MobileDeployActions").length > 0);
    await decisions(f, { deploying: true });
    await confirmAction(f, "cancelDeploy");
    await replyNotification(f, "MobileCancelDeploy", {
      cancelDeploy: {
        __typename: "Deploy",
        id: "dep-b",
        serviceId: "srv-a",
        status: "canceled",
        updatedAt: "2026-12-21T00:01:00Z",
        finishedAt: "2026-12-21T00:01:00Z",
      },
    });
    await history(deploy("dep-b", "canceled"), deploy("dep-a", "live"));
    await decisions(f);
    assert.equal(action(f, label("cancelDeploy")), undefined);
    assert.ok(
      treeText(f.root).includes(translate("safeActions.feedback.success")),
    );
  } finally {
    await f.close();
  }
});

test("a cron run started from the phone keeps its result through the re-read", async () => {
  const f = await openService(["tea-a"], ["can_view_activity"], {
    type: "cron_job",
  });
  const rows = (active) => ({
    serverActions: [
      ...lifecycleRows(false),
      ...actionRows({
        cron_run_now: active ? "unavailable" : "",
        cron_cancel_run: active ? "" : "no_active_run",
      }),
    ],
  });
  const run = {
    __typename: "CronJobRun",
    id: "crr-a",
    status: "running",
    startedAt: "2026-12-21T00:01:00Z",
    finishedAt: null,
  };
  const answer = async (active) => {
    while (pendingReads(f, "MobileServerActions").length)
      await replyNotification(f, "MobileServerActions", rows(active));
    while (pendingReads(f, "MobileDeployActions").length)
      await replyNotification(f, "MobileDeployActions", {
        deployActions: deployRows(),
      });
  };
  const runNow = translate("cron.runNow");
  try {
    await replyNotification(f, "MobileCronRuns", { cronJobRuns: [] });
    await answer(false);
    await press(f, runNow);
    await press(f, translate("safeActions.confirm"));
    await replyNotification(f, "MobileRunCronJob", { runCronJob: run });
    assert.equal(modals(f), 0);
    await replyNotification(f, "MobileCronRuns", { cronJobRuns: [run] });
    assert.equal(disabled(f, runNow), true);
    await answer(true);
    assert.ok(action(f, translate("cron.cancelCurrent")));
    assert.ok(
      treeText(f.root).includes(translate("safeActions.feedback.success")),
    );
  } finally {
    await f.close();
  }
});

// --- An open screen keeps its place while access is checked again (w42-routine/m2) ---
const {
  AccessBoundary,
} = require("../src/features/capabilities/access-required-screen");
const {
  SessionsListScreen,
} = require("../src/features/agent-sessions/sessions-list-screen");

const restricted = () => translate("access.restrictedTitle");
const inputs = (f) =>
  f.root.container.queryAll((node) => node.type === "TextInput");
/** Where the session composer takes the task. */
const taskInput = (f) =>
  inputs(f).find(
    (node) =>
      node.props.placeholder ===
      translate("agentSessions.composer.promptPlaceholder"),
  );
const operations = (f) =>
  f.requests.map(({ operation }) => operation.operationName);
/** Leaves the app and returns, up to the re-check's first request. */
async function leaveAndReturn(f) {
  await appState("inactive");
  await appState("background");
  await appState("active");
  assert.deepEqual(operations(f), ["MobileWorkspaceAccess"]);
}
/** Types a log search and waits until it is sent. */
async function searchLogs(f, text) {
  await React.act(async () => inputs(f)[0].props.onChangeText(text));
  await React.act(() => new Promise((resolve) => setTimeout(resolve, 310)));
}
async function openLogs(workspaces) {
  const reads = { histories: [], streams: [] };
  const line = (second) => ({
    id: `line-${second}`,
    message: `private line ${second}`,
    timestamp: `2026-12-21T12:00:0${second}Z`,
    labels: [],
  });
  const session = new LogSession({
    history: async (filters) => {
      reads.histories.push(filters);
      return { logs: [line(reads.histories.length)], hasMore: false };
    },
    subscribe: async (filters) => {
      const stream = { filters, closed: false };
      reads.streams.push(stream);
      return { close: () => (stream.closed = true) };
    },
  });
  const f = await fixture(() =>
    React.createElement(
      AccessBoundary,
      { action: "can_view_logs" },
      React.createElement(LogViewer, { resource: "srv-a", session }),
    ),
  );
  await f.reply("MobileWorkspaces", workspaceData(workspaces));
  await f.reply("MobileViewerCapabilities", capabilityData());
  await searchLogs(f, "private");
  await press(f, translate("logs.pause"));
  return { f, reads, session };
}
function assertLogsKept(f) {
  assert.equal(inputs(f)[0].props.value, "private");
  assert.ok(button(f.root, translate("logs.follow")), "still paused");
}

test("logs keep their search, pause and lines while access is checked again", async () => {
  const { f, reads, session } = await openLogs();
  try {
    const before = reads.histories.length;
    await appState("inactive");
    // A system prompt over the app: the screen under it is as it was.
    assertLogsKept(f);
    assert.ok(treeText(f.root).includes(`private line ${before}`));
    assert.ok(!treeText(f.root).includes(restricted()));
    assert.ok(reads.streams.every((stream) => stream.closed));
    await leaveAndReturn(f);
    assert.ok(!treeText(f.root).includes(restricted()));
    assertLogsKept(f);
    assert.equal(reads.histories.length, before, "nothing is read unconfirmed");
    await f.reply("MobileWorkspaceAccess", accessData());
    assertLogsKept(f);
    assert.equal(reads.histories.length, before + 1);
    assert.equal(reads.histories.at(-1).text, "private");
    assert.equal(reads.streams.filter((stream) => !stream.closed).length, 1);
    assert.ok(treeText(f.root).includes(`private line ${before}`));
    // Still paused: the missed line is counted, and shown once following.
    assert.ok(!treeText(f.root).includes(`private line ${before + 1}`));
    assert.ok(treeText(f.root).includes(`${translate("logs.follow")} (1)`));
    await React.act(async () => session.setPaused(false));
    const text = treeText(f.root);
    assert.ok(text.includes(`private line ${before}`), text);
    assert.ok(text.includes(`private line ${before + 1}`), text);
  } finally {
    await f.close();
  }
});

test("every log filter opens a stream only where bex-api has one, and Pre-deploy and Build read on without", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const streams = JSON.parse(
    fs.readFileSync(
      path.resolve(
        __dirname,
        "../../lego/backend/internal/logs/testdata/live-tail-types.json",
      ),
      "utf8",
    ),
  );
  let opened = [];
  let lines = [];
  let stream;
  const session = new LogSession({
    history: async () => ({ logs: lines, hasMore: false }),
    subscribe: async ({ types }, callbacks) => {
      opened.push(types?.join() ?? "all");
      stream = callbacks;
      return { close: () => undefined };
    },
  });
  const f = await fixture(() =>
    React.createElement(LogViewer, { resource: "srv-a", session }),
  );
  const status = () =>
    f.root.container
      .queryAll((node) => node.type === "Text")
      .map((node) => node.children.join(""));
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    const offered = Object.keys(translate("logs.type"));
    const chips = offered.filter((type) =>
      button(f.root, translate(`logs.type.${type}`)),
    );
    assert.deepEqual(chips, offered);
    // The view opens on All, so it comes last.
    for (const type of [...chips.filter((name) => name !== "all"), "all"]) {
      opened = [];
      await press(f, translate(`logs.type.${type}`));
      const live = streams[type] ?? type === "all";
      if (type === "build") {
        assert.ok(!status().includes(translate("logs.phase.live")));
        await React.act(async () => t.mock.timers.tick(4_000));
      }
      assert.deepEqual(opened, live ? [type] : [], type);
      assert.equal(status().includes(translate("logs.phase.live")), live, type);
    }

    await press(f, translate("logs.type.predeploy"));
    assert.ok(status().includes(translate("logs.phase.polling")));
    assert.ok(!status().includes(translate("logs.unavailable")));
    lines = [
      {
        id: "step",
        message: "migrating",
        timestamp: "2026-12-23T12:00:00Z",
        labels: [],
      },
    ];
    await React.act(async () => t.mock.timers.tick(5_000));
    assert.ok(treeText(f.root).includes("migrating"));
    lines = null;
    await React.act(async () => t.mock.timers.tick(5_000));
    assert.ok(treeText(f.root).includes("migrating"));
    assert.ok(status().includes(translate("logs.unavailable")));

    lines = [];
    await press(f, translate("logs.type.build"));
    const [noBuild] = new SSEParser().feed(
      'event: error\ndata: "no running build is available to follow"\n\n',
    );
    await React.act(async () => stream.onError(noBuild.error));
    assert.ok(status().includes(translate("logs.phase.polling")));
    assert.ok(!status().includes(translate("logs.unavailable")));
  } finally {
    await f.close();
  }
});

test("log search waits for a pause in typing and keeps the lines until the results are in", async (t) => {
  t.mock.timers.enable({
    apis: ["Date", "setTimeout"],
    now: 1_800_000_000_000,
  });
  const histories = [];
  let tails = 0;
  const session = new LogSession({
    history: (filters) =>
      new Promise((resolve, reject) => {
        histories.push({
          filters,
          fail: () => reject(new Error("lost")),
          answer: (message) =>
            resolve({
              logs: [
                {
                  id: message,
                  message,
                  timestamp: "2026-12-21T12:00:00Z",
                  labels: [],
                },
              ],
              hasMore: false,
            }),
        });
      }),
    subscribe: async () => {
      tails += 1;
      return { close: () => undefined };
    },
  });
  const f = await fixture(() =>
    React.createElement(LogViewer, { resource: "srv-a", session }),
  );
  const type = (text) =>
    React.act(async () => inputs(f)[0].props.onChangeText(text));
  const wait = (ms) => React.act(async () => t.mock.timers.tick(ms));
  const last = (method, message) =>
    React.act(async () => histories.at(-1)[method](message));
  const shows = (text) => treeText(f.root).includes(text);
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    assert.equal(histories.length, 1, "the first load does not wait");
    await last("answer", "first result");

    for (const text of ["t", "ti", "tim", "time", "timeo", "timeou"]) {
      await type(text);
      await wait(299);
    }
    await type("timeout");
    await wait(299);
    assert.equal(histories.length, 1);
    await wait(1);
    assert.equal(histories.length, 2);
    assert.equal(histories[1].filters.text, "timeout");
    assert.ok(shows("first result"));
    assert.ok(shows(translate("logs.updating")));
    await last("answer", "timeout result");
    assert.ok(shows("timeout result"));
    assert.ok(!shows("first result"));
    assert.ok(!shows(translate("logs.updating")));
    assert.equal(tails, 2);

    await type("timeouts");
    await press(f, translate("logs.type.build"));
    assert.equal(histories.length, 3, "a type is applied at once");
    assert.deepEqual(histories[2].filters.types, ["build"]);
    assert.equal(histories[2].filters.text, "timeouts");
    assert.ok(!shows("timeout result"));
    await last("answer", "build result");
    await wait(300);
    assert.equal(histories.length, 3, "the text went with the type");

    await type("");
    assert.equal(histories.length, 4, "clearing the search does not wait");
    assert.equal(histories[3].filters.text, undefined);
    assert.ok(shows("build result"));
    await last("fail");
    assert.ok(!shows("build result"));
    assert.ok(shows(translate("logs.unavailable")));

    await type("late");
    await React.act(async () => dataBoundary.reset("tea-a"));
    await wait(1_000);
    assert.equal(histories.length, 4, "a reset drops the waiting search");
  } finally {
    await f.close();
    t.mock.timers.reset();
  }
});

test("a log search reads operators where lines have them, and an empty one says what to type", async () => {
  const reads = [];
  const streams = [];
  let refusal;
  const session = new LogSession({
    history: async (filters) => {
      reads.push(filters);
      if (refusal) throw classifyLogError(400, refusal);
      return { logs: [], hasMore: false };
    },
    subscribe: async (filters) => {
      streams.push(filters);
      return { close: () => undefined };
    },
  });
  const viewer = (requests) => () =>
    React.createElement(LogViewer, {
      resource: "srv-a",
      session,
      initialType: "app",
      requests,
    });
  const f = await fixture(viewer(true));
  const asked = (filters) =>
    Object.fromEntries(
      ["types", "text", "level", "method", "statusCode", "path", "instance"]
        .filter((name) => filters.at(-1)[name])
        .map((name) => [name, filters.at(-1)[name]]),
    );
  const shows = (key, values) =>
    treeText(f.root).includes(translate(`logs.${key}`, values));
  const requestOperators = "level, method, status_code, host, path, instance";
  const requestHint = { type: translate("logs.type.request") };
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    assert.ok(shows("empty"), "no search, no advice");
    assert.ok(!shows("emptySearch"));
    assert.ok(inputs(f)[0].props.placeholder.includes("level:error"));

    // App lines have a level and an instance. A path stays text, and the
    // screen says where to search for it.
    await searchLogs(f, "level:error instance:18cfc path:/zzz* boom");
    const onApp = {
      types: ["app"],
      text: "path:/zzz* boom",
      level: ["error"],
      instance: ["srv-a-18cfc"],
    };
    assert.deepEqual(asked(reads), onApp);
    assert.deepEqual(asked(streams), onApp);
    assert.ok(shows("emptySearch"));
    assert.ok(
      shows("searchHelp", {
        fields: "level, instance",
        example: "level:error",
      }),
    );
    assert.ok(shows("searchRequests", requestHint));

    await searchLogs(f, "status_code:404 method:POST path:/zzz*");
    for (const [chip, types] of [
      ["request", { types: ["request"] }],
      ["all", {}],
    ]) {
      await press(f, translate(`logs.type.${chip}`));
      const onRequests = {
        ...types,
        method: ["POST"],
        statusCode: ["404"],
        path: ["/zzz*"],
      };
      assert.deepEqual(asked(reads), onRequests);
      assert.deepEqual(asked(streams), onRequests);
      assert.ok(
        shows("searchHelp", {
          fields: requestOperators,
          example: "path:/orders*",
        }),
      );
      assert.ok(!shows("searchRequests", requestHint));
      assert.ok(inputs(f)[0].props.placeholder.includes("path:/orders*"));
    }

    // A build line names no instance.
    await searchLogs(f, "level:error instance:18cfc");
    await press(f, translate("logs.type.build"));
    assert.deepEqual(asked(reads), {
      types: ["build"],
      text: "instance:18cfc",
      level: ["error"],
    });

    refusal =
      "bad request: invalid path filter: a /…/ value must be an RE2 regular expression (missing closing ])";
    await press(f, translate("logs.type.all"));
    await searchLogs(f, "path:/[/");
    assert.ok(shows("invalidSearch"));
    assert.ok(!shows("unavailable"));
    refusal = undefined;

    // A service or a plan without request lines is not sent to look there.
    await f.update(viewer(false));
    await searchLogs(f, "path:/zzz");
    assert.deepEqual(asked(reads), { text: "path:/zzz" });
    assert.ok(shows("emptySearch"));
    assert.ok(!shows("searchRequests", requestHint));
  } finally {
    await f.close();
  }
});

test("a screen whose access was lost closes after the check, and reads nothing before it", async () => {
  const { f, reads, session } = await openLogs();
  try {
    const before = reads.histories.length;
    await leaveAndReturn(f);
    await f.reply("MobileWorkspaceAccess", accessData("denied"));
    assert.equal(reads.histories.length, before);
    assert.equal(inputs(f).length, 0);
    assert.deepEqual(session.snapshot().lines, []);
    assert.ok(!treeText(f.root).includes("private line"));
    assert.ok(treeText(f.root).includes(translate("access.cannotOpen")));
    assert.deepEqual(announcements, [translate("access.changed")]);
    assert.deepEqual(routes, ["/"]);
  } finally {
    await f.close();
  }
});

test("another workspace does not inherit the open screen", async () => {
  const { f, reads, session } = await openLogs(["tea-a", "tea-b"]);
  try {
    const before = reads.histories.length;
    await React.act(async () => f.observed.workspace.switchWorkspace("tea-b"));
    assert.equal(inputs(f).length, 0);
    assert.deepEqual(session.snapshot().lines, []);
    assert.equal(reads.histories.length, before);
    // Removed from the workspace while the app was away: the same.
    await f.reply("MobileViewerCapabilities", capabilityData());
    assert.equal(inputs(f)[0].props.value, "");
    await leaveAndReturn(f);
    await f.reply("MobileWorkspaceAccess", accessData(undefined, ["tea-a"]));
    assert.equal(f.observed.workspace.status, "choose");
    assert.equal(inputs(f).length, 0);
  } finally {
    await f.close();
  }
});

test("a check that fails covers the screen, and a later one gives it back", async () => {
  const { f, reads } = await openLogs();
  const covered = () =>
    f.root.container.queryAll(
      (node) =>
        node.type === "View" && node.props.accessibilityElementsHidden === true,
    ).length === 1 && treeText(f.root).includes(restricted());
  try {
    await connection("offline");
    assert.ok(covered(), "offline");
    assert.ok(treeText(f.root).includes(translate("access.offline")));
    await connection("online");
    const before = reads.histories.length;
    // The first request after a return often fails.
    const membership = f.requests.shift();
    await React.act(async () => membership.observer.error(new Error("lost")));
    assert.equal(f.observed.workspace.status, "ready");
    assert.ok(covered(), "failed");
    assert.ok(treeText(f.root).includes(translate("access.unavailable")));
    const [retry] = f.root.container.queryAll(
      (node) =>
        node.props.onPress &&
        treeText({ container: node }).trim() === translate("auth.retry"),
    );
    await React.act(async () => retry.props.onPress());
    assert.ok(covered(), "a retry does not flash the screen");
    assert.equal(reads.histories.length, before);
    await f.reply("MobileWorkspaceAccess", accessData());
    assert.ok(!covered());
    assertLogsKept(f);
  } finally {
    await f.close();
  }
});

test("a task typed in the session composer survives leaving the app", async () => {
  const f = await fixture(() => React.createElement(SessionsListScreen));
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    await replyNotification(f, "MobileAgentSessions", { agentSessions: [] });
    await press(f, translate("agentSessions.composer.new"));
    await replyNotification(f, "MobileAgentSessionCapabilities", {
      agentSessionCapabilities: {
        __typename: "AgentSessionCapabilities",
        enabled: true,
        ready: true,
        githubConnected: true,
        githubConnectUrl: null,
        githubInstallUrl: null,
        modelKeyConfigured: true,
        missing: [],
        agents: [],
        templates: [],
        defaultTemplate: null,
        blockers: [],
      },
    });
    await replyNotification(f, "MobileAgentRepos", { repos: [] });
    await React.act(async () =>
      taskInput(f).props.onChangeText("fix the flaky test"),
    );
    await leaveAndReturn(f);
    assert.equal(taskInput(f).props.value, "fix the flaky test");
    await f.reply("MobileWorkspaceAccess", accessData());
    assert.equal(taskInput(f).props.value, "fix the flaky test");
    assert.deepEqual(operations(f), [
      "MobileAgentSessionCapabilities",
      "MobileAgentRepos",
      "MobileAgentSessions",
    ]);
  } finally {
    await f.close();
  }
});

// --- The activity timeline (w42-routine/m2) ---
const minuteOf = (minute) =>
  new Date(Date.UTC(2026, 11, 21, 8, minute)).toISOString();
const eventRow = (minute, type = "service_suspended") => ({
  __typename: "ServiceEvent",
  id: `evt-${minute}`,
  cursor: `cursor-${minute}`,
  type,
  timestamp: minuteOf(minute),
  details: null,
});
const deployRow = (minute) => ({
  __typename: "Deploy",
  id: `dep-${minute}`,
  serviceId: "srv-a",
  status: "live",
  trigger: null,
  image: null,
  rollbackOf: null,
  commitId: null,
  commitMessage: null,
  commitCreatedAt: null,
  createdAt: minuteOf(minute),
  updatedAt: minuteOf(minute),
  startedAt: null,
  finishedAt: null,
  preDeployStatus: null,
  failureReason: null,
  buildAvailable: null,
});
const countdown = (from, to) =>
  Array.from({ length: from - to + 1 }, (_, index) => from - index);
/** A server with these events and deploys, newest first. */
function activityServer(f) {
  const lists = { MobileServiceEvents: [], MobileDeployHistory: [] };
  return {
    lists,
    answer: async () => {
      for (;;) {
        const request = f.requests.find(
          (r) => lists[r.operation.operationName] !== undefined,
        );
        if (!request) return;
        const name = request.operation.operationName;
        const { cursor } = request.operation.variables;
        const start = cursor
          ? lists[name].findIndex(
              (row) => row.cursor === cursor || row.id === cursor,
            ) + 1
          : 0;
        // Without a start time the server answers the last hour only, and these
        // events are older.
        const asked =
          name !== "MobileServiceEvents" ||
          print(request.operation.query).includes("startTime:");
        const page = (asked ? lists[name] : []).slice(
          start,
          start + request.operation.variables.limit,
        );
        f.requests.splice(f.requests.indexOf(request), 1);
        await React.act(async () => {
          request.observer.next({
            data:
              name === "MobileServiceEvents"
                ? { serviceEvents: page }
                : { deploys: page },
          });
          request.observer.complete();
        });
      }
    },
  };
}
const {
  useServiceActivity,
} = require("../src/features/services/use-service-activity");
async function openActivity(events, deploys) {
  const f = await fixture();
  await f.reply("MobileWorkspaces", workspaceData());
  await f.reply("MobileViewerCapabilities", everyGrant());
  const server = activityServer(f);
  server.lists.MobileServiceEvents = events.map((m) => eventRow(m));
  server.lists.MobileDeployHistory = deploys.map(deployRow);
  const seen = {};
  function Activity() {
    seen.activity = useServiceActivity({
      serviceId: "srv-a",
      access: { open: true, active: true },
      pollInterval: 0,
    });
    return null;
  }
  await f.update(() => React.createElement(Activity));
  await server.answer();
  return {
    f,
    server,
    keys: () => seen.activity.timeline.map((item) => item.key),
    hasMore: () => seen.activity.hasMore,
    act: async (name, answer = server.answer) => {
      let done;
      await React.act(async () => {
        done = seen.activity[name]().catch(() => undefined);
      });
      await answer();
      await React.act(async () => done);
    },
  };
}
const eventKeys = (from, to) =>
  countdown(from, to).map((minute) => `event:evt-${minute}`);

test("events that arrive after earlier activity was loaded leave no hole", async () => {
  const a = await openActivity(countdown(50, 11), []);
  try {
    assert.deepEqual(a.keys(), eventKeys(50, 31));
    await a.act("loadMore");
    assert.deepEqual(a.keys(), eventKeys(50, 11));
    for (const newest of [52, 58]) {
      a.server.lists.MobileServiceEvents = countdown(newest, 11).map((m) =>
        eventRow(m),
      );
      await a.act("refetch");
      assert.deepEqual(a.keys(), eventKeys(newest, 11));
    }
    // More than a page since the last read: the pages in between are read too.
    a.server.lists.MobileServiceEvents = countdown(103, 11).map((m) =>
      eventRow(m),
    );
    await a.act("refetch");
    assert.deepEqual(a.keys(), eventKeys(103, 11));
  } finally {
    await a.f.close();
  }
});

test("the timeline ends where one of its lists has not been loaded yet", async () => {
  // Deploys reach back to minute 1, the first page of events to minute 31.
  const a = await openActivity(countdown(50, 11), [45, 20, 1]);
  try {
    // Rows of one minute: the deploy sorts first.
    const shown = [...eventKeys(50, 46), "deploy:dep-45", ...eventKeys(45, 31)];
    assert.deepEqual(a.keys(), shown);
    assert.equal(a.hasMore(), true);
    await a.act("loadMore");
    await a.act("loadMore");
    assert.equal(a.hasMore(), false);
    assert.equal(a.keys().length, 43);
    assert.equal(a.keys().at(-1), "deploy:dep-1");
  } finally {
    await a.f.close();
  }
});

test("nothing earlier means no button to load it, and a failed page keeps it", async () => {
  const short = await openActivity(countdown(12, 1), [5]);
  try {
    assert.equal(short.hasMore(), false);
  } finally {
    await short.f.close();
  }
  const a = await openActivity(countdown(50, 11), []);
  try {
    await a.act("loadMore", async () =>
      refuse(a.f, "MobileServiceEvents", new Error("connection lost")),
    );
    assert.deepEqual(a.keys(), eventKeys(50, 31));
    assert.equal(a.hasMore(), true);
    await a.act("loadMore");
    assert.deepEqual(a.keys(), eventKeys(50, 11));
    assert.equal(a.hasMore(), false);
  } finally {
    await a.f.close();
  }
});

const { formatTimestamp } = require("../src/common/format-util");
/** Every text under `node`, one line each. */
const lines = (node) =>
  node
    .queryAll((child) => child.type === "Text")
    .map((text) => text.children.join(""));

test("the rollback and cancel dialogs name the service and the version, and a rollback says that it turns auto-deploy off", async () => {
  const f = await openService(["tea-a"], ["can_view_activity"], {
    autoDeploy: true,
  });
  const time = (minute) => formatTimestamp(minuteOf(minute), locale);
  const dialog = () =>
    f.root.container
      .queryAll((node) => node.type === "Modal")
      .flatMap((modal) => modal.queryAll((node) => node.type === "ScrollView"))
      .flatMap(lines);
  const asks = (name, ...target) => [
    translate("safeActions.title"),
    translate("safeActions.message"),
    label(name),
    "Web",
    ...target,
    `${translate("workspace.current")}: tea-a`,
  ];
  const server = { deploying: true, rollback: true };
  try {
    await replyNotification(f, "MobileDeployHistory", {
      deploys: [
        {
          ...deployRow(30),
          status: "build_in_progress",
          image: "registry.example/web:v3",
        },
        deployRow(20),
        {
          ...deployRow(10),
          status: "deactivated",
          image: "registry.example/web:v1",
          commitId: "0123456789abcdef",
          commitMessage: "Fix the login page\n\nIt was blank.",
        },
      ],
    });
    await decisions(f, server);
    for (locale of Object.keys(translations)) {
      await f.update(() =>
        React.createElement(ServiceDetailScreen, { serviceId: "srv-a" }),
      );
      await press(f, label("rollbackDeploy"));
      assert.deepEqual(dialog(), [
        ...asks(
          "rollbackDeploy",
          translate("activity.rollbackTo", { deploy: "dep-10" }),
          "Fix the login page",
          time(10),
        ),
        translate("safeActions.autoDeployOff"),
      ]);
      await press(f, translate("safeActions.cancel"));
      await press(f, label("cancelDeploy"));
      assert.deepEqual(
        dialog(),
        asks("cancelDeploy", "dep-30", "registry.example/web:v3", time(30)),
      );
      await press(f, translate("safeActions.cancel"));
      assert.deepEqual(dialog(), []);
    }

    // Auto-deploy turned off elsewhere, with the dialog open.
    await press(f, label("rollbackDeploy"));
    const warned = dialog();
    const [page] = f.root.container.queryAll(
      (node) => node.type === "ScrollView",
    );
    await React.act(async () => page.props.refreshControl.props.onRefresh());
    await replyNotification(f, "MobileServiceSupervision", serviceRow());
    await decisions(f, server);
    assert.deepEqual(dialog(), warned.slice(0, -1));
  } finally {
    await f.close();
  }
});

test("a failed deploy and its event show the server's reason, and a rollback's row says that it is one", async () => {
  const f = await openService(["tea-a"], ["can_view_activity"]);
  const reason = "The container exited shortly after start (exit code 3).";
  const time = (minute) => formatTimestamp(minuteOf(minute), locale);
  const { deploy, rollbackTo } = translations.en.activity;
  const { status } = translations.en.vocabulary;
  try {
    await replyNotification(f, "MobileDeployHistory", {
      deploys: [
        { ...deployRow(30), rollbackOf: "dep-10" },
        { ...deployRow(20), status: "update_failed", failureReason: reason },
      ],
    });
    await replyNotification(f, "MobileServiceEvents", {
      serviceEvents: [
        {
          ...eventRow(21, "deploy_ended"),
          details: {
            __typename: "ServiceEventDetails",
            deployStatus: "failed",
            failureReason: reason,
          },
        },
      ],
    });
    const page = lines(f.root.container);
    assert.deepEqual(
      page.slice(page.indexOf(translate("activity.timelineTitle")) + 1),
      [
        [
          deploy,
          status.live,
          time(30),
          rollbackTo.replace("%{deploy}", "dep-10"),
        ],
        [
          translate("events.types.deploy_ended"),
          status.failed,
          time(21),
          reason,
        ],
        [deploy, status.update_failed, time(20), reason],
      ].flat(),
    );
  } finally {
    await f.close();
  }
});

test("a cron run's outcome is on its event and has its color, there and in the history", async () => {
  const { StyleSheet } = adapters["react-native"];
  const { colorTheme } = require("../src/common/theme").themes.light;
  const f = await openService(["tea-a"], ["can_view_activity"], {
    type: "cron_job",
  });
  const time = (minute) => formatTimestamp(minuteOf(minute), locale);
  const { types, reason, branchTransition } = translations.en.events;
  const vocabulary = translations.en.vocabulary;
  const history = translations.en.cron.status;
  // bex-api sends "" for each text that an event does not have.
  const event = (minute, type, details) => ({
    ...eventRow(minute, type),
    details: {
      __typename: "ServiceEventDetails",
      deployStatus: "",
      status: "",
      failureReason: "",
      reasonCode: "",
      branchFrom: "",
      branchTo: "",
      ...details,
    },
  });
  try {
    await replyNotification(f, "MobileCronRuns", {
      cronJobRuns: ["running", "unsuccessful", "canceled", "successful"].map(
        (status, number) => cronRun(number, status),
      ),
    });
    await replyNotification(f, "MobileDeployHistory", { deploys: [] });
    await replyNotification(f, "MobileServiceEvents", {
      serviceEvents: [
        event(24, "cron_job_run_started"),
        event(23, "cron_job_run_ended", {
          status: "failed",
          reasonCode: "non_zero_exit",
        }),
        event(22, "cron_job_run_ended", { status: "canceled" }),
        event(21, "cron_job_run_ended", { status: "succeeded" }),
        event(20, "branch_deleted", { branchFrom: "feature" }),
      ],
    });
    const page = lines(f.root.container);
    const ended = types.cron_job_run_ended;
    assert.deepEqual(
      page.slice(page.indexOf(translate("activity.timelineTitle")) + 1),
      [
        [types.cron_job_run_started, time(24)],
        [
          ended,
          vocabulary.status.failed,
          time(23),
          reason.replace("%{reason}", vocabulary.reason.non_zero_exit),
        ],
        [ended, vocabulary.status.canceled, time(22)],
        [ended, vocabulary.status.succeeded, time(21)],
        [
          types.branch_deleted,
          time(20),
          branchTransition.replace("%{from}", "feature").replace("%{to}", "—"),
        ],
      ].flat(),
    );
    const outcomes = [vocabulary.status, history].flatMap(Object.values);
    assert.deepEqual(
      f.root.container
        .queryAll((node) => node.type === "Text")
        .slice(page.indexOf(translate("cron.title")))
        .map((text) => [
          text.children.join(""),
          StyleSheet.flatten(text.props.style).color,
        ])
        .filter(([text]) => outcomes.includes(text)),
      [
        [history.running, colorTheme.warning],
        [history.failed, colorTheme.error],
        [history.canceled, colorTheme.mutedForeground],
        [history.successful, colorTheme.success],
        [vocabulary.status.failed, colorTheme.error],
        [vocabulary.status.canceled, colorTheme.mutedForeground],
        [vocabulary.status.succeeded, colorTheme.success],
      ],
    );
  } finally {
    await f.close();
  }
});

test("a service page names its type and status in the chosen language", async () => {
  const f = await fixture(() =>
    React.createElement(
      AccessBoundary,
      null,
      React.createElement(ServiceDetailScreen, { serviceId: "srv-a" }),
    ),
  );
  try {
    locale = "zh";
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    await replyNotification(f, "MobileServiceSupervision", serviceRow());
    const text = treeText(f.root);
    for (const word of [
      translations.zh.vocabulary.serviceType.web_service,
      translations.zh.vocabulary.status.running,
    ])
      assert.ok(text.includes(word), `${word} in ${text}`);
    assert.ok(!text.includes("Running"), text);
  } finally {
    await f.close();
  }
});

test("a service page re-reads everything once after a return, without an error", async () => {
  const f = await fixture(() =>
    React.createElement(
      AccessBoundary,
      null,
      React.createElement(ServiceDetailScreen, { serviceId: "srv-a" }),
    ),
  );
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    await replyNotification(f, "MobileServiceSupervision", serviceRow());
    await decisions(f);
    const settled = () => {
      const text = treeText(f.root);
      assert.ok(text.includes("Web"), text);
      assert.ok(action(f, label("restartService")), "the actions stay");
      assert.ok(!text.includes(translate("service.partialError")), text);
      assert.ok(!text.includes(translate("access.checking")), text);
      assert.ok(!text.includes(translate("access.unavailable")), text);
      assert.ok(!text.includes(restricted()), text);
    };
    settled();
    // A system prompt over the app: it stays in view.
    await appState("inactive");
    settled();
    await leaveAndReturn(f);
    settled();
    assert.equal(disabled(f, label("restartService")), true);
    await f.reply("MobileWorkspaceAccess", accessData());
    settled();
    assert.deepEqual(operations(f).sort(), [
      "MobileDeployActions",
      "MobileServerActions",
      "MobileServiceSupervision",
    ]);
    await replyNotification(f, "MobileServiceSupervision", serviceRow());
    await decisions(f);
    assert.equal(disabled(f, label("restartService")), false);
  } finally {
    await f.close();
  }
});

// --- Sign-in, log times and a missing service (w42-routine/001) ---
test("canceling sign-in returns to the plain screen; a failure still says so", async () => {
  const { default: SignInScreen } = require("../app/sign-in");
  const { InviteScreen } = require("../src/features/invites/invite-screen");
  const { AuthFailure } = require("../src/features/auth/errors");
  let outcome;
  auth = {
    state: { status: "signedOut" },
    signIn: () => Promise.reject(outcome),
  };
  for (const [Screen, area, actionKey] of [
    [SignInScreen, "auth", "auth.signInAction"],
    [InviteScreen, "invite", "invite.signIn"],
  ]) {
    const f = await fixture(() => React.createElement(Screen));
    const attempt = async (error) => {
      outcome = error;
      await press(f, translate(actionKey));
      assert.equal(disabled(f, translate(actionKey)), false);
      return treeText(f.root);
    };
    try {
      for (const [error, shown, hidden] of [
        [new AuthFailure("cancelled"), "signInBody", "signInError"],
        [new AuthFailure("offline"), "signInError", "signInBody"],
        [new Error("unexpected"), "signInError", "signInBody"],
        // A cancel after a failure clears the failure.
        [new AuthFailure("cancelled"), "signInBody", "signInError"],
      ]) {
        const text = await attempt(error);
        assert.ok(text.includes(translate(`${area}.${shown}`)), text);
        assert.ok(!text.includes(translate(`${area}.${hidden}`)), text);
      }
    } finally {
      await f.close();
    }
  }
  auth = {};
});

test("a full-screen message scrolls between margins, and every invitation has a way out", async () => {
  const { default: SignInScreen } = require("../app/sign-in");
  const { default: NotFound } = require("../app/+not-found");
  const { InviteScreen } = require("../src/features/invites/invite-screen");
  const { StyleSheet } = adapters["react-native"];
  const retryable = {
    status: "retryable",
    kind: "workspace",
    failure: "transport",
  };
  const back = "common.backToStatus";
  const later = ["invite.signIn", "invite.notNow"];
  // The last button of a case that has a target leads there, and does no more.
  const cases = [
    [SignInScreen, "signedOut", readyInvite, ["auth.signInAction"]],
    [NotFound, "signedOut", readyInvite, [back], "/"],
    [NotFound, "signedIn", readyInvite, [back], "/"],
    [InviteScreen, "signedOut", readyInvite, later, "/"],
    [InviteScreen, "expired", readyInvite, later, "/"],
    [InviteScreen, "signedIn", readyInvite, ["invite.accept", back], "/"],
    [InviteScreen, "signedIn", retryable, ["invite.retry", back], "/"],
  ];
  for (const state of [
    { status: "terminal", failure: "invalid" },
    { status: "empty" },
  ]) {
    cases.push(
      [InviteScreen, "signedOut", state, ["auth.signInAction"], "/"],
      [InviteScreen, "expired", state, ["auth.signInAction"], "/"],
      [InviteScreen, "signedIn", state, [back], "/"],
    );
  }
  try {
    for (const [Screen, status, state, buttonKeys, target] of cases) {
      auth = status === "signedIn" ? {} : { state: { status } };
      inviteState = state;
      const f = await fixture(() => React.createElement(Screen));
      const name = `${Screen.name} ${status} ${state.status}`;
      try {
        const scrolls = f.root.container.queryAll(
          (node) => node.type === "ScrollView",
        );
        assert.equal(scrolls.length, 1, name);
        const [scroll] = scrolls;
        // Short content is centered; long content grows past the screen.
        const container = StyleSheet.flatten([
          scroll.props.contentContainerStyle,
        ]);
        assert.equal(container.flexGrow, 1, name);
        assert.equal(container.flex, undefined, name);
        assert.equal(container.justifyContent, "center", name);
        const [content] = scroll.children;
        const { paddingHorizontal } = StyleSheet.flatten([content.props.style]);
        assert.equal(paddingHorizontal, 16, name);
        const within = (type) =>
          scroll.queryAll((node) => node.type === type).length;
        const all = (type) =>
          f.root.container.queryAll((node) => node.type === type).length;
        assert.equal(within("Text"), all("Text"), name);
        assert.equal(within("Pressable"), buttonKeys.length, name);
        for (const key of buttonKeys)
          assert.equal(disabled(f, translate(key)), false, `${name} ${key}`);
        if (target) {
          await press(f, translate(buttonKeys.at(-1)));
          assert.deepEqual(routes, [target], name);
        }
      } finally {
        await f.close();
      }
    }
  } finally {
    auth = {};
    inviteState = readyInvite;
  }
});

test("a log line shows the device's local time, above the message at large text sizes", async () => {
  const { formatLogTime } = require("../src/features/logs/log-viewer");
  const zone = process.env.TZ;
  try {
    for (const [name, want] of [
      ["America/Los_Angeles", "20:12:05.007"],
      ["Asia/Kolkata", "09:42:05.007"],
    ]) {
      process.env.TZ = name;
      assert.equal(formatLogTime("2026-12-21T04:12:05.007Z"), want);
    }
    assert.equal(formatLogTime("not a time"), "not a time");
  } finally {
    if (zone === undefined) delete process.env.TZ;
    else process.env.TZ = zone;
  }

  const { StyleSheet } = adapters["react-native"];
  const layout = async (scale) => {
    fontScale = scale;
    const { f } = await openLogs();
    try {
      const message = f.root.container.queryAll(
        (node) => node.type === "Text" && node.props.selectable === true,
      )[0];
      const [time] = message.parent.children;
      return {
        line: StyleSheet.flatten([message.parent.props.style]),
        time: StyleSheet.flatten([time.props.style]),
      };
    } finally {
      fontScale = 1;
      await f.close();
    }
  };
  const normal = await layout(1);
  assert.equal(normal.line.flexDirection, "row");
  // Sized by its text, never narrower: nothing to wrap in.
  assert.equal(normal.time.width, undefined);
  assert.equal(normal.time.flexShrink, 0);
  assert.equal((await layout(3)).line.flexDirection, "column");
});

test("a missing service opens one not-found screen; an outage keeps the page and its refresh", async () => {
  const open = async () => {
    const f = await fixture();
    await f.reply("MobileWorkspaces", workspaceData());
    const access = capabilityData();
    access.viewerCapabilities.grants.push({
      action: "can_view_activity",
      outcome: "allowed",
      reason: null,
    });
    await f.reply("MobileViewerCapabilities", access);
    await f.update(() =>
      React.createElement(ServiceDetailScreen, { serviceId: "srv-a" }),
    );
    return f;
  };
  const cards = ["metrics.title", "logs.title", "activity.timelineTitle"];

  for (const extensions of [
    { code: "NOT_FOUND", errorCode: "NOT_FOUND" },
    { code: 404, errorCode: "NOT_FOUND" },
  ]) {
    const missing = await open();
    try {
      await refuse(missing, "MobileServiceSupervision", {
        message: "not found",
        extensions,
      });
      const text = treeText(missing.root);
      assert.ok(text.includes(translate("service.notFoundTitle")), text);
      for (const key of [...cards, "service.loadError"])
        assert.ok(!text.includes(translate(key)), key);
      await press(missing, translate("common.backToStatus"));
      assert.deepEqual(routes, ["/"]);
    } finally {
      await missing.close();
    }
  }

  const outage = await open();
  try {
    await refuse(
      outage,
      "MobileServiceSupervision",
      new Error("connection lost"),
    );
    const text = treeText(outage.root);
    assert.ok(text.includes(translate("service.loadError")), text);
    assert.ok(!text.includes(translate("service.notFoundTitle")), text);
    // Nobody knows yet whose service it is.
    for (const key of cards) assert.ok(!text.includes(translate(key)), key);
    assert.deepEqual(operations(outage), []);
    const [scroll] = outage.root.container.queryAll(
      (node) => node.props.refreshControl,
    );
    await React.act(async () => {
      scroll.props.refreshControl.props.onRefresh();
    });
    await replyNotification(outage, "MobileServiceSupervision", serviceRow());
    assert.ok(treeText(outage.root).includes("Web"));
    for (const key of cards)
      assert.ok(treeText(outage.root).includes(translate(key)), key);
  } finally {
    await outage.close();
  }
});

test("a missing database opens one not-found screen in every language; an outage keeps the page and its refresh", async () => {
  for (const [id, screen, idProp, readName, field, typename] of [
    [
      "dpg-a",
      PostgresDetailScreen,
      "databaseId",
      "MobilePostgresLifecycle",
      "database",
      "Database",
    ],
    [
      "red-a",
      KeyValueDetailScreen,
      "keyValueId",
      "MobileKeyValueLifecycle",
      "keyValue",
      "KeyValue",
    ],
  ]) {
    const open = async () => {
      const f = await fixture();
      await f.reply("MobileWorkspaces", workspaceData());
      await f.reply("MobileViewerCapabilities", capabilityData());
      await f.update(() => React.createElement(screen, { [idProp]: id }));
      return f;
    };
    const row = {
      __typename: typename,
      id,
      ownerId: "tea-a",
      name: "orders",
      status: "available",
      suspended: "not_suspended",
      version: "17",
      plan: "starter",
      region: "fsn1",
      updatedAt: "2026-12-21T00:00:00Z",
    };
    const gone = {
      message: "not found",
      extensions: { code: 404, errorCode: "NOT_FOUND" },
    };
    const page = ["datastores.overview", "safeActions.cardTitle"];
    const assertMissing = (f) => {
      const text = treeText(f.root);
      for (const key of ["datastores.notFoundTitle", "datastores.notFoundBody"])
        assert.ok(text.includes(translate(key)), text);
      for (const key of [...page, "datastores.loadError"])
        assert.ok(!text.includes(translate(key)), key);
    };

    for (const language of Object.keys(translations)) {
      const missing = await open();
      try {
        locale = language;
        await refuse(missing, readName, gone);
        assertMissing(missing);
        await press(missing, translate("common.backToStatus"));
        assert.deepEqual(routes, ["/"]);
      } finally {
        await missing.close();
      }
    }

    const outage = await open();
    try {
      await refuse(outage, readName, new Error("connection lost"));
      const text = treeText(outage.root);
      for (const key of [...page, "datastores.loadError"])
        assert.ok(text.includes(translate(key)), text);
      assert.ok(!text.includes(translate("datastores.notFoundTitle")), text);
      const pull = async () => {
        const [scroll] = outage.root.container.queryAll(
          (node) => node.props.refreshControl,
        );
        await React.act(async () => {
          scroll.props.refreshControl.props.onRefresh();
        });
      };
      await pull();
      await replyNotification(outage, readName, { [field]: row });
      assert.ok(treeText(outage.root).includes("orders"));
      // Deleted while its page is open.
      await pull();
      await refuse(outage, readName, gone);
      assertMissing(outage);
    } finally {
      await outage.close();
    }
  }
});

test("a suspended database's insights say so, and recover once it answers", async (t) => {
  mockPollClock(t);
  const row = (status, suspended = "not_suspended") => ({
    __typename: "Database",
    id: "dpg-a",
    ownerId: "tea-a",
    name: "orders",
    status,
    suspended,
    version: "17",
    plan: "free",
    region: "fsn1",
    updatedAt: "2026-12-21T00:00:00Z",
  });
  const reads = [
    ["MobilePostgresSizes", "databaseSizes"],
    ["MobilePostgresTableScans", "databaseTableScans"],
  ];
  const f = await fixture();
  // What production answers while the database runs no queries.
  const refuseReads = async (sentence) => {
    for (const [name, field] of reads) {
      const [request] = pendingReads(f, name);
      assert.ok(request, `Missing ${name}`);
      f.requests.splice(f.requests.indexOf(request), 1);
      await React.act(async () => {
        request.observer.next({
          data: { [field]: null },
          errors: [
            { message: `service unavailable: ${sentence}`, path: [field] },
          ],
        });
        request.observer.complete();
      });
    }
  };
  const answerReads = async () => {
    await replyNotification(f, "MobilePostgresSizes", {
      databaseSizes: {
        __typename: "DatabaseSizes",
        database: { __typename: "DatabaseSize", sizePretty: "7798 kB" },
        tables: [],
      },
    });
    await replyNotification(f, "MobilePostgresTableScans", {
      databaseTableScans: [],
    });
  };
  // Access is confirmed again within its 30 s, so the page keeps polling.
  const nextPoll = async () => {
    await React.act(async () => t.mock.timers.tick(25_000));
    await replyNotification(f, "MobileViewerCapabilities", capabilityData());
    await React.act(async () => t.mock.timers.tick(5_000));
  };
  const shows = (present, absent) => {
    const text = treeText(f.root);
    for (const key of present)
      assert.ok(text.includes(translate(`postgresInsights.${key}`)), text);
    for (const key of absent)
      assert.ok(!text.includes(translate(`postgresInsights.${key}`)), text);
  };
  const alerts = () =>
    f.root.container.queryAll(
      (node) => node.props.accessibilityRole === "alert",
    ).length;
  const failed = ["state.transport-error", "transportError"];
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    await f.update(() =>
      React.createElement(PostgresDetailScreen, { databaseId: "dpg-a" }),
    );
    await replyNotification(f, "MobilePostgresLifecycle", {
      database: row("available"),
    });
    await answerReads();
    shows(["connectionState.current"], failed);
    await React.act(async () => t.mock.timers.tick(1));

    // Suspended elsewhere: these reads learn it before the page's own read.
    await nextPoll();
    await refuseReads("database is suspended; resume it to run SQL");
    shows(
      ["state.suspended", "connectionState.suspended", "blocked.suspended"],
      [...failed, "noTableData"],
    );
    assert.equal(alerts(), 0);

    await replyNotification(f, "MobilePostgresLifecycle", {
      database: row("suspended", "suspended"),
    });
    shows(["connectionState.suspended", "blocked.suspended"], failed);

    // Resumed: it restarts first, and refuses until it serves.
    await nextPoll();
    await refuseReads("database is restarting; run SQL once it is available");
    await replyNotification(f, "MobilePostgresLifecycle", {
      database: row("config_restart"),
    });
    shows(["connectionState.starting", "blocked.starting"], failed);

    // The page's next read finds it back before the insights are read again:
    // no failure, and a new read without waiting for the poll after.
    await nextPoll();
    await refuseReads("database is restarting; run SQL once it is available");
    await replyNotification(f, "MobilePostgresLifecycle", {
      database: row("available"),
    });
    shows([], failed);
    await React.act(async () => t.mock.timers.tick(1));
    shows([], failed);
    await answerReads();
    shows(["connectionState.current"], [...failed, "blocked.starting"]);
    assert.ok(treeText(f.root).includes("7798 kB"));
  } finally {
    await f.close();
    t.mock.timers.reset();
  }
});

test("a resumed Key Value store reads as restarting until it is available", async () => {
  const { StyleSheet } = adapters["react-native"];
  const { colorTheme } = require("../src/common/theme").themes.light;
  const {
    KeyValueInsightsCard,
  } = require("../src/features/keyvalue/keyvalue-insights-card");
  const f = await fixture();
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    for (const [status, suspended, health, color] of [
      ["suspended", "suspended", "suspended", colorTheme.mutedForeground],
      ["config_restart", "not_suspended", "restarting", colorTheme.warning],
      ["available", "not_suspended", "available", colorTheme.success],
      ["not_a_status", "not_suspended", "unknown", colorTheme.mutedForeground],
    ]) {
      await f.update(() =>
        React.createElement(KeyValueInsightsCard, {
          resourceId: "red-a",
          status,
          suspended,
        }),
      );
      const label = translate(`keyValueInsights.health.${health}`);
      const [shown] = f.root.container.queryAll(
        (node) => node.type === "Text" && node.children.join("") === label,
      );
      assert.ok(shown, `${status}: ${treeText(f.root)}`);
      assert.equal(StyleSheet.flatten(shown.props.style).color, color, status);
    }
  } finally {
    await f.close();
  }
});

test("an unreachable server is still a connection error, also for a suspended database", async () => {
  for (const suspended of ["not_suspended", "suspended"]) {
    const f = await fixture();
    try {
      await f.reply("MobileWorkspaces", workspaceData());
      await f.reply("MobileViewerCapabilities", capabilityData());
      await f.update(() =>
        React.createElement(PostgresDetailScreen, { databaseId: "dpg-a" }),
      );
      await replyNotification(f, "MobilePostgresLifecycle", {
        database: {
          __typename: "Database",
          id: "dpg-a",
          ownerId: "tea-a",
          name: "orders",
          status: suspended === "suspended" ? "suspended" : "available",
          suspended,
          version: "17",
          plan: "free",
          region: "fsn1",
          updatedAt: "2026-12-21T00:00:00Z",
        },
      });
      for (const name of ["MobilePostgresSizes", "MobilePostgresTableScans"])
        await refuse(f, name, new Error("Network request failed"));
      const text = treeText(f.root);
      assert.ok(
        text.includes(translate("postgresInsights.state.transport-error")),
        text,
      );
    } finally {
      await f.close();
    }
  }
});

// --- Screens nobody can see ask for nothing (w5/m1154) ---
const {
  ResourceStatusScreen,
} = require("../src/features/resources/resource-status-screen");
const {
  SessionDetailScreen,
} = require("../src/features/agent-sessions/detail/session-detail-screen");
const { LazyTabScreen } = require("../src/components/lazy-tab-screen");
const h = React.createElement;

/** A navigator that keeps every visited screen mounted, as the native ones do. */
function navigator(router) {
  return navigation.createNavigatorFactory((props) => {
    const { state, descriptors, NavigationContent } =
      navigation.useNavigationBuilder(router, props);
    return h(
      NavigationContent,
      null,
      state.routes.map((route) =>
        h(
          navigation.NavigationProvider,
          {
            key: route.key,
            route,
            navigation: descriptors[route.key].navigation,
          },
          descriptors[route.key].render(),
        ),
      ),
    );
  })();
}
const everyGrant = () => ({
  viewerCapabilities: {
    fresh: true,
    grants: [
      "can_view",
      "can_view_logs",
      "can_operate",
      "can_create",
      "can_view_billing",
      "can_view_activity",
    ].map((action) => ({ action, outcome: "allowed", reason: null })),
  },
});
const usageAnswer = (kind = "instance_seconds", period = "2026-12") => ({
  usage: {
    __typename: "UsageSummary",
    period,
    coverage: {
      __typename: "UsageCoverage",
      state: "complete",
      through: "2026-12-21T10:00:00Z",
      degradedSources: [],
    },
    totals: [{ __typename: "UsageTotal", kind, total: 3_600 }],
  },
});
const statusAnswer = (name = "web") => ({
  services: [
    {
      __typename: "Service",
      id: "srv-a",
      ownerId: "tea-a",
      name,
      displayName: name,
      type: "web_service",
      runtime: "image",
      phase: "running",
      suspended: "not_suspended",
      projectId: null,
      updatedAt: "2026-12-21T00:00:00Z",
    },
  ],
  databases: [],
  keyValues: [],
  projects: [],
});
const cronRun = (number, status = "successful") => ({
  __typename: "CronJobRun",
  id: `crr-${number}`,
  status,
  startedAt: "2026-12-21T00:01:00Z",
  finishedAt: status === "running" ? null : "2026-12-21T00:02:00Z",
});
/** The background work of the app itself, whichever screen is in view. */
const APP_READS = ["MobileViewerCapabilities", "MobileNotificationInbox"];

/** What a healthy server says to each operation. */
const healthyAnswers = () => ({
  MobileWorkspaces: () => workspaceData(),
  MobileViewerCapabilities: everyGrant,
  MobileWorkspaceAccess: () => ({ ...workspaceData(), ...everyGrant() }),
  MobileResourceStatus: () => statusAnswer(),
  MobileUsageGlance: () => usageAnswer(),
  MobileReceivedInvites: () => ({
    viewerWorkspaceInvites: [],
    viewerOrganizationInvites: [],
  }),
  MobileAgentSessions: () => ({ agentSessions: [] }),
  MobileAgentSession: () => ({ agentSession: null }),
  MobileServiceSupervision: () => serviceRow({ type: "cron_job" }),
  MobileDeployHistory: () => ({ deploys: [] }),
  MobileServiceEvents: () => ({ serviceEvents: [] }),
  MobileMetricSnapshot: () => ({
    metrics: { __typename: "Metrics", series: [], degradedSources: [] },
  }),
  MobileServerActions: () => ({
    serverActions: [
      ...lifecycleRows(false),
      ...actionRows({ cron_run_now: "", cron_cancel_run: "no_active_run" }),
    ],
  }),
  MobileDeployActions: () => ({ deployActions: deployRows() }),
  MobileCronRuns: () => ({ cronJobRuns: [] }),
  MobileNotificationInbox: () => inboxData(),
});
/** What a healthy server says about a database and a Key Value store. */
const datastoreAnswers = (series = []) => {
  const store = (typename, id) => ({
    __typename: typename,
    id,
    ownerId: "tea-a",
    name: "orders",
    status: "available",
    suspended: "not_suspended",
    version: "17",
    plan: "starter",
    region: "fsn1",
    updatedAt: "2026-12-21T00:00:00Z",
  });
  return {
    MobilePostgresLifecycle: () => ({ database: store("Database", "dpg-a") }),
    MobileDatabaseActions: () => ({ databaseActions: lifecycleRows(false) }),
    MobilePostgresCapacity: () => ({
      disk: series,
      capacity: series,
      connections: series,
    }),
    MobilePostgresSizes: () => ({ databaseSizes: null }),
    MobilePostgresTableScans: () => ({ databaseTableScans: [] }),
    MobileKeyValueLifecycle: () => ({
      keyValue: { ...store("KeyValue", "red-a"), inMemory: false },
    }),
    MobileKeyValueActions: () => ({ keyValueActions: lifecycleRows(false) }),
    MobileKeyValueInsights: () => ({
      disk: series,
      diskCapacity: series,
      memory: series,
      connections: series,
    }),
  };
};
/** Answers what was asked until nothing is; returns what it was. */
async function answerAll(requests, answers) {
  const sent = [];
  while (requests.length) {
    const { operation, observer } = requests.shift();
    const name = operation.operationName;
    sent.push(operation);
    assert.ok(answers[name], `no answer for ${name}`);
    await React.act(async () => {
      const answer = answers[name](operation.variables);
      if (answer instanceof Error) return observer.error(answer);
      observer.next(answer.errors ? answer : { data: answer });
      observer.complete();
    });
  }
  return sent;
}

/**
 * The app's real screens in real navigators, over a server that answers at
 * once and a mocked clock: tabs (Status, Activity, Sessions), then a service,
 * a session or the logs on top. `answers` changes what the server says.
 */
async function openApp(t, { extra, changes } = {}) {
  mockPollClock(t);
  const answers = { ...healthyAnswers(), ...changes };
  const session = new LogSession({
    history: async () => ({ logs: [], hasMore: false }),
    subscribe: async () => ({ close: () => undefined }),
  });
  const Stack = navigator(StackRouter);
  const Tab = navigator(TabRouter);
  const tab = (element) => () => h(LazyTabScreen, null, element);
  const screens = {
    index: tab(h(AccessBoundary, null, h(ResourceStatusScreen))),
    activity: tab(
      h(AccessBoundary, null, h(ResourceStatusScreen, { activityOnly: true })),
    ),
    sessions: tab(h(SessionsListScreen)),
    tabs: () =>
      h(
        Tab.Navigator,
        null,
        ["index", "activity", "sessions"].map((name) =>
          h(Tab.Screen, { key: name, name }, screens[name]),
        ),
      ),
    service: () =>
      h(AccessBoundary, null, h(ServiceDetailScreen, { serviceId: "srv-a" })),
    session: () => h(SessionDetailScreen, { sessionId: "ags-a" }),
    database: () =>
      h(AccessBoundary, null, h(PostgresDetailScreen, { databaseId: "dpg-a" })),
    keyValue: () =>
      h(AccessBoundary, null, h(KeyValueDetailScreen, { keyValueId: "red-a" })),
    logs: () =>
      h(
        AccessBoundary,
        { action: "can_view_logs" },
        h(LogViewer, { resource: "srv-a", session }),
        extra ? h(extra) : null,
      ),
  };
  const ref = navigation.createNavigationContainerRef();
  const Root = React.memo(() =>
    h(
      navigation.BaseNavigationContainer,
      { ref },
      h(
        Stack.Navigator,
        null,
        ["tabs", "service", "session", "database", "keyValue", "logs"].map(
          (name) => h(Stack.Screen, { key: name, name }, screens[name]),
        ),
      ),
    ),
  );
  const f = await fixture(() => h(Root), true);
  let sent = [];
  /** Answers what was asked until nothing is. */
  const answer = async () => {
    for (const operation of await answerAll(f.requests, answers))
      sent.push(operation.operationName);
  };
  const run = async (seconds) => {
    for (let i = 0; i < seconds * 2; i += 1) {
      await answer();
      await React.act(async () => t.mock.timers.tick(500));
    }
    await answer();
  };
  const go = (type, name) =>
    React.act(async () =>
      ref.dispatch({ type, ...(name ? { payload: { name } } : {}) }),
    );
  await run(1);
  return {
    f,
    answers,
    answer,
    run,
    push: (name) => go("PUSH", name),
    tab: (name) => go("NAVIGATE", name),
    back: () => go("GO_BACK"),
    /** The operations sent since the last call, without the app's own. */
    asked: () => {
      const names = sent.filter((name) => !APP_READS.includes(name));
      sent = [];
      return names.sort();
    },
    pulling: () =>
      f.root.container
        .queryAll((node) => node.type === "ScrollView")
        .some((node) => node.props.refreshControl?.props.refreshing),
    spinners: () =>
      f.root.container.queryAll((node) => node.type === "ActivityIndicator")
        .length,
    close: async () => {
      await f.close();
      t.mock.timers.reset();
    },
  };
}
const SERVICE_READS = [
  "MobileCronRuns",
  "MobileDeployActions",
  "MobileDeployHistory",
  "MobileMetricSnapshot",
  "MobileServerActions",
  "MobileServerActions",
  "MobileServiceEvents",
  "MobileServiceSupervision",
];

test("with logs open, covered screens and other tabs ask for nothing, also when the app is reopened", async (t) => {
  const app = await openApp(t);
  try {
    for (const name of ["activity", "sessions", "index"]) {
      await app.tab(name);
      await app.run(1);
    }
    await app.push("service");
    await app.run(1);
    assert.deepEqual(
      [...new Set(app.asked())].filter((name) => SERVICE_READS.includes(name)),
      [...new Set(SERVICE_READS)],
      "every screen did load",
    );
    await app.push("logs");
    await app.run(120);
    assert.deepEqual(app.asked(), []);

    await appState("background");
    await app.run(3);
    await appState("active");
    await app.run(10);
    assert.deepEqual(app.asked(), ["MobileWorkspaceAccess"]);
    await connection("offline");
    await connection("online");
    await app.run(10);
    assert.deepEqual(app.asked(), ["MobileWorkspaceAccess"]);

    // The return the covered screens missed is caught up on, once each.
    await app.back();
    await app.answer();
    assert.deepEqual(app.asked(), SERVICE_READS);
    await app.back();
    await app.answer();
    assert.deepEqual(app.asked(), [
      "MobileReceivedInvites",
      "MobileResourceStatus",
      "MobileUsageGlance",
    ]);
  } finally {
    await app.close();
  }
});

test("a screen in view again keeps its content, reads once when it is older than one interval, and runs nothing before the answer", async (t) => {
  const app = await openApp(t);
  const { f } = app;
  const runNow = translate("cron.runNow");
  try {
    await app.push("service");
    await app.run(1);
    await app.push("logs");
    app.asked();
    await app.run(20);
    await app.back();
    await app.answer();
    assert.deepEqual(app.asked(), [], "read less than one interval ago");
    // The decisions kept from before run out before a full poll interval.
    for (let second = 0; second < 40; second += 1) {
      assert.equal(disabled(f, label("restartService")), false, `${second} s`);
      await app.run(1);
    }
    app.asked();

    await app.push("logs");
    await app.run(40);
    app.answers.MobileServiceSupervision = () =>
      serviceRow({ type: "cron_job", displayName: "Renamed" });
    const spinners = app.spinners();
    await app.back();
    assert.ok(treeText(f.root).includes("Web"));
    assert.equal(app.pulling(), false);
    assert.equal(app.spinners(), spinners);
    for (const name of [label("restartService"), runNow]) {
      assert.equal(disabled(f, name), true, name);
      await press(f, name);
    }
    assert.equal(modals(f), 0);
    await app.answer();
    assert.deepEqual(app.asked(), SERVICE_READS);
    assert.ok(treeText(f.root).includes("Renamed"));
    assert.equal(disabled(f, label("restartService")), false);

    // In view it polls as before.
    await app.run(31);
    assert.deepEqual([...new Set(app.asked())], [...new Set(SERVICE_READS)]);

    // Status: its age is real, an invite sent meanwhile appears.
    const age = () => treeText(f.root).includes(translate("freshness.stale"));
    app.answers.MobileReceivedInvites = () => ({
      viewerWorkspaceInvites: [
        {
          __typename: "ViewerWorkspaceInvite",
          id: "inv-a",
          workspaceId: "tea-b",
          workspaceName: "Second",
          inviterName: "Ann",
          inviterEmail: "ann@example.com",
        },
      ],
      viewerOrganizationInvites: [],
    });
    const before = app.spinners();
    await app.back();
    assert.equal(age(), true);
    assert.equal(app.pulling(), false);
    assert.equal(app.spinners(), before);
    await app.answer();
    assert.equal(age(), false);
    assert.ok(treeText(f.root).includes(translate("invite.received.title")));
  } finally {
    await app.close();
  }
});

test("a database and a Key Value store stop under another screen and catch up on return", async (t) => {
  const app = await openApp(t);
  Object.assign(app.answers, datastoreAnswers());
  try {
    for (const name of ["database", "keyValue"]) {
      await app.push(name);
      await app.run(1);
    }
    const spinners = app.spinners();
    await app.push("logs");
    app.asked();
    await app.run(120);
    assert.deepEqual(app.asked(), []);
    await app.back();
    assert.equal(app.pulling(), false);
    assert.equal(app.spinners(), spinners);
    assert.equal(disabled(app.f, label("suspendKeyValue")), true);
    await app.answer();
    assert.deepEqual(app.asked(), [
      "MobileKeyValueActions",
      "MobileKeyValueInsights",
      "MobileKeyValueLifecycle",
    ]);
    assert.equal(disabled(app.f, label("suspendKeyValue")), false);
    await app.back();
    await app.answer();
    assert.deepEqual(app.asked(), [
      "MobileDatabaseActions",
      "MobilePostgresCapacity",
      "MobilePostgresLifecycle",
      "MobilePostgresSizes",
      "MobilePostgresTableScans",
    ]);
  } finally {
    await app.close();
  }
});

test("a finished session is not read again on return, a running one is", async (t) => {
  const app = await openApp(t);
  const session = (phase) => () => ({
    agentSession: {
      __typename: "AgentSession",
      id: "ags-a",
      ownerId: "tea-a",
      phase,
      status: phase,
      repo: "acme/web",
      branch: "main",
      turns: 1,
      createdAt: "2026-12-21T00:00:00Z",
      updatedAt: "2026-12-21T00:00:00Z",
      canceledAt: null,
      failureReason: null,
      deliveryMode: null,
      deliveryNote: null,
      headSha: null,
      prNumber: null,
      prUrl: null,
    },
  });
  try {
    app.answers.MobileAgentSession = session("running");
    await app.push("session");
    await app.run(1);
    await app.push("logs");
    app.asked();
    await app.run(60);
    app.answers.MobileAgentSession = session("completed");
    await app.back();
    await app.answer();
    assert.deepEqual(app.asked(), ["MobileAgentSession"]);
    await app.push("logs");
    await app.run(60);
    await appState("background");
    await appState("active");
    await app.run(1);
    app.asked();
    await app.back();
    await app.run(40);
    assert.deepEqual(app.asked(), []);
  } finally {
    await app.close();
  }
});

test("polls go on under the session composer, which is not a screen", async (t) => {
  const app = await openApp(t);
  try {
    app.answers.MobileAgentSessionCapabilities = () => ({
      agentSessionCapabilities: null,
    });
    app.answers.MobileAgentRepos = () => ({ repos: [] });
    await app.tab("sessions");
    await app.run(1);
    await press(app.f, translate("agentSessions.composer.new"));
    assert.equal(modals(app.f), 1);
    app.asked();
    await app.run(31);
    assert.ok(app.asked().includes("MobileAgentSessions"));
  } finally {
    await app.close();
  }
});

test("a cron run started before leaving still settles and shows its result", async (t) => {
  const app = await openApp(t);
  const { f } = app;
  try {
    await app.push("service");
    await app.run(1);
    // Not in the history yet, so the result is waited for.
    app.answers.MobileRunCronJob = () => ({
      runCronJob: cronRun(1, "running"),
    });
    await press(f, translate("cron.runNow"));
    await press(f, translate("safeActions.confirm"));
    await app.answer();
    await app.push("logs");
    app.answers.MobileCronRuns = () => ({
      cronJobRuns: [cronRun(1, "running")],
    });
    await app.run(10);
    await app.back();
    await app.answer();
    assert.ok(
      treeText(f.root).includes(translate("safeActions.feedback.success")),
    );
  } finally {
    await app.close();
  }
});

test("earlier cron runs and activity stay on return, and no gap opens in either list", async (t) => {
  const app = await openApp(t);
  const { f } = app;
  let runs = countdown(35, 1);
  let events = countdown(45, 1);
  const page = (rows, key, { cursor, limit }) => {
    const start = cursor ? rows.findIndex((row) => row[key] === cursor) + 1 : 0;
    return rows.slice(start, start + limit);
  };
  app.answers.MobileCronRuns = (variables) => ({
    cronJobRuns: page(
      runs.map((n) => cronRun(n)),
      "id",
      variables,
    ),
  });
  app.answers.MobileServiceEvents = (variables) => ({
    serviceEvents: page(
      events.map((n) => eventRow(n)),
      "cursor",
      variables,
    ),
  });
  const shownRuns = () =>
    [...new Set(treeText(f.root).match(/crr-\d+/g))].map((id) =>
      Number(id.slice(4)),
    );
  const suspensions = () =>
    treeText(f.root).split(translate("events.types.service_suspended")).length -
    1;
  const leaveFor = async (seconds) => {
    await app.push("logs");
    await app.run(seconds);
    await app.back();
    await app.answer();
  };
  try {
    await app.push("service");
    await app.run(1);
    for (const name of ["cron.loadMore", "activity.loadMore"]) {
      await press(f, translate(name));
      await app.answer();
    }
    const loadedRuns = shownRuns();
    const loadedEvents = suspensions();
    assert.ok(loadedRuns.length > 0);

    runs = countdown(38, 1);
    // More than a page of new events (w42-routine/m2/t002).
    events = countdown(70, 1);
    await leaveFor(60);
    assert.deepEqual(shownRuns(), [38, 37, 36, ...loadedRuns]);
    assert.equal(suspensions(), loadedEvents + 25);

    // So many new runs that the lists no longer meet: it starts over.
    runs = countdown(100, 1);
    await leaveFor(60);
    const latest = shownRuns();
    assert.deepEqual(latest, countdown(100, 101 - latest.length));
  } finally {
    await app.close();
  }
});

test("an unchanged access check renders no consumer; the badge updates and access still expires", async (t) => {
  let renders = 0;
  const Consumer = React.memo(() => {
    useCapabilities();
    renders += 1;
    return null;
  });
  const app = await openApp(t, { extra: Consumer });
  const { f } = app;
  try {
    await app.push("logs");
    await app.run(1);
    assert.equal(f.observed.notifications.unread, 0);
    const before = renders;
    app.answers.MobileNotificationInbox = () =>
      inboxData([
        {
          __typename: "PushNotification",
          id: "ntf-unread",
          event: "deploy_failed",
          title: "Deploy failed",
          body: "web",
          deepLink: "/services/srv-a",
          occurredAt: "2026-12-21T00:00:00Z",
          readAt: null,
        },
      ]);
    await app.run(60);
    assert.equal(renders, before);
    assert.equal(f.observed.notifications.unread, 1);
    assert.equal(notificationBadges.at(-1), 1);
    assert.equal(f.observed.notifications.inboxState, "ready");

    // The checks stop being answered: 30 s after the last answer, it is over.
    const checks = () => pendingReads(f, "MobileViewerCapabilities").length;
    while (!checks()) await React.act(async () => t.mock.timers.tick(500));
    await replyNotification(f, "MobileViewerCapabilities", everyGrant());
    await React.act(async () => t.mock.timers.tick(29_500));
    assert.equal(renders, before);
    assert.equal(f.observed.access.allows("can_view_logs"), true);
    await React.act(async () => t.mock.timers.tick(500));
    assert.equal(renders, before + 1);
    assert.equal(f.observed.access.allows("can_view_logs"), false);
    assert.equal(f.observed.access.state.status, "checking");
    await app.answer();
    assert.equal(f.observed.access.allows("can_view_logs"), true);

    // A confirmed loss closes the screen.
    app.answers.MobileViewerCapabilities = () => capabilityData("denied");
    await app.run(26);
    assert.equal(f.observed.access.denied("can_view_logs"), true);
    assert.equal(inputs(f).length, 0);
  } finally {
    await app.close();
  }
});

test("the usage card reads every five minutes, retries a failure each minute, and keeps its totals", async (t) => {
  const app = await openApp(t);
  const { f } = app;
  const usageReads = () =>
    app.asked().filter((name) => name === "MobileUsageGlance").length;
  const text = () => treeText(f.root);
  const compute = translate("usageGlance.meters.instance_seconds");
  const egress = translate("usageGlance.meters.egress_bytes");
  try {
    assert.equal(usageReads(), 1);
    assert.ok(text().includes(compute), text());
    await app.run(290);
    assert.equal(usageReads(), 0);
    app.answers.MobileUsageGlance = () => new Error("offline");
    await app.run(15);
    assert.equal(usageReads(), 1);
    assert.ok(text().includes(compute), "the old totals stay");
    assert.ok(text().includes(translate("usageGlance.refreshUnavailable")));
    await app.run(60);
    assert.equal(usageReads(), 1);
    assert.ok(text().includes(compute), "also after a second failure");

    // The month changed: period and totals come from one answer.
    app.answers.MobileUsageGlance = () =>
      usageAnswer("egress_bytes", "2027-01");
    await app.run(60);
    assert.equal(usageReads(), 1);
    assert.ok(text().includes("2027-01") && text().includes(egress), text());
    assert.ok(!text().includes("2026-12") && !text().includes(compute));
    assert.ok(!text().includes(translate("usageGlance.refreshUnavailable")));
    await app.run(240);
    assert.equal(usageReads(), 0);

    // A pull, a return to the app and a network that is back read at once.
    const [scroll] = f.root.container.queryAll(
      (node) => node.props.refreshControl,
    );
    await React.act(async () => {
      scroll.props.refreshControl.props.onRefresh();
    });
    assert.equal(app.pulling(), true);
    await app.answer();
    assert.equal(app.pulling(), false);
    assert.equal(usageReads(), 1);
    await appState("background");
    await appState("active");
    await app.answer();
    assert.equal(usageReads(), 1);
    await connection("offline");
    await connection("online");
    await app.answer();
    assert.equal(usageReads(), 1);

    // Back from a screen after a minute, the resources are due and usage is not.
    await app.push("logs");
    await app.run(60);
    await app.back();
    await app.answer();
    assert.deepEqual(app.asked(), [
      "MobileReceivedInvites",
      "MobileResourceStatus",
    ]);
  } finally {
    await app.close();
  }
});

// --- Links and the workspace on screen (w5/m1157) ---
const { getRoutes } = require("expo-router/build/getRoutes");
const {
  getReactNavigationConfig,
} = require("expo-router/build/getReactNavigationConfig");
const { getStateFromPath } = require("expo-router/build/fork/getStateFromPath");
// The app's own Stack and router. Only what draws them is replaced.
Object.assign(adapters, {
  "expo-constants": { __esModule: true, default: {} },
  "./Toast": {},
  "./views/Try": {},
  "./withLayoutContext": { withLayoutContext: () => AppStack },
  "../link/preview/LinkPreviewContext": { useLinkPreviewContext: () => ({}) },
  "../fork/native-stack/createNativeStackNavigator": {
    createNativeStackNavigator: () => ({}),
  },
});
const { getSingularId } = require("expo-router/build/useScreens");
const {
  getNavigateAction,
} = require("expo-router/build/global-state/getNavigationAction");
const { storeRef } = require("expo-router/build/global-state/store");
adapters["expo-router"].Stack =
  require("expo-router/build/layouts/StackClient").default;
const { openPage } = require("../src/features/navigation/open-page");

/** Expo Router's own reading of app/, which decides what a link does. */
function linking() {
  const root = path.resolve(__dirname, "../app");
  const files = fs
    .readdirSync(root, { recursive: true })
    .map(String)
    .filter((file) => file.endsWith(".tsx"));
  const load = (key) => require(path.join(root, key));
  const context = Object.assign(load, {
    keys: () => files.map((file) => `./${file}`),
    resolve: (key) => key,
    id: "app",
  });
  // Layouts are read for their initial route; screens are never rendered here.
  const routes = getRoutes(
    Object.assign(
      (key) =>
        key === "./(app)/_layout.tsx" ? load(key) : { default: () => null },
      context,
    ),
    {},
  );
  return {
    screens: {
      __root: { path: "", ...getReactNavigationConfig(routes, true) },
    },
  };
}
const AppNavigator = navigator(StackRouter);
const plainTabs = () => h("Text", null, "Tabs");
let tabs = plainTabs;
const DETAIL_ROUTES = [
  "services/[serviceId]",
  "services/[serviceId]/logs",
  "databases/[databaseId]",
  "key-values/[keyValueId]",
  "sessions/[sessionId]",
];
/** The Stack of app/(app)/_layout.tsx over the app's detail routes. */
function AppStack({ children, initialRouteName, UNSTABLE_router }) {
  const screens = React.Children.toArray(children);
  // As Expo Router reads the prop in useScreens.js.
  const getId = (name) =>
    screens.find(({ props }) => props.name === name)?.props.dangerouslySingular
      ? (options) => getSingularId(name, options)
      : undefined;
  return h(
    AppNavigator.Navigator,
    { initialRouteName, UNSTABLE_router },
    h(AppNavigator.Screen, { name: "(tabs)" }, () => tabs()),
    ...DETAIL_ROUTES.map((name) => {
      const { default: Route } = require(`../app/(app)/${name}`);
      return h(
        AppNavigator.Screen,
        { key: name, name, getId: getId(name) },
        () => h(Route),
      );
    }),
  );
}
/**
 * The real layout, providers and detail routes. `coldLink` starts the app, and
 * `beside` names the routes of app/ that can open next to the layout.
 */
async function openLayout(
  answers,
  coldLink,
  Drawer = React.Fragment,
  beside = [],
) {
  const { default: AppLayout } = require("../app/(app)/_layout");
  storage.clear();
  routes.length = 0;
  connectivity = "online";
  AppState.currentState = "active";
  locale = "en";
  await dataBoundary.reset(null);
  const { client, requests } = newClient();
  const Root = navigator(StackRouter);
  const Slot = navigator(StackRouter);
  const ref = navigation.createNavigationContainerRef();
  const config = linking();
  const initialState = coldLink && getStateFromPath(coldLink, config, []);
  let workspace;
  adapters["@/components/app-drawer"].AppDrawerProvider = ({ children }) => {
    workspace = useWorkspace();
    return h(Drawer, null, children);
  };
  container = ref;
  storeRef.current = {
    navigationRef: ref,
    linking: { config, getStateFromPath },
  };
  const noRouter = { ...appRouter };
  const go =
    (type) =>
    (href, { dangerouslySingular } = {}) =>
      ref.dispatch(
        getNavigateAction(href, {}, type, false, dangerouslySingular),
      );
  Object.assign(appRouter, {
    navigate: go("NAVIGATE"),
    replace: go("REPLACE"),
    canDismiss: () => {
      let state = ref.getRootState();
      while (state?.routes.length === 1) state = state.routes[0].state;
      return state !== undefined;
    },
    dismissAll: () => ref.dispatch({ type: "POP_TO_TOP" }),
  });
  /** The keys of the pages over the tabs, from the back to the front. */
  const pages = () => {
    let state = ref.getRootState();
    while (state.routes.at(-1).state && state.routes[0].name !== "(tabs)")
      state = state.routes.at(-1).state;
    return state.routes.slice(1).map(({ key }) => key);
  };
  const root = createRoot();
  await React.act(async () =>
    root.render(
      h(
        ApolloProvider,
        { client },
        h(
          navigation.BaseNavigationContainer,
          { ref, initialState },
          h(
            Root.Navigator,
            null,
            h(Root.Screen, { name: "__root" }, () =>
              h(
                Slot.Navigator,
                null,
                h(Slot.Screen, { name: "(app)" }, () => h(AppLayout)),
                ...beside.map((name) =>
                  h(Slot.Screen, { key: name, name }, () =>
                    h(require(`../app/${name}`).default),
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    ),
  );
  const answer = () => answerAll(requests, answers);
  await answer();
  return {
    root,
    answer,
    text: () => treeText(root),
    /** A link the system delivers to the running app. */
    link: (url) =>
      React.act(async () =>
        ref.dispatch(
          navigation.getActionFromState(
            getStateFromPath(url, config, []),
            config,
          ),
        ),
      ),
    /** A row, a button or an alert that opens a page. */
    tap: (url) => React.act(async () => openPage(url)),
    back: () => React.act(async () => ref.dispatch({ type: "GO_BACK" })),
    pages,
    /** The root's screens, from the back to the front. */
    rootScreens: () =>
      ref.getRootState().routes[0].state.routes.map(({ name }) => name),
    switchTo: (id) => React.act(async () => workspace.switchWorkspace(id)),
    close: async () => {
      await React.act(async () => root.unmount());
      container = noContainer;
      Object.assign(appRouter, noRouter);
      storeRef.current = {};
      client.stop();
    },
  };
}

test("a workspace switch closes an open detail, whether a tap or a link opened it", async () => {
  for (const how of ["tap", "link", "cold link"]) {
    const app = await openLayout(
      {
        ...healthyAnswers(),
        MobileWorkspaces: () => workspaceData(["tea-a", "tea-b"]),
      },
      how === "cold link" ? "/services/srv-a" : undefined,
    );
    try {
      assert.match(app.text(), /Tabs/, how);
      if (app[how]) await app[how]("/services/srv-a");
      await app.answer();
      assert.ok(app.text().includes("Web"), how);

      await app.switchTo("tea-b");
      const asked = await app.answer();
      assert.ok(asked.length > 0, how);
      assert.deepEqual(
        asked.filter(({ variables }) =>
          JSON.stringify(variables).includes("srv-a"),
        ),
        [],
        how,
      );
      assert.equal(app.text().trim(), "Tabs", how);

      // The same link in the new workspace is still followed.
      await app.link("/services/srv-a");
      await app.answer();
      assert.ok(app.text().includes(translate("service.notFoundTitle")), how);
    } finally {
      await app.close();
    }
  }
});

const itemRow = (typename, id, ownerId) => ({
  __typename: typename,
  id,
  ownerId,
  name: "Private item",
  displayName: "Private item",
  type: "web_service",
  runtime: "image",
  phase: "running",
  replicas: 1,
  runningInstances: 1,
  runningPlan: "starter",
  revision: "rev-1",
  status: "available",
  suspended: "not_suspended",
  version: "17",
  plan: "starter",
  region: "fsn1",
  updatedAt: "2026-12-21T00:00:00Z",
  createdAt: "2026-12-21T00:00:00Z",
  canceledAt: null,
  repo: "Private item",
  branch: "main",
  turns: 1,
  failureReason: null,
  deliveryMode: null,
  deliveryNote: null,
  headSha: null,
  prNumber: null,
  prUrl: null,
});
const DETAILS = [
  {
    url: "/services/srv-a",
    typename: "Service",
    read: ["MobileServiceSupervision", "service"],
    title: "service.notFoundTitle",
  },
  {
    url: "/services/srv-a/logs",
    typename: "Service",
    read: ["MobileServiceSupervision", "service"],
    title: "service.notFoundTitle",
  },
  {
    url: "/databases/dpg-a",
    typename: "Database",
    read: ["MobilePostgresLifecycle", "database"],
    title: "datastores.notFoundTitle",
  },
  {
    url: "/key-values/red-a",
    typename: "KeyValue",
    read: ["MobileKeyValueLifecycle", "keyValue"],
    title: "datastores.notFoundTitle",
  },
  {
    url: "/sessions/ags-a",
    typename: "AgentSession",
    read: ["MobileAgentSession", "agentSession"],
    title: "agentSessions.detail.notFoundTitle",
  },
];

test("a link to another workspace's item reads like one to an item that does not exist, and asks nothing else", async () => {
  const historyReads = [];
  const realFetch = globalThis.fetch;
  globalThis.fetch = async (url) => {
    historyReads.push(String(url));
    return new Response(JSON.stringify({ logs: [], hasMore: false }));
  };
  try {
    for (const { url, typename, read, title } of DETAILS) {
      const [name, field] = read;
      const id = url.split("/")[2];
      const refusedWith = (code) =>
        new CombinedGraphQLErrors({
          errors: [{ message: "x", extensions: { errorCode: code } }],
        });
      const shown = new Set();
      for (const answer of [
        { [field]: itemRow(typename, id, "tea-b") },
        { [field]: itemRow(typename, id, null) },
        { [field]: null },
        refusedWith("NOT_FOUND"),
        refusedWith("FORBIDDEN"),
      ]) {
        const app = await openLayout({
          ...healthyAnswers(),
          [name]: () => answer,
        });
        try {
          await app.link(url);
          const asked = await app.answer();
          assert.deepEqual(
            asked.map((operation) => operation.operationName),
            [name],
            url,
          );
          assert.ok(app.text().includes(translate(title)), app.text());
          assert.ok(!app.text().includes("Private item"), url);
          shown.add(app.text());
          assert.deepEqual(
            app.root.container
              .queryAll((node) => node.type === "Pressable")
              .map((node) => node.props.accessibilityLabel),
            [translate("common.backToStatus")],
            url,
          );
        } finally {
          await app.close();
        }
      }
      assert.equal(shown.size, 1, `${url} says which case it is`);
    }
    assert.deepEqual(historyReads, []);
  } finally {
    globalThis.fetch = realFetch;
  }
});

test("a link to an item of the workspace on screen opens it, and offers its actions", async () => {
  const store = { ...itemRow("", "", "tea-a") };
  const answers = {
    ...healthyAnswers(),
    MobileServiceSupervision: () => ({
      service: itemRow("Service", "srv-a", "tea-a"),
    }),
    MobilePostgresLifecycle: () => ({
      database: { ...store, __typename: "Database", id: "dpg-a" },
    }),
    MobileKeyValueLifecycle: () => ({
      keyValue: { ...store, __typename: "KeyValue", id: "red-a" },
    }),
    MobileAgentSession: () => ({
      agentSession: {
        ...itemRow("AgentSession", "ags-a", "tea-a"),
        phase: "running",
      },
    }),
    MobileDatabaseActions: () => ({ databaseActions: lifecycleRows(false) }),
    MobileKeyValueActions: () => ({ keyValueActions: lifecycleRows(false) }),
    MobilePostgresCapacity: () => ({ disk: [], capacity: [], connections: [] }),
    MobilePostgresSizes: () => ({ databaseSizes: null }),
    MobilePostgresTableScans: () => ({ databaseTableScans: [] }),
    MobileKeyValueInsights: () => ({
      disk: [],
      diskCapacity: [],
      memory: [],
      connections: [],
    }),
  };
  for (const [url, offered] of [
    ["/services/srv-a", label("restartService")],
    ["/databases/dpg-a", label("suspendDatabase")],
    ["/key-values/red-a", label("suspendKeyValue")],
    ["/sessions/ags-a", translate("agentSessions.detail.cancel")],
  ]) {
    const app = await openLayout(answers);
    try {
      await app.link(url);
      await app.answer();
      assert.ok(app.text().includes("Private item"), url);
      assert.equal(disabled(app, offered), false, url);
      // Every safe action names the workspace it was prepared in.
      await press(app, offered);
      assert.ok(
        app.text().includes(`${translate("workspace.current")}: tea-a`),
        url,
      );
    } finally {
      await app.close();
    }
  }
});

test("a service opened from its list waits for no owner check, and its logs ask for none", async (t) => {
  const app = await openApp(t);
  try {
    await app.push("service");
    // All of it at once: the list named the owner.
    for (const name of [
      "MobileServiceSupervision",
      "MobileDeployHistory",
      "MobileServiceEvents",
      "MobileMetricSnapshot",
    ])
      assert.ok(operations(app.f).includes(name), name);
  } finally {
    await app.close();
  }

  const realFetch = globalThis.fetch;
  const reads = [];
  globalThis.fetch = async (url) => {
    reads.push(String(url));
    return new Response(JSON.stringify({ logs: [], hasMore: false }));
  };
  const layout = await openLayout(healthyAnswers());
  try {
    await layout.link("/services/srv-a");
    await layout.answer();
    await layout.tap("/services/srv-a/logs");
    assert.deepEqual(await layout.answer(), []);
    assert.ok(inputs(layout).length > 0, "the log view is open");
    await React.act(() => new Promise((resolve) => setTimeout(resolve, 0)));
    assert.match(reads[0], /ownerId=tea-a/);
  } finally {
    await layout.close();
    globalThis.fetch = realFetch;
  }
});

test("a service's log search takes the operators of its type and its workspace's plan", async () => {
  const realFetch = globalThis.fetch;
  let read;
  globalThis.fetch = async (url) => {
    read = new URL(url).searchParams;
    return new Response(JSON.stringify({ logs: [], hasMore: false }));
  };
  try {
    for (const [type, plan, sent] of [
      ["web_service", "pro", { level: "error", path: "/x", instance: "18*" }],
      [
        "web_service",
        "hobby",
        { level: "error", text: "path:/x", instance: "18*" },
      ],
      ["cron_job", "pro", { level: "error", text: "path:/x instance:18*" }],
    ]) {
      const layout = await openLayout({
        ...healthyAnswers(),
        MobileWorkspaces: () => {
          const { workspaces } = workspaceData();
          return { workspaces: workspaces.map((row) => ({ ...row, plan })) };
        },
        MobileServiceSupervision: () => serviceRow({ type }),
      });
      try {
        await layout.link("/services/srv-a/logs");
        await layout.answer();
        await press(layout, translate("logs.type.all"));
        await searchLogs(layout, "level:error path:/x instance:18*");
        assert.deepEqual(
          Object.fromEntries(
            ["level", "text", "path", "instance"]
              .filter((name) => read.has(name))
              .map((name) => [name, read.get(name)]),
          ),
          sent,
          `${type} on ${plan}`,
        );
      } finally {
        await layout.close();
      }
    }
  } finally {
    globalThis.fetch = realFetch;
  }
});

/** One permission's answer changes; the others stay allowed. */
const grantsWith = (outcomes) => {
  const data = everyGrant();
  for (const grant of data.viewerCapabilities.grants)
    grant.outcome = outcomes[grant.action] ?? grant.outcome;
  return data;
};

test("activity reads stop while can_view_activity alone is unconfirmed, and catch up once", async (t) => {
  const app = await openApp(t);
  const { f } = app;
  const activityReads = [
    "MobileCronRuns",
    "MobileDeployHistory",
    "MobileMetricSnapshot",
    "MobileServiceEvents",
  ];
  const ofActivity = () =>
    app.asked().filter((name) => activityReads.includes(name));
  try {
    app.answers.MobileCronRuns = ({ cursor }) => ({
      cronJobRuns: cursor
        ? []
        : countdown(10, 1).map((number) => cronRun(number)),
    });
    app.answers.MobileServiceEvents = ({ limit }) => ({
      serviceEvents: countdown(45, 1)
        .slice(0, limit)
        .map((m) => eventRow(m)),
    });
    await app.push("service");
    await app.run(1);
    const before = treeText(f.root);
    assert.ok(before.includes(translate("activity.loadMore")));
    app.asked();

    app.answers.MobileViewerCapabilities = () =>
      grantsWith({ can_view_activity: "unavailable" });
    // Up to the access poll that says so.
    for (let i = 0; f.observed.access.allows("can_view_activity"); i += 1) {
      assert.ok(i < 60, "the access poll ran");
      await app.run(1);
    }
    app.asked();
    await app.run(70);
    const [scroll] = f.root.container
      .queryAll((node) => node.props.refreshControl)
      .slice(-1);
    await React.act(async () => scroll.props.refreshControl.props.onRefresh());
    for (const name of ["activity.loadMore", "cron.loadMore"]) {
      const more = button(f.root, translate(name));
      if (more) await React.act(async () => more.props.onPress?.());
    }
    await app.run(1);
    assert.deepEqual(ofActivity(), [], "unconfirmed");
    const during = treeText(f.root);
    for (const key of [
      "service.partialError",
      "cron.loadError",
      "metrics.error",
    ])
      assert.ok(!during.includes(translate(key)), key);
    assert.ok(during.includes(translate("activity.timelineTitle")));
    assert.ok(during.includes(translate("cron.title")));

    app.answers.MobileViewerCapabilities = everyGrant;
    for (let i = 0; !f.observed.access.allows("can_view_activity"); i += 1) {
      assert.ok(i < 60, "the access poll ran");
      await app.answer();
      await React.act(async () => t.mock.timers.tick(500));
    }
    await app.answer();
    assert.deepEqual(ofActivity(), activityReads, "confirmed");
  } finally {
    await app.close();
  }
});

/** A workspace that can start an agent session. */
const agentSetup = () => ({
  agentSessionCapabilities: {
    __typename: "AgentSessionCapabilities",
    enabled: true,
    ready: true,
    modelKeyReady: true,
    github: null,
    agents: [
      {
        __typename: "AgentProfile",
        id: "claude",
        label: "Claude",
        model: null,
        models: [],
      },
    ],
    templates: [],
    defaultTemplate: null,
  },
});
/** Opens the session composer of a workspace that has one repository. */
async function openComposer(app) {
  app.answers.MobileAgentSessionCapabilities = agentSetup;
  app.answers.MobileAgentRepos = () => ({
    repos: [
      {
        __typename: "Repo",
        fullName: "acme/web",
        defaultBranch: "main",
        private: true,
      },
    ],
  });
  await app.tab("sessions");
  await app.run(1);
  await press(app.f, translate("agentSessions.composer.new"));
  await app.answer();
}
test("the composer reads nothing unconfirmed, keeps its form, and reads once when access returns", async (t) => {
  const app = await openApp(t);
  const { f } = app;
  const setup = ["MobileAgentRepos", "MobileAgentSessionCapabilities"];
  const ofSetup = () => app.asked().filter((name) => setup.includes(name));
  const task = () => taskInput(f);
  try {
    await openComposer(app);
    assert.deepEqual(ofSetup(), setup);
    await React.act(async () => task().props.onChangeText("fix it"));

    // Only the repository list needs can_create.
    app.answers.MobileViewerCapabilities = () =>
      grantsWith({ can_create: "unavailable" });
    for (let i = 0; f.observed.access.allows("can_create"); i += 1) {
      assert.ok(i < 60, "the access poll ran");
      await app.run(1);
    }
    await app.run(40);
    assert.deepEqual(ofSetup(), []);
    assert.equal(task().props.value, "fix it");
    app.answers.MobileViewerCapabilities = everyGrant;
    await app.run(40);
    assert.deepEqual(ofSetup(), ["MobileAgentRepos"]);

    // A return re-reads both; an answer that fails leaves the form in place.
    await appState("background");
    app.answers.MobileAgentSessionCapabilities = () => new Error("lost");
    await appState("active");
    assert.deepEqual(ofSetup(), []);
    await app.answer();
    assert.deepEqual([...new Set(ofSetup())], setup);
    assert.equal(task().props.value, "fix it");
    assert.ok(treeText(f.root).includes("web"));

    app.answers.MobileAgentSessionCapabilities = agentSetup;
    await app.run(40);
    await press(f, translate("agentSessions.composer.submit"));
    assert.ok(
      treeText(f.root).includes(`${translate("workspace.current")}: tea-a`),
    );
  } finally {
    await app.close();
  }
});

// --- The access poll is refused, or its answer runs out ---
const { useLogSession } = require("../src/features/logs/use-log-session");
const accessRefused = (code = "FORBIDDEN", ids) => ({
  data: { ...(ids ? workspaceData(ids) : {}), viewerCapabilities: null },
  errors: [refusal("viewerCapabilities", code)],
});
const ACCESS_READS = ["MobileViewerCapabilities", "MobileWorkspaceAccess"];
/**
 * The whole app with a task typed in the session composer and a live log on
 * top. `poll` goes on to the next access poll, which stays unanswered.
 */
async function openWork(t) {
  const reads = { histories: 0, open: 0 };
  const session = new LogSession({
    history: async () => {
      reads.histories += 1;
      return {
        logs: [
          {
            id: "line-a",
            message: "private line",
            timestamp: "2026-12-21T12:00:00Z",
            labels: [],
          },
        ],
        hasMore: false,
      };
    },
    subscribe: async () => {
      reads.open += 1;
      return { close: () => (reads.open -= 1) };
    },
  });
  const filters = { resource: "srv-a" };
  const app = await openApp(t, {
    extra: () => {
      useLogSession(session, filters);
      return null;
    },
  });
  const { f } = app;
  await openComposer(app);
  await React.act(async () => taskInput(f).props.onChangeText("fix it"));
  await app.push("logs");
  await app.answer();
  assert.equal(session.snapshot().lines.length, 1);
  assert.equal(reads.open, 1);
  const waiting = () =>
    operations(f).filter((name) => ACCESS_READS.includes(name));
  return {
    ...app,
    session,
    reads,
    /** The access questions that wait for an answer. */
    waiting,
    poll: async () => {
      // Half a second at a time, and no answer to the poll itself.
      for (let i = 0; !waiting().length; i += 1) {
        assert.ok(i < 60, "the access poll ran");
        await React.act(async () => t.mock.timers.tick(500));
        for (const request of [...f.requests]) {
          const { operationName: name, variables } = request.operation;
          if (!ACCESS_READS.includes(name))
            await replyNotification(f, name, app.answers[name](variables));
        }
      }
      assert.deepEqual(waiting(), ["MobileViewerCapabilities"]);
    },
    say: async (name, answer) => {
      const [request] = pendingReads(f, name);
      assert.ok(request, `Missing ${name}: ${operations(f)}`);
      f.requests.splice(f.requests.indexOf(request), 1);
      await React.act(async () => {
        if (answer instanceof Error) return request.observer.error(answer);
        request.observer.next(answer);
        request.observer.complete();
      });
    },
  };
}

test("a refused access poll reads the membership, and a workspace that is gone leaves nothing behind", async (t) => {
  const inbox = "bex.notifications.inbox.v1:test-session:tea-a";
  for (const [left, status] of [
    [[], "empty"],
    [["tea-b"], "choose"],
  ]) {
    const app = await openWork(t);
    const { f, session, reads } = app;
    const forget = dataBoundary.registerResetHandler(() =>
      f.client.clearStore(),
    );
    try {
      await React.act(async () => {
        for (const listener of notificationReceived)
          listener(pushResponse("tea-a").notification);
      });
      assert.ok(storage.has(inbox));
      assert.notDeepEqual(f.client.cache.extract(), {});
      const generation = dataBoundary.getGeneration();

      await app.poll();
      await app.say("MobileViewerCapabilities", accessRefused());
      // Closed at once; what is held waits for the membership.
      assert.deepEqual(app.waiting(), ["MobileWorkspaceAccess"]);
      assert.equal(f.observed.access.state.status, "unavailable");
      assert.equal(f.observed.access.allows("can_view"), false);
      assert.equal(reads.open, 0);
      assert.equal(f.observed.workspace.selected.id, "tea-a");
      assert.equal(dataBoundary.getGeneration(), generation);
      assert.equal(taskInput(f).props.value, "fix it");

      await app.say("MobileWorkspaceAccess", accessRefused("FORBIDDEN", left));
      assert.equal(f.observed.workspace.selected, null);
      assert.equal(f.observed.workspace.status, status);
      assert.equal(dataBoundary.getGeneration(), generation + 1);
      assert.deepEqual(f.client.cache.extract(), {});
      assert.deepEqual(session.snapshot().lines, []);
      assert.ok(!storage.has(inbox));
      assert.equal(modals(f), 0);
      assert.deepEqual(app.waiting(), []);
    } finally {
      forget();
      await app.close();
    }
  }
});

test("an access poll that fails for another reason does not read the membership", async (t) => {
  for (const answer of [
    new TypeError("Network request failed"),
    new Error("Response not successful: Received status code 503"),
    ...[
      "NOT_FOUND",
      "AUTHZ_UNAVAILABLE",
      "WORKSPACE_2FA_REQUIRED",
      "WORKSPACE_GOOGLE_LOGIN_REQUIRED",
      "WORKSPACE_LOGIN_METHOD_REQUIRED",
      "insufficient_token_scope",
    ].map((code) => accessRefused(code)),
  ]) {
    const app = await openWork(t);
    const { f, session } = app;
    try {
      const generation = dataBoundary.getGeneration();
      await app.poll();
      await app.say("MobileViewerCapabilities", answer);
      assert.deepEqual(app.waiting(), []);
      assert.equal(f.observed.access.state.status, "unavailable");
      assert.equal(f.observed.workspace.selected.id, "tea-a");
      assert.equal(dataBoundary.getGeneration(), generation);
      assert.equal(session.snapshot().lines.length, 1);
      assert.equal(taskInput(f).props.value, "fix it");
    } finally {
      await app.close();
    }
  }
});

test("a refused access poll of someone who is still a member takes nothing away, and asks once", async (t) => {
  const app = await openWork(t);
  const { f } = app;
  const kept = () => {
    assert.equal(f.observed.workspace.selected.id, "tea-a");
    assert.equal(taskInput(f).props.value, "fix it");
    assert.equal(app.session.snapshot().lines.length, 1);
  };
  const refusedPoll = async () => {
    await app.poll();
    await app.say("MobileViewerCapabilities", accessRefused());
    assert.deepEqual(app.waiting(), ["MobileWorkspaceAccess"]);
  };
  const member = { data: { ...workspaceData(), ...everyGrant() } };
  try {
    // The same refusal again, or no answer at all: not before the next poll.
    for (const answer of [
      accessRefused("FORBIDDEN", ["tea-a"]),
      new TypeError("Network request failed"),
    ]) {
      await refusedPoll();
      await app.say("MobileWorkspaceAccess", answer);
      assert.deepEqual(app.waiting(), []);
      assert.equal(f.observed.access.state.status, "unavailable");
      kept();
    }

    // The membership check brings the access with it.
    await refusedPoll();
    await app.say("MobileWorkspaceAccess", member);
    assert.deepEqual(app.waiting(), []);
    assert.equal(f.observed.access.allows("can_view_logs"), true);
    assert.equal(app.reads.open, 1);
    kept();

    // Unless that was asked before the refusal.
    await app.poll();
    await React.act(async () => void f.observed.workspace.retry());
    await React.act(async () => t.mock.timers.tick(1));
    await app.say("MobileViewerCapabilities", accessRefused());
    await app.say("MobileWorkspaceAccess", member);
    assert.equal(f.observed.access.allows("can_view_logs"), false);
    assert.deepEqual(app.waiting(), ["MobileViewerCapabilities"]);
    assert.equal(
      pendingReads(f, "MobileViewerCapabilities")[0].operation.variables.fresh,
      true,
    );
    await app.say("MobileViewerCapabilities", accessRefused());
    assert.deepEqual(app.waiting(), []);
    assert.equal(f.observed.access.state.status, "unavailable");
    kept();
  } finally {
    await app.close();
  }
});

test("an answer about access runs out after 30 seconds, whatever the phone's clock says", async (t) => {
  for (const offset of [-1, -60_000]) {
    const app = await openWork(t);
    const { f } = app;
    const now = Date.now;
    try {
      await app.poll();
      await app.say("MobileViewerCapabilities", { data: everyGrant() });
      await app.poll();
      assert.equal(f.observed.access.state.status, "ready");
      assert.equal(app.reads.open, 1);
      Date.now = () => now() + offset;
      await React.act(async () => t.mock.timers.tick(5_000));
      assert.equal(f.observed.access.state.status, "checking", `${offset}`);
      assert.equal(app.reads.open, 0);

      await app.say("MobileViewerCapabilities", { data: everyGrant() });
      assert.equal(f.observed.access.state.status, "ready");
      assert.equal(app.reads.open, 1);
    } finally {
      Date.now = now;
      await app.close();
    }
  }
});

/** Confirms the typed task, and hands back the one create that was sent. */
async function confirmSession(f) {
  await press(f, translate("agentSessions.composer.submit"));
  const confirm = action(f, translate("safeActions.confirm")).props.onPress;
  await React.act(async () => {
    confirm();
    confirm();
  });
  const creates = pendingReads(f, "MobileCreateAgentSession");
  assert.equal(creates.length, 1);
  return { confirm, variables: creates[0].operation.variables };
}
const sessionCreated = (id) => ({
  createAgentSession: {
    __typename: "AgentSession",
    id,
    repo: "acme/web",
    branch: "bex-agent/fix-it",
    phase: "pending",
    status: "pending",
    createdAt: "2026-12-21T00:00:00Z",
  },
});
const timedOut = () => new TypeError("Network request timed out");

test("the answer to a new session closes its confirmation and shows the result, and one create is sent", async (t) => {
  const create = "MobileCreateAgentSession";
  const results = [
    "agentSessions.composer.submitted",
    ...Object.keys(translations.en.safeActions.feedback).map(
      (key) => `safeActions.feedback.${key}`,
    ),
  ];
  for (const [feedback, answer] of [
    [
      "agentSessions.composer.submitted",
      (f) => replyNotification(f, create, sessionCreated("ags-a")),
    ],
    [
      "safeActions.feedback.failed",
      (f) => refuse(f, create, new TypeError("Network request failed")),
    ],
    [
      "safeActions.feedback.timeoutUnknown",
      (f) => refuse(f, create, timedOut()),
    ],
  ]) {
    const app = await openApp(t);
    const { f } = app;
    try {
      await openComposer(app);
      await React.act(async () => taskInput(f).props.onChangeText("fix it"));
      const { confirm } = await confirmSession(f);
      assert.ok(action(f, translate("safeActions.pending")), feedback);

      await React.act(async () => {
        await answer(f);
        await new Promise(setImmediate);
        // A second tap, before the answer is drawn.
        confirm();
      });
      assert.deepEqual(pendingReads(f, create), [], feedback);
      // The composer itself is the modal that stays.
      assert.equal(modals(f), 1, feedback);
      assert.equal(action(f, translate("safeActions.pending")), undefined);
      assert.equal(action(f, translate("safeActions.confirm")), undefined);
      const shown = treeText(f.root);
      assert.deepEqual(
        results.filter((key) => shown.includes(translate(key))),
        [feedback],
      );
    } finally {
      await app.close();
    }
  }
});

test("a task confirmed again after a timeout is the same create, and a changed one is a new create", async (t) => {
  let keys = 0;
  t.mock.method(
    adapters["expo-crypto"],
    "randomUUID",
    () => `key-${(keys += 1)}`,
  );
  const app = await openApp(t);
  const { f } = app;
  const send = async (task) => {
    await React.act(async () => taskInput(f).props.onChangeText(task));
    const { variables } = await confirmSession(f);
    return variables;
  };
  const timeOut = async () => {
    await refuse(f, "MobileCreateAgentSession", timedOut());
    // A branch that comes from the time would be another one now.
    await app.run(2);
  };
  try {
    await openComposer(app);
    const first = await send("修复登录问题");
    assert.ok(first.idempotencyKey);
    assert.match(first.branch, /^bex-agent\/session-/);
    await timeOut();
    assert.deepEqual(await send("修复登录问题"), first);
    await timeOut();

    const changed = await send("修复注册问题");
    assert.notEqual(changed.idempotencyKey, first.idempotencyKey);
    assert.notEqual(changed.branch, first.branch);
    await timeOut();
    assert.deepEqual(await send("修复注册问题"), changed);
    await replyNotification(
      f,
      "MobileCreateAgentSession",
      sessionCreated("ags-first"),
    );
    await press(f, translate("agentSessions.composer.openSession"));
    assert.deepEqual(routes, ["/sessions/ags-first"]);
  } finally {
    await app.close();
  }
});

test("a new session counts its repository for this sign-in and workspace, and the next composer reads it", async (t) => {
  const key = "agent-repo-frequency:test-session:tea-a";
  const app = await openApp(t);
  const { f } = app;
  const read = t.mock.method(
    adapters["@react-native-async-storage/async-storage"],
    "getItem",
  );
  try {
    await React.act(async () => retainRepoFrequency([key]));
    await openComposer(app);
    await React.act(async () => taskInput(f).props.onChangeText("fix it"));
    await confirmSession(f);
    await replyNotification(
      f,
      "MobileCreateAgentSession",
      sessionCreated("ags-a"),
    );
    const uses = JSON.parse(storage.get(key));
    assert.equal(uses["acme/web"].count, 1);

    await press(f, translate("agentSessions.composer.openSession"));
    read.mock.resetCalls();
    await openComposer(app);
    assert.ok(read.mock.calls.some((call) => call.arguments[0] === key));
  } finally {
    await React.act(async () => retainRepoFrequency([]));
    await app.close();
  }
});

test("an action nobody answers says that it may have been accepted, whatever becomes of access meanwhile", async (t) => {
  const unknown = translate("safeActions.feedback.timeoutUnknown");
  const pending = translate("safeActions.pending");
  const pass = (ms) => React.act(async () => t.mock.timers.tick(ms));
  /** The next access check is due `seconds` after this. */
  const untilCheck = async (app, seconds) => {
    const checks = () => pendingReads(app.f, "MobileViewerCapabilities").length;
    while (!checks()) await pass(500);
    await app.run(25 - seconds);
  };
  for (const [action_, name, open, confirm] of [
    [
      "a new session",
      "MobileCreateAgentSession",
      async (app) => {
        await openComposer(app);
        await React.act(async () =>
          taskInput(app.f).props.onChangeText("fix it"),
        );
      },
      (app) => confirmSession(app.f),
    ],
    [
      "a restart",
      "MobileRestartService",
      async (app) => {
        await app.push("service");
        await app.run(1);
      },
      async ({ f }) => {
        await press(f, translate("safeActions.actions.restartService"));
        await press(f, translate("safeActions.confirm"));
      },
    ],
  ]) {
    // Access expires 5 s after a check that is not answered: during the wait,
    // or after it.
    for (const seconds of [24, 5]) {
      const app = await openApp(t);
      const { f } = app;
      const label = `${action_}, ${seconds} s before the check`;
      try {
        await open(app);
        await untilCheck(app, seconds);
        await confirm(app);
        await pass(19_500);
        assert.ok(action(f, pending), label);
        assert.equal(
          f.observed.access.allows("can_operate"),
          seconds === 24,
          label,
        );
        await pass(1_000);
        assert.equal(action(f, pending), undefined, label);
        assert.ok(treeText(f.root).includes(unknown), label);
        assert.equal(pendingReads(f, name).length, 1, `${label}: sent once`);
      } finally {
        await app.close();
      }
    }
  }
});

/** Passes the time to the next read of `name`, which has no answer yet. */
async function untilRead(t, f, name) {
  for (let i = 0; !pendingReads(f, name).length; i += 1) {
    assert.ok(i < 120, `${name} is read again`);
    if (pendingReads(f, "MobileViewerCapabilities").length)
      await replyNotification(f, "MobileViewerCapabilities", everyGrant());
    await React.act(async () => t.mock.timers.tick(500));
  }
}

test("a page keeps its item and the result of an action when it cannot be read again", async (t) => {
  const timeoutUnknown = translate("safeActions.feedback.timeoutUnknown");
  for (const [page, name, action_, mutation, notice] of [
    [
      "service",
      "MobileServiceSupervision",
      label("restartService"),
      "MobileRestartService",
      "service.partialError",
    ],
    [
      "database",
      "MobilePostgresLifecycle",
      label("suspendDatabase"),
      "MobileSuspendPostgres",
      "datastores.loadError",
    ],
    [
      "keyValue",
      "MobileKeyValueLifecycle",
      label("suspendKeyValue"),
      "MobileSuspendKeyValue",
      "datastores.loadError",
    ],
    [
      "session",
      "MobileAgentSession",
      translate("agentSessions.detail.cancel"),
      "MobileCancelAgentSession",
      "agentSessions.detail.refreshError",
    ],
  ]) {
    const session = itemRow("AgentSession", "ags-a", "tea-a");
    const app = await openApp(t, {
      changes: {
        ...datastoreAnswers(),
        MobileAgentSession: () => ({
          agentSession: { ...session, phase: "running", repo: "acme/web" },
        }),
        [mutation]: timedOut,
      },
    });
    const { f, answers } = app;
    const read = answers[name];
    const ofItem = page === "session" ? "acme/web" : "fsn1";
    const shown = () => ({
      item: treeText(f.root).includes(ofItem),
      result: treeText(f.root).includes(timeoutUnknown),
      notice: treeText(f.root).includes(translate(notice)),
    });
    try {
      await app.push(page);
      await app.run(1);
      await press(f, action_);
      await press(f, translate("safeActions.confirm"));
      await app.answer();
      const answered = { item: true, result: true, notice: false };
      assert.deepEqual(shown(), answered, page);

      answers[name] = () => new TypeError("Network request failed");
      await app.run(31);
      const failed = { ...answered, notice: true };
      assert.deepEqual(shown(), failed, page);
      await untilRead(t, f, name);
      assert.deepEqual(shown(), failed, `${page}: reading`);
      answers[name] = read;
      await app.answer();
      assert.deepEqual(shown(), answered, page);
    } finally {
      await app.close();
    }
  }
});

const lost = () => new TypeError("Network request failed");

/**
 * Passes the time to the next read of `name`, answers all others, and leaves
 * that one waiting for `app.answer()`.
 */
async function untilOnlyRead(t, app, name) {
  const { requests } = app.f;
  const waiting = [];
  for (let i = 0; !waiting.length; i += 1) {
    assert.ok(i < 700, `${name} is read again`);
    await React.act(async () => t.mock.timers.tick(500));
    for (const request of pendingReads(app.f, name))
      waiting.push(...requests.splice(requests.indexOf(request), 1));
    await app.answer();
  }
  requests.push(...waiting);
}

test("a failed read keeps its notice, moves nothing and allows nothing while it is tried again", async (t) => {
  const datastore = "datastores.loadError";
  const session = "agentSessions.detail";
  for (const [page, name, notice, neverRead = notice, action_] of [
    [
      "service",
      "MobileServiceSupervision",
      "service.partialError",
      "service.loadError",
      translate("cron.runNow"),
    ],
    ["service", "MobileDeployHistory", "service.partialError"],
    ["service", "MobileServiceEvents", "service.partialError"],
    [
      "database",
      "MobilePostgresLifecycle",
      datastore,
      datastore,
      label("suspendDatabase"),
    ],
    [
      "keyValue",
      "MobileKeyValueLifecycle",
      datastore,
      datastore,
      label("suspendKeyValue"),
    ],
    [
      "session",
      "MobileAgentSession",
      `${session}.refreshError`,
      `${session}.unavailable`,
    ],
  ])
    for (const wasRead of [true, false]) {
      const app = await openApp(t, {
        changes: {
          ...datastoreAnswers(),
          MobileAgentSession: () => ({
            agentSession: {
              ...itemRow("AgentSession", "ags-a", "tea-a"),
              phase: "running",
            },
          }),
        },
      });
      const { f, answers } = app;
      const read = answers[name];
      const message = translate(wasRead ? notice : neverRead);
      const when = `${page}: ${name}, ${wasRead ? "read before" : "never read"}`;
      const shown = () => ({ text: pageText(app), spinners: app.spinners() });
      const allowed = () => {
        const row = action_ && button(f.root, action_);
        return Boolean(row && !row.props.disabled);
      };
      try {
        if (!wasRead) answers[name] = lost;
        await app.push(page);
        await app.run(1);
        assert.equal(allowed(), Boolean(action_ && wasRead), when);
        answers[name] = lost;
        if (wasRead) await untilOnlyRead(t, app, name);
        await app.answer();
        const failed = shown();
        assert.ok(failed.text.includes(message), `${when}: ${failed.text}`);
        assert.equal(allowed(), false, when);

        await untilOnlyRead(t, app, name);
        assert.deepEqual(shown(), failed, `${when}, reading`);
        assert.equal(allowed(), false, `${when}, reading`);

        answers[name] = read;
        await app.answer();
        assert.ok(!pageText(app).includes(message), when);
        assert.equal(allowed(), Boolean(action_), when);
      } finally {
        await app.close();
      }
    }
});

test("a metric without samples says so also while it is read again", async (t) => {
  const app = await openApp(t);
  try {
    await app.push("service");
    await app.run(1);
    const shown = pageText(app);
    assert.ok(shown.includes(translate("metrics.noData")), shown);
    await untilOnlyRead(t, app, "MobileMetricSnapshot");
    assert.equal(pageText(app), shown);
  } finally {
    await app.close();
  }
});

test("the usage card says that it could not refresh until it does", async (t) => {
  const app = await openApp(t, { changes: { MobileUsageGlance: lost } });
  const shown = () => {
    const text = treeText(app.f.root);
    return {
      total: text.includes(translate("usageGlance.meters.instance_seconds")),
      never: text.includes(translate("usageGlance.states.unavailable")),
      old: text.includes(translate("usageGlance.refreshUnavailable")),
    };
  };
  try {
    const never = { total: false, never: true, old: false };
    assert.deepEqual(shown(), never);
    await untilOnlyRead(t, app, "MobileUsageGlance");
    assert.deepEqual(shown(), never, "reading");
    app.answers.MobileUsageGlance = () => usageAnswer();
    await app.answer();
    assert.deepEqual(shown(), { total: true, never: false, old: false });

    app.answers.MobileUsageGlance = lost;
    await untilOnlyRead(t, app, "MobileUsageGlance");
    await app.answer();
    const old = { total: true, never: false, old: true };
    assert.deepEqual(shown(), old);
    await untilOnlyRead(t, app, "MobileUsageGlance");
    assert.deepEqual(shown(), old, "reading");
  } finally {
    await app.close();
  }
});

const oneSample = (value, time = new Date().toISOString()) => [
  {
    __typename: "MetricSeries",
    unit: "count",
    labels: [],
    values: [{ __typename: "MetricValue", time, value }],
  },
];
const metricAnswer = (value) => ({
  metrics: { __typename: "MetricsResult", series: oneSample(value) },
});
const sizesAnswer = (sizePretty) => ({
  databaseSizes: {
    __typename: "DatabaseSizes",
    database: { __typename: "DatabaseSize", sizePretty },
    tables: [],
  },
});
const scansAnswer = (name) => ({
  databaseTableScans: [
    {
      __typename: "DatabaseTableScan",
      schema: "public",
      name,
      seqScans: 1,
      indexScans: 2,
      deadRows: 3,
    },
  ],
});
const sessionRow = (repo) => ({ ...itemRow("AgentSession", "ags-a"), repo });
/** Each list or card: its read, what two answers show, and its two errors. */
const LISTS = [
  {
    read: "MobileResourceStatus",
    field: "services",
    answer: statusAnswer,
    first: "resource-one",
    second: "resource-two",
    notice: "resources.partialError",
    failed: "resources.loadError",
  },
  {
    read: "MobileAgentSessions",
    field: "agentSessions",
    // The schema allows no null in it, so the whole answer is null.
    required: true,
    open: (app) => app.tab("sessions"),
    answer: (repo) => ({ agentSessions: [sessionRow(repo)] }),
    first: "acme/one",
    second: "acme/two",
    notice: "agentSessions.refreshError",
    failed: "agentSessions.unavailable",
  },
  {
    read: "MobileCronRuns",
    field: "cronJobRuns",
    open: (app) => app.push("service"),
    answer: (id) => ({ cronJobRuns: [{ ...cronRun(1), id }] }),
    first: "crr-one",
    second: "crr-two",
    notice: "cron.refreshError",
    failed: "cron.loadError",
  },
  {
    read: "MobileMetricSnapshot",
    field: "metrics",
    open: (app) => app.push("service"),
    answer: (value) => metricAnswer(Number(value)),
    first: "4321",
    second: "8765",
    notice: "metrics.refreshError",
    failed: "metrics.error",
  },
  {
    read: "MobileKeyValueInsights",
    field: "memory",
    open: (app) => app.push("keyValue"),
    answer: (value) => ({
      disk: oneSample(1),
      diskCapacity: oneSample(2),
      memory: oneSample(Number(value)),
      connections: oneSample(3),
    }),
    first: "4321",
    second: "8765",
    notice: "metrics.refreshError",
    failed: "metrics.error",
  },
  ...[
    {
      read: "MobilePostgresCapacity",
      field: "connections",
      answer: (value) => ({
        disk: oneSample(1),
        capacity: oneSample(2),
        connections: oneSample(Number(value)),
      }),
      first: "4321",
      second: "8765",
    },
    {
      read: "MobilePostgresSizes",
      field: "databaseSizes",
      answer: sizesAnswer,
      first: "7798 kB",
      second: "8 MB",
    },
    {
      read: "MobilePostgresTableScans",
      field: "databaseTableScans",
      answer: scansAnswer,
      first: "public.orders",
      second: "public.users",
    },
  ].map((read) => ({
    ...read,
    open: (app) => app.push("database"),
    notice: "metrics.refreshError",
    failed: "postgresInsights.transportError",
  })),
];
/** bex-api's answer when it could not, or would not, read the list. */
const unread = (list, code) => ({
  data: list.required
    ? null
    : { ...list.answer(list.first), [list.field]: null },
  errors: [refusal(list.field, code)],
});
const CRON_RUNS = LISTS.find(({ field }) => field === "cronJobRuns");
const listShown = (f, list) => {
  const text = treeText(f.root).replace(/(\d),(\d)/g, "$1$2");
  return {
    first: text.includes(list.first),
    second: text.includes(list.second),
    notice: text.includes(translate(list.notice)),
    failed: text.includes(translate(list.failed)),
  };
};
const openList = async (t, list) => {
  const app = await openApp(t, {
    changes: {
      ...datastoreAnswers(),
      [list.read]: () => list.answer(list.first),
    },
  });
  await list.open?.(app);
  await app.run(1);
  return { ...app, shown: () => listShown(app.f, list) };
};
const nothing = { first: false, second: false, notice: false, failed: false };

/** The text of the page in front, without the Status screen under it. */
const pageText = (app) =>
  treeText({
    container: app.f.root.container
      .queryAll((node) => node.type === "ScrollView")
      .at(-1),
  });

test("a service's page has the rows of its type and plan, and asks for no other metric", async (t) => {
  const everyRow = [
    "service.replicas",
    "metrics.cpu",
    "metrics.memory",
    "metrics.network",
    "safeActions.actions.restartService",
  ];
  const free = { runningPlan: "free" };
  for (const [changes, missing] of [
    [{ type: "web_service" }, []],
    [{ type: "private_service" }, []],
    [{ type: "background_worker" }, []],
    [{ type: "web_service", ...free }, ["metrics.cpu", "metrics.memory"]],
    [
      { type: "static_site", runningInstances: null, ...free },
      everyRow.filter((row) => row !== "metrics.network"),
    ],
    [
      { type: "cron_job", runningInstances: null },
      ["service.replicas", "metrics.cpu", "metrics.memory"],
    ],
  ]) {
    const metrics = new Set();
    const app = await openApp(t, {
      changes: {
        MobileServiceSupervision: () => serviceRow(changes),
        MobileMetricSnapshot: ({ name }) => {
          metrics.add(name);
          return metricAnswer(1);
        },
      },
    });
    try {
      await app.push("service");
      await app.run(1);
      const text = pageText(app);
      const type = JSON.stringify(changes);
      assert.deepEqual(
        everyRow.filter((row) => !text.includes(translate(row))),
        missing,
        type,
      );
      assert.ok(text.includes(translate("safeActions.actions.suspendService")));
      assert.deepEqual(
        [...metrics].sort(),
        missing.includes("metrics.cpu")
          ? ["BANDWIDTH"]
          : ["BANDWIDTH", "CPU", "MEMORY"],
        type,
      );
    } finally {
      await app.close();
    }
  }
});

test("CPU and memory of a service that stopped are no current values, and say when the last sample was", async (t) => {
  let stoppedAt = null;
  // The API's samples are two minutes apart and end at the time of the read, so
  // the newest one of a stopped service is another one at each read. This
  // phone's clock is 20 seconds slow.
  const newest = () => {
    const step = 120_000;
    const now = Date.now();
    const missed = stoppedAt ? Math.ceil((now - stoppedAt) / step) : 0;
    return new Date(now + 20_000 - missed * step).toISOString();
  };
  const app = await openApp(t, {
    changes: {
      MobileServiceSupervision: () => serviceRow(),
      // Outbound network has a sample at every step, also of a stopped one.
      MobileMetricSnapshot: ({ name }) =>
        name === "BANDWIDTH"
          ? metricAnswer(8765)
          : {
              metrics: {
                __typename: "MetricsResult",
                series: oneSample(4321, newest()),
              },
            },
    },
  });
  const rows = () => {
    const text = pageText(app).replace(/(\d),(\d)/g, "$1$2");
    return {
      values: text.split("4321").length - 1,
      ages:
        text.split(translate("metrics.lastSample", { time: "" }).trim())
          .length - 1,
      network: text.includes("8765"),
    };
  };
  const running = { values: 2, ages: 0, network: true };
  try {
    await app.push("service");
    await app.run(600);
    assert.deepEqual(rows(), running);

    stoppedAt = Date.now();
    await app.run(239);
    assert.deepEqual(rows(), running, "two samples are missing");
    let seconds = 239;
    while (rows().values) {
      await app.run(1);
      seconds += 1;
      assert.ok(seconds <= 300, "five minutes");
    }
    for (const end = seconds + 300; seconds < end; seconds += 1) {
      assert.deepEqual(
        rows(),
        { values: 0, ages: 2, network: true },
        `${seconds} s`,
      );
      await app.run(1);
    }
    const [lastSample] = translate("metrics.lastSample", { time: "|" }).split(
      "|",
    );
    assert.ok(
      pageText(app).includes(
        lastSample + formatTimestamp(newest(), "en").split(",")[0],
      ),
    );

    stoppedAt = null;
    await app.run(31);
    assert.deepEqual(rows(), running, "it runs again");

    // Reads that fail keep the values, under the notice that they may be old.
    app.answers.MobileMetricSnapshot = lost;
    await app.run(600);
    assert.deepEqual(rows(), running);
    assert.ok(pageText(app).includes(translate("metrics.refreshError")));
  } finally {
    await app.close();
  }
});

test("a suspended database keeps its disk figures, and its connections only while they are current", async (t) => {
  // The API's samples are two minutes apart and end at the time of the read.
  const step = 120_000;
  let stoppedAt = null;
  const newest = () => {
    const missed = stoppedAt ? Math.ceil((Date.now() - stoppedAt) / step) : 0;
    return new Date(Date.now() - missed * step).toISOString();
  };
  const measured = () => ({
    disk: oneSample(5432, newest()),
    capacity: oneSample(6543, newest()),
    connections: oneSample(4321, newest()),
  });
  const app = await openInsights(t, { MobilePostgresCapacity: measured });
  const { answers } = app;
  const [lastSample] = translate("metrics.lastSample", { time: "|" }).split(
    "|",
  );
  const age = () =>
    lastSample + formatTimestamp(newest(), "en").replace(/(\d),(\d)/g, "$1$2");
  const shown = () => app.shown("5432", "6543", "4321", lastSample);
  const current = ["5432", "6543", "4321"];
  const old = ["5432", "6543", lastSample];
  const page = answers.MobilePostgresLifecycle;
  try {
    await app.run(600);
    assert.deepEqual(shown(), current, "running");

    stoppedAt = Date.now();
    answers.MobilePostgresLifecycle = () => ({
      database: {
        ...page().database,
        status: "suspended",
        suspended: "suspended",
      },
    });
    await app.run(239);
    assert.deepEqual(shown(), current, "two samples are missing");
    let seconds = 239;
    while (shown().includes("4321")) {
      await app.run(1);
      seconds += 1;
      assert.ok(seconds <= 300, "five minutes");
    }
    for (const end = seconds + 300; seconds < end; seconds += 1) {
      assert.deepEqual(shown(), old, `${seconds} s`);
      await app.run(1);
    }
    assert.deepEqual(app.shown(age()), [age()]);

    stoppedAt = null;
    answers.MobilePostgresLifecycle = page;
    await app.run(31);
    assert.deepEqual(shown(), current, "it runs again");

    // Reads that fail keep the values, under the notice that they may be old.
    answers.MobilePostgresCapacity = lost;
    await app.run(600);
    assert.deepEqual(shown(), current);
    assert.equal(app.notices(), 1);
  } finally {
    await app.close();
  }
});

test("a store in memory says that it has no disk, and any other keeps its storage row", async (t) => {
  const noDisk = translate("keyValueInsights.noDisk");
  const noData = translate("metrics.noData");
  const stored = "4321 / 4321 (100.0%)";
  for (const [inMemory, series, expected] of [
    [true, [], { noDisk: true, noData: false, stored: false }],
    [false, oneSample(4321), { noDisk: false, noData: false, stored: true }],
    [false, [], { noDisk: false, noData: true, stored: false }],
    // The server did not say.
    [null, oneSample(4321), { noDisk: false, noData: false, stored: true }],
  ]) {
    const answers = datastoreAnswers();
    const app = await openApp(t, {
      changes: {
        ...answers,
        MobileKeyValueLifecycle: () => ({
          keyValue: { ...answers.MobileKeyValueLifecycle().keyValue, inMemory },
        }),
        MobileKeyValueInsights: () => ({
          disk: series,
          diskCapacity: series,
          memory: oneSample(8765),
          connections: oneSample(9876),
        }),
      },
    });
    const shown = () => {
      const text = pageText(app).replace(/(\d),(\d)/g, "$1$2");
      assert.ok(text.includes(translate("keyValueInsights.storage")), text);
      assert.ok(text.includes("8765") && text.includes("9876"), text);
      return {
        noDisk: text.includes(noDisk),
        noData: text.includes(noData),
        stored: text.includes(stored),
      };
    };
    try {
      await app.push("keyValue");
      await app.run(1);
      const about = `inMemory ${inMemory}, ${series.length} series`;
      assert.deepEqual(shown(), expected, about);
      // The page keeps what it knew when it cannot be read again.
      app.answers.MobileKeyValueLifecycle = lost;
      await app.run(31);
      assert.deepEqual(shown(), expected, `${about}, page lost`);
    } finally {
      await app.close();
    }
  }
});

test("an age is counted at its limit, and every 30 seconds before and after it", async (t) => {
  mockPollClock(t);
  const { useFreshness } = require("../src/common/hooks/freshness");
  const updatedAt = Date.now();
  let draws = 0;
  let status;
  const Age = () => {
    draws += 1;
    ({ status } = useFreshness(updatedAt, { staleAfterMs: 100_000 }));
    return null;
  };
  const root = createRoot();
  const run = async (seconds) => {
    for (let i = 0; i < seconds; i += 1)
      await React.act(async () => t.mock.timers.tick(1_000));
  };
  try {
    await React.act(async () => root.render(h(Age)));
    await run(99);
    assert.deepEqual({ status, draws }, { status: "fresh", draws: 4 });
    await run(1);
    assert.deepEqual({ status, draws }, { status: "stale", draws: 5 });
    await run(300);
    assert.deepEqual({ status, draws }, { status: "stale", draws: 15 });
  } finally {
    await React.act(async () => root.unmount());
    t.mock.timers.reset();
  }
});

test("a static site's logs open on Build and offer no filter that is always empty", async () => {
  const realFetch = globalThis.fetch;
  let read;
  globalThis.fetch = async (url) => {
    read = new URL(url).searchParams;
    return new Response(JSON.stringify({ logs: [], hasMore: false }));
  };
  const every = Object.keys(translate("logs.type"));
  try {
    for (const [type, offered, opensOn] of [
      ["static_site", ["all", "build"], "build"],
      ["web_service", every, "app"],
    ]) {
      const layout = await openLayout({
        ...healthyAnswers(),
        MobileServiceSupervision: () => serviceRow({ type }),
      });
      const chip = (name) =>
        button(layout.root, translate(`logs.type.${name}`));
      const selected = () =>
        every.filter((name) => chip(name)?.props.accessibilityState.selected);
      try {
        await layout.link("/services/srv-a/logs");
        await layout.answer();
        await React.act(() => new Promise((done) => setTimeout(done, 0)));
        assert.deepEqual(every.filter(chip), offered, type);
        assert.deepEqual(selected(), [opensOn], type);
        assert.deepEqual(read.getAll("type"), [opensOn], type);
        await press(layout, translate("logs.type.all"));
        assert.deepEqual(selected(), ["all"], type);
      } finally {
        await layout.close();
      }
    }
  } finally {
    globalThis.fetch = realFetch;
  }
});

test("a list keeps what it showed, with its notice, until it is read again", async (t) => {
  for (const list of LISTS) {
    const app = await openList(t, list);
    const { f, answers, shown } = app;
    const kept = { ...nothing, first: true, notice: true };
    try {
      assert.deepEqual(shown(), { ...nothing, first: true }, list.read);
      for (const [failure, answer] of [
        ["lost", lost],
        ["unread", () => unread(list, "INTERNAL")],
        ["lost again", lost],
      ]) {
        const label = `${list.read}: ${failure}`;
        answers[list.read] = answer;
        await app.run(31);
        assert.deepEqual(shown(), kept, label);
        await untilRead(t, f, list.read);
        assert.deepEqual(shown(), kept, `${label}, reading`);
      }
      answers[list.read] = () => list.answer(list.second);
      await app.answer();
      assert.deepEqual(shown(), { ...nothing, second: true }, list.read);
    } finally {
      await app.close();
    }
  }
});

test("the counts of a kept Status list are kept with it, and only an answer makes it new", async (t) => {
  const app = await openList(t, LISTS[0]);
  const { f, answers } = app;
  const updated = () =>
    treeText(f.root).includes(translate("freshness.current"));
  try {
    assert.equal(updated(), true);
    answers.MobileResourceStatus = lost;
    await app.run(31);
    assert.match(treeText(f.root), / 1 Healthy 0 Review 0 Unknown /);
    assert.equal(updated(), false);
    await untilRead(t, f, "MobileResourceStatus");
    assert.equal(updated(), false);
  } finally {
    await app.close();
  }
});

test("a list keeps nothing that the server refuses", async (t) => {
  for (const list of LISTS) {
    const app = await openList(t, list);
    const { answers, shown } = app;
    try {
      answers[list.read] = lost;
      await app.run(31);
      assert.equal(shown().first, true, list.read);
      for (const answer of [() => unread(list, "FORBIDDEN"), lost]) {
        answers[list.read] = answer;
        await app.run(31);
        assert.equal(shown().first, false, list.read);
      }
    } finally {
      await app.close();
    }
  }
});

/** The page of a database whose three insight reads answer, and its texts. */
async function openInsights(t, changes = {}) {
  const app = await openApp(t, {
    changes: {
      ...datastoreAnswers(oneSample(4321)),
      MobilePostgresSizes: () => sizesAnswer("7798 kB"),
      MobilePostgresTableScans: () => scansAnswer("orders"),
      ...changes,
    },
  });
  await app.push("database");
  await app.run(1);
  const reads = [
    "MobilePostgresCapacity",
    "MobilePostgresSizes",
    "MobilePostgresTableScans",
  ];
  return {
    ...app,
    reads,
    lose: () => reads.forEach((name) => (app.answers[name] = lost)),
    /** Each of these keys or values, and whether the card shows it. */
    shown: (...wanted) => {
      const page = treeText(app.f.root).replace(/(\d),(\d)/g, "$1$2");
      // Not the Status screen below it, whose words are the same.
      const text = page.slice(
        page.indexOf(translate("postgresInsights.title")),
      );
      return wanted.filter((key) => {
        const copy = translate(`postgresInsights.${key}`);
        return text.includes(copy === `postgresInsights.${key}` ? key : copy);
      });
    },
    notices: () =>
      treeText(app.f.root).split(translate("metrics.refreshError")).length - 1,
  };
}
const INSIGHT_VALUES = ["4321", "7798 kB", "public.orders"];

test("a database is not called reachable on an answer that could not be had again", async (t) => {
  const app = await openInsights(t);
  const { f, answers, reads, lose, shown, notices } = app;
  const states = [
    ...["current", "stale", "degraded", "transport-error"].map(
      (state) => `connectionState.${state}`,
    ),
    "transportError",
  ];
  const partial = "state.degraded";
  const healthy = Object.fromEntries(
    reads.map((name) => [name, answers[name]]),
  );
  try {
    assert.deepEqual(shown(...states), ["connectionState.current"]);
    lose();
    await app.run(31);
    const kept = [...INSIGHT_VALUES, "connectionState.stale"];
    assert.deepEqual(shown(...INSIGHT_VALUES, ...states, partial), kept);
    await untilRead(t, f, "MobilePostgresSizes");
    assert.deepEqual(shown(...INSIGHT_VALUES, ...states, partial), kept);
    Object.assign(answers, healthy);
    await app.answer();
    assert.deepEqual(shown(...states, partial), ["connectionState.current"]);

    // The logical size is under Capacity, a table's size under the tables.
    answers.MobilePostgresSizes = lost;
    await app.run(31);
    assert.equal(notices(), 2);
    answers.MobilePostgresSizes = healthy.MobilePostgresSizes;

    // Opened again, the page begins with what the cache holds.
    await app.back();
    lose();
    await app.push("database");
    await app.run(1);
    assert.deepEqual(shown(...INSIGHT_VALUES, ...states, partial), kept);
  } finally {
    await app.close();
  }
});

test("a database that is suspended or starting keeps no earlier insights, also when it cannot be asked again", async (t) => {
  const refused = (field, sentence) => () => ({
    data: { [field]: null },
    errors: [{ message: `service unavailable: ${sentence}`, path: [field] }],
  });
  const ofDatabase = ["7798 kB", "public.orders"];
  for (const [state, sentence] of [
    ["suspended", "database is suspended; resume it to run SQL"],
    ["starting", "database is restarting; run SQL once it is available"],
  ]) {
    const app = await openInsights(t);
    const { f, answers, lose, shown } = app;
    const blocked = [`connectionState.${state}`, `blocked.${state}`];
    try {
      assert.deepEqual(shown(...ofDatabase), ofDatabase);
      answers.MobilePostgresSizes = refused("databaseSizes", sentence);
      answers.MobilePostgresTableScans = refused(
        "databaseTableScans",
        sentence,
      );
      await app.run(31);
      assert.deepEqual(shown(...ofDatabase, ...blocked), blocked);
      await untilRead(t, f, "MobilePostgresSizes");
      assert.deepEqual(shown(...ofDatabase, ...blocked), blocked, "reading");

      // Its metrics are not read from the database: they stay.
      lose();
      await app.run(31);
      assert.deepEqual(shown(...INSIGHT_VALUES, "transportError"), [
        "4321",
        "transportError",
      ]);
    } finally {
      await app.close();
    }
  }
});

test("a suspended database's insights do not come back with a lost poll", async (t) => {
  const app = await openInsights(t);
  const { answers, lose, shown, notices } = app;
  const page = answers.MobilePostgresLifecycle;
  const blocked = ["connectionState.suspended", "blocked.suspended"];
  try {
    // The page learns it, and no insight can be read after that.
    answers.MobilePostgresLifecycle = () => ({
      database: {
        ...page().database,
        status: "suspended",
        suspended: "suspended",
      },
    });
    lose();
    await app.run(31);
    assert.deepEqual(shown("public.orders", ...blocked), blocked);
    // One notice, for the capacity that is still shown.
    assert.equal(notices(), 1);
  } finally {
    await app.close();
  }
});

test("a part of the capacity that was never read is missing, not old", async (t) => {
  const answer = {
    disk: oneSample(4321),
    capacity: oneSample(5432),
    connections: null,
  };
  const app = await openInsights(t, {
    MobilePostgresCapacity: () => ({
      data: answer,
      errors: [refusal("connections", "INTERNAL")],
    }),
  });
  const { answers, shown, notices } = app;
  try {
    assert.deepEqual(shown("4321", "state.degraded", "state.stale"), [
      "4321",
      "state.degraded",
    ]);
    assert.equal(notices(), 0);
    await app.run(31);
    assert.equal(notices(), 0, "the rest is new");

    // Nothing was measured: there is no value to call old.
    answers.MobilePostgresCapacity = () => ({
      disk: [],
      capacity: [],
      connections: [],
    });
    await app.run(31);
    answers.MobilePostgresCapacity = lost;
    await app.run(31);
    assert.equal(notices(), 0);
    assert.deepEqual(shown("state.degraded", "state.stale"), [
      "state.degraded",
    ]);
  } finally {
    await app.close();
  }
});

test("the Key Value card is not current on values that could not be read again", async (t) => {
  const list = LISTS.find(({ read }) => read === "MobileKeyValueInsights");
  const measured = () => {
    const now = new Date().toISOString();
    return {
      disk: oneSample(1, now),
      diskCapacity: oneSample(2, now),
      memory: oneSample(3, now),
      connections: oneSample(4, now),
    };
  };
  const app = await openList(t, { ...list, answer: measured });
  const { f, answers } = app;
  const says = (state) =>
    treeText(f.root)
      .replace(/\s+/g, " ")
      .includes(
        `${translate("keyValueInsights.window")} · ${translate(`freshness.${state}`)}`,
      );
  try {
    assert.equal(says("current"), true, treeText(f.root));
    answers[list.read] = lost;
    await app.run(31);
    assert.equal(says("stale"), true, treeText(f.root));
    await untilRead(t, f, list.read);
    assert.equal(says("stale"), true, "reading");
    answers[list.read] = measured;
    await app.answer();
    assert.equal(says("current"), true);
  } finally {
    await app.close();
  }
});

test("a refresh of the cron runs that fails keeps the earlier ones, and is not the refresh an action waits for", async (t) => {
  const app = await openApp(t);
  const { f, answers } = app;
  const runs = countdown(25, 1).map((number) => cronRun(number));
  const history = ({ cursor, limit }) => {
    const start = runs.findIndex((run) => run.id === cursor) + 1;
    return { cronJobRuns: runs.slice(start, start + limit) };
  };
  const shown = () => new Set(treeText(f.root).match(/crr-\d+/g)).size;
  const required = () =>
    treeText(f.root).includes(translate("cron.refreshRequired"));
  try {
    answers.MobileCronRuns = history;
    await app.push("service");
    await app.run(1);
    await press(f, translate("cron.loadMore"));
    await app.answer();
    assert.equal(shown(), 20);

    answers.MobileCronRuns = lost;
    const scroll = f.root.container
      .queryAll((node) => node.props.refreshControl)
      .at(-1);
    await React.act(async () => {
      scroll.props.refreshControl.props.onRefresh();
    });
    await app.answer();
    assert.equal(shown(), 20);
    assert.ok(action(f, translate("cron.loadMore")));
    assert.equal(action(f, translate("cron.runNow")), undefined);

    answers.MobileCronRuns = history;
    await app.run(31);
    answers.MobileRunCronJob = timedOut;
    await press(f, translate("cron.runNow"));
    await press(f, translate("safeActions.confirm"));
    await app.run(10);
    assert.equal(required(), true);
    for (const [answer, still] of [
      [lost, true],
      [() => unread(CRON_RUNS, "INTERNAL"), true],
      [history, false],
    ]) {
      answers.MobileCronRuns = answer;
      await press(f, translate("cron.refresh"));
      await app.answer();
      assert.equal(required(), still);
    }
  } finally {
    await app.close();
  }
});

test("a list that stays on screen shows nothing of another workspace or service", async (t) => {
  const {
    MetricSnapshots,
  } = require("../src/features/metrics/metric-snapshots");
  const { CronRunsCard } = require("../src/features/cron/cron-runs-card");
  const {
    KeyValueInsightsCard,
  } = require("../src/features/keyvalue/keyvalue-insights-card");
  const {
    PostgresInsightsCard,
  } = require("../src/features/postgres/postgres-insights-card");
  const running = { status: "available", suspended: "not_suspended" };
  const database = (id) =>
    h(PostgresInsightsCard, { databaseId: id, ...running });
  const cards = {
    MobileKeyValueInsights: (id) =>
      h(KeyValueInsightsCard, { resourceId: id, ...running }),
    MobilePostgresCapacity: database,
    MobilePostgresSizes: database,
    MobilePostgresTableScans: database,
    MobileMetricSnapshot: (id) => h(MetricSnapshots, { resourceId: id }),
    MobileCronRuns: (id) =>
      h(CronRunsCard, {
        serviceId: id,
        serviceLabel: id,
        suspended: false,
        serviceEvidenceCurrent: true,
        onOpenLogs: () => undefined,
      }),
    MobileAgentSessions: () => h(SessionsListScreen),
    // Without the AccessBoundary that would unmount it.
    MobileResourceStatus: () => h(ResourceStatusScreen),
  };
  for (const list of LISTS) {
    const card = cards[list.read];
    mockPollClock(t);
    const answers = {
      ...healthyAnswers(),
      ...datastoreAnswers(),
      MobileWorkspaces: () => workspaceData(["tea-a", "tea-b"]),
      [list.read]: () => list.answer(list.first),
    };
    const f = await fixture();
    const run = async (seconds) => {
      for (let i = 0; i < seconds * 2; i += 1) {
        await answerAll(f.requests, answers);
        await React.act(async () => t.mock.timers.tick(500));
      }
    };
    const shown = () => listShown(f, list);
    try {
      await run(1);
      await f.update(() => card("srv-a"));
      await run(1);
      answers[list.read] = lost;
      await run(31);
      const kept = { ...nothing, first: true, notice: true };
      assert.deepEqual(shown(), kept, list.read);

      await f.update(() => card("srv-b"));
      if (card.length === 0)
        await React.act(async () =>
          f.observed.workspace.switchWorkspace("tea-b"),
        );
      assert.equal(shown().first, false, `${list.read}: reading`);
      await run(31);
      const failed = { ...nothing, failed: true };
      const spinners = () =>
        f.root.container.queryAll((node) => node.type === "ActivityIndicator")
          .length;
      assert.deepEqual(shown(), failed, list.read);
      assert.equal(spinners(), 0, list.read);
      // Only the header of a tab says that it is read again.
      await untilRead(t, f, list.read);
      assert.deepEqual(shown(), failed, `${list.read}: read again`);
      assert.equal(spinners(), card.length === 0 ? 1 : 0, list.read);
    } finally {
      await f.close();
      t.mock.timers.reset();
    }
  }
});

test("the router opens the invite screen for an invite link and never holds its token", () => {
  const { redirectSystemPath } = require("../app/+native-intent");
  const token = "a".repeat(32);
  const config = linking();
  for (const link of [
    `https://dashboard.bex.co/invite?invite=${token}`,
    `https://dashboard.bex.co/invite#invite=${token}`,
    `https://dashboard.bex.co/invite?a=b#org-invite=${token}`,
    `https://dashboard.bex.co/team-invite/${token}`,
    `https://dashboard.bex.co/org-invite/${token}`,
    `bex://invite?invite=${token}`,
  ]) {
    const path = redirectSystemPath({ path: link, initial: true });
    let state = getStateFromPath(path, config, []);
    assert.ok(!JSON.stringify(state).includes(token), link);
    while (state.routes.at(-1).state) state = state.routes.at(-1).state;
    assert.equal(state.routes.at(-1).name, "invite", link);
  }
});

test("leaving an invitation opens Status, and leaves no other page or app open behind it", async (t) => {
  const { Redirect } = adapters["expo-router"];
  t.after(() => {
    inviteState = readyInvite;
    adapters["expo-router"].Redirect = Redirect;
  });
  adapters["expo-router"].Redirect = ({ href }) =>
    React.useEffect(() => appRouter.replace(href), [href]);
  const membership = { kind: "workspace", id: "tea-a", name: "Acme" };
  for (const [state, leaveKey] of [
    [readyInvite, "common.backToStatus"],
    [{ status: "terminal", failure: "invalid" }, "common.backToStatus"],
    [
      { status: "accepted", membership, refreshFailed: false },
      "invite.openWorkspace",
    ],
  ])
    for (const before of ["a cold start", "Status", "a service"]) {
      const name = `${state.status} over ${before}`;
      inviteState = state;
      const cold = before === "a cold start";
      const app = await openLayout(
        healthyAnswers(),
        cold ? "/invite" : undefined,
        undefined,
        ["index", "invite"],
      );
      try {
        if (before === "a service") await app.link("/services/srv-a");
        if (!cold) await app.link("/invite");
        await app.answer();
        assert.equal(app.rootScreens().at(-1), "invite", name);
        await press(app, translate(leaveKey));
        await app.answer();
        // A second app would poll beside the first, and the swipe that opens
        // the drawer would go back to it.
        assert.deepEqual(app.rootScreens(), ["(app)"], name);
        assert.equal(app.text().trim(), "Tabs", name);
      } finally {
        await app.close();
      }
    }
});

test("the sign-in callback hands on the address that arrived", async () => {
  const { default: OAuthRedirect } = require("../app/oauth2redirect");
  const linking = adapters["expo-linking"];
  const router = adapters["expo-router"];
  const { useLocalSearchParams } = router;
  const params = { code: "c", state: "s" };
  const right = "co.bex.mobile:/oauth2redirect";
  let url;
  let cleared = 0;
  const completed = [];
  const { useLinkingURL, clearInitialURL } = linking;
  router.useLocalSearchParams = () => params;
  linking.useLinkingURL = () => url;
  linking.clearInitialURL = () => (cleared += 1);
  auth = {
    state: { status: "signedOut" },
    completeSignIn: async (address) => {
      completed.push(address);
      if (!address.startsWith(right)) throw new Error("refused");
    },
  };
  try {
    url = "bex://oauth2redirect?code=c&state=s";
    const f = await fixture(() => React.createElement(OAuthRedirect));
    try {
      assert.deepEqual(completed, [url]);
      assert.ok(treeText(f.root).includes(translate("auth.signInError")));
      // The real callback after it is still taken, once.
      url = `${right}?code=c&state=s&scope=openid&iss=x`;
      await f.update(() => React.createElement(OAuthRedirect));
      await f.update(() => React.createElement(OAuthRedirect));
      assert.deepEqual(completed.slice(1), [url]);
      assert.ok(treeText(f.root).includes(translate("auth.callbackTitle")));
      assert.equal(cleared, 0, "the open screen still checks it");
    } finally {
      await f.close();
    }
    assert.equal(cleared, 1);
    // A platform that gives no address does not break sign-in.
    completed.length = 0;
    url = null;
    const g = await fixture(() => React.createElement(OAuthRedirect));
    try {
      assert.deepEqual(completed, [`${right}?code=c&state=s`]);
    } finally {
      await g.close();
    }
  } finally {
    auth = {};
    router.useLocalSearchParams = useLocalSearchParams;
    Object.assign(linking, { useLinkingURL, clearInitialURL });
  }
});

// --- Large text, long names and a turned phone (w42-routine/013) ---
const { StyleSheet } = adapters["react-native"];
const styleOf = (node) => StyleSheet.flatten([node.props.style]);
const textsIn = (node) =>
  node.type === "Text"
    ? [node]
    : node.queryAll((child) => child.type === "Text");
/** Each row of `page` that is not free to wrap, as the texts it puts beside each other. */
const textsBeside = (page) =>
  page
    .queryAll(
      (node) =>
        styleOf(node).flexDirection === "row" &&
        styleOf(node).flexWrap !== "wrap",
    )
    .map((row) =>
      row.children
        .filter((child) => typeof child !== "string")
        .filter(
          (child) =>
            textsIn(child).length ||
            child.type === "Svg" ||
            child.queryAll((node) => node.type === "Svg").length,
        )
        .map((child) => treeText({ container: child })),
    )
    .filter((beside) => beside.length > 1);

/** Enough samples for a chart. */
const series = [
  {
    __typename: "MetricSeries",
    unit: "bytes",
    labels: [],
    values: [
      { __typename: "MetricValue", time: "2026-12-21T00:00:00Z", value: 1 },
      { __typename: "MetricValue", time: "2026-12-21T00:01:00Z", value: 2 },
    ],
  },
];

test("at the largest text size a label has its own line, and its longest word fits it", async (t) => {
  t.after(() => (fontScale = 1));
  // The longest names these pages show, in the two languages checked on a phone.
  const pages = {
    cronJob: ["cron.title", "metrics.network"],
    service: [
      "service.latestDeploy",
      "service.replicas",
      "metrics.memory",
      "metrics.network",
      "activity.timelineTitle",
      "events.types.env_vars_changed",
      "vocabulary.status.build_failed",
      "safeActions.actions.rollbackDeploy",
      "safeActions.actions.restartService",
    ],
    database: [
      "datastores.id",
      "postgresInsights.connection",
      "postgresInsights.logicalSize",
      "postgresInsights.diskCapacity",
      "safeActions.actions.restartDatabase",
    ],
    keyValue: [
      "keyValueInsights.connectionHealth",
      "keyValueInsights.storage",
      "keyValueInsights.memory",
      "safeActions.actions.suspendKeyValue",
    ],
  };
  for (const language of ["en", "de"]) {
    for (const [name, keys] of Object.entries(pages)) {
      fontScale = 3.571;
      const app = await openApp(t);
      try {
        locale = language;
        Object.assign(app.answers, datastoreAnswers(series), {
          MobileServiceSupervision: () =>
            serviceRow({
              type: name === "cronJob" ? "cron_job" : "web_service",
            }),
          MobileMetricSnapshot: () => ({
            metrics: { __typename: "Metrics", series, degradedSources: [] },
          }),
          MobileDeployHistory: () => ({
            deploys: [
              { ...deployRow(30), status: "build_failed" },
              deployRow(20),
              { ...deployRow(10), status: "deactivated" },
            ],
          }),
          MobileDeployActions: () => ({
            deployActions: deployRows(false, true),
          }),
          MobileServiceEvents: () => ({
            serviceEvents: [eventRow(20, "env_vars_changed")],
          }),
          MobileCronRuns: () => ({ cronJobRuns: [cronRun(1)] }),
        });
        await app.push(name === "cronJob" ? "service" : name);
        await app.run(1);
        const page = app.f.root.container
          .queryAll((node) => node.type === "ScrollView")
          .at(-1);
        assert.deepEqual(textsBeside(page), [], `${language} ${name}`);
        for (const key of keys) {
          const label = translate(key);
          const [text] = page.queryAll(
            (node) => node.type === "Text" && node.children.join("") === label,
          );
          assert.ok(text, `${label} is on the ${name} page`);
          const longest = Math.max(
            ...label.split(/[\s-]+/).map((word) => word.length),
          );
          // A letter of a long word is at most 0.6 of the font size wide, and
          // a card leaves 326 of the 390 points.
          const width = longest * 0.6 * styleOf(text).fontSize * fontScale;
          assert.ok(width <= 326, `${label}: ${width}`);
        }
      } finally {
        await app.close();
      }
    }
  }
});

/** How a text is drawn: its lines, and its size and longest word on the screen. */
const drawn = (page, text) => {
  const [node] = page.queryAll(
    (child) => child.type === "Text" && child.children.join("") === text,
  );
  assert.ok(node, `${text} is on the page`);
  const size = styleOf(node).fontSize * fontScale;
  const words = text.match(/[\p{L}\p{N}.]+/gu).map((word) => word.length);
  return {
    lines: node.props.numberOfLines,
    ellipsis: node.props.ellipsizeMode,
    size,
    // A letter of a long word is at most 0.6 of the font size wide.
    longest: Math.max(...words) * 0.6 * size,
  };
};

test("at the largest text size a full-screen message keeps its words whole, on lines that stay together", async (t) => {
  const { default: NotFound } = require("../app/+not-found");
  const { AuthStateScreen } = require("../src/features/auth/auth-screen");
  const { InviteScreen } = require("../src/features/invites/invite-screen");
  t.after(async () => {
    fontScale = 1;
    inviteState = readyInvite;
    await turn(UPRIGHT);
  });
  const message = (name) => [
    () =>
      React.createElement(AuthStateScreen, {
        titleKey: `${name}Title`,
        bodyKey: `${name}Body`,
        noticeKey: "auth.signOutUnconfirmed",
        actionKey: "auth.signInAction",
        onAction: () => undefined,
      }),
    `${name}Title`,
  ];
  const invitation = (state, titleKey) => [
    () => {
      inviteState = state;
      return React.createElement(InviteScreen);
    },
    titleKey,
  ];
  const signIn = message("auth.signIn");
  const organization = invitation(
    { status: "ready", kind: "organization" },
    "invite.organizationTitle",
  );
  const membership = { kind: "workspace", id: "tea-a", name: "bex-canary" };
  const messages = [
    signIn,
    ...[
      "auth.loading",
      "auth.expired",
      "auth.callback",
      "workspace.switching",
      "workspace.offline",
      "workspace.error",
      "workspace.empty",
      "deepLink.invalid",
      "service.notFound",
      "datastores.notFound",
      "agentSessions.detail.notFound",
    ].map(message),
    [() => React.createElement(NotFound), "common.notFoundTitle"],
    organization,
    invitation(readyInvite, "invite.title"),
    invitation(
      { status: "retryable", kind: "workspace", failure: "transport" },
      "invite.retryTitle",
    ),
    invitation(
      { status: "terminal", failure: "invalid" },
      "invite.failedTitle",
    ),
    invitation(
      { status: "accepted", membership, refreshFailed: true },
      "invite.acceptedTitle",
    ),
  ];
  const f = await fixture();
  /** The message's texts, its button's left out: size, line and longest word. */
  const show = async (render) => {
    await f.update(render);
    const { container } = f.root;
    const buttons = container.queryAll((node) => node.type === "Pressable");
    return textsIn(container)
      .filter((node) => !buttons.some((it) => textsIn(it).includes(node)))
      .map((node) => {
        const text = node.children.join("");
        const { fontSize, lineHeight, textAlign } = styleOf(node);
        assert.equal(textAlign, "center", text);
        const { longest } = drawn(container, text);
        return { text, fontSize, lineHeight, longest };
      });
  };
  try {
    for (const language of ["en", "de", "ru"]) {
      locale = language;
      for (const [render, titleKey] of messages) {
        fontScale = 1;
        const normal = await show(render);
        assert.equal(normal[0].text, translate(titleKey));
        fontScale = 3.571;
        // A message takes 560 points of a turned phone, and has two margins.
        for (const [window, room] of [
          [UPRIGHT, 358],
          [TURNED, 528],
        ]) {
          await turn(window);
          for (const [index, large] of (await show(render)).entries()) {
            const { text, fontSize, lineHeight } = normal[index];
            assert.equal(large.text, text);
            assert.ok(large.longest <= room, `${text}: ${large.longest}`);
            // Both are rounded up to whole points on the screen.
            const spread = large.lineHeight / large.fontSize;
            const change = Math.abs(spread - lineHeight / fontSize);
            assert.ok(change < 1 / large.fontSize, `${text}: ${change}`);
          }
        }
        await turn(UPRIGHT);
      }
    }
    // At the normal text size nothing is made smaller.
    fontScale = 1;
    locale = "de";
    const sizes = async (render) =>
      (await show(render)).map(({ fontSize, lineHeight }) => [
        fontSize,
        lineHeight,
      ]);
    assert.deepEqual(await sizes(signIn[0]), [
      [28, 33.99],
      [14, 20.99],
      [14, 20.99],
    ]);
    assert.deepEqual(await sizes(organization[0]), [
      [24, 28.99],
      [14, 23.99],
    ]);
  } finally {
    await f.close();
  }
});

test("at the largest text size Status puts each count and each amount on its own line, in whole words", async (t) => {
  t.after(() => (fontScale = 1));
  for (const language of ["en", "ru"]) {
    fontScale = 3.571;
    const app = await openApp(t);
    try {
      locale = language;
      const usage = usageAnswer("storage_gb_seconds").usage;
      app.answers.MobileUsageGlance = () => ({
        usage: {
          ...usage,
          coverage: {
            ...usage.coverage,
            state: "partial",
            degradedSources: ["storage"],
          },
        },
      });
      await app.run(301);
      const [page] = app.f.root.container.queryAll(
        (node) => node.type === "ScrollView",
      );
      assert.deepEqual(textsBeside(page), [], language);
      // A card leaves 326 of the 390 points, and the page 358.
      for (const [key, room] of [
        ["status.overview", 358],
        ["status.body", 358],
        ["status.healthy", 326],
        ["status.review", 326],
        ["status.unknown", 326],
        ["usageGlance.title", 326],
        ["usageGlance.states.partial", 326],
        ["usageGlance.meters.storage_gb_seconds", 326],
      ]) {
        const { longest } = drawn(page, translate(key));
        assert.ok(longest <= room, `${translate(key)}: ${longest}`);
      }
      // The three counts are a list, not columns.
      const counts = page.queryAll((node) =>
        ["healthy", "review", "unknown"].every((key) =>
          node.children.some(
            (child) =>
              typeof child !== "string" &&
              treeText({ container: child }).endsWith(
                translate(`status.${key}`),
              ),
          ),
        ),
      );
      assert.equal(counts.length, 1);
      assert.notEqual(styleOf(counts[0]).flexDirection, "row");
    } finally {
      await app.close();
    }
  }
});

/** The row of a list that starts with `name`. */
const rowOf = (app, name) =>
  app.f.root.container.queryAll(
    (node) =>
      node.type === "Pressable" && textsIn(node)[0]?.children.join("") === name,
  )[0];

test("every state on Sessions keeps its words whole, and at the largest text size it stands below its session", async (t) => {
  t.after(() => (fontScale = 1));
  const phases = Object.keys(translations.en.agentSessions.phase);
  for (const language of ["en", "de", "pt", "ru"])
    // Just below the size at which texts go below each other, and above it.
    for (const scale of [1, 1.235, 3.571]) {
      fontScale = scale;
      const app = await openApp(t, {
        changes: {
          MobileAgentSessions: () => ({
            agentSessions: phases.map((phase) => ({
              ...sessionRow(`acme/${phase}`),
              id: `ags-${phase}`,
              phase,
            })),
          }),
        },
      });
      try {
        locale = language;
        await app.tab("sessions");
        await app.run(31);
        for (const phase of phases) {
          const row = rowOf(app, `acme/${phase}`);
          const state = translate(`agentSessions.phase.${phase}`);
          const what = `${state} at ${scale}`;
          const shown = drawn(row, state);
          assert.equal(shown.lines, undefined, what);
          const [name, ...others] = textsIn(row);
          const column = others.find(
            (node) => node.children.join("") === state,
          ).parent;
          const large = scale > 1.3;
          assert.equal(column === name.parent, large, what);
          // The row's 326 points less the icon, the gaps and the chevron.
          const room = large ? 258 : styleOf(column).maxWidth - 20;
          assert.ok(shown.longest <= room, `${what}: ${shown.longest}`);
        }
      } finally {
        await app.close();
      }
    }
});

test("at the largest text size Status shows each type and state whole", async (t) => {
  t.after(() => (fontScale = 1));
  const { serviceType: types, status: states } = translations.en.vocabulary;
  const [service] = statusAnswer().services;
  const row = (id, changes) => ({
    ...service,
    id,
    displayName: id,
    ...changes,
  });
  for (const language of ["en", "de", "pt", "ru"])
    for (const scale of [1.235, 3.571]) {
      fontScale = scale;
      const app = await openApp(t, {
        changes: {
          MobileResourceStatus: () => ({
            ...statusAnswer(),
            services: [
              ...Object.keys(types).map((type) => row(type, { type })),
              ...Object.keys(states).map((phase) => row(phase, { phase })),
            ],
          }),
        },
      });
      try {
        locale = language;
        await app.run(31);
        const large = scale > 1.3;
        for (const [kind, words, room] of [
          ["serviceType", types, 248],
          // Less the dot and its gap.
          ["status", states, 236],
        ])
          for (const word of Object.keys(words)) {
            const text = translate(`vocabulary.${kind}.${word}`);
            const what = `${text} at ${scale}`;
            const { lines, longest } = drawn(rowOf(app, word), text);
            assert.equal(lines, large ? undefined : 1, what);
            if (large) assert.ok(longest <= room, `${what}: ${longest}`);
          }
        // Beside the name a long state does not grow until it is cut.
        if (language === "de" && !large)
          assert.equal(drawn(rowOf(app, "failed"), "Fehlgeschlagen").size, 13);
      } finally {
        await app.close();
      }
    }
});

test("the header shows the workspace's whole name at the largest text size, beside New too", async (t) => {
  t.after(() => (fontScale = 1));
  const name = "acme-platform";
  const accounts = () => {
    const { workspaces } = workspaceData();
    return { workspaces: [{ ...workspaces[0], name }] };
  };
  fontScale = 3.571;
  const app = await openApp(t, {
    changes: {
      MobileWorkspaces: accounts,
      MobileWorkspaceAccess: () => ({ ...accounts(), ...everyGrant() }),
    },
  });
  const { container } = app.f.root;
  try {
    // The header's spinner keeps its place, or the name would change its lines
    // with every refresh.
    const headers = () =>
      container.queryAll((node) =>
        node.children.some(({ type }) => type === "AppDrawerButton"),
      );
    const spinner = () =>
      headers()[0].children.find(({ type }) => type === "ActivityIndicator");
    assert.equal(spinner().props.animating, false);
    // The menu button, the spinner and three gaps leave 286 points.
    let title = drawn(headers()[0], name);
    assert.deepEqual([title.lines, title.ellipsis], [2, "middle"]);
    assert.ok(title.longest <= 286, `${title.longest}`);
    // It stays on screen, so it only doubles.
    assert.ok(title.size <= 40.01);

    await app.tab("sessions");
    await app.run(1);
    const sessions = headers().at(-1);
    const [right] = sessions.queryAll((node) => node.props.onLayout);
    assert.ok(treeText({ container: right }).includes("New"));
    await React.act(async () =>
      right.props.onLayout({ nativeEvent: { layout: { width: 120 } } }),
    );
    title = drawn(sessions, name);
    assert.ok(title.longest <= 286 - 128, `${title.longest}`);
    assert.equal(title.lines, 2);
  } finally {
    await app.close();
  }
});

test("a tab's header is no part of the page that scrolls, and iOS still finds that page for its tab bar", async (t) => {
  const app = await openApp(t);
  const { container } = app.f.root;
  try {
    for (const tab of ["index", "activity", "sessions"]) {
      await app.tab(tab);
      await app.run(1);
      const screen = container
        .queryAll((node) => node.type === "SafeAreaView")
        .at(-1);
      const buttons = (node) =>
        node.queryAll(({ type }) => type === "AppDrawerButton").length;
      assert.equal(buttons(screen), 1, tab);
      // React Native loses track of a header that it moves with the scrolling,
      // and its buttons then drop each press that moves.
      let first = screen;
      while (first.type !== "ScrollView") first = first.children[0];
      assert.equal(buttons(first), 0, tab);
    }
  } finally {
    await app.close();
  }
});

test("the page moves its search field above the keyboard", async (t) => {
  const app = await openApp(t);
  const { container } = app.f.root;
  try {
    for (const tab of ["index", "activity"]) {
      await app.tab(tab);
      await app.run(1);
      const page = container
        .queryAll((node) => node.type === "ScrollView")
        .filter(
          (node) =>
            node.queryAll(({ props }) => props.testID === "resource-search")
              .length,
        )
        .at(-1);
      assert.equal(page.props.automaticallyAdjustKeyboardInsets, true, tab);
    }
  } finally {
    await app.close();
  }
});

test("on a phone of either kind the keyboard leaves in view what belongs to its field", async (t) => {
  const { Platform } = adapters["react-native"];
  t.after(() => {
    Platform.OS = "ios";
    phone = UPRIGHT;
  });
  /** The view that makes room for the keyboard, around a field. */
  const roomAround = (container, placeholder) =>
    container
      .queryAll((node) => node.type === "KeyboardAvoidingView")
      .find(
        (node) =>
          node.queryAll(({ props }) => props.placeholder === placeholder)
            .length,
      ).props;
  const bar = 24;
  phone = { ...UPRIGHT, bottom: bar };
  for (const os of ["ios", "android"]) {
    Platform.OS = os;
    const app = await openComposerWith(t);
    try {
      const { container } = app.f.root;
      const form = roomAround(container, composerText("promptPlaceholder"));
      assert.equal(form.behavior, "padding", os);

      await press(app.f, composerText("repo"));
      const list = roomAround(container, composerText("searchRepo"));
      assert.equal(list.behavior, "padding", os);
      const sheet = container
        .queryAll((node) => styleOf(node).borderTopLeftRadius > 0)
        .at(-1);
      const below = styleOf(sheet).paddingBottom;
      assert.equal(below, 16 + bar, `${os}: the last row, above the bar`);
      assert.equal(
        below + list.keyboardVerticalOffset,
        16,
        `${os}: and above the keyboard, which covers the bar`,
      );
    } finally {
      await app.close();
    }

    const layout = await openLayout(healthyAnswers(), "/services/srv-a/logs");
    try {
      const { container } = layout.root;
      const [search] = container.queryAll((node) => node.type === "TextInput");
      const page = roomAround(container, search.props.placeholder);
      assert.equal(page.behavior, "padding", os);
    } finally {
      await layout.close();
    }
  }
});

test("on Android the field of a modal takes the focus again once the modal's window can open the keyboard", async (t) => {
  const { Platform } = adapters["react-native"];
  const { Modal } = require("../src/components/modal");
  enableMockTimers(t, { apis: ["setTimeout"] });
  const root = createRoot();
  t.after(async () => {
    Platform.OS = "ios";
    focusedField = null;
    await React.act(async () => root.unmount());
  });
  let asked = [];
  const field = (name) => ({
    blur: () => asked.push(`${name} blur`),
    focus: () => asked.push(`${name} focus`),
  });
  const onPage = field("page");
  const inModal = field("modal");
  /** Opens the modal over the page's field; `taken` has the focus in it. */
  const open = async (taken) => {
    asked = [];
    focusedField = onPage;
    const render = (visible) =>
      React.act(async () => root.render(h(Modal, { visible }, "form")));
    await render(false);
    await render(true);
    focusedField = taken;
    const [native] = root.container.queryAll((node) => node.type === "Modal");
    native.props.onShow({});
    assert.deepEqual(asked, [], "the window has no focus yet");
    t.mock.timers.tick(1000);
    return asked;
  };
  Platform.OS = "android";
  assert.deepEqual(await open(inModal), ["modal blur", "modal focus"]);
  assert.deepEqual(await open(inModal), ["modal blur", "modal focus"], "again");
  assert.deepEqual(await open(onPage), [], "no field in the modal has it");
  assert.deepEqual(await open(null), []);
  Platform.OS = "ios";
  assert.deepEqual(await open(inModal), [], "iOS opens the keyboard itself");
});

test("at the normal text size the counts stay in a row, and the header on one line without room for a spinner", async (t) => {
  const app = await openApp(t);
  try {
    const page = app.f.root.container;
    const [title] = page.queryAll(
      (node) =>
        node.type === "Text" && node.props.accessibilityLabel === "tea-a",
    );
    assert.equal(title.props.numberOfLines, 1);
    assert.equal(styleOf(title).fontSize, 20);
    assert.equal(app.spinners(), 0);
    const rows = textsBeside(page).map((beside) => beside.join(", "));
    const counts = ["healthy", "review", "unknown"].map((key) =>
      translate(`status.${key}`),
    );
    for (const row of [
      `1 ${counts[0]}, 0 ${counts[1]}, 0 ${counts[2]}`,
      `2026-12, ${translate("usageGlance.states.complete")}`,
    ])
      assert.ok(rows.includes(row), rows.join("\n"));
  } finally {
    await app.close();
  }
});

// Only a phone lays a page out (mobile/e2e/m4-safe-actions.md). For a view with
// `flex: 1` React Native works out just once where its size starts from, so one
// that was measured in a column starts its width in a row from its old height.
test("a text-size change that turns a column into a row leaves no view with an old size to start from", async (t) => {
  t.after(() => (fontScale = 1));
  /** How each view is laid out: what `flex` decides, and in what direction. */
  const layout = (app) =>
    new Map(
      app.f.root.container
        .queryAll((node) => node.type === "View")
        .map((node) => {
          const { flex, flexBasis = "auto" } = styleOf(node);
          const { flexDirection = "column" } = styleOf(node.parent);
          return [
            node,
            { once: flex > 0 || flexBasis !== "auto", flexDirection },
          ];
        }),
    );
  const turned = [];
  const old = [];
  // Status lies under each of these pages.
  for (const [page, type] of [
    ["service", "web_service"],
    ["service", "cron_job"],
    ["keyValue"],
  ]) {
    fontScale = 3.571;
    const app = await openApp(t);
    try {
      Object.assign(app.answers, datastoreAnswers(series), {
        MobileServiceSupervision: () => serviceRow({ type }),
        MobileMetricSnapshot: () => ({
          metrics: { __typename: "Metrics", series, degradedSources: [] },
        }),
        MobileCronRuns: () => ({ cronJobRuns: [cronRun(1)] }),
      });
      await app.push(page);
      await app.run(1);
      for (const size of [1, 3.571, 1]) {
        const before = layout(app);
        fontScale = size;
        await turn({ ...UPRIGHT });
        for (const [node, now] of layout(app)) {
          if (!before.has(node) || isDeepStrictEqual(now, before.get(node)))
            continue;
          const text = treeText({ container: node });
          turned.push(text);
          if (now.once) old.push(text);
        }
      }
    } finally {
      await app.close();
    }
  }
  assert.deepEqual([...new Set(old)], []);
  for (const text of [
    translate("status.unknown"),
    translate("metrics.memory"),
    translate("keyValueInsights.storage"),
    "crr-1",
  ])
    assert.ok(
      turned.some((shown) => shown.includes(text)),
      `${text} turns`,
    );
});

test("a label and its value share a row at the normal text size", async (t) => {
  const app = await openApp(t);
  try {
    await app.push("service");
    await app.run(1);
    const page = app.f.root.container
      .queryAll((node) => node.type === "ScrollView")
      .at(-1);
    const rows = textsBeside(page).map((beside) => beside.join(": "));
    assert.ok(
      rows.includes(`${translate("service.region")}: fsn1`),
      rows.join("\n"),
    );
  } finally {
    await app.close();
  }
});

test("a long name keeps its end in the lists and above its page", async (t) => {
  const app = await openApp(t);
  const name = "qa-20261223-w013-abc";
  try {
    app.answers.MobileResourceStatus = () => statusAnswer(name);
    app.answers.MobileServiceSupervision = () =>
      serviceRow({ displayName: name });
    const cut = () => {
      const shown = app.f.root.container.queryAll(
        (node) => node.type === "Text" && node.children.join("") === name,
      );
      return shown.map(({ props }) => [
        props.numberOfLines,
        props.ellipsizeMode,
      ]);
    };
    await app.tab("activity");
    await app.run(31);
    assert.deepEqual(cut(), [
      [2, "middle"],
      [2, "middle"],
    ]);
    await app.push("service");
    await app.run(1);
    assert.deepEqual(cut().at(-1), [2, "middle"]);
  } finally {
    await app.close();
  }
});

test("on iOS a text of several lines gets a line height that leaves its box room", async (t) => {
  const { FontScaleProvider, Text } = require("../src/components/text");
  const { Platform } = adapters["react-native"];
  t.after(() => {
    fontScale = 1;
    Platform.OS = "ios";
  });
  const root = createRoot();
  t.after(() => React.act(async () => root.unmount()));
  const lineHeight = async (numberOfLines, style) => {
    await React.act(async () =>
      root.render(
        h(FontScaleProvider, null, h(Text, { numberOfLines, style }, "a name")),
      ),
    );
    const [text] = root.container.queryAll((node) => node.type === "Text");
    return styleOf(text).lineHeight;
  };
  // What a line needs: in the iPhone's font, in the mono font, as given.
  const texts = [12, 13, 14, 16, 18, 20].flatMap((fontSize) => [
    [{ fontSize }, 1.1934 * fontSize],
    [{ fontSize, fontFamily: "mono" }, 1.32 * fontSize],
    [{ fontSize, lineHeight: 1.5 * fontSize }, 1.5 * fontSize],
  ]);
  for (const scale of [0.823, 1, 1.118, 1.235, 1.353, 2.143, 3.571]) {
    fontScale = scale;
    for (const [style, needed] of texts) {
      const what = `${JSON.stringify(style)} at ${scale}`;
      const line = (await lineHeight(2, style)) * scale;
      assert.ok(line > needed * scale - 0.03, `${what}: ${line}`);
      for (const lines of [2, 3, 33]) {
        // React Native makes the box whole pixels high, a third of a point each.
        const box = Math.ceil(lines * line * 3) / 3;
        assert.ok(Math.abs(box - Math.round(box)) < 1e-9, `${what}: ${box}`);
        assert.ok(box - lines * line > 0.001, `${what}: ${line}`);
      }
      // A text without a limit can be as long.
      assert.equal((await lineHeight(undefined, style)) * scale, line, what);
      // One line is always drawn, and Android measures in another way.
      assert.equal(await lineHeight(1, style), style.lineHeight, what);
      Platform.OS = "android";
      assert.equal(await lineHeight(2, style), style.lineHeight, what);
      assert.equal(await lineHeight(undefined, style), style.lineHeight, what);
      Platform.OS = "ios";
    }
  }
});

test("on Alerts the link that marks all read goes below a heading it does not fit beside", async (t) => {
  const {
    NotificationInboxScreen,
  } = require("../src/features/notifications/notifications-screen");
  t.after(() => (fontScale = 1));
  initialNotification = null;
  const alerts = Array.from({ length: 15 }, (_, index) => ({
    id: `notification-${index}`,
    event: "deploy_failed",
    title: "Deploy failed",
    body: "",
    deepLink: "/services/srv-a",
    occurredAt: "2026-12-26T00:00:00Z",
    readAt: null,
  }));
  for (const language of ["en", "de", "ru"]) {
    for (const scale of [1, 3.571]) {
      fontScale = scale;
      const f = await fixture(
        () => React.createElement(NotificationInboxScreen),
        true,
      );
      try {
        locale = language;
        await f.reply("MobileWorkspaces", workspaceData());
        await f.reply("MobileViewerCapabilities", capabilityData());
        await replyNotification(
          f,
          "MobileNotificationInbox",
          inboxData(alerts),
        );
        const page = f.root.container;
        const heading = translate("notifications.recent", { count: 15 });
        const link = translate("notifications.markAllRead");
        // `textsBeside` leaves out a row that is free to wrap.
        for (const beside of textsBeside(page))
          assert.ok(!beside.includes(heading), beside.join(", "));
        for (const [text, size] of [
          [heading, 16],
          [link, 14],
        ]) {
          const shown = drawn(page, text);
          if (scale === 1) assert.equal(shown.size, size);
          assert.ok(shown.longest <= 358, `${text}: ${shown.longest}`);
        }
      } finally {
        await f.close();
      }
    }
  }
});

test("two deploys of one long image can be told apart by their tag", async (t) => {
  const { Platform } = adapters["react-native"];
  t.after(() => {
    fontScale = 1;
    Platform.OS = "ios";
  });
  const path = "registry.example/a-team/a-project/a-service-with-a-long-name";
  const images = [`${path}:v1.25.2-alpine`, `${path}:v1.25.1-alpine`];
  // Only iOS cuts the middle of two lines. Large text leaves too little of
  // the tag there, so nothing is cut.
  for (const [os, scale, lines, ellipsis] of [
    ["ios", 1, 2, "middle"],
    ["ios", 3.571, undefined, undefined],
    ["android", 1, undefined, undefined],
  ]) {
    fontScale = scale;
    Platform.OS = os;
    const app = await openApp(t);
    try {
      app.answers.MobileDeployHistory = () => ({
        deploys: images.map((image, index) => ({
          ...deployRow(20 - index),
          image,
        })),
      });
      await app.push("service");
      await app.run(1);
      for (const image of images) {
        const shown = drawn(app.f.root.container, image);
        assert.equal(shown.lines, lines, `${os} ${scale}`);
        assert.equal(shown.ellipsis, ellipsis, `${os} ${scale}`);
      }
    } finally {
      await app.close();
    }
  }
});

test("a dialog turns with the phone, and its safe area is its own", async () => {
  const f = await openService();
  try {
    await decisions(f);
    await press(f, label("restartService"));
    const [modal] = f.root.container.queryAll((node) => node.type === "Modal");
    const turns = modal.props.supportedOrientations;
    assert.ok(turns.includes("portrait") && turns.includes("landscape"));
    assert.equal(modal.children[0].type, "SafeAreaProvider");
  } finally {
    await f.close();
  }
});

// --- A page opens in front of the drawer and Settings (w42-routine/014) ---
/**
 * The real layout inside the real drawer. Its animations never end, so the menu
 * stays mounted and Settings has to close by itself. `moved` holds the places
 * the page was set to without one: 0 in its own, 1 beside the menu. `keyboard`
 * counts how often the app closed it.
 */
async function openDrawerLayout(changes = {}) {
  const native = adapters["react-native"];
  const listen = () => ({ remove: () => undefined });
  const moved = [];
  const keyboard = { closed: 0 };
  Object.assign(native, {
    Image: "Image",
    Keyboard: {
      ...native.Keyboard,
      dismiss: () => (keyboard.closed += 1),
    },
    BackHandler: { addEventListener: listen },
    Animated: {
      Value: class {
        interpolate = () => 0;
        setValue = (value) => moved.push(value);
        stopAnimation = (done) => done(1);
      },
      View: "View",
      timing: () => ({ start: () => undefined }),
    },
    findNodeHandle: () => null,
  });
  native.AccessibilityInfo.addEventListener = listen;
  adapters["@/assets/images/logo.png"] = 1;
  adapters["@/features/profile/current-user-provider"] = {
    CurrentUserProvider: ({ children }) => children,
    useCurrentUserState: () => account,
  };
  const {
    AppDrawerProvider,
    useAppDrawer,
  } = require("../src/components/app-drawer/app-drawer-context");
  let openDrawer;
  function MenuButton() {
    ({ openDrawer } = useAppDrawer());
    return null;
  }
  const answers = {
    ...healthyAnswers(),
    MobileWorkspaces: () => workspaceData(["tea-a", "tea-b"]),
    MobileServiceSupervision: ({ id }) =>
      serviceRow({ id, displayName: `Page of ${id}` }),
    ...changes,
  };
  const app = await openLayout(answers, undefined, ({ children }) =>
    h(AppDrawerProvider, null, h(MenuButton), children),
  );
  const row = (name) =>
    app.root.container.queryAll((node) =>
      node.props.accessibilityLabel?.startsWith(name),
    )[0];
  const pressRow = (name) => React.act(async () => row(name).props.onPress());
  const f = {
    ...app,
    row,
    moved,
    keyboard,
    drawer: () =>
      app.root.container.queryAll((node) => node.props.accessibilityViewIsModal)
        .length === 1,
    settings: () => app.text().includes(translate("settings.colorScheme")),
    openDrawer: () => React.act(async () => openDrawer()),
    pressRow,
    openSettings: async () => {
      await f.openDrawer();
      await pressRow("Signed in as Ada");
      assert.ok(f.settings());
    },
  };
  return f;
}

test("a page opens in front of Settings and the drawer, whether a link or an alert opened it", async () => {
  for (const how of ["link", "tap"]) {
    const app = await openDrawerLayout();
    try {
      // The second time the page is already the one in front.
      for (const id of ["srv-a", "srv-a", "srv-b"]) {
        await app.openSettings();
        await app[how](`/services/${id}`);
        await app.answer();
        assert.equal(app.settings(), false, `${how} ${id}`);
        assert.equal(app.drawer(), false, `${how} ${id}`);
        assert.ok(app.text().includes(`Page of ${id}`), `${how} ${id}`);
      }
      await app.openDrawer();
      assert.ok(app.drawer());
      await app[how]("/services/srv-a");
      await app.answer();
      assert.equal(app.drawer(), false, how);
    } finally {
      await app.close();
    }
  }
});

test("a page that opens closes a confirmation and a session composer, unless one is sending or holds a task", async () => {
  for (const how of ["link", "tap"]) {
    tabs = () => h(SessionsListScreen);
    const app = await openDrawerLayout({
      ...datastoreAnswers(),
      MobileAgentSessionCapabilities: agentSetup,
      MobileAgentRepos: () => ({ repos: [] }),
    });
    const task = () => inputs(app).find((node) => node.props.multiline);
    const compose = async () => {
      await app.pressRow(translate("agentSessions.composer.new"));
      await app.answer();
      assert.ok(task());
    };
    try {
      await compose();
      await app[how]("/services/srv-a");
      await app.answer();
      assert.equal(modals(app), 0, how);

      await app.link("/");
      await compose();
      await app.pressRow(translate("agentSessions.composer.repo"));
      await app[how]("/services/srv-a");
      await app.answer();
      assert.equal(modals(app), 2, how);
      const [, list] = app.root.container.queryAll(
        (node) => node.type === "Modal",
      );
      await React.act(async () => list.props.onRequestClose());

      await React.act(async () => task().props.onChangeText("fix the test"));
      await app[how]("/services/srv-a");
      await app.answer();
      assert.ok(app.text().includes("Page of srv-a"), how);
      assert.equal(task()?.props.value, "fix the test", how);
      await app.pressRow(translate("agentSessions.composer.close"));

      await press(app, label("restartService"));
      assert.equal(modals(app), 1);
      await app[how]("/databases/dpg-a");
      await app.answer();
      assert.equal(modals(app), 0, how);

      await app.link("/services/srv-a");
      await app.answer();
      await confirmAction(app, "restartService");
      await app[how]("/databases/dpg-a");
      assert.equal(modals(app), 1, how);
      assert.ok(app.text().includes(translate("safeActions.pending")), how);
    } finally {
      tabs = plainTabs;
      await app.close();
    }
  }
});

test("the drawer stays open while a workspace is switched, and while its screens come up", async () => {
  const app = await openDrawerLayout();
  // The navigator forgets the screens it lost in a timer of its own.
  const settle = () =>
    React.act(() => new Promise((resolve) => setTimeout(resolve, 5)));
  let release;
  const stop = dataBoundary.registerResetHandler(
    () => new Promise((resolve) => (release = resolve)),
  );
  try {
    await app.link("/services/srv-a");
    await app.answer();
    await app.openDrawer();
    await app.pressRow("tea-b, ");
    await settle();
    assert.ok(!app.text().includes("Page of srv-a"));
    assert.ok(app.drawer());
    await React.act(async () => release());
    assert.equal(app.drawer(), false);

    await app.openDrawer();
    await app.answer();
    await settle();
    assert.match(app.text(), /Tabs/);
    assert.ok(app.drawer());
  } finally {
    stop();
    await app.close();
  }
});

// --- A swipe on the menu (w42-routine/019) and on the page (w42-routine/023) ---
/** A finger put on `node` at the left edge of the window. */
const swipe = (node, ...places) => swipeFrom(0, node, ...places);
/**
 * A finger put on `node`, `startX` points from the left edge of the window,
 * moved to each of `places` from there and lifted. It offers the touch as React
 * Native's renderer does: the innermost taker gets it, its parents are asked
 * about every move, and one of them that takes it ends the press. Answers the
 * node that got the touch first.
 */
async function swipeFrom(startX, node, ...places) {
  const chain = [];
  for (let at = node; at; at = at.parent) chain.push(at);
  const track = { touchActive: true, currentPageX: startX, currentPageY: 0 };
  const touchHistory = {
    touchBank: [track],
    numberActiveTouches: 1,
    indexOfSingleActiveTouch: 0,
    mostRecentTimeStamp: 0,
  };
  const newEvent = () => ({
    nativeEvent: { touches: [track] },
    touchHistory,
    stopPropagation() {
      this.stopped = true;
    },
  });
  const tell = (at, name) => at?.props[name]?.(newEvent());
  /** The first of the asked that takes the touch. A row always takes a new one. */
  const taker = (name, asked) => {
    const event = newEvent();
    return [
      ...asked.map((at) => [at, `${name}Capture`]).reverse(),
      ...asked.map((at) => [at, name]),
    ].find(
      ([at, prop]) =>
        !event.stopped &&
        (at.props[prop]?.(event) ||
          (prop === "onStartShouldSetResponder" && at.props.onPress)),
    )?.[0];
  };
  const first = taker("onStartShouldSetResponder", chain);
  await React.act(async () => {
    let owner = first;
    tell(owner, "onResponderGrant");
    for (const [x, y] of places) {
      track.previousPageX = track.currentPageX;
      track.previousPageY = track.currentPageY;
      track.currentPageX = startX + x;
      track.currentPageY = y;
      track.currentTimeStamp = touchHistory.mostRecentTimeStamp += 100;
      const asked = chain.slice(chain.indexOf(owner) + 1);
      const next = taker("onMoveShouldSetResponder", asked);
      if (next) {
        tell(owner, "onResponderTerminate");
        owner = next;
        tell(owner, "onResponderGrant");
      }
      tell(owner, "onResponderMove");
    }
    tell(owner, "onResponderRelease");
    owner?.props.onPress?.();
  });
  return first;
}
const LEFT = [
  [-20, 2],
  [-60, 4],
  [-150, 6],
];
const RIGHT = LEFT.map(([x, y]) => [-x, y]);

test("at the largest text size the menu shows a workspace's name in two lines, and its whole role and plan", async (t) => {
  t.after(() => (fontScale = 1));
  const { workspaces } = workspaceData(["tea-a", "tea-b"]);
  const named = () => ({
    workspaces: [
      { ...workspaces[0], name: "acme-production" },
      { ...workspaces[1], name: "acme-staging" },
    ],
  });
  // Of 390 points the menu has 331.5, a row 299.5, and a name beside the check 265.5.
  for (const [language, role] of [
    ["en", "Admin · Free"],
    ["ru", "Администратор · Free"],
  ]) {
    for (const scale of [1, 3.571]) {
      fontScale = scale;
      const app = await openDrawerLayout({ MobileWorkspaces: named });
      try {
        locale = language;
        await app.openDrawer();
        for (const { name } of named().workspaces) {
          const row = app.root.container.queryAll(
            (node) =>
              node.type === "Pressable" &&
              node.props.accessibilityLabel?.startsWith(name),
          )[0];
          const title = drawn(row, name);
          const status = drawn(row, role);
          if (scale === 1) {
            assert.deepEqual([title.lines, title.size], [1, 16]);
            assert.deepEqual([status.lines, status.size], [1, 13]);
            continue;
          }
          assert.deepEqual([title.lines, title.ellipsis], [2, "middle"]);
          assert.equal(status.lines, undefined);
          for (const { longest } of [title, status])
            assert.ok(longest <= 265.5, `${name}: ${longest}`);
        }
      } finally {
        await app.close();
      }
    }
  }
});

test("at the largest text size the menu and Settings show the whole name and email, and initials that fit their circle", async (t) => {
  t.after(() => {
    account = ADA;
    fontScale = 1;
    phone = UPRIGHT;
  });
  const name = "Wilhelmina Worthington-Featherstonehaugh";
  const email = "wilhelmina.worthington-featherstonehaugh@example.com";
  account = { status: "ready", user: { name, email } };
  // Sizes of the name, the email and the initials, and how far the email grows.
  const menu = { at: [16, 13, 14], grows: 2 };
  const settings = { at: [18, 13, 18], grows: 3.571 };
  const check = (place, room, { at, grows }, about) => {
    const shown = [name, email, "WW"].map((text) => drawn(place, text));
    const [first, second, initials] = shown;
    const lines = fontScale === 1 ? 1 : undefined;
    assert.deepEqual([first.lines, second.lines], [lines, lines], about);
    if (fontScale === 1) {
      const sizes = shown.map(({ size }) => size);
      assert.deepEqual(sizes, at, about);
      return;
    }
    // The name keeps its words whole. The email may break anywhere.
    assert.ok(first.longest <= room, `${about}: ${first.longest}`);
    assert.ok(Math.abs(second.size - at[1] * grows) < 0.01, about);
    // A W is 0.92 of the font size wide and 0.7 high.
    const [circle] = place.queryAll((node) =>
      node.children.some(
        (child) => child.type === "Text" && child.children.join("") === "WW",
      ),
    );
    const across = Math.hypot(2 * 0.92, 0.7) * initials.size;
    assert.ok(across <= styleOf(circle).width, `${about}: ${across}`);
  };
  for (const scale of [1, 3.571]) {
    fontScale = scale;
    const app = await openDrawerLayout();
    try {
      await app.openDrawer();
      // Beside the picture and the arrow the menu's 299.5 points leave 215.5.
      check(app.row("Signed in as W"), 215.5, menu, `menu ${scale}`);
      await app.pressRow("Signed in as W");
      const [modal] = app.root.container.queryAll(
        (node) => node.type === "Modal",
      );
      check(modal, 294, settings, `Settings ${scale}`);
    } finally {
      await app.close();
    }
  }
});

test("at the largest text size the menu says in whole words that the account could not be loaded", async (t) => {
  t.after(() => {
    account = ADA;
    fontScale = 1;
  });
  fontScale = 3.571;
  for (const [language, status, key] of [
    ["en", "offline", "drawer.identityOffline"],
    ["de", "unavailable", "drawer.identityUnavailable"],
    ["ru", "offline", "drawer.identityOffline"],
  ]) {
    account = { status, retry: () => undefined };
    const app = await openDrawerLayout();
    try {
      locale = language;
      await app.openDrawer();
      const [menu] = app.root.container.queryAll(
        (node) => node.props.accessibilityViewIsModal,
      );
      for (const text of ["drawer.signedIn", key, "drawer.identityRetry"]) {
        const { lines, longest } = drawn(menu, translate(text));
        assert.equal(lines, undefined, translate(text));
        assert.ok(longest <= 215.5, `${translate(text)}: ${longest}`);
      }
    } finally {
      await app.close();
    }
  }
});

test("the menu closes the keyboard, opened with its button or pulled out from the edge", async () => {
  const page = (app) =>
    app.root.container.queryAll(({ children }) => children[0] === "Tabs")[0];
  for (const open of [
    (app) => app.openDrawer(),
    // Given up again: the keyboard closes when the swipe takes hold.
    (app) => swipeFrom(4, page(app), [20, 0], [0, 0]),
  ]) {
    const app = await openDrawerLayout();
    try {
      await app.answer();
      assert.equal(app.keyboard.closed, 0);
      await open(app);
      assert.equal(app.keyboard.closed, 1);
    } finally {
      await app.close();
    }
  }
});

test("what holds a dialog that is not open takes no touch from the row under it", async () => {
  const app = await openDrawerLayout();
  try {
    await app.openDrawer();
    const [menu] = app.root.container.queryAll(
      (node) => node.props.accessibilityViewIsModal,
    );
    const outside = menu.children.filter(
      ({ type, children }) => type === "View" && !children.length,
    );
    assert.deepEqual(
      outside.map(({ props }) => props.pointerEvents),
      ["box-none"],
    );
  } finally {
    await app.close();
  }
});

test("a swipe left that starts on the menu closes it, and presses nothing", async () => {
  const app = await openDrawerLayout();
  const shown = () =>
    app.row("tea-a, ")?.props.accessibilityState.selected &&
    !app.row("tea-b, ").props.accessibilityState.selected;
  try {
    for (const start of [
      () => app.row("tea-b, "),
      () => app.row("Signed in as Ada"),
      // The empty part under the list.
      () => app.row(translate("drawer.menuLabel")),
    ]) {
      await app.openDrawer();
      assert.ok(shown());
      await swipe(start(), ...LEFT);
      assert.equal(app.drawer(), false);
      assert.equal(app.settings(), false);
      assert.ok(shown());
    }
    // The strip of page beside the menu.
    await app.openDrawer();
    await swipe(app.row(translate("drawer.closeBackdrop")), ...LEFT);
    assert.equal(app.drawer(), false);
  } finally {
    await app.close();
  }
});

test("a swipe on the menu that is given up leaves it open, and presses nothing", async () => {
  const app = await openDrawerLayout();
  try {
    await app.openDrawer();
    for (const places of [
      [[-20, 0]],
      [
        [-60, 0],
        [-20, 0],
        [0, 0],
      ],
      [
        [40, 0],
        [80, 0],
      ],
    ])
      for (const name of ["tea-b, ", "Signed in as Ada"]) {
        await swipe(app.row(name), ...places);
        assert.ok(app.drawer(), `${name}${places}`);
        assert.equal(app.settings(), false, `${name}${places}`);
        assert.ok(app.row("tea-a, ").props.accessibilityState.selected);
      }

    // A finger that trembles still taps.
    await swipe(app.row("tea-a, "), [-3, 2]);
    assert.equal(app.drawer(), false);
    await app.openDrawer();
    await swipe(app.row("tea-b, "), [-3, 2]);
    await app.answer();
    assert.equal(app.drawer(), false);
    await app.openDrawer();
    assert.ok(app.row("tea-b, ").props.accessibilityState.selected);
  } finally {
    await app.close();
  }
});

test("a swipe to the right on a page opens the menu from the left edge, and not from the middle", async () => {
  const app = await openDrawerLayout();
  const drawn = (text) =>
    app.root.container.queryAll(
      (node) => node.type === "Text" && treeText({ container: node }) === text,
    )[0];
  try {
    for (const [path, text] of [
      ["/", "Tabs"],
      ["/services/srv-a", "Page of srv-a"],
    ]) {
      await app.link(path);
      await app.answer();
      for (const [startX, opens] of [
        [4, true],
        [32, true],
        [33, false],
        [195, false],
        [320, false],
      ]) {
        await swipeFrom(startX, drawn(text), ...RIGHT);
        assert.equal(app.drawer(), opens, `${path} from ${startX}`);
        if (opens) await app.pressRow(translate("drawer.closeBackdrop"));
        assert.equal(app.drawer(), false);
      }
    }
  } finally {
    await app.close();
  }
});

test("a swipe across a row of the page presses nothing, and a tap that slipped still does", async () => {
  tabs = () => h(ResourceStatusScreen);
  const app = await openDrawerLayout({
    MobileResourceStatus: () => statusAnswer("api"),
  });
  const page = () => app.text().includes("Page of srv-a");
  try {
    await app.answer();
    for (const places of [LEFT, RIGHT]) {
      await swipeFrom(195, app.row("api, "), ...places);
      await app.answer();
      assert.ok(!page() && !app.drawer(), `${places}`);
    }
    await swipeFrom(195, app.row("api, "), [12, 2]);
    await app.answer();
    assert.ok(page());
  } finally {
    tabs = plainTabs;
    await app.close();
  }
});

test("a swipe in a modal stays in it: Settings stays open, and no menu opens behind a dialog", async () => {
  const app = await openDrawerLayout();
  try {
    await app.openSettings();
    for (const start of [
      () => app.row(translate("settings.themeDark")),
      () =>
        app.root.container
          .queryAll((node) => node.type === "ScrollView")
          .find((node) => treeText({ container: node }).includes("Deutsch")),
    ]) {
      await swipe(start(), ...LEFT);
      assert.ok(app.settings() && app.drawer());
    }

    await app.link("/services/srv-a");
    await app.answer();
    await press(app, label("restartService"));
    assert.equal(app.drawer(), false);
    const [dialog] = app.root.container.queryAll(
      (node) => node.type === "SafeAreaProvider",
    );
    const message = dialog.queryAll((node) => node.type === "Text")[0];
    for (const start of [dialog.children[0], message]) {
      await swipe(start, ...RIGHT);
      assert.equal(app.drawer(), false);
      assert.equal(modals(app), 1);
    }
  } finally {
    await app.close();
  }
});

test("a swipe across a row in a modal presses nothing, and a tap that slipped still does", async (t) => {
  t.after(() => (chooseLanguage = () => undefined));
  const chosen = [];
  chooseLanguage = (language) => chosen.push(language);
  const app = await openDrawerLayout();
  const swipes = [
    [4, RIGHT],
    [195, LEFT],
    [195, RIGHT],
  ];
  try {
    await app.openSettings();
    for (const [startX, places] of swipes) {
      await swipeFrom(startX, app.row("Español"), ...places);
      assert.deepEqual(chosen, [], `${startX} ${places}`);
      assert.ok(app.settings() && app.drawer());
    }
    // The edge is the drawer's only on a page.
    for (const startX of [4, 195])
      await swipeFrom(startX, app.row("Español"), [12, 2]);
    assert.deepEqual(chosen, ["es", "es"]);

    await app.link("/services/srv-a");
    await app.answer();
    await press(app, label("restartService"));
    const cancel = () => app.row(translate("common.cancel"));
    for (const [startX, places] of swipes) {
      await swipeFrom(startX, cancel(), ...places);
      assert.equal(modals(app), 1, `${startX} ${places}`);
    }
    await swipeFrom(195, cancel(), [12, 2]);
    assert.equal(modals(app), 0);
  } finally {
    await app.close();
  }
});

test("a touch on a text in a modal is left to the native modal, so that iOS scrolls the list around it", async () => {
  const app = await openDrawerLayout();
  try {
    await app.openSettings();
    const text = app.root.container
      .queryAll((node) => node.type === "Text")
      .find(
        (node) =>
          treeText({ container: node }) === translate("settings.language"),
      );
    // iOS scrolls no list in a view that has the touch.
    assert.equal((await swipe(text, [0, -60])).type, "Modal");
  } finally {
    await app.close();
  }
});

// --- A turned phone (w42-routine/028) ---
test("on a turned phone the menu's rows start beside the notch and keep their width", async (t) => {
  t.after(() => {
    fontScale = 1;
    phone = UPRIGHT;
  });
  for (const [scale, language, role] of [
    [1, "en", "Admin · Free"],
    [3.571, "ru", "Администратор · Free"],
  ]) {
    fontScale = scale;
    const app = await openDrawerLayout();
    try {
      locale = language;
      await app.openDrawer();
      await turn(TURNED);
      const menu = styleOf(app.row(translate("drawer.menuLabel")));
      assert.deepEqual([menu.paddingLeft, menu.width], [47, 340 + 47]);
      // Of the 340 points a name beside the check has 274.
      for (const text of ["tea-a", role]) {
        const { longest } = drawn(app.row("tea-a, "), text);
        assert.ok(longest <= 274, `${text}: ${longest}`);
      }
    } finally {
      await app.close();
      phone = UPRIGHT;
    }
  }
});

test("on a turned phone a long name in Settings keeps clear of the notch", async (t) => {
  const name = "Donaudampfschifffahrtsgesellschaft";
  t.after(() => {
    account = ADA;
    fontScale = 1;
    phone = UPRIGHT;
  });
  account = { status: "ready", user: { name, email: "" } };
  fontScale = 3.571;
  const app = await openDrawerLayout();
  try {
    await app.openDrawer();
    await app.pressRow("Signed in as D");
    await turn(TURNED);
    const [modal] = app.root.container.queryAll(
      (node) => node.type === "Modal",
    );
    // Of 844 points the notch takes 47, the picture and the margins 96.
    const { longest } = drawn(modal, name);
    assert.ok(longest <= 701, `${longest}`);
  } finally {
    await app.close();
  }
});

test("a phone turned with the menu open moves the page to the menu's new edge", async (t) => {
  t.after(() => (phone = UPRIGHT));
  const app = await openDrawerLayout();
  try {
    await turn(TURNED);
    await turn(UPRIGHT);
    assert.deepEqual(app.moved, []);
    await app.openDrawer();
    await turn(TURNED);
    assert.deepEqual(app.moved, [1]);
    await turn(UPRIGHT);
    assert.deepEqual(app.moved, [1, 1]);
  } finally {
    await app.close();
  }
});

test("the page's frame changes when the menu has closed, so that iOS measures the notch again", async () => {
  const app = await openDrawerLayout();
  // The app's own drawer is the only view that is moved.
  const frame = () => {
    const [page] = app.root.container.queryAll(
      (node) => styleOf(node).transform,
    );
    return Object.entries(styleOf(page)).filter(([name]) =>
      /^margin/.test(name),
    );
  };
  try {
    const closed = frame();
    await app.openDrawer();
    assert.notDeepEqual(frame(), closed);
    // Not before the page is back in its place.
    await app.pressRow(translate("drawer.closeBackdrop"));
    assert.notDeepEqual(frame(), closed);

    adapters["react-native"].Animated.timing = () => ({
      start: (done) => done?.(),
    });
    await app.openDrawer();
    await app.pressRow(translate("drawer.closeBackdrop"));
    assert.deepEqual(frame(), closed);
  } finally {
    await app.close();
  }
});

test("at large text sizes on a turned phone the whole menu scrolls, and Settings stays open while it turns", async (t) => {
  t.after(() => {
    fontScale = 1;
    phone = UPRIGHT;
  });
  const scrolling = (app) => {
    const [list] = app.root.container.queryAll(
      (node) => node.type === "FlatList",
    );
    return ["bex", "Ada"].map((text) =>
      treeText({ container: list }).includes(text),
    );
  };
  for (const [scale, whole] of [
    [1, false],
    [3.571, true],
  ]) {
    fontScale = scale;
    const app = await openDrawerLayout();
    try {
      await app.openDrawer();
      assert.deepEqual(scrolling(app), [false, false], `${scale}`);
      await turn(TURNED);
      assert.deepEqual(scrolling(app), [whole, whole], `${scale}`);
      await app.pressRow("Signed in as Ada");
      assert.ok(app.settings());
      await turn(UPRIGHT);
      assert.ok(app.settings(), `${scale}`);
      await turn(TURNED);
      assert.ok(app.settings(), `${scale}`);
    } finally {
      await app.close();
      phone = UPRIGHT;
    }
  }
});

// --- A link keeps the page behind it (w42-routine/017) ---
test("an action's result is on its page after a link or an alert opened another item before the answer", async () => {
  for (const [path, one, other, name, result] of [
    ["services", "srv-a", "srv-b", "restartService", "success"],
    ["databases", "dpg-a", "dpg-b", "suspendDatabase", "success"],
    ["key-values", "red-a", "red-b", "suspendKeyValue", "success"],
    ["sessions", "ags-a", "ags-b", null, "acceptedUnverified"],
  ]) {
    for (const how of ["link", "tap"]) {
      const sent = [];
      const send = (field) => (variables) => {
        const id = variables.id ?? variables.serviceId;
        sent.push(id);
        return { [field]: item(id) };
      };
      const item = (id) => ({
        ...itemRow("Item", id, "tea-a"),
        displayName: `Page of ${id}`,
        name: `Page of ${id}`,
        repo: `Page of ${id}`,
        serviceId: id,
        ...(sent.includes(id) && {
          revision: "rev-2",
          suspended: "suspended",
          updatedAt: "2026-12-21T00:01:00Z",
        }),
      });
      const app = await openDrawerLayout({
        ...datastoreAnswers(),
        MobileServiceSupervision: ({ id }) => ({
          service: { ...item(id), suspended: "not_suspended" },
        }),
        MobilePostgresLifecycle: ({ id }) => ({ database: item(id) }),
        MobileKeyValueLifecycle: ({ id }) => ({ keyValue: item(id) }),
        MobileAgentSession: ({ id }) => ({ agentSession: item(id) }),
        MobileRestartService: send("restartServer"),
        MobileSuspendPostgres: send("suspendDatabase"),
        MobileSuspendKeyValue: send("suspendKeyValue"),
        MobileCancelAgentSession: send("cancelAgentSession"),
      });
      const about = `${path} ${how}`;
      try {
        await app[how](`/${path}/${one}`);
        await app.answer();
        await press(
          app,
          name ? label(name) : translate("agentSessions.detail.cancel"),
        );
        await press(app, translate("safeActions.confirm"));
        await app[how](`/${path}/${other}`);
        assert.ok(app.text().includes(translate("safeActions.pending")), about);
        assert.equal(modals(app), 1, about);

        await app.answer();
        assert.deepEqual(sent, [one], about);
        assert.equal(modals(app), 0, about);
        assert.ok(app.text().includes(`Page of ${other}`), about);

        await app.back();
        assert.ok(!app.text().includes(`Page of ${other}`), about);
        assert.ok(app.text().includes(`Page of ${one}`), about);
        assert.ok(
          app.text().includes(translate(`safeActions.feedback.${result}`)),
          about,
        );
      } finally {
        await app.close();
      }
    }
  }
});

test("links in a row leave each item once to go back through", async () => {
  const app = await openDrawerLayout();
  try {
    for (const id of ["srv-a", "srv-b", "srv-a", "srv-b", "srv-b", "srv-b"])
      await app.link(`/services/${id}`);
    await app.answer();
    assert.equal(app.pages().length, 2);
    await app.back();
    assert.ok(app.text().includes("Page of srv-a"));
    assert.ok(!app.text().includes("Page of srv-b"));

    // Neither does tapping the alert for the page in front.
    for (let i = 0; i < 3; i += 1) await app.tap("/services/srv-a");
    assert.equal(app.pages().length, 1);
    await app.back();
    assert.match(app.text(), /Tabs/);
  } finally {
    await app.close();
  }
});

test("an alert or a button never moves a page that is open further back", async () => {
  const realFetch = globalThis.fetch;
  globalThis.fetch = async () =>
    new Response(JSON.stringify({ logs: [], hasMore: false }));
  const app = await openDrawerLayout();
  try {
    await app.link("/services/srv-a/logs");
    await app.link("/services/srv-a");
    await app.answer();
    for (const open of [
      () => press(app, translate("logs.open")),
      () => app.tap("/services/srv-a"),
    ]) {
      const before = app.pages();
      await open();
      await app.answer();
      const after = app.pages();
      assert.equal(after.length, before.length + 1);
      assert.deepEqual(after.slice(0, -1), before);
      assert.ok(!before.includes(after.at(-1)));
    }
  } finally {
    await app.close();
    globalThis.fetch = realFetch;
  }
});

test("Back to Status closes the pages behind a link that led nowhere", async () => {
  for (const url of [
    "/services/srv-gone",
    "/services/no-such-kind",
    "/services/srv-a/logs",
  ]) {
    const app = await openDrawerLayout({
      MobileServiceSupervision: ({ id }) =>
        id === "srv-gone" ? { service: null } : serviceRow({ id }),
      MobileViewerCapabilities: () => grantsWith({ can_view_logs: "denied" }),
    });
    try {
      await app.link("/services/srv-b");
      await app.link(url);
      await app.answer();
      assert.equal(app.pages().length, 2, url);
      const button = app.root.container
        .queryAll(
          (node) =>
            node.props.onPress &&
            treeText({ container: node }).trim() ===
              translate("common.backToStatus"),
        )
        .at(-1);
      await React.act(async () => button.props.onPress());
      assert.deepEqual(app.pages(), [], url);
      assert.ok(app.text().trim().endsWith("Tabs"), url);
    } finally {
      await app.close();
    }
  }
});

test("a role change shows Status with no page left over the tabs", async () => {
  let outcomes = {};
  const app = await openDrawerLayout({
    MobileWorkspaceAccess: () => ({
      ...workspaceData(["tea-a", "tea-b"]),
      ...grantsWith(outcomes),
    }),
  });
  try {
    await app.link("/services/srv-a");
    await app.link("/services/srv-b");
    await app.answer();
    assert.equal(app.pages().length, 2);

    outcomes = { can_operate: "denied" };
    await appState("background");
    await appState("active");
    await app.answer();
    assert.deepEqual(app.pages(), []);
    assert.ok(app.text().trim().endsWith("Tabs"));
  } finally {
    await app.close();
  }
});

// --- What the session composer says of a read that failed (w42-routine/063) ---
const composerText = (key) => translate(`agentSessions.composer.${key}`);
const repoRows = (...names) => ({
  repos: names.map((fullName) => ({
    __typename: "Repo",
    fullName,
    defaultBranch: "main",
    private: true,
  })),
});
/** The session composer over `changes`: its texts, and those of its list. */
async function openComposerWith(t, changes) {
  const app = await openApp(t, {
    changes: {
      MobileAgentSessionCapabilities: agentSetup,
      MobileAgentRepos: () => repoRows("acme/web"),
      ...changes,
    },
  });
  const { f } = app;
  const sheet = (index) =>
    f.root.container.queryAll((node) => node.type === "Modal")[index];
  const textOf = (index) =>
    treeText({ container: sheet(index) }).replace(/\s+/g, " ");
  const retries = (index) =>
    sheet(index).queryAll(
      (node) =>
        node.type === "Pressable" &&
        treeText({ container: node }).includes(translate("auth.retry")),
    );
  await app.tab("sessions");
  await app.run(1);
  await press(f, composerText("new"));
  await app.answer();
  app.asked();
  return {
    ...app,
    form: () => textOf(0),
    list: () => textOf(1),
    /** The buttons that read again, in the form (0) or in its list (1). */
    retries,
    /** Presses one of them; its reads stay unanswered. */
    readAgain: (index = 0) =>
      React.act(async () => retries(index)[0].props.onPress()),
    chosen: () =>
      f.root.container.queryAll(
        (node) =>
          node.type === "Pressable" &&
          node.props.accessibilityLabel === composerText("repo"),
      )[0].props.accessibilityValue?.text,
    sendable: () => !disabled(f, composerText("submit")),
    type: (task) =>
      React.act(async () => taskInput(f).props.onChangeText(task)),
  };
}

test("a session composer whose setup cannot be read says so, and reads it again in place", async (t) => {
  const app = await openComposerWith(t, {
    MobileAgentSessionCapabilities: lost,
  });
  try {
    const failed = app.form();
    assert.ok(failed.includes(composerText("setupError")), failed);
    for (const key of ["setupTitle", "needGithub", "connectGithub"])
      assert.ok(!failed.includes(composerText(key)), key);

    await app.readAgain();
    assert.equal(app.form(), failed, "reading");
    assert.equal(app.retries(0)[0].props.disabled, true);
    await app.answer();
    assert.equal(app.form(), failed, "failed again");
    assert.equal(app.retries(0)[0].props.disabled, false);

    app.answers.MobileAgentSessionCapabilities = agentSetup;
    await app.readAgain();
    await app.answer();
    assert.ok(!app.form().includes(composerText("setupError")));
    assert.equal(app.chosen(), "web");
    await app.type("fix it");
    assert.ok(app.sendable());
  } finally {
    await app.close();
  }
});

test("a session composer asks to connect GitHub only when the server says that it is not connected", async (t) => {
  const setup = (changes) => () => ({
    agentSessionCapabilities: {
      ...agentSetup().agentSessionCapabilities,
      ready: false,
      github: {
        __typename: "AgentSessionGitHubReadiness",
        connected: true,
        accountLogin: "acme",
        installUrl: "https://github.com/apps/bex",
      },
      ...changes,
    },
  });
  const github = {
    ...setup()().agentSessionCapabilities.github,
    connected: false,
  };
  const said = ["needGithub", "connectGithub", "needModelKey", "notEnabled"];
  for (const [answer, expected] of [
    [setup({ github }), ["needGithub", "connectGithub"]],
    [setup({ modelKeyReady: false }), ["needModelKey"]],
    // A server without the feature reports no connection either.
    [
      setup({ enabled: false, github: { ...github, installUrl: null } }),
      ["notEnabled"],
    ],
  ]) {
    const app = await openComposerWith(t, {
      MobileAgentSessionCapabilities: answer,
    });
    try {
      const text = app.form();
      assert.deepEqual(
        said.filter((key) => text.includes(composerText(key))),
        expected,
      );
    } finally {
      await app.close();
    }
  }
});

test("a session composer without repositories says why, and reads them again from the form or its list", async (t) => {
  for (const [why, answer] of [
    ["reposError", lost],
    ["noRepos", () => repoRows()],
  ])
    for (const from of [0, 1]) {
      const app = await openComposerWith(t, { MobileAgentRepos: answer });
      const { f } = app;
      const when = `${why}, from the ${from ? "list" : "form"}`;
      try {
        await app.type("fix it");
        assert.ok(app.form().includes(composerText(why)), when);
        assert.equal(app.sendable(), false, when);

        if (from) {
          await press(f, composerText("repo"));
          assert.ok(app.list().includes(composerText(why)), when);
          assert.ok(!app.list().includes(composerText("searchEmpty")), when);
        }
        await app.readAgain(from);
        assert.equal(app.retries(from)[0].props.disabled, true, when);
        await app.answer();
        assert.ok(app.form().includes(composerText(why)), when);

        app.answers.MobileAgentRepos = () => repoRows("acme/web");
        await app.readAgain(from);
        await app.answer();
        assert.ok(!app.form().includes(composerText(why)), when);
        assert.equal(app.retries(0).length, 0, when);
        assert.equal(taskInput(f).props.value, "fix it", when);
        assert.equal(app.chosen(), "web", when);
        assert.ok(app.sendable(), when);

        if (!from) await press(f, composerText("repo"));
        assert.ok(app.list().includes("acme/web"), when);
        const search = inputs(f).find(
          (node) => node.props.placeholder === composerText("searchRepo"),
        );
        await React.act(async () => search.props.onChangeText("zzz"));
        assert.ok(app.list().includes(composerText("searchEmpty")), when);
      } finally {
        await app.close();
      }
    }
});

test("the repository list of a session composer says nothing of its rows before they are read", async (t) => {
  const app = await openComposerWith(t);
  const { f } = app;
  try {
    // A new visit without anything read before.
    await press(f, composerText("close"));
    await f.client.clearStore();
    await press(f, composerText("new"));
    await replyNotification(f, "MobileAgentSessionCapabilities", agentSetup());
    await press(f, composerText("repo"));
    for (const key of ["reposError", "noRepos", "searchEmpty"])
      for (const text of [app.form(), app.list()])
        assert.ok(!text.includes(composerText(key)), key);
    await app.answer();
    assert.ok(app.list().includes("acme/web"));
  } finally {
    await app.close();
  }
});

test("a session composer keeps its task and choices when a later read fails, and says so until one answers", async (t) => {
  for (const name of ["MobileAgentSessionCapabilities", "MobileAgentRepos"]) {
    const app = await openComposerWith(t, {
      MobileAgentRepos: () => repoRows("acme/web", "acme/api"),
    });
    const { f, answers } = app;
    const read = answers[name];
    const shown = () => ({
      task: taskInput(f)?.props.value,
      repo: app.chosen(),
      agent: app.form().includes(composerText("agentAuto")),
      sendable: app.sendable(),
      note: app.form().includes(composerText("refreshError")),
    });
    try {
      await app.type("fix it");
      await press(f, "acme/api");
      const kept = {
        task: "fix it",
        repo: "api",
        agent: true,
        sendable: true,
        note: false,
      };
      assert.deepEqual(shown(), kept, name);

      answers[name] = lost;
      await appState("background");
      await appState("active");
      await app.answer();
      const failed = { ...kept, note: true };
      assert.deepEqual(shown(), failed, name);
      answers[name] = read;
      await app.readAgain();
      assert.deepEqual(shown(), failed, `${name}, reading`);
      await app.answer();
      assert.deepEqual(shown(), kept, name);
    } finally {
      await app.close();
    }
  }
});

test("reading a session composer again asks for access first while it is unconfirmed", async (t) => {
  const app = await openComposerWith(t, { MobileAgentRepos: lost });
  const { f } = app;
  try {
    // The checks go on failing, as they do on a connection that is gone.
    const unanswered = () => new TypeError("Network request failed");
    app.answers.MobileViewerCapabilities = unanswered;
    app.answers.MobileWorkspaceAccess = unanswered;
    for (let i = 0; f.observed.access.allows("can_create"); i += 1) {
      assert.ok(i < 80, "access runs out");
      await app.run(1);
    }
    await app.run(10);
    app.answers.MobileViewerCapabilities = everyGrant;
    app.answers.MobileWorkspaceAccess = () => ({
      ...workspaceData(),
      ...everyGrant(),
    });
    app.answers.MobileAgentRepos = () => repoRows("acme/web");
    assert.ok(app.form().includes(composerText("reposError")));
    app.asked();

    // No time passes: neither a poll nor a return of the app is what reads.
    await app.readAgain();
    await app.answer();
    assert.ok(f.observed.access.allows("can_create"));
    assert.equal(
      app.asked().filter((name) => name === "MobileAgentRepos").length,
      1,
    );
    assert.ok(!app.form().includes(composerText("reposError")));
    assert.equal(app.chosen(), "web");
  } finally {
    await app.close();
  }
});

test("a session composer opens on the repository used most, and never replaces a choice", async (t) => {
  const key = "agent-repo-frequency:test-session:tea-a";
  const uses = JSON.stringify({
    "acme/api": { count: 1, lastUsed: 2 },
    "acme/docs": { count: 3, lastUsed: 1 },
    // Used most, but no longer in the list.
    "acme/gone": { count: 9, lastUsed: 3 },
  });
  const listed = () => repoRows("acme/web", "acme/api", "acme/docs");
  for (const person of ["leaves it", "chooses first"]) {
    let answerUses;
    t.mock.method(
      adapters["@react-native-async-storage/async-storage"],
      "getItem",
      (name) =>
        name === key
          ? new Promise((resolve) => (answerUses = () => resolve(uses)))
          : Promise.resolve(storage.get(name) ?? null),
    );
    const app = await openComposerWith(t, { MobileAgentRepos: listed });
    const { f } = app;
    try {
      // The list answers before the phone's own storage does.
      assert.equal(app.chosen(), undefined, person);
      if (person === "chooses first") {
        await press(f, composerText("repo"));
        await press(f, "acme/web");
        assert.equal(app.chosen(), "web");
      }
      await React.act(async () => answerUses());
      const expected = person === "chooses first" ? "web" : "docs";
      assert.equal(app.chosen(), expected, person);

      // Another order of the list changes nothing.
      app.answers.MobileAgentRepos = () => repoRows("acme/api", "acme/web");
      await appState("background");
      await appState("active");
      await app.answer();
      assert.equal(app.chosen(), expected, person);
    } finally {
      await app.close();
      t.mock.restoreAll();
    }
  }
});

test("a tap on a wheel's row turns it to the middle, the row there is the highlighted one, and Done takes it", async (t) => {
  const native = adapters["react-native"];
  const before = { ScrollView: native.ScrollView, Animated: native.Animated };
  t.after(() => Object.assign(native, before));
  const turns = [];
  Object.assign(native, {
    // With the one method of its ref that the wheel calls.
    ScrollView: ({ ref, ...props }) => {
      React.useImperativeHandle(ref, () => ({
        scrollTo: ({ y }) => turns.push(y),
      }));
      return h("ScrollView", props);
    },
    Animated: {
      Value: class {
        setValue = () => undefined;
        stopAnimation = () => undefined;
      },
      View: "View",
      timing: () => undefined,
      parallel: () => ({ start: () => undefined }),
    },
  });
  const { Picker } = require("../src/components/picker");
  const rows = ["one", "two", "three", "four"];
  const root = createRoot();
  const selected = [];
  const all = (matches) => root.container.queryAll(matches);
  const row = (name) =>
    all((node) => node.props.testID === `picker-item-${name}`)[0];
  const highlighted = () =>
    rows.filter((name) => {
      const [text] = row(name).queryAll((node) => node.type === "Text");
      const bold = styleOf(text).fontWeight === "600";
      assert.equal(row(name).props.accessibilityState.selected, bold, name);
      return bold;
    });
  const wheel = () => all((node) => node.type === "ScrollView")[0];
  const turnTo = (y) =>
    React.act(async () =>
      wheel().props.onScroll({ nativeEvent: { contentOffset: { y } } }),
    );
  const done = () =>
    React.act(async () =>
      all((node) => node.props.testID === "picker-confirm")[0].props.onPress(),
    );
  const open = (visible = true) =>
    React.act(async () =>
      root.render(
        h(Picker, {
          visible,
          items: rows.map((value) => ({ value, label: value })),
          selectedValue: "two",
          onSelect: ({ value }) => selected.push(value),
          onCancel: () => undefined,
        }),
      ),
    );
  try {
    await open();
    assert.deepEqual(highlighted(), ["two"]);
    const height = styleOf(row("one")).height;

    // While it turns, whatever is in the middle is highlighted.
    await swipe(row("four"));
    assert.deepEqual(turns, [3 * height]);
    await turnTo(1.6 * height);
    assert.deepEqual(highlighted(), ["three"]);
    // Done does not wait for the wheel.
    await done();
    assert.deepEqual(selected, ["four"]);
    await turnTo(3 * height);
    assert.deepEqual(highlighted(), ["four"]);

    // A finger that turns it on ends what the tap asked for.
    await React.act(async () => wheel().props.onScrollBeginDrag());
    await turnTo(-0.7 * height);
    assert.deepEqual(highlighted(), ["one"]);
    await done();
    assert.deepEqual(selected, ["four", "one"]);

    // A sideways swipe is no tap (w42-routine/029).
    await swipeFrom(100, row("three"), [30, 0], [60, 0]);
    assert.equal(turns.length, 1);
    assert.deepEqual(highlighted(), ["one"]);

    // VoiceOver has no wheel to turn.
    await React.act(async () => row("three").props.onAccessibilityTap());
    assert.deepEqual(selected, ["four", "one", "three"]);

    await open(false);
    await open();
    assert.deepEqual(highlighted(), ["two"]);
  } finally {
    await React.act(async () => root.unmount());
  }
});
