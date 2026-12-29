// The second reporter of `yarn test:unit`: it fails the run when the report of
// a file has no end. Node passes a file whose process ended with 0, whatever it
// had reported by then, so tests that were lost looked like tests that passed.
const path = require("node:path");

module.exports = async function* wholeReport(events) {
  const open = new Map();
  for await (const { type, data } of events) {
    // The runner announces each file as a test named by its path. The last
    // thing the file's own process reports is its summary.
    if (type === "test:enqueue" && path.resolve(data.name) === data.file)
      open.set(data.file, data.name);
    if (type === "test:summary") open.delete(data.file);
  }
  for (const name of open.values()) {
    process.exitCode = 1;
    yield `✖ ${name}: its process ended before its report did, so tests of it may be missing above\n`;
  }
};
