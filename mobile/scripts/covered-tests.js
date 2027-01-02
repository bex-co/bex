// A covered page on Android, where it lies in the view of modules/bex-covered.
// Where the Tab key then goes is tested on an emulator: e2e/android/run.js.
const assert = require("node:assert/strict");
const { readFileSync } = require("node:fs");
const path = require("node:path");
const React = require("react");
const { createRoot, loadApp, test } = require("./harness");
const h = React.createElement;

const MODULE = path.join(__dirname, "../modules/bex-covered");

loadApp({
  "react-native": {
    Platform: { OS: "android" },
    StyleSheet: { create: (styles) => styles },
    View: "View",
  },
  expo: { requireNativeView: (name) => name },
});
const { Covered } = require("../src/components/covered");

test("on Android the page is in the view that keeps the keys out, and the cover is not", async () => {
  let mounts = 0;
  function Page() {
    React.useEffect(() => void (mounts += 1), []);
    return h("Page");
  }
  const root = createRoot();
  const all = (type) => root.container.queryAll((node) => node.type === type);
  /** What `by` makes of the view around the page. */
  const show = async (by) => {
    await React.act(async () => root.render(h(Covered, { by }, h(Page))));
    const [view, ...others] = all("BexCovered");
    assert.deepEqual(others, []);
    assert.equal(all("Page")[0].parent, view);
    return view;
  };

  assert.equal((await show(null)).props.covered, false);
  const view = await show(h("Notice"));
  assert.equal(view.props.covered, true);
  assert.equal(all("Notice").length, 1);
  assert.equal(view.queryAll((node) => node.type === "Notice").length, 0);
  assert.equal((await show(null)).props.covered, false);
  assert.equal(mounts, 1, "the page kept its state");
});

test("the names in the app are the ones in Kotlin", () => {
  const { android } = require(path.join(MODULE, "expo-module.config.json"));
  const [className] = android.modules;
  const file = `${className.replaceAll(".", "/")}.kt`;
  const source = readFileSync(
    path.join(MODULE, "android/src/main/java", file),
    "utf8",
  );
  const name = className.split(".").at(-1);
  assert.match(source, new RegExp(`^class ${name} : Module\\(\\)`, "m"));
  assert.match(source, /Name\("BexCovered"\)/);
  assert.match(source, /Prop\("covered"\)/);
});
