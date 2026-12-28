// The app beside the system's bars: the tab bar on Android, what stands behind
// Android's buttons, and the color of those buttons.
const {
  UPRIGHT,
  adapters,
  fixture,
  h,
  label,
  openApp,
  press,
  styleOf,
  translate,
  turn,
} = require("./harness");
const { createRoot, test } = require("../harness");
const assert = require("node:assert/strict");
const React = require("react");

// Expo Router's own puts `tabBarStyle` on the bar and the background in it.
adapters["expo-router"].Tabs = Object.assign(
  ({ screenOptions }) =>
    h(
      "TabBar",
      { style: screenOptions.tabBarStyle },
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
const { ThemeProvider, themes, withAlpha } = require("../../src/common/theme");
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
