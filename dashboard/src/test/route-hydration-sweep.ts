import type { ReactElement } from "react";
import { cleanup } from "@testing-library/react";
import { afterEach, expect, vi } from "vitest";
import { a11yViolations } from "./axe";
import { edgeRewrittenAddresses } from "./edge-email";
import {
  BROWSER_ENVIRONMENT,
  CHINESE_BROWSER_ENVIRONMENT,
  SERVER_ENVIRONMENT,
  hydrateAcrossEnvironments,
  type HydrationEnvironment,
} from "./hydration";

// w21/m337: the first tree each page-level test renders is also server-rendered
// in one environment and hydrated in another, after the test's assertions have
// passed, so the test's own fixtures are the page's data and its mocks cost the
// test nothing. A page that renders different text on the two sides (a time
// zone, a clock, a language) fails the test that rendered it, with React's own
// description of the two trees.
//
// Swept: every route test, every `*page*.test.tsx`, and the forms that shipped
// a mismatch. The wrapper below only records the element; the probe runs in
// afterEach. The server's markup must also hold no email address the edge
// rewrites (w6/341).

const SWEPT_FILES =
  /(\/src\/routes\/__tests__\/|page[^/]*\.test\.tsx$|automation-form\.test\.tsx$)/;

// A fixture the probe cannot render soundly, with the reason: it holds the page
// in a state no server renders, so there is no mismatch to find or fix.
const EXEMPT: Record<string, string> = {
  "services.$serviceId.scaling.test.tsx":
    "it holds the route's loader pending on purpose; a server render waits for loaders, so that state is never rendered",
};

// A fixture the accessibility pass cannot judge, with the reason.
const A11Y_EXEMPT = new Map<string, string>();

// axe's verdict is a function of the markup, and a file's tests often render the
// same page again, so the result is kept per markup (a setup file is evaluated
// once per test file).
const a11yByMarkup = new Map<string, string[]>();

// The two sides differ in zone and clock; the second also in language (the same
// language on both sides, as in the app, where the server reads the viewer's
// cookie). One pair per test, by name: a probe mounts the tree again, and a
// fixture with state (a feed, a counter) answers its second mount differently.
const PAIRS: Array<{
  server: HydrationEnvironment;
  client: HydrationEnvironment;
}> = [
  { server: SERVER_ENVIRONMENT, client: BROWSER_ENVIRONMENT },
  {
    server: { ...SERVER_ENVIRONMENT, language: "zh" },
    client: CHINESE_BROWSER_ENVIRONMENT,
  },
];

const rendered: ReactElement[] = [];

function testFile(): string {
  return String(expect.getState().testPath);
}

function testFileName(): string {
  const path = testFile();
  return path.slice(path.lastIndexOf("/") + 1);
}

function swept(): boolean {
  return SWEPT_FILES.test(testFile()) && !(testFileName() in EXEMPT);
}

vi.mock("@testing-library/react", async (importOriginal) => {
  const actual =
    await importOriginal<typeof import("@testing-library/react")>();
  return {
    ...actual,
    render: ((ui: ReactElement, ...rest: unknown[]) => {
      if (swept()) rendered.push(ui);
      return (actual.render as (...args: unknown[]) => unknown)(ui, ...rest);
    }) as typeof actual.render,
  };
});

// The pair a test's own probe uses, and the other one.
function pairsFor(testName: string) {
  let hash = 0;
  for (const char of testName) hash = (hash * 31 + char.charCodeAt(0)) >>> 0;
  const index = hash % PAIRS.length;
  return { own: PAIRS[index], other: PAIRS[(index + 1) % PAIRS.length] };
}

// React's message opens with a generic paragraph; the tree diff that names the
// differing element and text follows the link.
function describeMismatch(error: unknown): string {
  const message = String((error as Error)?.message ?? error);
  const link = "https://react.dev/link/hydration-mismatch";
  const at = message.indexOf(link);
  return (at < 0 ? message : message.slice(at + link.length))
    .trim()
    .slice(0, 1500);
}

// The probe runs after the test's own afterEach hooks, so a fixture that resets
// its mocks there (a hook mock that returns undefined again) cannot render the
// page a second time. That is the fixture's end state, not a page that
// mismatches, so a render that errors on either side is skipped, not failed.
// What fails is React reporting that the server markup and the client disagree.
const SERVER_RENDER_ERRORED =
  "Switched to client rendering because the server rendering errored";

afterEach(async () => {
  const elements = rendered.splice(0);
  if (!swept() || elements.length === 0) return;
  // Only the first render of a test: later ones are the same page moved to
  // another state, and the test's mocks have usually been reset by now.
  const { own, other } = pairsFor(expect.getState().currentTestName ?? "");
  const { server, client } = own;
  const [element] = elements;
  const a11yExempt = A11Y_EXEMPT.has(testFileName());
  // The test's own tree is still mounted here, and the probe's act() would flush
  // its pending updates against mocks the test has already reset.
  cleanup();
  // The accessibility pass reads the hydrated page in both languages: the
  // probe's own pair, then the other pair, whose hydration result is not judged
  // (a fixture with state answers a second mount differently). The markup is
  // copied while the tree is mounted (the body, so a dialog in a portal counts)
  // and checked after it is gone: axe yields to the event loop, which under a
  // mounted Radix modal leaves its `pointer-events: none` on the page.
  const snapshots: Array<{ language: string | undefined; html: string }> = [];
  const snapshot = (language: string | undefined) => () => {
    snapshots.push({ language, html: document.body.innerHTML });
  };
  let probe;
  try {
    probe = await hydrateAcrossEnvironments(() => element, {
      server,
      client,
      inspect: a11yExempt ? undefined : snapshot(client.language),
    });
  } catch {
    return;
  }
  if (probe.serverErrored) return;
  if (!a11yExempt) {
    try {
      await hydrateAcrossEnvironments(() => element, {
        server: other.server,
        client: other.client,
        inspect: snapshot(other.client.language),
      });
    } catch {
      // The fixture cannot mount a second time; the first language was judged.
    }
  }
  const mismatches = probe.recovered.filter(
    (error) =>
      !String((error as Error)?.message ?? error).includes(
        SERVER_RENDER_ERRORED,
      ),
  );
  if (mismatches.length > 0) {
    throw new Error(
      `hydration mismatch (server ${server.timeZone}/${server.language}, browser ${client.timeZone}/${client.language}):\n` +
        mismatches.map(describeMismatch).join("\n---\n"),
    );
  }
  // w6/341: Cloudflare rewrites an address in the server's HTML, and its
  // decoder, which the script policy refuses, breaks hydration in production.
  const addresses = edgeRewrittenAddresses(probe.html);
  if (addresses.length > 0) {
    throw new Error(
      `the server HTML holds ${[...new Set(addresses)].join(", ")}, which Cloudflare's Email Address Obfuscation rewrites; render it with EmailText or MailtoLink (src/common/components/email-address.tsx)`,
    );
  }
  const accessibility: string[] = [];
  for (const { language, html } of snapshots) {
    let found = a11yByMarkup.get(html);
    if (!found) {
      const host = document.createElement("div");
      host.innerHTML = html;
      document.body.appendChild(host);
      try {
        found = await a11yViolations(host);
      } finally {
        host.remove();
      }
      a11yByMarkup.set(html, found);
    }
    for (const violation of found)
      accessibility.push(`[${language}] ${violation}`);
  }
  if (accessibility.length > 0) {
    throw new Error(
      `accessibility violations in the rendered page:\n${[...new Set(accessibility)].join("\n")}`,
    );
  }
});
