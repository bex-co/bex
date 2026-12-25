import { beforeEach, expect, it, vi } from "vitest";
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
  reload.mockClear();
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

it("reloads once for each entry script that would not load", () => {
  // An element's error event reaches window only while it is captured.
  expect(capture).toBe(true);
  fail(script("/_assets/index-old.js"));
  fail(script("/_assets/index-old.js"));
  expect(reload).toHaveBeenCalledTimes(1);
  fail(script("/_assets/index-new.js"));
  fail(script("/_assets/index-old.js"));
  expect(reload).toHaveBeenCalledTimes(2);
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
  expect(reload).not.toHaveBeenCalled();
});
