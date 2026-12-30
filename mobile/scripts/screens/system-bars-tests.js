// The app beside the system's bars: the tab bar on Android, what stands behind
// Android's buttons, the color of those buttons, and the controls of an iPad's
// window.
const {
  UPRIGHT,
  accessData,
  adapters,
  appState,
  capabilityData,
  drawn,
  fixture,
  h,
  label,
  openApp,
  openDrawerLayout,
  press,
  styleOf,
  translate,
  turn,
  workspaceData,
  world,
} = require("./harness");
const { createRoot, test } = require("../harness");
const assert = require("node:assert/strict");
const React = require("react");

// Expo Router's own puts `tabBarStyle` on the bar, the background in it, and
// `tabBarItemStyle` on each tab.
adapters["expo-router"].Tabs = Object.assign(
  ({ screenOptions }) =>
    h(
      "TabBar",
      {
        style: screenOptions.tabBarStyle,
        itemStyle: screenOptions.tabBarItemStyle,
      },
      screenOptions.tabBarBackground(),
    ),
  { Screen: () => null, Protected: () => null },
);
adapters["expo-router/unstable-native-tabs"] = {};
adapters["@/components/haptic-tab"] = { HapticTab: "HapticTab" };
adapters["@/components/tab-bar-icon"] = { TabBarIcon: "TabBarIcon" };
adapters["expo-status-bar"] = { StatusBar: "StatusBar" };
adapters["react-native"].StyleSheet.absoluteFill = {
  position: "absolute",
  top: 0,
  right: 0,
  bottom: 0,
  left: 0,
};
const {
  gutter,
  ThemeProvider,
  themes,
  withAlpha,
} = require("../../src/common/theme");
const { default: TabLayout } = require("../../app/(app)/(tabs)/_layout");

const SIDEWAYS = { ...UPRIGHT, width: 844, height: 390 };
/** An Android phone with a notch of 52, and each way it can be held. */
const PHONES = {
  "upright, gestures": { ...UPRIGHT, bottom: 24 },
  "upright, buttons": { ...UPRIGHT, bottom: 48 },
  "notch left, gestures": { ...SIDEWAYS, left: 52, bottom: 24 },
  "notch right, gestures": { ...SIDEWAYS, right: 52, bottom: 24 },
  "notch left, buttons right": { ...SIDEWAYS, left: 52, right: 48 },
  "buttons left, notch right": { ...SIDEWAYS, left: 48, right: 52 },
};

test("on Android the tab bar keeps clear of the notch and of the system's buttons, and stays as it is upright", async () => {
  adapters["react-native"].Platform = { OS: "android" };
  for (const [scheme, theme] of Object.entries(themes)) {
    const app = await fixture(
      () => h(ThemeProvider, { theme }, h(TabLayout)),
      true,
    );
    for (const [name, phone] of Object.entries(PHONES)) {
      await turn(phone);
      const about = `${scheme}, ${name}`;
      const [bar] = app.root.container.queryAll(
        (node) => node.type === "TabBar",
      );
      const { paddingLeft, paddingRight, height } = styleOf(bar);
      const views = bar.children.map(styleOf);
      const pill = views.at(-1);
      // The tabs and the shape behind them, 12 points inside the safe area.
      const sides = [phone.left + 12, phone.right + 12];
      assert.deepEqual([paddingLeft, paddingRight], sides, about);
      assert.deepEqual([pill.left, pill.right], sides, about);
      // Further out than the page, the first tab would be read before it.
      assert.equal(bar.props.itemStyle.marginHorizontal + 12, gutter, about);
      assert.deepEqual(
        [height, pill.bottom],
        [80 + phone.bottom, 6 + phone.bottom],
        about,
      );
      // Below it the page scrolls under the buttons, in its own color.
      const strips = views.slice(0, -1).map((strip) => ({
        place: [strip.left, strip.right, strip.bottom, strip.height],
        color: strip.backgroundColor,
      }));
      const strip = {
        place: [0, 0, 0, 48],
        color: withAlpha(theme.colorTheme.background, 0.9),
      };
      assert.deepEqual(strips, phone.bottom === 48 ? [strip] : [], about);
    }
    await app.close();
    await turn(UPRIGHT);
  }
});
test("on Android a page is laid out clear of the bars and the notch from the start", async (t) => {
  t.after(() => turn(UPRIGHT));
  const { SafeAreaView } = require("../../src/components/safe-area-view");
  const native = adapters["react-native"];
  const upright = { ...UPRIGHT, top: 50, bottom: 24 };
  const edges = ["top", "right", "bottom", "left"];
  const pages = () => [
    h(SafeAreaView, { key: "all" }),
    h(SafeAreaView, { key: "tab", edges: ["top", "left", "right"] }),
    h(SafeAreaView, { key: "dialog", style: { flex: 1, padding: 16 } }),
    h(SafeAreaView, {
      key: "sides",
      edges: ["bottom"],
      style: [{ paddingHorizontal: 8 }, { paddingBottom: 4 }],
    }),
  ];
  native.Platform = { OS: "android" };
  await turn(upright);
  // Its own view is told of the bars once it is on the screen, and then moves.
  const f = await fixture(pages);
  const paddings = () =>
    f.root.container.children.map((page) => {
      const style = styleOf(page);
      return [
        page.type,
        ...edges.map(
          (edge) => style[`padding${edge[0].toUpperCase()}${edge.slice(1)}`],
        ),
      ];
    });
  assert.deepEqual(paddings(), [
    ["View", 50, 0, 24, 0],
    ["View", 50, 0, 0, 0],
    ["View", 66, 16, 40, 16],
    ["View", 0, 8, 28, 8],
  ]);
  await turn({ ...SIDEWAYS, top: 24, left: 52, right: 48 });
  assert.deepEqual(paddings(), [
    ["View", 24, 48, 0, 52],
    ["View", 24, 48, 0, 52],
    ["View", 40, 64, 16, 68],
    ["View", 0, 8, 4, 8],
  ]);
  // An iPhone measures and lays out in one step, also where a page is moved.
  native.Platform = { OS: "ios" };
  await f.update(pages);
  assert.deepEqual(
    f.root.container.children.map(({ type }) => type),
    Array(4).fill("SafeAreaView"),
  );
  await f.close();
});
test("Android leaves the strip behind its buttons to the app", () => {
  const { plugins } = require("../../app.json").expo;
  const [, options] = plugins.find(([name]) => name === "expo-navigation-bar");
  assert.equal(options.enforceContrast, false);
});
test("the system's icons and buttons follow the app's color scheme, not the phone's", async () => {
  const {
    ThemeProvider: AppTheme,
    useThemeMode,
  } = require("../../src/common/providers/theme-provider");
  let phoneTurns;
  adapters["react-native"].Appearance = {
    getColorScheme: () => "light",
    addChangeListener: (listener) => {
      phoneTurns = (colorScheme) => listener({ colorScheme });
      return { remove: () => undefined };
    },
  };
  let choose;
  const Page = () => {
    choose = useThemeMode().setMode;
    return null;
  };
  const root = createRoot();
  const bars = () =>
    ["StatusBar", "NavigationBar"].map(
      (type) =>
        root.container.queryAll((node) => node.type === type)[0].props.style,
    );
  await React.act(async () => root.render(h(AppTheme, null, h(Page))));
  assert.deepEqual(bars(), ["dark", "dark"]);
  await React.act(async () => phoneTurns("dark"));
  assert.deepEqual(bars(), ["light", "light"]);
  await React.act(async () => choose("light"));
  assert.deepEqual(bars(), ["dark", "dark"]);
  await React.act(async () => phoneTurns("light"));
  await React.act(async () => choose("dark"));
  assert.deepEqual(bars(), ["light", "light"]);
});
test("over the dark page behind a confirmation Android's buttons are light", async (t) => {
  const app = await openApp(t);
  const buttons = () =>
    app.f.root.container
      .queryAll((node) => node.type === "NavigationBar")
      .map(({ props }) => props.style);
  try {
    await app.push("service");
    await app.run(1);
    assert.deepEqual(buttons(), []);
    await press(app.f, label("restartService"));
    assert.deepEqual(buttons(), ["light"]);
    await press(app.f, translate("common.cancel"));
    assert.deepEqual(buttons(), []);
  } finally {
    await app.close();
  }
});
// --- The controls of an iPad's window (w42-routine/092) ---
const IPAD = { width: 744, height: 1133 };
/** As iPadOS 26.5 reports it: the controls end 66 points from the left, and 53 from the top. */
const WINDOW = {
  ...UPRIGHT,
  width: 375,
  height: 646,
  screen: IPAD,
  top: 10,
  corner: { left: 66, top: 53 },
};
/** Where no controls lie over a page, each with what the system reports there. */
const WITHOUT_CONTROLS = {
  "an iPad's full screen": {
    ...UPRIGHT,
    ...IPAD,
    top: 32,
    corner: { left: 9.5, top: 32 },
  },
  // After a start in a window, the first change to full screen leaves these.
  "full screen with the numbers of the window": { ...WINDOW, ...IPAD },
  "below the tab bar of a wide window": {
    ...WINDOW,
    width: 700,
    top: 96,
    corner: { left: 66, top: 96 },
  },
  "beside another app before iPadOS 26": {
    ...UPRIGHT,
    ...IPAD,
    width: 372,
    screen: IPAD,
    top: 24,
  },
  "an iPhone with rounded corners": {
    ...UPRIGHT,
    top: 62,
    corner: { left: 18, top: 62 },
  },
};
/** How far from the window's left edge a node starts, as the first of its rows. */
const startOf = (node) => {
  let start = styleOf(node).marginLeft ?? 0;
  for (let at = node.parent; at?.props; at = at.parent) {
    const { marginLeft, paddingLeft, paddingHorizontal } = styleOf(at);
    start += (marginLeft ?? 0) + (paddingLeft ?? paddingHorizontal ?? 0);
  }
  return start;
};
const first = (f, matches) => {
  const [node] = f.root.container.queryAll(matches);
  assert.ok(node);
  return node;
};
const named = (key) => (node) =>
  node.props.accessibilityLabel === translate(key);
/** Checks `read()` in the window, and in each place without controls after it. */
async function besideControls(read, inWindow, elsewhere) {
  try {
    await turn(WINDOW);
    assert.deepEqual(read(), inWindow, "in a window");
    for (const [place, phone] of Object.entries(WITHOUT_CONTROLS)) {
      await turn(phone);
      assert.deepEqual(read(), elsewhere, place);
    }
  } finally {
    await turn(UPRIGHT);
  }
}

test("in an iPad's window the menu button, Back, the menu's logo and X stand beside the window's controls", async () => {
  const { DetailHeader } = require("../../src/components/detail-header");
  const { TopBar } = require("../../src/components/top-bar");
  const pages = await fixture(() => [
    h(TopBar, { key: "tab" }),
    h(DetailHeader, { key: "page", title: "web", subtitle: "Service" }),
  ]);
  const headers = () => [
    startOf(first(pages, (node) => node.type === "AppDrawerButton")),
    startOf(first(pages, named("common.back"))),
  ];
  try {
    await besideControls(headers, [66, 66], [16, 16]);
  } finally {
    await pages.close();
  }
  const app = await openDrawerLayout();
  try {
    await app.openSettings();
    const menu = () => [
      startOf(first(app, (node) => node.type === "Image")),
      startOf(first(app, named("settings.close"))),
    ];
    await besideControls(menu, [66, 66], [16, 16]);
  } finally {
    await app.close();
  }
});
test("a title beside the controls of an iPad's window has the room that is left", async (t) => {
  t.after(async () => {
    world.fontScale = 1;
    await turn(UPRIGHT);
  });
  const { ScreenToolbar } = require("../../src/components/screen-toolbar");
  const { TopBar } = require("../../src/components/top-bar");
  const NAME = "Zahlungsabwicklung";
  const TITLE = "Benachrichtigungen";
  const { workspaces } = workspaceData();
  const f = await fixture(() => [
    h(TopBar, { key: "tab" }),
    h(ScreenToolbar, { key: "page", title: TITLE }),
  ]);
  const sizes = () =>
    [NAME, TITLE].map((text) => drawn(f.root.container, text).size);
  try {
    await f.reply("MobileWorkspaces", {
      workspaces: workspaces.map((workspace) => ({ ...workspace, name: NAME })),
    });
    world.fontScale = 3.571;
    // Of 375 points the controls take 50 beside the gutter.
    await turn({ ...UPRIGHT, width: 325 });
    const narrow = sizes();
    await turn({ ...UPRIGHT, width: 375 });
    const wide = sizes();
    await turn(WINDOW);
    assert.deepEqual(sizes(), narrow);
    for (const [index, size] of narrow.entries()) assert.ok(size < wide[index]);
    // And no more: a longer title would push what is at the right out.
    const title = first(f, (node) => node.children.join("") === TITLE);
    assert.equal(styleOf(title.parent).maxWidth, 325 - 2 * (16 + 44 + 8));
  } finally {
    await f.close();
  }
});
test("a sheet in an iPad's window ends below the window's controls, and its header is the usual one", async (t) => {
  const native = adapters["react-native"];
  const { Animated } = native;
  t.after(() => Object.assign(native, { Animated }));
  native.Animated = {
    Value: class {
      setValue = () => undefined;
      stopAnimation = () => undefined;
    },
    View: "View",
    timing: () => undefined,
    parallel: () => ({ start: () => undefined }),
  };
  const { Picker } = require("../../src/components/picker");
  const {
    SearchableListModal,
  } = require("../../src/components/searchable-list");
  const nothing = () => undefined;
  const sheet = { visible: true, title: "Sheet", items: [], onSelect: nothing };
  const f = await fixture(() => [
    h(Picker, { ...sheet, key: "wheel", onCancel: nothing }),
    h(SearchableListModal, {
      ...sheet,
      key: "list",
      cancelLabel: translate("common.close"),
      onCancel: nothing,
    }),
  ]);
  const sheets = () => {
    const [behind, close] = f.root.container.queryAll(named("common.close"));
    return [
      startOf(first(f, ({ props }) => props.testID === "picker-cancel")),
      startOf(close),
      styleOf(behind).minHeight,
    ];
  };
  try {
    await besideControls(sheets, [16, 16, 53], [16, 16, undefined]);
  } finally {
    await f.close();
  }
});
test("a full-screen message and the workspace chooser start below the controls of an iPad's window", async () => {
  const { MessageScreen } = require("../../src/components/message-screen");
  const {
    ChooseWorkspaceScreen,
  } = require("../../src/features/workspaces/choose-workspace-screen");
  const f = await fixture();
  try {
    await f.reply("MobileWorkspaces", workspaceData(["tea-a", "tea-b"]));
    await f.reply("MobileViewerCapabilities", capabilityData());
    await appState("background");
    await appState("active");
    await f.reply("MobileWorkspaceAccess", accessData(undefined, ["tea-b"]));
    await f.update(() => [
      h(MessageScreen, { key: "message" }, "Message"),
      h(ChooseWorkspaceScreen, { key: "chooser", onSignOut: () => undefined }),
    ]);
    const tops = () => {
      const message = first(f, (node) => node.type === "ScrollView");
      const title = first(
        f,
        (node) => node.children.join("") === translate("workspace.choose"),
      );
      return [
        styleOf({ props: { style: message.props.contentContainerStyle } })
          .paddingVertical,
        styleOf(title.parent).paddingTop,
      ];
    };
    // The safe area above them ends 43 points before the controls do.
    await besideControls(tops, [43, 43], [0, 24]);
  } finally {
    await f.close();
  }
});
