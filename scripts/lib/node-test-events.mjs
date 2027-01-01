// A node:test reporter that prints the events `go test -json` prints, so that
// scripts/test-under-load.py counts Node's tests as it counts Go's: each
// top-level test of a file, with what it or its subtests failed on. When the
// file's process dies or never ends, the test that was running fails. Between
// tests no event says so, only Node's exit status.
import path from "node:path";
import { inspect } from "node:util";

export default async function* goTestEvents(source) {
  let running = ""; // the top-level test that has started and not ended
  for await (const { type, data } of source) {
    const { details, file, name, nesting } = data;
    // To Node the file is a test too, around its own.
    const isFile = name !== undefined && path.resolve(name) === file;
    const Test = isFile || nesting > 0 ? running : name;
    const event = (Action, fields) =>
      `${JSON.stringify({ Action, Package: path.relative("", file ?? ""), Test, ...fields })}\n`;

    if (type === "test:stdout" || type === "test:stderr")
      yield event("output", { Output: data.message });
    if (type === "test:fail") {
      const { cause, exitCode, signal } = details.error;
      const end = exitCode || signal;
      yield event("output", {
        Output: `not ok: ${name}${end ? ` ended with ${end}` : ""}\n${inspect(cause ?? details.error)}\n`,
      });
    }
    if (!Test || nesting > 0 || (isFile && type !== "test:fail")) continue;
    if (type === "test:dequeue") {
      running = name;
      yield event("run");
    }
    if (type === "test:pass" || type === "test:fail") {
      running = "";
      const passed = data.skip === undefined ? "pass" : "skip";
      yield event(type === "test:fail" ? "fail" : passed, {
        Elapsed: details.duration_ms / 1000,
      });
    }
  }
}
