// Lets a plain Node test require the app's TypeScript, with native modules
// replaced by `adapters` (module name -> exports).
const fs = require("node:fs");
const path = require("node:path");
const Module = require("node:module");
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
