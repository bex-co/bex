// Lets a plain Node test require the app's TypeScript, with native modules
// replaced by `adapters` (module name -> exports).
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const Module = require("node:module");
const babel = require("@babel/core");
const React = require("react");
const ts = require("typescript");
const sourceRoot = path.resolve(__dirname, "../src");

exports.loadAppWith = function loadAppWith(adapters) {
  const originalLoad = Module._load;
  Module._load = function (request, parent, isMain) {
    if (Object.hasOwn(adapters, request)) return adapters[request];
    if (request.startsWith("@/"))
      request = path.join(sourceRoot, request.slice(2));
    return originalLoad.call(this, request, parent, isMain);
  };
  for (const extension of [".ts", ".tsx"]) {
    require.extensions[extension] = (module, filename) => {
      const { outputText } = ts.transpileModule(
        fs.readFileSync(filename, "utf8"),
        {
          fileName: filename,
          compilerOptions: {
            module: ts.ModuleKind.CommonJS,
            jsx: ts.JsxEmit.ReactJSX,
            esModuleInterop: true,
            target: ts.ScriptTarget.ES2022,
          },
        },
      );
      module._compile(outputText, filename);
    };
  }
};

const TextAncestor = React.createContext(false);
/** React Native's `Text`, which tells the texts in it that they are its parts. */
exports.nativeText = {
  Text: (props) =>
    React.createElement(
      TextAncestor,
      { value: true },
      React.createElement("Text", props),
    ),
  unstable_TextAncestorContext: TextAncestor,
};

let addedWeight = 0;
const boldTextListeners = new Set();
/**
 * Android's bold text, as modules/bex-launcher tells it. `turn` is the phone's,
 * and `redrawn` the fields that were drawn again for it.
 */
const boldText = {
  redrawn: [],
  redraw: async (view) => void boldText.redrawn.push(view),
  addedWeight: () => addedWeight,
  addListener: (event, listener) => {
    assert.equal(event, "onChange");
    boldTextListeners.add(listener);
    return { remove: () => boldTextListeners.delete(listener) };
  },
  turn: (weight) => {
    addedWeight = weight;
    for (const listener of boldTextListeners) listener();
  },
};
exports.boldText = boldText;
/** `expo`, for an app that asks it for nothing but that. */
exports.expoWithBoldText = {
  requireNativeModule: (name) => {
    assert.equal(name, "BexBoldText");
    return boldText;
  },
};

/**
 * React Native's `TextInput`, as far as the keyboard goes: `onFocus` is the tap
 * that opens it, and `world.focusedField` the field that has it. A field that is
 * not editable takes none, and `blur` does nothing to a field without it.
 */
exports.nativeTextInput = (world) =>
  Object.assign(
    ({ ref, ...props }) => {
      const [field] = React.useState(() => ({
        blur: () => {
          if (world.focusedField === field) world.focusedField = null;
        },
      }));
      React.useImperativeHandle(ref, () => field);
      const onFocus = () => {
        if (props.editable !== false) world.focusedField = field;
      };
      return React.createElement("TextInput", { ...props, onFocus });
    },
    { State: { currentlyFocusedInput: () => world.focusedField } },
  );

/** Expo Router's `useFocusEffect`, over the test's own `useIsFocused`. */
exports.focusEffect = (useIsFocused) => (effect) => {
  const focused = useIsFocused();
  React.useEffect(() => (focused ? effect() : undefined), [effect, focused]);
};

/** Lets a test require the React Native files that match, from their source. */
exports.compileReactNative = function compileReactNative(files) {
  const loadJs = require.extensions[".js"];
  require.extensions[".js"] = (module, filename) => {
    if (!files.test(filename)) return loadJs(module, filename);
    const { code } = babel.transformFileSync(filename, {
      babelrc: false,
      configFile: false,
      caller: { name: "metro", platform: "ios" },
      presets: ["babel-preset-expo"],
      cwd: path.resolve(__dirname, ".."),
    });
    module._compile(code, filename);
  };
};
