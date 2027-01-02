// The app's screens, mounted with its real providers and Apollo over a server
// that each test answers by hand. Only native modules and sign-in are replaced
// (the adapters below). What a test changes lives on `world`, which every test
// starts fresh, as ../harness.js does the rest.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const React = require("react");
const { ApolloClient, ApolloLink, InMemoryCache } = require("@apollo/client");
const { ApolloProvider } = require("@apollo/client/react");
const { Observable } = require("rxjs");
const {
  compileReactNative,
  expoWithBoldText,
  focusEffect,
  nativeText,
  nativeTextInput,
} = require("../load-app");
const {
  createRoot,
  loadApp,
  mockClock,
  onReset,
  resetToLoaded,
  timeFormatsOf,
} = require("../harness");
const world = {};
const listeners = new Set();
const announcements = [];
const routes = [];
const storage = new Map();
const networkListeners = new Set();
const ADA = { status: "ready", user: { name: "Ada", email: "" } };
/**
 * The window, and how much of its sides a notch or a bar covers, or of its foot
 * a bar. `corner` is where a page is clear of what lies in the top left corner
 * too: beside it, or below it.
 */
const UPRIGHT = { width: 390, height: 844, left: 0, right: 0, bottom: 0 };
const TURNED = { width: 844, height: 390, left: 47, right: 0, bottom: 0 };
const phoneListeners = new Set();
const watchPhone = (listener) => {
  phoneListeners.add(listener);
  return () => phoneListeners.delete(listener);
};
const usePhone = () =>
  React.useSyncExternalStore(watchPhone, () => world.phone);
const phoneChanges = (next) =>
  React.act(async () => {
    Object.assign(world, next);
    for (const listener of phoneListeners) listener();
  });
const turn = (phone) => phoneChanges({ phone });
/** The phone's zone and 24-hour setting, as app and page now have them. */
const setClock = (clock) => phoneChanges({ clock });
const formatTime = (value) =>
  timeFormatsOf(world.locale, world.clock).formatTime(value);
const readyInvite = { status: "ready", kind: "workspace", preview: null };
let translations;
const translate = (key, values = {}) => {
  const message = key
    .split(".")
    .reduce((value, part) => value?.[part], translations?.[world.locale]);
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
const notificationReceived = new Set();
const notificationTapped = new Set();
const notificationBadges = [];
const sessionClearHooks = new Set();
const authListeners = new Set();
const notificationIdentity = {
  status: "signedIn",
  session: { subject: "test-subject", sessionId: "test-session" },
};
/** Closed: a refresh got no answer, and the pages stay (ADR012 §8b). */
const closeSession = (closed) =>
  React.act(async () => {
    world.auth = closed
      ? { state: { status: "expired", open: notificationIdentity.session } }
      : {};
    authListeners.forEach((listener) => listener());
  });
const appRouter = {
  navigate: (route) => routes.push(route),
  replace: (route) => routes.push(route),
  canDismiss: () => false,
};
const noNavigator = { getState: () => undefined };
const noContainer = { getRootState: () => undefined, addListener: () => {} };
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
    TextInput: nativeTextInput(world),
    Keyboard: {
      addListener: () => ({ remove: () => undefined }),
      dismiss: () => undefined,
    },
    BackHandler: {
      addEventListener: () => ({ remove: () => undefined }),
      exitApp: () => undefined,
    },
    ActivityIndicator: "ActivityIndicator",
    TouchableOpacity: "TouchableOpacity",
    ScrollView: "ScrollView",
    RefreshControl: "RefreshControl",
    KeyboardAvoidingView: "KeyboardAvoidingView",
    Linking: { openURL: async () => undefined },
    useWindowDimensions: () => {
      const { width, height, scale = 1 } = usePhone();
      return { width, height, scale, fontScale: world.fontScale };
    },
    // An iPad's window can be smaller than its `screen`.
    Dimensions: { get: () => world.phone.screen ?? world.phone },
    // React Native's own takes each touch that nothing in it wants.
    Modal: ({ visible = true, ...props }) =>
      visible
        ? React.createElement("Modal", {
            onStartShouldSetResponder: () => true,
            ...props,
          })
        : null,
    // Without its ref: the plain element has none of the list's methods. While a
    // field has the keyboard, React Native's own uses up a tap to close it.
    FlatList: ({ data, renderItem, ref: _ref, ...props }) =>
      React.createElement(
        "FlatList",
        {
          onStartShouldSetResponderCapture: () =>
            world.focusedField !== null && !props.keyboardShouldPersistTaps,
          ...props,
        },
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
    useNavigationContainerRef: () => world.container,
    useNavigation: () =>
      React.useContext(navigation.NavigationContext) ?? noNavigator,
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
    useSafeAreaInsets: ({ cornerAdaptation } = {}) => {
      const { top = 0, left, right, bottom, corner } = usePhone();
      const insets = { top, right, bottom, left };
      if (cornerAdaptation === "horizontal") insets.left = corner?.left ?? left;
      if (cornerAdaptation === "vertical") insets.top = corner?.top ?? top;
      return insets;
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
  "@expo/vector-icons/Ionicons": {
    __esModule: true,
    default: Object.assign((props) => h("Ionicons", props), {
      loadFont: async () => undefined,
    }),
  },
  "expo-navigation-bar": { NavigationBar: "NavigationBar" },
  "expo-secure-store": {
    getItemAsync: async () => null,
    setItemAsync: async () => undefined,
  },
  "expo-linking": {
    getLinkingURL: () => null,
    useLinkingURL: () => null,
    clearInitialURL: () => undefined,
  },
  "./invite-provider": {
    useInvite: () => ({
      state: world.inviteState,
      readPreview: async () => undefined,
    }),
  },
  "expo-crypto": {
    randomUUID: () => "11111111-1111-4111-8111-111111111111",
    CryptoDigestAlgorithm: { SHA256: "SHA-256" },
    digestStringAsync: async (_, value) => `digest-of-${value}`,
  },
  expo: { ...expoWithBoldText, requireOptionalNativeModule: () => null },
  "expo-notifications": {
    setNotificationHandler: () => undefined,
    setBadgeCountAsync: async (count) => {
      notificationBadges.push(count);
    },
    getLastNotificationResponse: () => world.initialNotification,
    clearLastNotificationResponse: () => {
      world.initialNotification = null;
    },
    addNotificationReceivedListener: (listener) => {
      notificationReceived.add(listener);
      return { remove: () => notificationReceived.delete(listener) };
    },
    addNotificationResponseReceivedListener: (listener) => {
      notificationTapped.add(listener);
      return { remove: () => notificationTapped.delete(listener) };
    },
    useLastNotificationResponse: () => {
      const [last, setLast] = React.useState(undefined);
      React.useLayoutEffect(() => {
        setLast(world.initialNotification);
        notificationTapped.add(setLast);
        return () => void notificationTapped.delete(setLast);
      }, []);
      return last;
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
      return world.notificationClient;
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
    useAuth: () => ({
      state: notificationIdentity,
      ...React.useSyncExternalStore(
        (listener) => {
          authListeners.add(listener);
          return () => authListeners.delete(listener);
        },
        () => world.auth,
      ),
    }),
    authManager: {
      getAccessToken: async () => "token",
      getState: () => world.auth?.state ?? notificationIdentity,
      registerSessionClearHook: (hook) => {
        sessionClearHooks.add(hook);
        return () => sessionClearHooks.delete(hook);
      },
    },
  },
  "@/features/profile/current-user-provider": {
    CurrentUserProvider: ({ children }) => children,
    useCurrentUserState: () => world.account,
  },
  "@/common/hooks/use-translations": {
    useTranslations: () => ({
      t: translate,
      language: world.locale,
      setLanguage: (language) => world.chooseLanguage(language),
      ...timeFormatsOf(
        world.locale,
        React.useSyncExternalStore(watchPhone, () => world.clock),
      ),
    }),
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
  },
};
loadApp(adapters);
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
} = require("../../src/features/workspaces/workspace-provider");
const {
  CapabilitiesProvider,
  useCapabilities,
} = require("../../src/features/capabilities/capabilities-provider");
const { TextSizeProvider } = require("../../src/components/text");
const { createBoundaryLink } = require("../../src/common/apollo/boundary-link");
const { dataBoundary } = require("../../src/common/apollo/data-boundary");
const { LostConnectionError } = require("../../src/common/request");
const { RequestTimeoutError } = require("../../src/common/time-limit");
const { createAccessLink } = require("../../src/common/apollo/access-link");
const {
  createTimeLimitLink,
} = require("../../src/common/apollo/time-limit-link");
translations = {
  en: require("../../src/translations/en").en,
  de: require("../../src/translations/de").de,
  es: require("../../src/translations/es").es,
  ja: require("../../src/translations/ja").ja,
  ko: require("../../src/translations/ko").ko,
  pt: require("../../src/translations/pt").pt,
  ru: require("../../src/translations/ru").ru,
  zh: require("../../src/translations/zh").zh,
};
const {
  NotificationsProvider,
  useNotifications,
} = require("../../src/features/notifications/notifications-provider");
const { LogSession } = require("../../src/features/logs/log-session");
const { LogViewer } = require("../../src/features/logs/log-viewer");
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
  world.notificationClient = client;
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
  world.connectivity = network;
  AppState.currentState = "active";
  world.locale = "en";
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
            React.createElement(
              TextSizeProvider,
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
const CONTROLS = ["Pressable", "TouchableOpacity", "TextInput"];
const isStop = ({ type, props }) => props.accessible || CONTROLS.includes(type);
/** What a screen reader stops at under `node`, in order, by what it says. */
const stops = (node) => {
  if (typeof node === "string" || node.props["aria-hidden"]) return [];
  const inside = () => node.children.flatMap(stops);
  const { accessibilityLabel } = node.props;
  if (node.type === "Text")
    return [accessibilityLabel ?? node.children.join("")];
  if (node.type === "Ionicons") return ["an icon"];
  if (!isStop(node)) return inside();
  // Android stops at a stop inside another one too, and an iPhone never does.
  const within = node.queryAll(isStop).flatMap(stops);
  return [accessibilityLabel ?? inside().join(", "), ...within];
};
/** The headings under `node`, in order: a screen reader can jump to the next. */
const headings = (node) =>
  node
    .queryAll(({ props }) => props.accessibilityRole === "header")
    .map((heading) => heading.children.join(""));
const button = (root, label) =>
  root.container.queryAll(
    (node) =>
      node.type === "Pressable" && node.props.accessibilityLabel === label,
  )[0];
async function connection(next, state = AppState.currentState) {
  await React.act(async () => {
    world.connectivity = next;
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
const {
  ServiceDetailScreen,
} = require("../../src/features/services/service-detail-screen");
const {
  PostgresDetailScreen,
} = require("../../src/features/postgres/postgres-detail-screen");
const {
  KeyValueDetailScreen,
} = require("../../src/features/keyvalue/keyvalue-detail-screen");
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
/** Where every resource runs (lego/types/datacenters). */
const FALKENSTEIN = {
  __typename: "DataCenter",
  id: "fsn1",
  name: "Falkenstein, Germany",
};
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
    dataCenter: FALKENSTEIN,
    updatedAt: "2026-12-21T00:00:00Z",
    autoDeploy: false,
    ...changes,
  },
});
const label = (name) => translate(`safeActions.actions.${name}`);
const action = (f, name) => button(f.root, name);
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
/**
 * What a screen reader was given to say since the last call. A text is said a
 * second after it came, so this passes that second of the mock clock.
 */
async function heard(t) {
  await React.act(async () => t.mock.timers.tick(1_000));
  return announcements.splice(0);
}
/** The mock clock of the poll tests, from a time that is the same in every run. */
const mockPollClock = (t) => mockClock(t, 1_800_000_000_000);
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
const {
  AccessBoundary,
} = require("../../src/features/capabilities/access-required-screen");
const {
  SessionsListScreen,
} = require("../../src/features/agent-sessions/sessions-list-screen");
const restricted = () => translate("access.restrictedTitle");
const unconfirmed = () => translate("access.unconfirmedTitle");
/** The title over a page that access does not open, or null. */
const accessTitle = (f) =>
  [restricted(), unconfirmed()].find((title) =>
    treeText(f.root).includes(title),
  ) ?? null;
/** "Try again" under a text that says what failed. */
const retryButton = (f) =>
  f.root.container
    .queryAll((node) => node.type === "Pressable")
    .find(
      (node) =>
        treeText({ container: node }).trim() === translate("auth.retry"),
    );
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
  failureReasonTemplate: null,
  buildAvailable: null,
});
const countdown = (from, to) =>
  Array.from({ length: from - to + 1 }, (_, index) => from - index);
/** Every text under `node`, one line each. */
const lines = (node) =>
  node
    .queryAll((child) => child.type === "Text")
    .map((text) => text.children.join(""));
const {
  ResourceStatusScreen,
} = require("../../src/features/resources/resource-status-screen");
const {
  SessionDetailScreen,
} = require("../../src/features/agent-sessions/detail/session-detail-screen");
const { LazyTabScreen } = require("../../src/components/lazy-tab-screen");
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
  finishedAt: status === "pending" ? null : "2026-12-21T00:02:00Z",
});
/** The background work of the app itself, whichever screen is in view. */
const APP_READS = ["MobileViewerCapabilities", "MobileNotificationInbox"];
/** Some plans of bex-api's catalog, each kind's under its own type. */
const planCatalog = (typename, names) => () => ({
  plans: Object.entries(names).map(([id, name]) => ({
    __typename: typename,
    id,
    name,
  })),
});
/** What a healthy server says to each operation. */
const healthyAnswers = () => ({
  MobilePostgresPlans: planCatalog("DatabaseInstanceType", {
    free: "Free",
    "basic-256mb": "Basic 256MB",
  }),
  MobileKeyValuePlans: planCatalog("KeyValueInstanceType", {
    free: "Free",
    pro_plus: "Pro Plus",
  }),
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
    dataCenter: FALKENSTEIN,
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
const { openPage } = require("../../src/features/navigation/open-page");
/** Expo Router's own reading of app/, which decides what a link does. */
function linking() {
  const root = path.resolve(__dirname, "../../app");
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
    h(AppNavigator.Screen, { name: "(tabs)" }, () => world.tabs()),
    ...DETAIL_ROUTES.map((name) => {
      const { default: Route } = require(`../../app/(app)/${name}`);
      return h(
        AppNavigator.Screen,
        { key: name, name, getId: getId(name) },
        () => h(Route),
      );
    }),
  );
}
/** Gives this test Expo Router's `Redirect`, for a stack that it moves. */
function followRedirects() {
  const { useIsFocused } = adapters["expo-router"];
  adapters["expo-router"].Redirect = ({ href }) => {
    const focused = useIsFocused();
    React.useEffect(() => {
      if (focused) appRouter.replace(href);
    }, [focused, href]);
  };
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
  const { default: AppLayout } = require("../../app/(app)/_layout");
  storage.clear();
  routes.length = 0;
  world.connectivity = "online";
  AppState.currentState = "active";
  world.locale = "en";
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
  world.container = ref;
  storeRef.current = {
    navigationRef: ref,
    linking: { config, getStateFromPath },
  };
  const noRouter = { ...appRouter };
  // As the router's queue does, once the effects that ask for a move are done:
  // before that, a stack that has just opened a page does not show it yet.
  const go =
    (type) =>
    (href, { dangerouslySingular } = {}) =>
      queueMicrotask(() =>
        ref.dispatch(
          getNavigateAction(href, {}, type, false, dangerouslySingular),
        ),
      );
  Object.assign(appRouter, {
    navigate: go("NAVIGATE"),
    replace: go("REPLACE"),
    dismissTo: go("POP_TO"),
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
                    h(require(`../../app/${name}`).default),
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
    selected: () => workspace.selected?.id,
    close: async () => {
      await React.act(async () => root.unmount());
      world.container = noContainer;
      Object.assign(appRouter, noRouter);
      storeRef.current = {};
      client.stop();
    },
  };
}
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
  dataCenter: FALKENSTEIN,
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
  title: null,
  prNumber: null,
  prState: null,
  prUrl: null,
});
/** One permission's answer changes; the others stay allowed. */
const grantsWith = (outcomes) => {
  const data = everyGrant();
  for (const grant of data.viewerCapabilities.grants)
    grant.outcome = outcomes[grant.action] ?? grant.outcome;
  return data;
};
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
const timedOut = () => new RequestTimeoutError();
/** Passes the time to the next read of `name`, which has no answer yet. */
async function untilRead(t, f, name) {
  for (let i = 0; !pendingReads(f, name).length; i += 1) {
    assert.ok(i < 120, `${name} is read again`);
    if (pendingReads(f, "MobileViewerCapabilities").length)
      await replyNotification(f, "MobileViewerCapabilities", everyGrant());
    await React.act(async () => t.mock.timers.tick(500));
  }
}
const lost = () => new LostConnectionError();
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
const sessionRow = (repo) => ({
  ...itemRow("AgentSession", "ags-a", "tea-a"),
  repo,
});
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
/** The text of the page in front, without the Status screen under it. */
const pageText = (app) =>
  treeText({
    container: app.f.root.container
      .queryAll((node) => node.type === "ScrollView")
      .at(-1),
  });
// --- Large text, long names and a turned phone (w42-routine/013) ---
const { StyleSheet } = adapters["react-native"];
const styleOf = ({ props: { style } }) =>
  StyleSheet.flatten([
    typeof style === "function" ? style({ pressed: false }) : style,
  ]);
const textsIn = (node) =>
  node.type === "Text"
    ? [node]
    : node.queryAll((child) => child.type === "Text");
/** The row of a list that starts with `name`. */
const rowOf = (app, name) =>
  app.f.root.container.queryAll(
    (node) =>
      node.type === "Pressable" && textsIn(node)[0]?.children.join("") === name,
  )[0];
/** How a text is drawn: its lines, and its size and longest word on the screen. */
const drawn = (page, text) => {
  const [node] = page.queryAll(
    (child) => child.type === "Text" && child.children.join("") === text,
  );
  assert.ok(node, `${text} is on the page`);
  const size = styleOf(node).fontSize * world.fontScale;
  const words = text.match(/[\p{L}\p{N}.]+/gu).map((word) => word.length);
  return {
    lines: node.props.numberOfLines,
    ellipsis: node.props.ellipsizeMode,
    size,
    // A letter of a long word is at most 0.6 of the font size wide.
    longest: Math.max(...words) * 0.6 * size,
  };
};
// --- A page opens in front of the drawer and Settings (w42-routine/014) ---
/**
 * The real layout inside the real drawer. Its animations never end, so the menu
 * stays mounted and Settings has to close by itself. `moved` holds the places
 * the page was set to without one: 0 in its own, 1 beside the menu.
 */
async function openDrawerLayout(changes = {}) {
  const native = adapters["react-native"];
  const listen = () => ({ remove: () => undefined });
  const moved = [];
  Object.assign(native, {
    Image: "Image",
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
  const {
    AppDrawerProvider,
    useAppDrawer,
  } = require("../../src/components/app-drawer/app-drawer-context");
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

/** What a test may change: every test starts with these values. */
const fresh = () => ({
  connectivity: "online",
  locale: "en",
  chooseLanguage: () => undefined,
  account: ADA,
  fontScale: 1,
  phone: UPRIGHT,
  clock: undefined,
  focusedField: null,
  auth: {},
  inviteState: readyInvite,
  notificationClient: undefined,
  initialNotification: null,
  container: noContainer,
  tabs: plainTabs,
});
Object.assign(world, fresh());
onReset(() => {
  Object.assign(world, fresh());
  AppState.currentState = "active";
});
resetToLoaded(
  listeners,
  announcements,
  routes,
  storage,
  networkListeners,
  phoneListeners,
  notificationReceived,
  notificationTapped,
  notificationBadges,
  sessionClearHooks,
);

module.exports = {
  world,
  ADA,
  FALKENSTEIN,
  LISTS,
  TURNED,
  UPRIGHT,
  accessData,
  accessTitle,
  action,
  actionRows,
  adapters,
  agentSetup,
  announcements,
  answerAll,
  appState,
  assertLogsKept,
  button,
  capabilityData,
  closeSession,
  composerText,
  confirmAction,
  confirmSession,
  connection,
  countdown,
  cronRun,
  datastoreAnswers,
  decisions,
  deployRow,
  deployRows,
  disabled,
  drawn,
  eventRow,
  everyGrant,
  fixture,
  followRedirects,
  formatTime,
  grantsWith,
  h,
  headings,
  healthyAnswers,
  heard,
  inboxData,
  inputs,
  itemRow,
  label,
  leaveAndReturn,
  lifecycleRows,
  lines,
  linking,
  listShown,
  lost,
  metricAnswer,
  minuteOf,
  mockPollClock,
  modals,
  notificationBadges,
  notificationReceived,
  notificationTapped,
  oneSample,
  openApp,
  openComposer,
  openComposerWith,
  openDrawerLayout,
  openLayout,
  openList,
  openLogs,
  openService,
  operations,
  pageText,
  pendingReads,
  plainTabs,
  press,
  pushResponse,
  readyInvite,
  refusal,
  refuse,
  replyNotification,
  repoRows,
  restartOption,
  restricted,
  retryButton,
  routes,
  rowOf,
  scansAnswer,
  searchLogs,
  serviceRow,
  sessionClearHooks,
  sessionRow,
  setClock,
  sizesAnswer,
  statusAnswer,
  stops,
  storage,
  styleOf,
  swipe,
  swipeFrom,
  taskInput,
  textsIn,
  timedOut,
  translate,
  translations,
  treeText,
  turn,
  unconfirmed,
  unread,
  untilOnlyRead,
  untilRead,
  usageAnswer,
  workspaceData,
};
