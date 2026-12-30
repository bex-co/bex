// The app's language and its clock, with expo-localization's own hook over a
// phone whose settings each test makes.
const assert = require("node:assert/strict");
const React = require("react");
const {
  createRoot,
  loadApp,
  onReset,
  resetToLoaded,
  test,
} = require("./harness");
const { compileReactNative } = require("./load-app");
const h = React.createElement;

const listeners = new Set();
const stateListeners = new Set();
const storage = new Map();
let phoneLanguages;
let phoneClock;
loadApp({
  "react-native": {
    AppState: {
      addEventListener: (_, listener) => {
        stateListeners.add(listener);
        return { remove: () => stateListeners.delete(listener) };
      },
    },
  },
  "./ExpoLocalization": {
    __esModule: true,
    default: {
      getLocales: () =>
        phoneLanguages.map((languageCode) => ({ languageCode })),
      getCalendars: () => [{ ...phoneClock }],
    },
    addLocaleListener: (listener) => {
      listeners.add(listener);
      return listener;
    },
    removeSubscription: (listener) => listeners.delete(listener),
  },
  "@react-native-async-storage/async-storage": {
    getItem: async (key) => storage.get(key) ?? null,
    setItem: async (key, value) => void storage.set(key, value),
  },
});
compileReactNative(/expo-localization\/build\//);
resetToLoaded(listeners, stateListeners, storage);
onReset(() => {
  phoneLanguages = ["en"];
  phoneClock = { timeZone: "America/Los_Angeles", uses24hourClock: false };
});

const {
  LanguageProvider,
} = require("../src/common/providers/language-provider");
const { useTranslations } = require("../src/common/hooks/use-translations");

/** Android sends one event for every change of its settings, a turn included. */
const phoneChanges = (languages = phoneLanguages) =>
  React.act(async () => {
    phoneLanguages = languages;
    for (const listener of listeners) listener();
  });

/** To Settings and back: Android tells the app no more than that. */
const phoneReturns = (clock) =>
  React.act(async () => {
    for (const listener of stateListeners) listener("background");
    Object.assign(phoneClock, clock);
    for (const listener of stateListeners) listener("active");
  });

async function open() {
  const page = { mounts: 0, draws: 0 };
  function Page() {
    const { t, setLanguage, formatTime, formatLogTime } = useTranslations();
    React.useEffect(() => void (page.mounts += 1), []);
    page.draws += 1;
    page.time = formatTime("2026-12-31T02:06:12.345Z").replace(/\s/g, " ");
    page.logTime = formatLogTime("2026-12-31T02:06:12.345Z");
    page.choose = (language) => React.act(async () => setLanguage(language));
    return h("Text", null, t("navigation.sessions"));
  }
  const root = createRoot();
  await React.act(async () => root.render(h(LanguageProvider, null, h(Page))));
  page.text = () => root.container.children[0].children[0];
  page.close = () => React.act(async () => root.unmount());
  return page;
}

test("an open page follows the phone's language", async () => {
  const page = await open();
  assert.equal(page.text(), "Sessions");
  await phoneChanges(["es"]);
  assert.equal(page.text(), "Sesiones");
  await phoneChanges(["it", "de"]);
  assert.equal(page.text(), "Sitzungen", "the first that the app speaks");
  await phoneChanges(["it"]);
  assert.equal(page.text(), "Sessions", "none that the app speaks");
  assert.equal(page.mounts, 1);
  await page.close();
  assert.equal(listeners.size, 0);
  assert.equal(stateListeners.size, 0);
});

test("an open page has the phone's new time zone and clock as soon as the app is in front again", async () => {
  const page = await open();
  assert.equal(page.time, "Dec 30, 2026, 6:06 PM");
  assert.equal(page.logTime, "18:06:12.345");
  await phoneReturns({ timeZone: "Europe/Berlin" });
  assert.equal(page.time, "Dec 31, 2026, 3:06 AM");
  assert.equal(page.logTime, "03:06:12.345");
  await phoneReturns({ uses24hourClock: true });
  assert.equal(page.time, "Dec 31, 2026, 03:06");
  await phoneReturns({ timeZone: "Asia/Tokyo", uses24hourClock: false });
  assert.equal(page.time, "Dec 31, 2026, 11:06 AM");
  await page.choose("de");
  await phoneReturns({ uses24hourClock: true });
  assert.equal(page.time, "31.12.2026, 11:06");
  assert.equal(page.mounts, 1);
});

test("a language chosen in Settings stays when the phone's changes", async () => {
  const page = await open();
  await page.choose("ko");
  await phoneChanges(["es"]);
  assert.equal(page.text(), "세션");
  await page.close();

  const next = await open();
  assert.equal(next.text(), "세션", "after a new start");
  await phoneChanges(["de"]);
  assert.equal(next.text(), "세션");
});

test("a change that leaves the language and the clock as they are draws no page again", async () => {
  const page = await open();
  const { draws } = page;
  await phoneChanges();
  await phoneReturns();
  assert.equal(page.draws, draws);
});
