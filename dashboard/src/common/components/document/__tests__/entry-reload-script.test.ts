import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { memoryStorage } from "@/test/mocks/storage";
import { entryReloadScript } from "../entry-reload-script";

// The real load, in a browser, is scripts/check-rollout-reload.mjs.

const reload = vi.fn();
const location = { origin: "https://dashboard.example.test", reload };
let storage: Storage;
let listeners: Record<string, (event: { target: unknown }) => void>;

const script = (path: string, type = "module") => ({
  target: { tagName: "SCRIPT", type, src: location.origin + path },
});

/** What a browser does with the script in each document it loads. */
function start() {
  listeners = {};
  const listen = (
    type: string,
    listener: (event: { target: unknown }) => void,
    capture: unknown,
  ) => {
    // An element's error event reaches window only while it is captured.
    expect(capture).toBe(true);
    listeners[type] = listener;
  };
  new Function(
    "addEventListener",
    "sessionStorage",
    "location",
    entryReloadScript,
  )(listen, storage, location);
}

beforeEach(() => {
  vi.useFakeTimers();
  reload.mockReset();
  storage = memoryStorage();
  document.head.innerHTML = "";
});

afterEach(() => {
  vi.useRealTimers();
  document.head.innerHTML = "";
});

/** How long after this failure the page reloads; undefined when it never does. */
function reloadsAfter(path: string) {
  const failed = Date.now();
  let at: number | undefined;
  reload.mockImplementation(() => (at = Date.now() - failed));
  listeners.error(script(path));
  vi.runAllTimers();
  return at;
}

it("reloads six times for each entry script that would not load, waiting longer each time", () => {
  start();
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
  start();
  listeners.error({ target: undefined });
  listeners.error({
    target: { tagName: "IMG", src: `${location.origin}/_assets/a.png` },
  });
  listeners.error(script("/analytics.js"));
  listeners.error(script("/_assets/index-old.js", ""));
  listeners.error({
    target: {
      tagName: "SCRIPT",
      type: "module",
      src: "https://x.test/_assets/a.js",
    },
  });
  vi.runAllTimers();
  expect(reload).not.toHaveBeenCalled();
});

const APP = `${location.origin}/_assets/style-old.css`;
const ORY = `${location.origin}/_assets/index-old.css`;

/** A head with these stylesheets; `loaded` are the ones that did not fail. */
function head(hrefs: string[], loaded: string[] = []) {
  document.head.innerHTML = [
    '<meta charset="utf-8">',
    ...hrefs.map(
      (href) =>
        `<link rel="stylesheet" href="${href}" data-precedence="default">`,
    ),
    '<link rel="icon" href="/favicon.ico">',
  ].join("");
  for (const link of links()) {
    Object.defineProperty(link, "sheet", {
      get() {
        if (loaded.includes(link.href)) return { cssRules: { length: 1 } };
        // As Chrome answers for a sheet that would not load.
        return {
          get cssRules() {
            throw new DOMException("", "SecurityError");
          },
        };
      },
    });
  }
}

const links = () => [
  ...document.head.querySelectorAll<HTMLLinkElement>('link[rel="stylesheet"]'),
];

/**
 * Lets every request for the sheet at `place` fail, and says after how long the
 * page asked for it again, until it reloads or asks no more.
 */
function asksWhileFailing(place: number): (number | "reload")[] {
  const asks: (number | "reload")[] = [];
  let failed = Date.now();
  for (let i = 0; i < 20; i++) {
    const before = links()[place];
    listeners.error({ target: before });
    vi.runAllTimers();
    if (reload.mock.calls.length > 0) return [...asks, "reload"];
    if (links()[place] === before) return asks;
    asks.push(Date.now() - failed);
    failed = Date.now();
  }
  throw new Error("it asks for ever");
}

it("asks at once, in its place, for a stylesheet that had failed before the script ran", () => {
  head([APP, ORY], [ORY]);
  const [app, ory] = links();
  const order = [...document.head.children].map((node) => node.tagName);
  start();
  const [again, same] = links();
  expect(again).not.toBe(app);
  expect(again.href).toBe(APP);
  expect(again.dataset.precedence).toBe("default");
  // The page is not painted without it meanwhile.
  expect(again.getAttribute("blocking")).toBe("render");
  expect(same).toBe(ory);
  expect([...document.head.children].map((node) => node.tagName)).toEqual(
    order,
  );
  expect(reload).not.toHaveBeenCalled();
});

it("reloads for the app's stylesheet once two more requests have failed, six times and never again", () => {
  for (let load = 1; load <= 6; load++) {
    reload.mockReset();
    head([APP]);
    start();
    expect(asksWhileFailing(0)).toEqual([1000, "reload"]);
  }
  reload.mockReset();
  head([APP]);
  start();
  expect(asksWhileFailing(0)).toEqual([1000, 2000, 4000, 8000, 16000]);
  // Another build's stylesheet starts afresh.
  head([`${location.origin}/_assets/style-new.css`]);
  start();
  expect(asksWhileFailing(0)).toEqual([1000, "reload"]);
});

it.each(["input", "click"])(
  "never reloads for a stylesheet after the first %s",
  (type) => {
    head([APP]);
    start();
    listeners[type]({ target: document.body });
    expect(asksWhileFailing(0)).toEqual([1000, 2000, 4000, 8000, 16000]);
    expect(reload).not.toHaveBeenCalled();
  },
);

it("leaves the reloads to the entry script when that failed too", () => {
  for (let load = 1; load <= 6; load++) {
    head([APP]);
    start();
    expect(reloadsAfter("/_assets/index-old.js")).toBeDefined();
  }
  head([APP]);
  start();
  expect(reloadsAfter("/_assets/index-old.js")).toBeUndefined();
  reload.mockReset();
  expect(asksWhileFailing(0)).toEqual([1000, 2000, 4000, 8000, 16000]);
});

it("never reloads for a stylesheet the page can do without", () => {
  head([APP, ORY], [APP]);
  start();
  expect(asksWhileFailing(1)).toEqual([1000, 2000, 4000, 8000, 16000]);
  expect(reload).not.toHaveBeenCalled();
});

it("leaves alone a stylesheet that is not the build's, and a preload", () => {
  head(["https://x.test/_assets/a.css", `${location.origin}/src/style.css`]);
  const before = links();
  start();
  for (const target of before) listeners.error({ target });
  const preload = document.createElement("link");
  preload.rel = "preload";
  preload.href = APP;
  document.head.append(preload);
  listeners.error({ target: preload });
  vi.runAllTimers();
  expect(links()).toEqual(before);
  expect(preload.isConnected).toBe(true);
  expect(reload).not.toHaveBeenCalled();
});
