// A covered page and a text field on Android, with modules/bex-covered. Where the
// keys then go is tested on an emulator: e2e/android/run.js.
const assert = require("node:assert/strict");
const { readFileSync } = require("node:fs");
const path = require("node:path");
const React = require("react");
const { createRoot, loadApp, test } = require("./harness");
const { nativeTextInput } = require("./load-app");
const h = React.createElement;

const MODULE = path.join(__dirname, "../modules/bex-covered");

const Platform = { OS: "android" };
const world = { focusedField: null, touched: true };
loadApp({
  "react-native": {
    Platform,
    StyleSheet: { create: (styles) => styles, flatten: (style) => style },
    View: "View",
    TextInput: nativeTextInput(world),
    findNodeHandle: (field) => (field ? 7 : null),
    useWindowDimensions: () => ({ fontScale: 1, scale: 1 }),
  },
  "@/components/text": { useBoldText: () => undefined },
  expo: {
    requireNativeView: (name) => name,
    requireNativeModule: (name) => {
      assert.equal(name, "BexCovered");
      return {
        isInTouchMode: async (view) => {
          assert.equal(view, 7);
          return world.touched;
        },
      };
    },
  },
});
const { Covered } = require("../src/components/covered");
const { TextInput } = require("../src/components/text-input");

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

test("on Android only Enter on a hardware keyboard leaves the focus in a field of one line", async (t) => {
  t.after(() => (Platform.OS = "android"));
  const root = createRoot();
  /** Whether the field has the focus after the key, in React Native's way. */
  const staysAfter = async (touched, props) => {
    world.touched = touched;
    await React.act(async () => root.render(h(TextInput, props)));
    const [field] = root.container.queryAll(({ type }) => type === "TextInput");
    field.props.onFocus();
    assert.ok(world.focusedField);
    const { multiline, submitBehavior, onSubmitEditing } = field.props;
    const behavior =
      submitBehavior ?? (multiline ? "newline" : "blurAndSubmit");
    if (behavior === "blurAndSubmit") world.focusedField = null;
    if (behavior !== "newline")
      await React.act(async () => onSubmitEditing?.({}));
    return world.focusedField !== null;
  };

  assert.equal(await staysAfter(false), true, "Enter");
  assert.equal(await staysAfter(true), false, "Done on the screen");
  assert.equal(await staysAfter(true, { multiline: true }), true, "a new line");
  Platform.OS = "ios";
  assert.equal(await staysAfter(false), false, "as iOS has it");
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
  assert.match(source, /AsyncFunction\("isInTouchMode"\)/);
});
