import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { memoryStorage } from "@/test/mocks/storage";
import { entryReloadScript } from "../entry-reload-script";

// The real load, in a browser, is scripts/check-rollout-reload.mjs.

let fail: (event: { target: unknown }) => void;
let capture: unknown;
const reload = vi.fn();
const location = { origin: "https://dashboard.example.test", reload };
const script = (path: string, type = "module") => ({
  target: { tagName: "SCRIPT", type, src: location.origin + path },
});

beforeEach(() => {
  vi.useFakeTimers();
  reload.mockReset();
  const listen = (type: string, listener: typeof fail, options: unknown) => {
    expect(type).toBe("error");
    fail = listener;
    capture = options;
  };
  new Function(
    "addEventListener",
    "sessionStorage",
    "location",
    entryReloadScript,
  )(listen, memoryStorage(), location);
});

afterEach(() => vi.useRealTimers());

/** How long after this failure the page reloads; undefined when it never does. */
function reloadsAfter(path: string) {
  const failed = Date.now();
  let at: number | undefined;
  reload.mockImplementation(() => (at = Date.now() - failed));
  fail(script(path));
  vi.runAllTimers();
  return at;
}

it("reloads six times for each entry script that would not load, waiting longer each time", () => {
  // An element's error event reaches window only while it is captured.
  expect(capture).toBe(true);
  expect(reloadsAfter("/_assets/index-old.js")).toBe(0);
  expect(reloadsAfter("/_assets/index-old.js")).toBe(1000);
  expect(reloadsAfter("/_assets/index-new.js")).toBe(0);
  expect(reloadsAfter("/_assets/index-old.js")).toBe(2000);
  expect(reloadsAfter("/_assets/index-old.js")).toBe(4000);
  expect(reloadsAfter("/_assets/index-old.js")).toBe(8000);
  expect(reloadsAfter("/_assets/index-old.js")).toBe(16000);
  expect(reloadsAfter("/_assets/index-old.js")).toBeUndefined();
  expect(reloadsAfter("/_assets/index-new.js")).toBe(1000);
});

it("ignores every other error", () => {
  fail({ target: undefined });
  fail({ target: { tagName: "IMG", src: `${location.origin}/_assets/a.png` } });
  fail(script("/analytics.js"));
  fail(script("/_assets/index-old.js", ""));
  fail({
    target: {
      tagName: "SCRIPT",
      type: "module",
      src: "https://x.test/_assets/a.js",
    },
  });
  vi.runAllTimers();
  expect(reload).not.toHaveBeenCalled();
});
