import { describe, expect, it } from "vitest";
import { logLineMatcher, type LogLineSearch } from "../log-line-match";
import type { LogLine } from "../../types";

function line(patch: Partial<LogLine>): LogLine {
  return {
    key: "k",
    timestamp: "2026-12-10T00:00:00Z",
    instance: "",
    message: "",
    spans: null,
    resource: "",
    type: "app",
    level: "",
    method: "",
    statusCode: "",
    host: "",
    path: "",
    ...patch,
  };
}

const NONE: LogLineSearch = { text: "", level: "", instance: "" };

function finds(search: Partial<LogLineSearch>, patch: Partial<LogLine>) {
  const matches = logLineMatcher({ ...NONE, ...search });
  if (!matches) throw new Error("the search set nothing");
  return matches(line(patch));
}

// w4/825: the deploy page filters its lines in the browser with the rules
// bex-api's read applies (internal/logs/filterpattern.go, storedLevels).
describe("logLineMatcher", () => {
  it("is null when the search sets nothing", () => {
    expect(logLineMatcher(NONE)).toBeNull();
  });

  it.each([
    // A literal is found anywhere, case folded.
    ["Ready", "server ready in 2s", true],
    ["a*b", "a*b", true],
    // `*` matches any run of characters, within the line.
    ["listening*10000", "Listening on port 10000", true],
    ["listening*10000", "Listening on port 8080", false],
    // `/…/` is a regular expression on the text as shown, unanchored.
    ["/port \\d{4}$/", "Listening on port 8080", true],
    ["/^port/", "Listening on port 8080", false],
    ["/LISTENING/", "Listening", false],
    // RE2's flag group becomes the expression's flags.
    ["/(?i)LISTENING/", "Listening", true],
    // One that does not compile matches nothing, as the server refuses it.
    ["/(/", "(", false],
    // Too short to be an expression: a literal.
    ["//", "a // comment", true],
  ])("text %s in %j: %s", (text, message, want) => {
    expect(finds({ text }, { message })).toBe(want);
  });

  it("matches the text a line shows, not its color escapes", () => {
    const message = "\u001b[32m==>\u001b[0m Build \u001b[1msuccessful\u001b[0m";
    expect(finds({ text: "==> build successful" }, { message })).toBe(true);
    expect(finds({ text: "/^==> Build/" }, { message })).toBe(true);
  });

  it.each([
    ["error", "error", true],
    ["error", "info", false],
    ["error", "", false],
    // A literal is the whole label, as a label matcher is anchored.
    ["err", "error", false],
    // `warning` takes the `warn` stored before w8/031, and the reverse.
    ["warning", "warn", true],
    ["warn", "warning", true],
    // `fatal` takes the `error` a fatal line is stored as.
    ["fatal", "error", true],
    ["critical", "critical", true],
    ["Critical", "critical", true],
    ["critical", "error", false],
    ["*", "", true],
    ["e*", "error", true],
    ["e*", "info", false],
    ["/rr/", "error", true],
  ])("level %s on a %j line: %s", (level, lineLevel, want) => {
    expect(finds({ level }, { level: lineLevel })).toBe(want);
  });

  it.each([
    ["srv-web-bv612", "srv-web-bv612", true],
    ["srv-web-bv612", "srv-web-r9x2p", false],
    // w3-routine/240: the slug a line shows in brackets is its instance, as
    // bex-api reads `bv612` as the line's resource's `srv-web-bv612`.
    ["bv612", "srv-web-bv612", true],
    ["bv612", "srv-web-r9x2p", false],
    // A 20-character id bex issued before w4/m736 shows its first 5.
    ["bv612", "srv-web-bv612abcdefghijklmno", true],
    // A slug lengthened because another instance shares its first 5 is
    // named by the whole of it, so the shared 5 name neither.
    ["bv612a", "srv-web-bv612a", true],
    ["bv612", "srv-web-bv612a", false],
    ["bv61", "srv-web-bv612", false],
    ["*-bv612", "srv-web-bv612", true],
    ["srv-web-*", "srv-other-bv612", false],
    ["/bv6/", "srv-web-bv612", true],
  ])("instance %s on %s: %s", (instance, lineInstance, want) => {
    expect(finds({ instance }, { instance: lineInstance })).toBe(want);
  });

  it("selects the same lines by a slug as by the full id", () => {
    const lines = ["srv-web-bv612", "srv-web-r9x2p", "srv-web-bv612"].map(
      (instance, i) => line({ key: String(i), instance }),
    );
    const keep = (instance: string) =>
      lines.filter(logLineMatcher({ ...NONE, instance })!).map((l) => l.key);
    expect(keep("bv612")).toEqual(["0", "2"]);
    expect(keep("bv612")).toEqual(keep("srv-web-bv612"));
    expect(keep("r9x2p")).toEqual(["1"]);
  });

  it("needs every filter set to match", () => {
    const search = { text: "boot", level: "error" };
    expect(finds(search, { message: "boot failed", level: "error" })).toBe(
      true,
    );
    expect(finds(search, { message: "boot ok", level: "info" })).toBe(false);
    expect(finds(search, { message: "other", level: "error" })).toBe(false);
  });
});
