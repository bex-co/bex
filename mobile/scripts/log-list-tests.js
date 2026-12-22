// Mounts the log viewer on React Native's own FlatList, compiled from its
// source, and counts the rows it draws. access-recovery-tests.js replaces the
// list with a mock that draws every row each time.
const assert = require("node:assert/strict");
const { test } = require("node:test");
const Module = require("node:module");
const path = require("node:path");
const babel = require("@babel/core");
const React = require("react");
const { createRoot } = require("test-renderer");
const { loadAppWith } = require("./load-app");
const h = React.createElement;
globalThis.__DEV__ = false;

let scrollView;
class ScrollView extends React.Component {
  scrollTo() {}
  render() {
    scrollView = this.props;
    return h("ScrollView", {}, this.props.children);
  }
}
const View = (props) => h("View", props, props.children);
const StyleSheet = {
  create: (styles) => styles,
  flatten: (style) =>
    Object.assign({}, ...[style].flat(Infinity).filter(Boolean)),
  compose: (first, second) => [first, second],
  hairlineWidth: 1,
};
const Platform = { OS: "ios", select: (values) => values.ios };
const reactNative = {
  Platform,
  StyleSheet,
  View,
  ScrollView,
  Text: "Text",
  Pressable: "Pressable",
  TextInput: "TextInput",
  RefreshControl: "RefreshControl",
  Appearance: { getColorScheme: () => "light" },
  AppState: {
    currentState: "active",
    addEventListener: () => ({ remove() {} }),
  },
  I18nManager: { isRTL: false },
  useWindowDimensions: () => ({ width: 390, height: 844, fontScale: 1 }),
};
loadAppWith({
  "react-native": reactNative,
  "expo-router": { useIsFocused: () => true },
  "@/common/hooks/use-translations": {
    useTranslations: () => ({ t: (key) => key }),
  },
  "@/common/apollo/network-state": { useNetworkState: () => "online" },
  "@/features/capabilities/capabilities-provider": {
    useCapabilities: () => ({ allows: () => true }),
  },
});

// The list's own imports from inside React Native, by the end of their path.
const internals = {
  "View/View": { __esModule: true, default: View },
  "StyleSheet/StyleSheet": { default: StyleSheet },
  "differ/deepDiffer": { default: () => false },
  "Utilities/Platform": { default: Platform },
  ReactNativeFeatureFlags: new Proxy(
    {},
    { get: (_, name) => name === "__esModule" || (() => false) },
  ),
};
const load = Module._load;
Module._load = function (request, parent, isMain) {
  const internal =
    /@?react-native\//.test(parent?.filename ?? "") &&
    Object.keys(internals).find((end) => request.endsWith(end));
  return internal
    ? internals[internal]
    : load.call(this, request, parent, isMain);
};
const loadJs = require.extensions[".js"];
require.extensions[".js"] = (module, filename) => {
  if (
    !/@react-native\/virtualized-lists|react-native\/Libraries\/Lists/.test(
      filename,
    )
  )
    return loadJs(module, filename);
  const { code } = babel.transformFileSync(filename, {
    babelrc: false,
    configFile: false,
    caller: { name: "metro", platform: "ios" },
    presets: ["babel-preset-expo"],
    cwd: path.resolve(__dirname, ".."),
  });
  module._compile(code, filename);
};
reactNative.FlatList =
  require("react-native/Libraries/Lists/FlatList.js").default;

let rowsDrawn = 0;
const requestLine = require("../src/features/logs/request-line");
const { requestLead } = requestLine;
requestLine.requestLead = (line) => {
  rowsDrawn += 1;
  return requestLead(line);
};
const { LogSession } = require("../src/features/logs/log-session");
const { LogViewer } = require("../src/features/logs/log-viewer");
const { ThemeProvider, themes } = require("../src/common/theme");

const line = (number) => ({
  id: `line-${number}`,
  message: `\u001b[32mINFO\u001b[0m request ${number}`,
  timestamp: new Date(1_800_000_000_000 + number * 10).toISOString(),
  labels: [],
});
const text = (node) =>
  typeof node === "string" ? node : (node.children ?? []).map(text).join("");
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
async function until(condition, what) {
  for (let waited = 0; !condition(); waited += 10) {
    assert.ok(waited < 20_000, `timed out: ${what}`);
    await sleep(10);
  }
}

/** The viewer after its 100 lines of history, all of them mounted. */
async function openViewer(capacity) {
  let callbacks;
  const session = new LogSession(
    {
      history: async () => ({
        logs: Array.from({ length: 100 }, (_, index) => line(99 - index)),
        hasMore: false,
      }),
      subscribe: async (_, given) => {
        callbacks = given;
        return { close() {} };
      },
    },
    capacity,
  );
  const root = createRoot();
  const render = (theme) =>
    root.render(
      h(ThemeProvider, { theme }, h(LogViewer, { resource: "srv-a", session })),
    );
  const all = (type) => root.container.queryAll((node) => node.type === type);
  const messages = () => all("Text").filter((node) => node.props.selectable);
  const shown = () =>
    messages().map((node) => Number(/request (\d+)/.exec(text(node))[1]));
  render(themes.light);
  await until(() => session.snapshot().phase === "live", "live");
  await until(() => shown().length > 0, "first rows");
  // Give the list sizes, so it mounts what is around the end.
  const rowHeight = 20;
  const height = 100 * rowHeight;
  const layout = (y, rowsHeight) => ({
    nativeEvent: { layout: { x: 0, y, width: 390, height: rowsHeight } },
  });
  await until(() => {
    scrollView.onLayout(layout(0, 600));
    for (const cell of all("View").filter((node) => node.props.onLayout)) {
      const number = /request (\d+)/.exec(text(cell))?.[1];
      if (number) cell.props.onLayout(layout(number * rowHeight, rowHeight));
    }
    scrollView.onContentSizeChange(390, height);
    scrollView.onScroll({
      timeStamp: Date.now(),
      nativeEvent: {
        contentOffset: { x: 0, y: height - 600 },
        contentSize: { width: 390, height },
        layoutMeasurement: { width: 390, height: 600 },
      },
    });
    return shown().length === 100;
  }, "all rows mounted");
  await sleep(200);
  rowsDrawn = 0;
  return {
    root,
    session,
    render,
    messages,
    shown,
    send: (number) => callbacks.onLine(line(number)),
    screen: () => text(root.container),
    toggle: (label) =>
      all("Pressable")
        .find((node) => node.props.accessibilityLabel === label)
        .props.onPress(),
  };
}

for (const [name, capacity] of [
  ["below the limit", 500],
  ["at the limit, where the oldest line leaves", 100],
])
  test(`one new line draws one row ${name}`, async () => {
    const viewer = await openViewer(capacity);
    viewer.send(100);
    await until(() => viewer.shown().includes(100), "the new line");
    await sleep(200);
    assert.equal(rowsDrawn, 1);
    assert.equal(viewer.shown().includes(0), capacity > 100);
    viewer.root.unmount();
  });

test("a theme change restyles the mounted rows", async () => {
  const viewer = await openViewer(500);
  const colors = () =>
    new Set(
      viewer
        .messages()
        .map((node) => StyleSheet.flatten(node.props.style).color),
    );
  assert.deepEqual([...colors()], [themes.light.colorTheme.foreground]);
  viewer.render(themes.dark);
  await until(() => !colors().has(themes.light.colorTheme.foreground), "dark");
  assert.deepEqual([...colors()], [themes.dark.colorTheme.foreground]);
  viewer.root.unmount();
});

test("a paused list keeps its rows, and following again shows the newest", async () => {
  const viewer = await openViewer(100);
  const before = viewer.shown();
  viewer.toggle("logs.pause");
  await until(() => viewer.screen().includes("logs.follow"), "paused");
  for (let number = 100; number < 250; number += 1) viewer.send(number);
  await until(() => viewer.screen().includes("logs.follow (150)"), "count");
  await sleep(200);
  assert.deepEqual(viewer.shown(), before);
  assert.equal(rowsDrawn, 0);
  assert.ok(!viewer.screen().includes("logs.skipped"));
  viewer.toggle("logs.follow");
  await until(() => viewer.shown().includes(249), "the newest line");
  assert.ok(!viewer.shown().includes(149), "older than the newest 100");
  assert.ok(viewer.screen().includes("logs.skipped"));
  viewer.root.unmount();
});
