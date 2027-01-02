// Draws the app's root layout through Expo Router's own route wrapper, breaks
// what is in it, and reads the reports it sends with the dashboard's own
// receiver.
const assert = require("node:assert/strict");
const { test, beforeEach } = require("node:test");
const React = require("react");
const { createRoot } = require("test-renderer");
const { expoWithBoldText, loadAppWith, nativeText } = require("./load-app");
const h = React.createElement;
globalThis.IS_REACT_ACT_ENVIRONMENT = true;
globalThis.__DEV__ = false;

const SECRETS = /ada@example\.com|srv-0a1b2c|qa-token|0F1E2D3C/;
const MESSAGE = "no name for ada@example.com srv-0a1b2c token=qa-token";
/** The folder of an installed app, which holds an id of the device's own. */
const CONTAINER =
  "/private/var/containers/Bundle/Application/0F1E2D3C-0000-4000-8000-000000000000/bex.app/";

/** What breaks: a page, a provider, or nothing. */
let broken;
let layoutMounts = 0;
const routes = [];
const Platform = { OS: "ios", select: (values) => values.ios };
const passThrough = ({ children }) => children;
let route = "services/[serviceId]/logs";
let noticesOff = 0;

/** An error as Hermes throws one from a release build. */
function hermesError(message = MESSAGE, frames = [], name = "TypeError") {
  const error = new Error(message);
  error.name = name;
  error.stack = [`${name}: ${message}`, ...frames].join("\n");
  return error;
}
const IOS_FRAMES = [
  "    at map (native)",
  `    at LogRow (${CONTAINER}main.jsbundle:198498:53)`,
  `    at renderWithHooks (${CONTAINER}main.jsbundle:1234:9)`,
];

function Page() {
  if (broken === "page") throw hermesError(MESSAGE, IOS_FRAMES);
  return h("Text", null, `page ${route}`);
}
function Provider({ children }) {
  if (broken === "provider") throw hermesError(MESSAGE, IOS_FRAMES);
  return children;
}
/** The navigator between the root layout and the page. */
function Stack() {
  React.useEffect(() => void (layoutMounts += 1), []);
  const Screen = getQualifiedRouteComponent(pageNode(route));
  return h(React.Fragment, null, h("Text", null, "Tabs"), h(Screen, screen));
}
const screen = {
  navigation: {
    isFocused: () => false,
    getState: () => undefined,
    addListener: () => () => undefined,
  },
};

const storage = new Map();
let locale = "en";
const WINDOW = { width: 390, height: 844, fontScale: 1 };
const adapters = {
  expo: expoWithBoldText,
  "react-native": {
    Platform,
    AppState: { addEventListener: () => ({ remove: () => undefined }) },
    LogBox: { ignoreAllLogs: () => void (noticesOff += 1) },
    Appearance: {
      getColorScheme: () => "light",
      addChangeListener: () => ({ remove: () => undefined }),
    },
    StyleSheet: {
      create: (styles) => styles,
      flatten: (style) =>
        Object.assign({}, ...[style].flat(Infinity).filter(Boolean)),
      hairlineWidth: 1,
    },
    View: "View",
    ...nativeText,
    Pressable: "Pressable",
    ActivityIndicator: "ActivityIndicator",
    ScrollView: "ScrollView",
    useWindowDimensions: () => WINDOW,
    Dimensions: { get: () => WINDOW },
    useColorScheme: () => "light",
  },
  "react-native-safe-area-context": {
    SafeAreaView: "SafeAreaView",
    useSafeAreaInsets: () => ({ top: 0, right: 0, bottom: 0, left: 0 }),
  },
  "react-native-svg": {
    __esModule: true,
    default: "Svg",
    G: "G",
    Line: "Line",
    Rect: () => {
      throw hermesError(MESSAGE, IOS_FRAMES, "RangeError");
    },
    Text: "SvgText",
  },
  "@react-native-async-storage/async-storage": {
    getItem: async (key) => storage.get(key) ?? null,
    setItem: async (key, value) => void storage.set(key, value),
  },
  "expo-localization": {
    useLocales: () => [{ languageCode: locale }],
    getCalendars: () => [{ timeZone: "UTC", uses24hourClock: null }],
  },
  "expo-constants": {
    __esModule: true,
    default: { expoConfig: { version: "0.3.1" } },
  },
  "expo-navigation-bar": { NavigationBar: "NavigationBar" },
  "expo-status-bar": { StatusBar: "StatusBar" },
  "expo-router": {
    Stack,
    router: {
      canDismiss: () => true,
      dismissAll: () => routes.push("dismiss"),
      replace: (href) => routes.push(href),
    },
  },
  "@/features/auth/config": {
    mobileConfig: { dashboardOrigin: "https://dashboard.test" },
  },
  // The app's providers, without those that need a phone.
  "@/common/providers/providers": {
    Providers: ({ children }) =>
      h(
        require("../src/common/providers/language-provider").LanguageProvider,
        null,
        h(
          require("../src/common/providers/theme-provider").ThemeProvider,
          null,
          h(Provider, null, children),
        ),
      ),
  },
  // The parts of Expo Router's wrapper that draw nothing here.
  "./Toast": {},
  "./Splash": { hideAsync: () => undefined },
  "../views/Splash": {},
  "./link/zoom/ZoomTransitionEnabler": { ZoomTransitionEnabler: () => null },
  "./link/zoom/zoom-transition-context-providers": {
    ZoomTransitionTargetContextProvider: passThrough,
  },
  "./react-navigation/native": { useStateForPath: () => undefined },
  "./global-state/utils": { useColorSchemeChangesIfNeeded: () => undefined },
  // The dashboard's receiver writes its line here.
  "@/common/lib/server-log": {
    writeServerLog: (line) => logged.push(line),
  },
  // Only a content security policy's report reads it, and the app sends none.
  "@/common/lib/route-skeleton-manifest": { ROUTE_SKELETON_MANIFEST: {} },
};
loadAppWith(adapters);

/** The app's last resort, as React Native keeps it. */
let globalHandler;
const closed = [];
const closesApp = (error, isFatal) => closed.push([error, isFatal]);
globalThis.ErrorUtils = {
  getGlobalHandler: () => globalHandler,
  setGlobalHandler: (handler) => (globalHandler = handler),
};

const logged = [];
const requests = [];
let answer;
const {
  receiveClientError,
} = require("../../dashboard/src/common/server-fn/client-errors");
globalThis.fetch = async (url, init) => {
  requests.push({ url, ...init });
  if (answer) return answer(init);
  return receiveClientError(new Request(url, init));
};

const { getQualifiedRouteComponent } = require("expo-router/build/useScreens");
const { storeRef } = require("expo-router/build/global-state/store");
const pageNodes = new Map();
function pageNode(name) {
  if (!pageNodes.has(name)) {
    pageNodes.set(name, {
      type: "route",
      route: name,
      contextKey: `./(app)/${name}.tsx`,
      children: [],
      loadRoute: () => ({ default: Page }),
    });
  }
  return pageNodes.get(name);
}

/** The app as a launch loads it: each has its own set of what was sent. */
function launch() {
  for (const file of ["../src/common/client-errors", "../app/_layout"])
    delete require.cache[require.resolve(file)];
  delete require.cache[require.resolve("../src/components/error-screen")];
  delete require.cache[require.resolve("../src/common/d3/bar-chart-d3")];
  globalHandler = closesApp;
  const layout = require("../app/_layout");
  const node = {
    type: "layout",
    route: "",
    contextKey: "./_layout.tsx",
    children: [],
    loadRoute: () => layout,
  };
  return getQualifiedRouteComponent(node);
}
async function open() {
  const Root = launch();
  const root = createRoot({ onCaughtError: () => undefined });
  await React.act(async () => root.render(h(Root, screen)));
  const all = (type) =>
    root.container.queryAll((node) => node.type === type, {
      includeSelf: true,
    });
  const text = (node) =>
    typeof node === "string" ? node : node.children.map(text).join("");
  return {
    all,
    texts: () => all("Text").map(text),
    draw: () => React.act(async () => root.render(h(Root, { ...screen }))),
    press: (label) =>
      React.act(async () => {
        const [button] = all("Pressable").filter(
          ({ props }) => props.accessibilityLabel === label,
        );
        assert.ok(button, `no button ${label}`);
        await button.props.onPress();
      }),
    close: () => React.act(async () => root.unmount()),
  };
}

beforeEach(() => {
  broken = undefined;
  answer = undefined;
  layoutMounts = 0;
  Platform.OS = "ios";
  locale = "en";
  route = "services/[serviceId]/logs";
  storeRef.current = {};
  for (const list of [routes, logged, requests, closed]) list.length = 0;
  require("../../dashboard/src/common/server-fn/client-errors").resetClientErrorLimitForTests();
});

const SCREEN = [
  "This screen stopped working",
  "The error is in the app, not in your services. Try again.",
];

test("a page that fails to draw offers a retry, and the tabs around it stay", async () => {
  const app = await open();
  try {
    assert.deepEqual(app.texts(), ["Tabs", `page ${route}`]);
    broken = "page";
    await app.draw();
    const failed = ["Tabs", ...SCREEN, "Try again", "Back to Status"];
    assert.deepEqual(app.texts(), failed);
    await app.press("Try again");
    assert.deepEqual(app.texts(), failed, "the cause is still there");

    await app.press("Back to Status");
    assert.deepEqual(routes, ["dismiss", "/"]);

    broken = undefined;
    await app.press("Try again");
    assert.deepEqual(app.texts(), ["Tabs", `page ${route}`]);
    assert.equal(layoutMounts, 1);
    assert.deepEqual(closed, []);
  } finally {
    await app.close();
  }
  assert.deepEqual(logged, [
    {
      level: "warn",
      msg: "client_error route TypeError in LogRow at main.jsbundle:198498:53 on ios 0.3.1",
      path: "/services/$serviceId/logs",
    },
  ]);
});

test("Status itself offers no way back to Status", async () => {
  route = "(tabs)/index";
  broken = "page";
  const app = await open();
  try {
    assert.deepEqual(app.texts(), ["Tabs", ...SCREEN, "Try again"]);
  } finally {
    await app.close();
  }
  assert.equal(logged[0].path, "/");
});

test("a provider that fails shows the root screen in the phone's language", async () => {
  locale = "de";
  storeRef.current = {
    routeInfo: { segments: ["(app)", "databases", "[databaseId]"] },
  };
  broken = "provider";
  const app = await open();
  try {
    const { common, auth } = require("../src/translations/de").de;
    const failed = [common.crashTitle, common.crashBody, auth.retry];
    assert.deepEqual(app.texts(), failed);
    assert.equal(app.all("StatusBar").length, 1);
    broken = undefined;
    await app.press(auth.retry);
    assert.deepEqual(app.texts(), ["Tabs", `page ${route}`]);
  } finally {
    await app.close();
  }
  assert.deepEqual(
    logged.map(({ path }) => path),
    ["/databases/$databaseId"],
  );
});

test("a chart that fails is reported, and the page around it stays", async () => {
  await (await open()).close();
  const { BarChartD3 } = require("../src/common/d3/bar-chart-d3");
  const root = createRoot({ onCaughtError: () => undefined });
  await React.act(async () =>
    root.render(
      h(BarChartD3, {
        data: [{ label: "a", value: 1 }],
        accessibilityLabel: "chart",
      }),
    ),
  );
  await React.act(async () => root.unmount());
  assert.deepEqual(
    logged.map(({ msg }) => msg),
    [
      "client_error script RangeError in LogRow at main.jsbundle:198498:53 on ios 0.3.1",
    ],
  );
});

/** Lets a report that was sent be answered. */
const settle = () => new Promise((resolve) => setImmediate(resolve));

test("an uncaught error is reported before the app closes on it", async () => {
  launch();
  Platform.OS = "android";
  storeRef.current = { routeInfo: { segments: ["(app)", "(tabs)"] } };
  const error = hermesError(
    // A message may hold a stack of its own.
    `${MESSAGE}\n    at srv0a1b2c (address at index.android.bundle:1:1)`,
    [
      "    at apply (native)",
      "    at anonymous (address at InternalBytecode.js:1:33)",
      "    at ?anon_0_onPress (address at index.android.bundle:1:12345678)",
    ],
    "Invariant Violation",
  );
  let arrived;
  answer = () => new Promise((resolve) => (arrived = resolve));
  globalHandler(error, true);
  await settle();
  assert.deepEqual(closed, [], "closed before the report left");
  arrived();
  await settle();
  assert.deepEqual(closed, [[error, true]]);

  const [request] = requests;
  assert.equal(request.url, "https://dashboard.test/api/client-errors");
  assert.equal(request.credentials, "omit");
  assert.doesNotMatch(JSON.stringify(request), SECRETS);
  answer = undefined;
  await fetch(request.url, { method: "POST", body: request.body });
  assert.deepEqual(logged, [
    {
      level: "warn",
      msg: "client_error script InvariantViolation in anon_0_onPress at index.android.bundle:1:12345678 on android 0.3.1",
      path: "/",
    },
  ]);
});

test("the app closes on an uncaught error whatever becomes of the report", async (t) => {
  launch();
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const pass = async (ms) => {
    t.mock.timers.tick(ms);
    for (let i = 0; i < 5; i += 1) await settle();
  };
  // The network hangs, and does not even end when it is told to.
  answer = () => new Promise(() => undefined);
  const hung = hermesError("hung", IOS_FRAMES);
  globalHandler(hung, true);
  await pass(1_999);
  assert.deepEqual(closed, []);
  await pass(1);
  assert.deepEqual(closed, [[hung, true]]);
  await pass(60_000);
  assert.equal(closed.length, 1);
  assert.ok(requests[0].signal.aborted);

  answer = () => Promise.reject(new Error("The network connection was lost."));
  const odd = [
    hermesError("offline", IOS_FRAMES, "OfflineError"),
    hermesError("hung", IOS_FRAMES), // reported already
    null,
    "a string",
    Object.assign(new Error("x"), { name: undefined, stack: undefined }),
  ];
  for (const error of odd) {
    globalHandler(error, true);
    await pass(0);
  }
  assert.deepEqual(
    closed.slice(1).map(([error]) => error),
    odd,
  );
});

test("a report names each different error once, and ten in a launch", async () => {
  launch();
  const { reportCrash } = require("../src/common/client-errors");
  const crash = (name) =>
    reportCrash("script", hermesError(MESSAGE, IOS_FRAMES, name));
  await crash("First");
  await crash("First");
  assert.equal(requests.length, 1);
  for (let i = 0; i < 20; i += 1) await crash(`Error${i}`);
  assert.equal(requests.length, 10);
  for (const request of requests)
    assert.doesNotMatch(JSON.stringify(request), SECRETS);

  // The next launch starts over, and a development build sends nothing.
  launch();
  const next = require("../src/common/client-errors");
  globalThis.__DEV__ = true;
  try {
    await next.reportCrash("script", hermesError());
    assert.equal(requests.length, 10);
  } finally {
    globalThis.__DEV__ = false;
  }
  await next.reportCrash("script", hermesError());
  assert.equal(requests.length, 11);
});

test("only a test run of a development build leaves out React Native's notices", () => {
  const noticesLeftOut = (dev, variable) => {
    globalThis.__DEV__ = dev;
    if (variable) process.env.EXPO_PUBLIC_BEX_NO_DEVTOOLS = variable;
    noticesOff = 0;
    try {
      launch();
      return noticesOff === 1;
    } finally {
      globalThis.__DEV__ = false;
      delete process.env.EXPO_PUBLIC_BEX_NO_DEVTOOLS;
    }
  };
  assert.equal(noticesLeftOut(true, "1"), true);
  assert.equal(noticesLeftOut(true), false);
  assert.equal(noticesLeftOut(false, "1"), false);
});

test("the class and the route pass the receiver's patterns", async () => {
  launch();
  const { reportCrash, routeTemplate } = require("../src/common/client-errors");
  assert.equal(routeTemplate("/(app)/(tabs)/index"), "/");
  assert.equal(routeTemplate("/+not-found"), "/not-found");
  assert.equal(routeTemplate("/a/[b]/c.d"), "/a/$b/c.d");
  const react = "Minified React error #310; visit https://react.dev/errors/310";
  await reportCrash("route", hermesError(react), "/not-found");
  await reportCrash("script", "ada@example.com");
  await reportCrash("script", hermesError(MESSAGE, [], "!"));
  assert.deepEqual(
    logged.map(({ msg }) => msg),
    [
      "client_error route React310 on ios 0.3.1",
      "client_error script NonError on ios 0.3.1",
      "client_error script Error on ios 0.3.1",
    ],
  );
});
