import { describe, expect, it } from "vitest";
import {
  endsSession,
  NO_SHELL,
  RECONNECT_TRIES,
  reconnectDelay,
  type ShellClose,
  START_FAILED,
} from "@/common/lib/shell-reconnect";

// Render's rule (docs/render-artifacts/shell-page.md § Reconnecting, w1/m692).
describe("reconnectDelay", () => {
  it("waits 1, 2, 4, 8 and 16 s before Render's five tries", () => {
    expect(
      Array.from({ length: RECONNECT_TRIES }, (_, n) => reconnectDelay(n)),
    ).toEqual([1000, 2000, 4000, 8000, 16000]);
  });

  it("never waits more than 30 s", () => {
    expect(reconnectDelay(5)).toBe(30_000);
    expect(reconnectDelay(12)).toBe(30_000);
  });
});

describe("endsSession", () => {
  const cases: [string, ShellClose, boolean, boolean][] = [
    ["a clean exit after output", { kind: "exit", code: 0 }, true, true],
    ["exit 3 after output", { kind: "exit", code: 3 }, true, true],
    ["exit 137 (SIGKILL)", { kind: "exit", code: 137 }, true, false],
    ["exit 143 (SIGTERM)", { kind: "exit", code: 143 }, true, false],
    ["an exit before any output", { kind: "exit", code: 0 }, false, false],
    ["a clean close after output", { kind: "close", code: 1000 }, true, true],
    [
      "a clean close before output",
      { kind: "close", code: 1000 },
      false,
      false,
    ],
    ["a dropped connection", { kind: "close", code: 1006 }, true, false],
    [
      "an error with a reason",
      { kind: "error", reason: "timeout" },
      true,
      false,
    ],
    ["an error with no reason", { kind: "error" }, true, false],
    // w1/174: the gateway's exec failures.
    ["no /bin/sh", { kind: "error", reason: NO_SHELL }, false, true],
    [
      "no /bin/sh after output",
      { kind: "error", reason: NO_SHELL },
      true,
      true,
    ],
    [
      "a shell that couldn't start",
      { kind: "error", reason: START_FAILED },
      false,
      false,
    ],
    [
      "a stream lost after output",
      { kind: "error", reason: "stream_lost" },
      true,
      false,
    ],
  ];
  it.each(cases)("%s", (_, close, hasOutput, ends) => {
    expect(endsSession(close, hasOutput)).toBe(ends);
  });
});
