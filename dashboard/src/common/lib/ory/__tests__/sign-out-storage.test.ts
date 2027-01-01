import { readFileSync } from "node:fs";
import { join } from "node:path";
import ts from "typescript";
import { afterEach, expect, it, vi } from "vitest";
import type { Session } from "@ory/client-fetch";
import { clearBrowserAccountState } from "../logout";
import {
  forgetTabAccount,
  holdTabToAccount,
  resetTabAccountForTests,
} from "../tab-account";
import { memoryStorage } from "@/test/mocks/storage";
import {
  localConstants,
  parseSource,
  readSources,
  unwrap,
  type Locals,
} from "@/test/source-tree";

vi.mock("@/common/apollo/client", () => ({
  getClient: () => ({ clearStore: async () => {} }),
}));

/**
 * Every Web Storage key a sign-out leaves in the browser, with the reason
 * (docs/ADR012-auth.md § 8c-2). The dashboard's other keys must be gone after
 * `clearBrowserAccountState`, so a new key is either cleared there or listed
 * here. A trailing `*` stands for what the code appends to the key.
 *
 * "As Render's" means that Render's sign-out keeps its own counterpart.
 */
const KEPT: Record<string, string> = {
  // Preferences.
  "bex-user-settings": "the theme settings, as Render's",
  "vite-ui-theme": "the theme, as Render's",
  i18nextLng: "the language, which the sign-in page uses too",
  "bex-services-table-sort-options": "a table's sort, as Render's",
  "bex-env-group-table-sort-options": "a table's sort, as Render's",
  "bex.logs.display": "the log explorer's line display, as Render's",
  "bex.logs.order": "the log explorer's direction, as Render's",
  "bex.agentSessions.sidebarOwner.*":
    "a workspace's Mine or Everyone; the kept selection names a workspace too",
  "bex.overviewShape.*":
    "how many cards a workspace's skeleton draws; the kept selection names a workspace too",
  "bex.recentSearches.*":
    "an account's recent searches by workspace, as Render's; only that account reads them",
  // Dismissals.
  "bex-otel-banner-dismissed": "a dismissed banner, as Render's",
  "bex-oidc-recommendation-dismissed": "a dismissed banner, as Render's",
  "postgres-upgrade-available-dismissed":
    "a dismissed banner by database id, as Render's",
  "bex.gettingStarted.dismissed.*":
    "a dismissed card by workspace id, as Render's onboarding dismissals",
  // The browser's alerts (user decision 2026-12-23).
  "bex.webpush.on:*": "the same account's next sign-in resumes its alerts",
  "bex.webpush.browserId":
    "a new id each time would leave rows that count toward the 10-browser limit",
  // The next sign-in, and the document.
  "bex.auth.sso-providers": "the installation's providers, not the account's",
  "bex.auth.next": "where the next sign-in goes on to",
  "bex.auth.device-code": "the device sign-in the next account confirms",
  "bex.ory-flow.*": "the sign-in form in progress",
  "bex.settings-save":
    "the button or field an Account Settings Save was sent from, until its answer; no value typed",
  "bex.pendingInviteToken": "Switch accounts takes the invite as another one",
  "bex:preload-error-reload:*": "how often a build has reloaded this tab",
  "bex:entry-error-reload:*":
    "how often a script or stylesheet has reloaded this tab",
};

/**
 * What another account's sign-in after an expired session leaves beside the
 * keys above, with the reason. Every other key is forgotten then as well.
 */
const KEPT_FOR_THE_NEXT: Record<string, string> = {
  "bex.lastAccount": "names the account that signed in",
  "bex.auth.oauth-continue": "the client sign-in it is in the middle of",
  "bex.telemetry.session":
    "its own session replaces it, and counts twice if forgotten after that",
  "bex.telemetry.checkout": "whether this tab opened Checkout; names nobody",
  "bex.webpush.account": "BrowserPushSync ends another account's alerts",
  "bex.webpush.session": "BrowserPushSync ends another account's alerts",
  "bex.webpush.language": "BrowserPushSync ends another account's alerts",
  "bex.webpush.pending": "BrowserPushSync ends another account's alerts",
};

/**
 * The calls that write a key, with the position of the key among their
 * arguments. A function that takes the key from its caller is listed here, so
 * that the callers' keys are read instead.
 */
const WRITERS: { name: string; key: number; file?: string }[] = [
  { name: "setItem", key: 0 },
  { name: "createLocalSetting", key: 0 },
  { name: "createWorkspaceLocalStore", key: 0 },
  { name: "writeAccountRecord", key: 0 },
  { name: "usePersistedSort", key: 0 },
  { name: "saveSortState", key: 0 },
  {
    name: "writeSnapshot",
    key: 0,
    file: "features/projects/lib/resource-sort.ts",
  },
  {
    name: "keepWorkspaces",
    key: 0,
    file: "features/notifications/lib/browser-push.ts",
  },
  { name: "write", key: 1, file: "common/lib/telemetry-router.ts" },
];

const ENTRY_SCRIPT = "common/components/document/entry-reload-script.js.txt";

type StorageName = "localStorage" | "sessionStorage";

function writerNamed(name: string | undefined, path: string) {
  return WRITERS.find(
    (writer) => writer.name === name && (!writer.file || writer.file === path),
  );
}

/** The name a call calls: `f(…)`, `x.f(…)` or `x()?.f(…)`. */
function calledName(call: ts.CallExpression): string | undefined {
  const callee = call.expression;
  if (ts.isIdentifier(callee)) return callee.text;
  return ts.isPropertyAccessExpression(callee) ? callee.name.text : undefined;
}

/** Whether `node` is inside a writer, which hands on its caller's key. */
function insideWriter(node: ts.Node, path: string): boolean {
  for (let at = node.parent; at; at = at.parent) {
    if (ts.isFunctionDeclaration(at) && writerNamed(at.name?.text, path)) {
      return true;
    }
  }
  return false;
}

const prefix = (key: string) => (key.endsWith("*") ? key : `${key}*`);

/** The keys an expression names, or none when the file does not say. */
function keysOf(node: ts.Node | undefined, names: Locals): string[] {
  if (!node) return [];
  if (ts.isFunctionLike(node)) {
    const body = "body" in node ? node.body : undefined;
    if (!body) return [];
    if (!ts.isBlock(body)) return keysOf(body, names);
    const last = body.statements.at(-1);
    return last && ts.isReturnStatement(last)
      ? keysOf(last.expression, names)
      : [];
  }
  const value = unwrap(node as ts.Expression);
  if (ts.isStringLiteralLike(value)) return [value.text];
  if (ts.isIdentifier(value)) return keysOf(names.get(value.text), names);
  if (ts.isCallExpression(value)) return keysOf(value.expression, names);
  if (ts.isBinaryExpression(value))
    return keysOf(value.left, names).map(prefix);
  if (ts.isElementAccessExpression(value)) {
    return keysOf(value.expression, names);
  }
  if (ts.isObjectLiteralExpression(value)) {
    return value.properties.flatMap((property) =>
      ts.isPropertyAssignment(property)
        ? keysOf(property.initializer, names)
        : [],
    );
  }
  if (ts.isTemplateExpression(value)) {
    return value.head.text
      ? [prefix(value.head.text)]
      : keysOf(value.templateSpans[0].expression, names).map(prefix);
  }
  return [];
}

/**
 * Every key the dashboard's code writes, and the storage it goes to: the local
 * one unless the call says otherwise. A wrong guess fails the test below, since
 * a key that is cleared from the other storage counts as left.
 */
function writtenKeys(): Map<string, StorageName> {
  const sources = new Map(readSources());
  sources.set(
    ENTRY_SCRIPT,
    readFileSync(
      join(import.meta.dirname, "../../../../", ENTRY_SCRIPT),
      "utf8",
    ),
  );
  const writes = new RegExp(`\\b(${WRITERS.map((w) => w.name).join("|")})\\b`);
  const files = [...sources]
    .filter(([path, text]) => !path.startsWith("test/") && writes.test(text))
    .map(([path, text]) => ({ path, source: parseSource(path, text) }));

  // What a file can import: any source's exported constant, by its name.
  const exported: Locals = new Map();
  for (const [path, text] of sources) {
    if (!/export const \w*(KEY|PREFIX)\b/.test(text)) continue;
    for (const [name, value] of localConstants(parseSource(path, text))) {
      if (new RegExp(`export const ${name}\\b`).test(text)) {
        exported.set(name, value);
      }
    }
  }

  const keys = new Map<string, StorageName>();
  for (const { path, source } of files) {
    const names = new Map<string, ts.Node>([
      ...exported,
      ...localConstants(source),
    ]);
    source.forEachChild((node) => {
      if (ts.isFunctionDeclaration(node) && node.name) {
        names.set(node.name.text, node);
      }
    });
    const visit = (node: ts.Node) => {
      ts.forEachChild(node, visit);
      if (!ts.isCallExpression(node)) return;
      const name = calledName(node);
      const writer = writerNamed(name, path);
      if (!writer) return;
      const found = keysOf(node.arguments[writer.key], names as Locals);
      if (found.length === 0 && !insideWriter(node, path)) {
        throw new Error(
          `${path}: cannot tell which key ${node.getText(source)} writes; name it in a constant, or list the function it is in under WRITERS`,
        );
      }
      const session =
        name === "writeAccountRecord" ||
        node.getText(source).includes("sessionStorage");
      for (const key of found) {
        keys.set(
          name === "createWorkspaceLocalStore" ? `${key}.*` : key,
          session ? "sessionStorage" : "localStorage",
        );
      }
    };
    visit(source);
  }
  return keys;
}

const signIn = (account: string) =>
  holdTabToAccount({ id: "s", identity: { id: account } } as Session, "/");

/** The written keys that are left once usr-a, which wrote them all, is
 *  followed by `next`. */
async function keysLeftAfter(next: () => Promise<void>): Promise<string[]> {
  vi.stubGlobal("localStorage", memoryStorage());
  vi.stubGlobal("sessionStorage", memoryStorage());
  await signIn("usr-a");
  const written = writtenKeys();
  const stored = (key: string) => key.replace(/\*$/, "of-the-account");
  for (const [key, storage] of written) {
    if (window[storage].getItem(stored(key)) !== null) continue;
    window[storage].setItem(
      stored(key),
      JSON.stringify({ account: "usr-a", value: "1" }),
    );
  }

  await next();

  return [...written]
    .filter(([key, storage]) => window[storage].getItem(stored(key)) !== null)
    .map(([key]) => key)
    .sort();
}

const expired = (next: string) => () => {
  forgetTabAccount();
  return signIn(next);
};

afterEach(() => {
  resetTabAccountForTests();
  vi.unstubAllGlobals();
});

it("leaves only the listed storage keys after a sign-out", async () => {
  expect(await keysLeftAfter(clearBrowserAccountState)).toEqual(
    Object.keys(KEPT).sort(),
  );
});

it("leaves only the listed storage keys to another account after an expired session", async () => {
  expect(await keysLeftAfter(expired("usr-b"))).toEqual(
    Object.keys({ ...KEPT, ...KEPT_FOR_THE_NEXT }).sort(),
  );
});

it("leaves every storage key to the same account after an expired session", async () => {
  expect(await keysLeftAfter(expired("usr-a"))).toEqual(
    [...writtenKeys().keys()].sort(),
  );
});
