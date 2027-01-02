// Mounts the log viewer on React Native's own FlatList, compiled from its
// source, over a scroll view that lays the rows out as the phone would. Counts
// the rows drawn and reads which are in view. scripts/screens/harness.js
// replaces the list with a mock that draws every row each time.
const assert = require("node:assert/strict");
const { test } = require("node:test");
const Module = require("node:module");
const React = require("react");
const { createRoot } = require("test-renderer");
const {
  compileReactNative,
  expoWithBoldText,
  loadAppWith,
  nativeText,
} = require("./load-app");
const h = React.createElement;
globalThis.__DEV__ = false;

const LIST_HEIGHT = 600;
/** The log list's scroll view. The chips above it scroll sideways. */
let logs;
class ScrollView extends React.Component {
  offset = 0;
  height = 0;
  listHeight = LIST_HEIGHT;
  rows = [];
  laidOut = new Map();
  componentDidMount() {
    if (this.props.horizontal) return;
    logs = this;
    this.props.onLayout(layoutEvent(0, LIST_HEIGHT));
    this.scheduleLayout();
  }
  componentDidUpdate() {
    this.scheduleLayout();
  }
  componentWillUnmount() {
    this.closed = true;
    clearTimeout(this.mounting);
  }
  scheduleLayout() {
    if (this.props.horizontal) return;
    this.settled = false;
    clearImmediate(this.pending);
    this.pending = setImmediate(() => !this.closed && this.layOut());
  }
  /** Reports what moved in the phone's order: the content, then each row. */
  layOut() {
    this.rows = [];
    const moved = [];
    let y = 0;
    const put = (node, top, height) => {
      const place = `${top} ${height}`;
      if (!node.props.onLayout || this.laidOut.get(node) === place) return;
      this.laidOut.set(node, place);
      moved.push([node, layoutEvent(top, height)]);
    };
    const numberOf = (node) => Number(/request (\d+)/.exec(text(node))?.[1]);
    for (const node of this.content.children) {
      const number = numberOf(node);
      const { height: given } = StyleSheet.flatten(node.props.style);
      const height = given ?? rowHeight(number);
      if (given !== undefined)
        // Rows drawn out of sight. In the flow, a box limits what it holds.
        for (const row of node.queryAll(({ props }) => props.onLayout)) {
          const { position } = StyleSheet.flatten(row.parent.props.style);
          const tall = rowHeight(numberOf(row));
          put(row, 0, position === "absolute" ? tall : Math.min(given, tall));
        }
      else if (!Number.isNaN(number)) this.rows.push({ number, y, height });
      put(node, y, height);
      y += height;
    }
    if (y !== this.said) {
      this.said = y;
      clearTimeout(this.mounting);
      if (mountDelay)
        this.mounting = setTimeout(() => this.mount(y), mountDelay);
      else this.mount(y);
      this.props.onContentSizeChange(390, y);
    }
    for (const [node, event] of moved) node.props.onLayout(event);
    this.settled = this.height === y;
  }
  /** The view itself has its new height, which a scroll goes by. */
  mount(height) {
    this.height = height;
    this.settled = true;
    if (this.offset > this.end()) this.move(this.end());
  }
  end = () => Math.max(0, this.height - this.listHeight);
  within = (y) => Math.min(Math.max(0, y), this.end());
  scrollTo = ({ y }) => this.move(this.within(y));
  scrollToEnd = () => this.move(this.end());
  move(y) {
    this.offset = y;
    this.props.onScroll(this.event());
  }
  event = (velocity = 0) => ({
    timeStamp: Date.now(),
    nativeEvent: {
      contentOffset: { x: 0, y: this.offset },
      contentSize: { width: 390, height: this.height },
      layoutMeasurement: { width: 390, height: this.listHeight },
      velocity: { x: 0, y: velocity },
    },
  });
  /**
   * A finger moves the list by `distance`, past its edges too. A flick goes on
   * for `momentum`, and a list past its edge returns to it.
   */
  drag(distance, momentum = 0) {
    this.props.onScrollBeginDrag(this.event());
    for (let step = 0; step < 10; step += 1)
      this.move(this.offset + distance / 10);
    this.props.onScrollEndDrag(this.event(momentum && 1));
    if (!momentum && this.offset === this.within(this.offset)) return;
    this.props.onMomentumScrollBegin(this.event());
    for (let step = 0; step < 10; step += 1)
      this.move(this.offset + momentum / 10);
    this.move(this.within(this.offset));
    this.props.onMomentumScrollEnd(this.event());
  }
  /** The keyboard opens over the end of the list, or closes. */
  moveKeyboard(event, listHeight) {
    const said = layoutEvent(0, listHeight);
    // iOS says where the list's edge will be, and then moves it there.
    if (Platform.OS === "ios") this.props.onLayout(said);
    this.listHeight = listHeight;
    if (Platform.OS === "android") {
      if (this.offset > this.end()) this.move(this.end());
      this.props.onLayout(said);
    }
    for (const listener of keyboard[event]) listener();
  }
  openKeyboard = () => this.moveKeyboard("keyboardDidShow", 264);
  closeKeyboard = () => this.moveKeyboard("keyboardDidHide", LIST_HEIGHT);
  /** The lines in view from edge to edge, oldest first. */
  inView = () =>
    this.rows
      .filter(
        ({ y, height }) =>
          y >= this.offset && y + height <= this.offset + this.listHeight,
      )
      .map(({ number }) => number);
  render() {
    return h(
      "ScrollView",
      { ref: (node) => (this.content = node) },
      this.props.children,
    );
  }
}
const layoutEvent = (y, height) => ({
  nativeEvent: { layout: { x: 0, y, width: 390, height } },
});
/** How tall a line is, and the text of an empty log. Set before the viewer opens. */
let rowHeight = () => 20;
/** Android tells the new height first, and scrolls before it puts the rows up. */
let mountDelay = 0;
let fontScale = 1;
const View = (props) => h("View", props, props.children);
const StyleSheet = {
  create: (styles) => styles,
  flatten: (style) =>
    Object.assign({}, ...[style].flat(Infinity).filter(Boolean)),
  compose: (first, second) => [first, second],
  hairlineWidth: 1,
};
const Platform = { OS: "ios", select: (values) => values.ios };
/** What a screen reader was given to say. */
const spoken = [];
/** Who hears that the keyboard has stopped moving. */
const keyboard = { keyboardDidShow: new Set(), keyboardDidHide: new Set() };
const reactNative = {
  Platform,
  Keyboard: {
    addListener: (event, listener) => {
      keyboard[event].add(listener);
      return { remove: () => keyboard[event].delete(listener) };
    },
    dismiss: () => logs.listHeight < LIST_HEIGHT && logs.closeKeyboard(),
  },
  StyleSheet,
  View,
  ScrollView,
  ...nativeText,
  Pressable: "Pressable",
  TextInput: "TextInput",
  RefreshControl: "RefreshControl",
  Appearance: { getColorScheme: () => "light" },
  AppState: {
    currentState: "active",
    addEventListener: () => ({ remove() {} }),
  },
  I18nManager: { isRTL: false },
  useWindowDimensions: () => ({ width: 390, height: 844, fontScale }),
  AccessibilityInfo: { announceForAccessibility: (said) => spoken.push(said) },
};
loadAppWith({
  "react-native": reactNative,
  expo: expoWithBoldText,
  "expo-router": { useIsFocused: () => true },
  "@/common/hooks/use-translations": {
    useTranslations: () => ({ t: (key) => key, formatLogTime: String }),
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
compileReactNative(
  /@react-native\/virtualized-lists|react-native\/Libraries\/Lists/,
);
reactNative.FlatList =
  require("react-native/Libraries/Lists/FlatList.js").default;

let rowsDrawn = 0;
/** How many of those rows each line has. */
const linesDrawn = new Map();
const countLine = (id) => linesDrawn.set(id, (linesDrawn.get(id) ?? 0) + 1);
const requestLine = require("../src/features/logs/request-line");
const { requestLead } = requestLine;
requestLine.requestLead = (line) => {
  rowsDrawn += 1;
  countLine(line.id);
  return requestLead(line);
};
const { MAX_STYLED_SPANS } = require("../src/features/logs/ansi");
const { LogSession } = require("../src/features/logs/log-session");
const { LogViewer } = require("../src/features/logs/log-viewer");
const { ThemeProvider, themes } = require("../src/common/theme");
const { TextSizeProvider } = require("../src/components/text");

const plainMessage = (number) => `\u001b[32mINFO\u001b[0m request ${number}`;
/** What a line says. Set before the viewer opens. */
let messageOf = plainMessage;
const line = (number) => ({
  id: `line-${number}`,
  message: messageOf(number),
  timestamp: new Date(1_800_000_000_000 + number * 10).toISOString(),
  labels: [],
});
const text = (node) =>
  typeof node === "string" ? node : (node.children ?? []).map(text).join("");
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
async function until(condition, what, every = 10) {
  for (let waited = 0; !condition(); waited += every) {
    assert.ok(waited < 20_000, `timed out: ${what}`);
    await sleep(every);
  }
}

const range = (from, to) =>
  Array.from({ length: to - from }, (_, index) => from + index);

/** The viewer after its history: 100 lines, or what `find` has for a filter. */
async function openViewer(capacity, find = () => range(0, 100)) {
  let callbacks;
  const session = new LogSession(
    {
      history: async (filters) => ({
        logs: find(filters).map(line).reverse(),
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
      h(
        TextSizeProvider,
        null,
        h(
          ThemeProvider,
          { theme },
          h(LogViewer, { resource: "srv-a", session }),
        ),
      ),
    );
  const all = (type) => root.container.queryAll((node) => node.type === type);
  const messages = () => all("Text").filter((node) => node.props.selectable);
  const shown = () =>
    messages().map((node) => Number(/request (\d+)/.exec(text(node))[1]));
  const press = (label) =>
    all("Pressable")
      .find((node) => node.props.accessibilityLabel === label)
      .props.onPress();
  /** Until nothing is drawn or laid out any more. */
  const settle = async () => {
    let quiet = 0;
    let before;
    await until(() => {
      const now = `${logs.offset} ${logs.height}`;
      quiet = logs.settled && now === before ? quiet + 1 : 0;
      before = now;
      return quiet >= 15;
    }, "the list at rest");
  };
  render(themes.light);
  await until(() => session.snapshot().phase === "live", "live");
  await settle();
  rowsDrawn = 0;
  linesDrawn.clear();
  return {
    root,
    session,
    render,
    settle,
    messages,
    shown,
    send: (...numbers) =>
      numbers.forEach((number) => callbacks.onLine(line(number))),
    screen: () => text(root.container),
    input: () => all("TextInput")[0],
    press,
    search: async (words) => {
      const before = session.snapshot().results;
      all("TextInput")[0].props.onChangeText(words);
      await until(() => session.snapshot().results > before, "the results");
      await settle();
    },
  };
}

for (const [name, capacity] of [
  ["below the limit", 500],
  ["at the limit, where the oldest line leaves", 100],
])
  test(`one new line draws no other line again ${name}`, async () => {
    const viewer = await openViewer(capacity);
    viewer.send(100);
    await until(() => viewer.shown().includes(100), "the new line");
    await sleep(200);
    // Its own row can be drawn twice: when the list takes longer than 30 ms, as
    // on a busy machine, the line is drawn out of sight too, for its height.
    assert.deepEqual([...linesDrawn.keys()], ["line-100"]);
    assert.equal(viewer.shown().includes(0), capacity > 100);
    viewer.root.unmount();
  });

test("a row draws a bounded number of texts, and all of its line", async (t) => {
  messageOf = (number) =>
    `request ${number} ${"\u001b[31ma\u001b[32mb".repeat(5_000)}`;
  t.after(() => (messageOf = plainMessage));
  const viewer = await openViewer(500, () => range(0, 3));
  assert.deepEqual(viewer.shown(), [0, 1, 2]);
  for (const [index, node] of viewer.messages().entries()) {
    assert.equal(text(node), `request ${index} ${"ab".repeat(5_000)}`);
    const texts = node.queryAll(({ type }) => type === "Text");
    assert.ok(texts.length > 500, "coloured");
    assert.ok(texts.length <= MAX_STYLED_SPANS + 1, `${texts.length} texts`);
    // The coloured parts leave the height of the lines to the text they are in.
    const heights = [node, ...texts].map(
      ({ props }) => StyleSheet.flatten(props.style).lineHeight,
    );
    assert.deepEqual([...new Set(heights.slice(1))], [undefined]);
    assert.ok(heights[0] > 0);
  }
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
  viewer.press("logs.pause");
  await until(() => viewer.screen().includes("logs.follow"), "paused");
  viewer.send(...range(100, 250));
  await until(() => viewer.screen().includes("logs.follow (150)"), "count");
  await sleep(200);
  assert.deepEqual(viewer.shown(), before);
  assert.equal(rowsDrawn, 0);
  assert.ok(!viewer.screen().includes("logs.skipped"));
  viewer.press("logs.follow");
  await until(() => viewer.shown().includes(249), "the newest line");
  assert.ok(!viewer.shown().includes(149), "older than the newest 100");
  assert.ok(viewer.screen().includes("logs.skipped"));
  await until(() => spoken.length, "what a screen reader says of it");
  assert.deepEqual(spoken, ["logs.skipped"]);
  viewer.root.unmount();
});

const FOLLOWING = "logs.pause";
const PAUSED = "logs.follow";
/** The newest line is in view, whole, and the log follows. */
function assertFollows(viewer, newest) {
  assert.equal(logs.inView().at(-1), newest);
  assert.ok(viewer.screen().includes(FOLLOWING), "follows");
}

// Lines that wrap: 30 of them, the first draw, are more than the list keeps
// drawn around the top.
const tall = () => 120;
const uneven = (number) => (number % 3 === 0 ? 200 : 28);

for (const [name, height] of [
  ["that all wrap", tall],
  ["of any height", uneven],
])
  test(`lines ${name} open at the newest, which stays in view`, async (t) => {
    rowHeight = height;
    t.after(() => (rowHeight = () => 20));
    const viewer = await openViewer(120);
    assertFollows(viewer, 99);
    // Past the 120 lines it holds, where the oldest leave.
    for (const next of [100, 101, 110, 125, 160]) {
      viewer.send(...range(logs.inView().at(-1) + 1, next + 1));
      await until(() => viewer.shown().includes(next), "the new line");
      await viewer.settle();
      assertFollows(viewer, next);
    }
    viewer.root.unmount();
  });

// Once lines leave a full log, FlatList knows only the average height of the rows
// it does not draw.
const twoOrThreeLines = (number) => (number % 4 === 0 ? 76 : 56);
for (const [capacity, height] of [
  [120, uneven],
  [500, twoOrThreeLines],
])
  test(`bursts into a full log of ${capacity} lines come to rest at the newest`, async (t) => {
    rowHeight = height;
    t.after(() => (rowHeight = () => 20));
    const viewer = await openViewer(capacity);
    let next = 100;
    for (const burst of [30, capacity, 30, 1, 5, 60]) {
      viewer.send(...range(next, (next += burst)));
      await until(() => viewer.shown().includes(next - 1), "the new lines");
      await viewer.settle();
      assertFollows(viewer, next - 1);
      assert.equal(logs.offset, logs.end());
    }
    viewer.root.unmount();
  });

/** The row at the top of the view, and how far it lies from there. */
function atTop() {
  const { number, y } = logs.rows.find(
    ({ y: top, height }) => top + height > logs.offset,
  );
  return { number, from: y - logs.offset };
}
/** Where on the screen a row is now. */
const placeOf = (number) =>
  logs.rows.find((row) => row.number === number).y - logs.offset;
/** A slow scroll up, which draws rows on its way. They move no other row. */
async function scrollUp(distance) {
  logs.props.onScrollBeginDrag(logs.event());
  for (let moved = 0; moved < distance; moved += 50) {
    const { number, from } = atTop();
    logs.move(logs.offset - 50);
    await sleep(10);
    assert.ok(Math.abs(placeOf(number) - from - 50) < 1, `line ${number}`);
  }
  logs.props.onScrollEndDrag(logs.event());
}

const oneToTwentyRows = (number) =>
  16 + 20 * (1 + (((number * 7919) % 97) % 20));
const longStretches = (number) => (Math.floor(number / 40) % 2 ? 36 : 220);
for (const [name, height] of [
  ["two heights", uneven],
  ["1 to 20 rows of text", oneToTwentyRows],
  ["long stretches of one height", longStretches],
])
  test(`in a full log of ${name}, a reader who scrolls up keeps the place`, async (t) => {
    rowHeight = height;
    t.after(() => (rowHeight = () => 20));
    const viewer = await openViewer(500);
    let next = 640;
    // More than the list draws at once: the rest is drawn once for its height.
    const drawnOnce = async () => {
      await until(() => {
        const shown = viewer.shown();
        return (
          range(next - 500, next).every((n) => linesDrawn.has(`line-${n}`)) &&
          shown.length === logs.rows.length // None out of sight any more.
        );
      }, "every height");
      await viewer.settle();
      assert.ok(viewer.shown().length < 100, "and is not kept");
    };
    viewer.send(...range(100, next));
    await drawnOnce();
    // Out of sight, and in the list, which on a busy machine can be most lines.
    const most = Math.max(...linesDrawn.values());
    assert.ok(most <= 2, `a line was drawn ${most} times`);
    // One by one, so that every line has another index than when it was drawn.
    for (; next < 660; next += 1) {
      viewer.send(next);
      await until(() => viewer.shown().includes(next), "the new line");
    }
    await viewer.settle();
    assertFollows(viewer, 659);
    for (const scrolls of [1, 2]) {
      await scrollUp(1500);
      const { number, from } = atTop();
      viewer.send(...range(next, (next += 30)));
      await until(
        () => viewer.screen().includes(`${PAUSED} (${30 * scrolls})`),
        "count",
      );
      await viewer.settle();
      assert.ok(Math.abs(placeOf(number) - from) < 1, `line ${number}`);
    }

    // Turned, the phone wraps every line elsewhere.
    const turn = (turned) => {
      rowHeight = turned;
      logs.scheduleLayout();
    };
    const { number } = atTop();
    turn((line) => height(line + 1));
    await viewer.settle();
    turn(height);
    await viewer.settle();
    assert.ok(Math.abs(atTop().number - number) <= 5, "turned and back");
    viewer.press(PAUSED);
    await viewer.settle();
    // The rows in the list are laid out again. Every other line is drawn again.
    linesDrawn.clear();
    viewer.shown().forEach((number) => countLine(`line-${number}`));
    turn((line) => height(line + 1));
    await drawnOnce();
    assertFollows(viewer, next - 1);
    await scrollUp(1500);
    viewer.root.unmount();
  });

for (const delay of [5, 120])
  test(`rows put up ${delay} ms after their height is told still open at the newest`, async (t) => {
    rowHeight = uneven;
    mountDelay = delay;
    t.after(() => {
      rowHeight = () => 20;
      mountDelay = 0;
    });
    const viewer = await openViewer(500);
    await until(() => logs.inView().at(-1) === 99, "the newest line");
    viewer.send(...range(100, 130));
    await until(() => logs.inView().at(-1) === 129, "the new lines");
    await viewer.settle();
    assertFollows(viewer, 129);
    // Scrolled up, it is left where the reader put it.
    logs.drag(-400);
    await until(() => viewer.screen().includes(PAUSED), "paused");
    const { offset } = logs;
    await sleep(300);
    assert.equal(logs.offset, offset);
    viewer.root.unmount();
  });

test("a search, a type and a cleared search end at the newest match", async (t) => {
  rowHeight = uneven;
  t.after(() => (rowHeight = () => 20));
  const viewer = await openViewer(500, ({ text: words, types }) =>
    words ? range(0, 40) : types ? range(0, 70) : range(0, 100),
  );
  assertFollows(viewer, 99);
  await viewer.search("marker");
  assertFollows(viewer, 39);
  viewer.send(40);
  await until(() => viewer.shown().includes(40), "the new match");
  await viewer.settle();
  assertFollows(viewer, 40);
  await viewer.search("");
  assertFollows(viewer, 99);
  viewer.press("logs.type.build");
  await until(() => viewer.shown().includes(69), "the build lines");
  await viewer.settle();
  assertFollows(viewer, 69);

  // A pause outlives a search, which still opens at its newest match.
  viewer.press("logs.pause");
  await until(() => viewer.screen().includes(PAUSED), "paused");
  logs.drag(-400);
  await viewer.settle();
  await viewer.search("marker");
  assert.equal(logs.inView().at(-1), 39);
  assert.ok(viewer.screen().includes(PAUSED));
  // One that only a scroll up made does not.
  viewer.press("logs.follow");
  await viewer.settle();
  logs.drag(-400);
  await until(() => viewer.screen().includes(PAUSED), "paused");
  await viewer.search("other");
  assertFollows(viewer, 39);
  viewer.root.unmount();
});

for (const [name, up, down] of [
  ["drag", [-400], [600]],
  ["flick", [-15, -900], [30, 1200]],
])
  test(`a ${name} up keeps the reader's place, and one to the end follows`, async (t) => {
    rowHeight = tall;
    t.after(() => (rowHeight = () => 20));
    const viewer = await openViewer(100);
    logs.drag(...up);
    await until(() => viewer.screen().includes(PAUSED), "paused");
    await viewer.settle();
    const place = [logs.offset, ...logs.inView()];
    viewer.send(...range(100, 110));
    await until(() => viewer.screen().includes(`${PAUSED} (10)`), "count");
    await viewer.settle();
    assert.deepEqual([logs.offset, ...logs.inView()], place);
    // Closer, but not there.
    logs.drag(60);
    await viewer.settle();
    assert.ok(viewer.screen().includes(PAUSED));
    logs.drag(...down);
    await until(() => viewer.shown().includes(109), "the newest line");
    await viewer.settle();
    assertFollows(viewer, 109);

    logs.drag(...up);
    await until(() => viewer.screen().includes(PAUSED), "paused again");
    viewer.send(110);
    viewer.press("logs.follow");
    await until(() => viewer.shown().includes(110), "the newest line");
    await viewer.settle();
    assertFollows(viewer, 110);
    viewer.root.unmount();
  });

test("lines that arrive under a resting finger neither pause nor pull", async (t) => {
  rowHeight = tall;
  t.after(() => (rowHeight = () => 20));
  const viewer = await openViewer(500);
  const { offset } = logs;
  logs.props.onScrollBeginDrag(logs.event());
  logs.move(offset + 60); // Past the end, as it was then.
  viewer.send(100, 101, 102);
  await until(() => viewer.shown().includes(102), "the new lines");
  await viewer.settle();
  logs.move(offset - 5);
  logs.move(offset + 5);
  assert.equal(logs.offset, offset + 5);
  assert.ok(viewer.screen().includes(FOLLOWING));
  logs.props.onScrollEndDrag(logs.event());
  await viewer.settle();
  assertFollows(viewer, 102);
  viewer.root.unmount();
});

for (const os of ["ios", "android"]) {
  test(`on ${os} the newest line stays above the keyboard, and a paused reader's place stays`, async (t) => {
    Platform.OS = os;
    rowHeight = tall;
    t.after(() => {
      Platform.OS = "ios";
      rowHeight = () => 20;
    });
    const viewer = await openViewer(500);
    logs.openKeyboard();
    await viewer.settle();
    assertFollows(viewer, 99);
    viewer.send(100);
    await until(() => viewer.shown().includes(100), "the new line");
    await viewer.settle();
    assertFollows(viewer, 100);
    logs.closeKeyboard();
    await viewer.settle();
    assertFollows(viewer, 100);
    assert.equal(logs.offset, logs.end(), "and no empty room below it");

    logs.drag(-400);
    await until(() => viewer.screen().includes(PAUSED), "paused");
    const { offset } = logs;
    logs.openKeyboard();
    await viewer.settle();
    assert.equal(logs.offset, offset);
    // The type that is chosen already: the same lines, with more room.
    viewer.press("logs.type.all");
    await viewer.settle();
    assert.equal(logs.listHeight, LIST_HEIGHT, "the keyboard closed");
    assert.equal(logs.offset, offset);
    assert.ok(viewer.screen().includes(PAUSED));
    viewer.root.unmount();
    const heard = () => Object.values(keyboard).some(({ size }) => size > 0);
    await until(() => !heard(), "a closed list hears nothing");
  });

  test(`on ${os} a drag closes the keyboard, and pauses only when it goes up`, async (t) => {
    Platform.OS = os;
    rowHeight = tall;
    t.after(() => {
      Platform.OS = "ios";
      rowHeight = () => 20;
    });
    const viewer = await openViewer(500);
    assert.equal(logs.props.keyboardDismissMode, "on-drag");
    for (const [up, newest] of [
      [5, 102],
      [60, 105],
    ]) {
      logs.openKeyboard();
      await viewer.settle();
      logs.props.onScrollBeginDrag(logs.event());
      logs.closeKeyboard();
      logs.move(logs.end());
      viewer.send(newest - 2, newest - 1, newest);
      await until(() => viewer.shown().includes(newest), "the new lines");
      await viewer.settle();
      logs.move(logs.offset - up);
      logs.props.onScrollEndDrag(logs.event());
      await viewer.settle();
      if (up < 24) assertFollows(viewer, newest);
      else assert.ok(viewer.screen().includes(PAUSED));
    }
    viewer.root.unmount();
  });
}

test("a pre-deploy log with no lines says so, and not that it is live", async () => {
  const viewer = await openViewer(500, ({ types }) =>
    types ? [] : range(0, 100),
  );
  viewer.press("logs.type.predeploy");
  await until(() => viewer.screen().includes("logs.phase.polling"), "read");
  await viewer.settle();
  assert.ok(viewer.screen().includes("logs.empty"));
  assert.ok(!viewer.screen().includes("logs.phase.live"));
  assert.ok(!viewer.screen().includes("logs.unavailable"));
  viewer.root.unmount();
});

test("the text of an empty log is read from its start", async (t) => {
  rowHeight = () => 2 * LIST_HEIGHT;
  t.after(() => (rowHeight = () => 20));
  const viewer = await openViewer(500, () => []);
  assert.ok(viewer.screen().includes("logs.empty"));
  assert.equal(logs.offset, 0);
  viewer.send(1);
  await until(() => viewer.shown().includes(1), "the first line");
  await viewer.settle();
  assert.equal(logs.offset, logs.end());
  viewer.root.unmount();
});

test("a bounce at the end, or of a log too short to scroll, does not pause", async (t) => {
  rowHeight = tall;
  t.after(() => (rowHeight = () => 20));
  const viewer = await openViewer(500, ({ text: words }) =>
    range(0, words ? 4 : 100),
  );
  logs.drag(200);
  await viewer.settle();
  assertFollows(viewer, 99);
  await viewer.search("rare");
  viewer.session.subscribe(({ paused }) =>
    assert.ok(!paused, "not even briefly"),
  );
  logs.drag(-200);
  await viewer.settle();
  assertFollows(viewer, 3);
  viewer.root.unmount();
});

test("a scroll that no finger made neither pauses nor follows", async (t) => {
  rowHeight = tall;
  t.after(() => (rowHeight = () => 20));
  const viewer = await openViewer(500);
  // As when the phone is turned: the rows and the content get shorter.
  const turn = async (height) => {
    rowHeight = () => height;
    logs.scheduleLayout();
    await viewer.settle();
  };
  await turn(60);
  assertFollows(viewer, 99);
  await turn(120);
  assertFollows(viewer, 99);
  logs.drag(-400);
  await until(() => viewer.screen().includes(PAUSED), "paused");
  await turn(60);
  assert.equal(logs.offset, logs.end(), "moved to the new end");
  assert.ok(viewer.screen().includes(PAUSED));
  viewer.root.unmount();
});

// React Native keeps the old size of a text node it is not given anew, which
// only a phone shows. What the app adds: every text is a new node, and nothing
// else is.
test("another text size replaces the texts and keeps the screen", async (t) => {
  t.after(() => (fontScale = 1));
  const viewer = await openViewer(500);
  await viewer.search("half-typed");
  logs.drag(-400);
  await until(() => viewer.screen().includes(PAUSED), "paused");
  await viewer.settle();
  const list = logs;
  const input = viewer.input();
  const place = logs.inView();
  const texts = new Set(viewer.messages());
  fontScale = 2;
  viewer.render(themes.light);
  await viewer.settle();
  assert.equal(viewer.messages().length, texts.size);
  assert.ok(viewer.messages().every((node) => !texts.has(node)));
  assert.equal(viewer.input(), input);
  assert.equal(viewer.input().props.value, "half-typed");
  assert.equal(logs, list);
  assert.deepEqual(logs.inView(), place);
  assert.ok(viewer.screen().includes(PAUSED));
  viewer.root.unmount();
});
