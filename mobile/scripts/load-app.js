// Lets a plain Node test require the app's TypeScript, with native modules
// replaced by `adapters` (module name -> exports).
const fs = require("node:fs");
const path = require("node:path");
const Module = require("node:module");
const babel = require("@babel/core");
const React = require("react");
const ts = require("typescript");
const sourceRoot = path.resolve(__dirname, "../src");
const dashboardRoot = path.resolve(__dirname, "../../dashboard/src");

exports.loadAppWith = function loadAppWith(adapters) {
  const originalLoad = Module._load;
  Module._load = function (request, parent, isMain) {
    if (Object.hasOwn(adapters, request)) return adapters[request];
    if (request.startsWith("@/")) {
      // `@/` is the source root of the app the importing file belongs to.
      const inDashboard = parent?.filename?.startsWith(
        dashboardRoot + path.sep,
      );
      const root = inDashboard ? dashboardRoot : sourceRoot;
      request = path.join(root, request.slice(2));
    }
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
