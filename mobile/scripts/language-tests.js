// The app's language, with expo-localization's own hook over a phone whose
// languages each test sets.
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
const storage = new Map();
let phoneLanguages;
loadApp({
  "./ExpoLocalization": {
    __esModule: true,
    default: {
      getLocales: () =>
        phoneLanguages.map((languageCode) => ({ languageCode })),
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
resetToLoaded(listeners, storage);
onReset(() => (phoneLanguages = ["en"]));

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

async function open() {
  const page = { mounts: 0, draws: 0 };
  function Page() {
    const { t, setLanguage } = useTranslations();
    React.useEffect(() => void (page.mounts += 1), []);
    page.draws += 1;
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

test("a change that leaves the language as it is draws no page again", async () => {
  const page = await open();
  const { draws } = page;
  await phoneChanges();
  assert.equal(page.draws, draws);
});
