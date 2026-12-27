import { forgetOAuthContinue } from "@/features/onboarding/lib/password-setup";
import type { Session } from "@ory/client-fetch";
import { resetAuthRedirect } from "@/common/apollo/auth-redirect";
import { currentHref } from "@/common/lib/safe-next";
import {
  fetchSession,
  invalidateSessionCache,
} from "@/common/server-fn/session";
import { forgetReauthDrafts } from "@/common/hooks/use-reauth-draft";
import { forgetCheckout } from "@/common/lib/telemetry-router";
import { forgetSqlHistory } from "@/features/databases/lib/sql";
import { forgetPendingDisplayNames } from "@/features/workspaces/lib/pending-display-name";
import { clearLoginBlocks } from "@/features/workspaces/lib/workspace-login-block";
import { forgetHandedEnvGroupContents } from "@/features/env-groups/hooks/use-handed-env-group-contents";
import { holdBrowserToAccount } from "@/common/lib/ory/browser-account";

/**
 * The account a tab's account-scoped state belongs to (docs/ADR012-auth.md
 * § 8c-2).
 *
 * Every tab of a browser rides one Kratos session cookie, so a sign-out or a
 * sign-in in one tab changes the account behind all of them. A tab's Apollo
 * cache, unsaved drafts and SQL history were filled under the first account it
 * showed, and it renders them only while the browser is still signed in as that
 * account. Once the browser is signed out or signed in as another account, the
 * tab forgets what it typed and loads its page afresh as whoever is signed in
 * now: the sign-in page, or the other account's own view of the page.
 *
 * The tabs tell each other over a BroadcastChannel. A tab announces the first
 * account it shows, and a sign-out announces that no account is signed in. The
 * root route also checks the session it reads on every navigation, which
 * covers a change that no tab announced. A document that Back brings back from
 * the browser's cache heard nothing while it was away, so it is checked too.
 */

const CHANNEL = "bex-account";

/** How long a document that Back returned asks a failing session check again. */
const RETURN_PATIENCE_MS = 30_000;
const RETURN_RETRY_MS = 2_000;

/** What one tab tells the others: the account now signed in, or null. */
type Announcement = { account: string | null };

let tabAccount: string | null = null;
/** The last account this document showed, kept through a sign-in here. */
let shownAccount: string | null = null;
let channel: BroadcastChannel | null = null;
let leaving = false;
/** Counts each time the document is left or returned, to drop a stale check. */
let returns = 0;
const replaceDocument = (href: string) => window.location.replace(href);
let reloadDocument: (href: string) => void = replaceDocument;

function accountOf(session: Session | null | undefined): string | null {
  return session?.identity?.id ?? null;
}

function isAnnouncement(data: unknown): data is Announcement {
  if (typeof data !== "object" || data === null || !("account" in data)) {
    return false;
  }
  const { account } = data as { account: unknown };
  return account === null || typeof account === "string";
}

/**
 * The root-relative `href` as an absolute URL on this tab's own origin,
 * without its hash, so the same URL loads afresh rather than only scrolling.
 * Whatever the path holds, the URL stays on this origin: anything that would
 * resolve elsewhere becomes the origin's root.
 */
function sameOriginHref(href: string): string {
  const { origin } = window.location;
  try {
    const url = new URL(origin + href);
    if (href.startsWith("/") && url.origin === origin) {
      url.hash = "";
      return url.href;
    }
  } catch {
    // Not a URL: load the root instead.
  }
  return `${origin}/`;
}

/**
 * Forget what this document's memory holds for the account it showed: the
 * login requirements bex-api refused it for, which must not wall the next
 * sign-in (w1/219), and the variables and secret files it handed to New
 * Environment Group, which Back would open again.
 */
export function forgetDocumentRecords(): void {
  clearLoginBlocks();
  forgetHandedEnvGroupContents();
}

/**
 * Forget what the tab's sessionStorage holds for its account. The rest of the
 * tab's state lives in memory and goes with the document; these survive a
 * reload.
 */
export function forgetTabRecords(): void {
  forgetReauthDrafts();
  forgetSqlHistory();
  forgetOAuthContinue();
  forgetPendingDisplayNames();
  forgetCheckout();
}

/**
 * Forget what the tab holds for its account and load `href` as a new document.
 * Never resolves: the caller holds while the document is replaced.
 */
function leaveAccount(href: string): Promise<never> {
  if (!leaving) {
    leaving = true;
    forgetTabRecords();
    reloadDocument(sameOriginHref(href));
  }
  return new Promise<never>(() => {});
}

function onAnnouncement(event: MessageEvent<unknown>): void {
  if (!isAnnouncement(event.data)) return;
  if (tabAccount === null || event.data.account === tabAccount) return;
  void leaveAccount(currentHref());
}

function announce(account: string | null): void {
  if (typeof BroadcastChannel === "undefined") return;
  const message: Announcement = { account };
  if (channel) {
    // A channel never receives its own messages, so this tab hears none of it.
    channel.postMessage(message);
    return;
  }
  const once = new BroadcastChannel(CHANNEL);
  once.postMessage(message);
  once.close();
}

/** Hide or show the document, keeping its scroll position and its focus. */
function cover(covered: boolean): void {
  document.documentElement.style.opacity = covered ? "0" : "";
}

/** Leave a document that shows an account covered, in case Back returns it. */
function onPageHide(): void {
  returns += 1;
  if (tabAccount !== null) cover(true);
}

/** Who is signed in now, past the answer the tab keeps for a moment. */
function askAfresh(): ReturnType<typeof fetchSession> {
  invalidateSessionCache();
  return fetchSession();
}

/** Resolves after `ms`, or as soon as the network comes back. */
function pause(ms: number): Promise<void> {
  return new Promise((resolve) => {
    const done = () => {
      clearTimeout(timer);
      window.removeEventListener("online", done);
      resolve();
    };
    const timer = setTimeout(done, ms);
    window.addEventListener("online", done);
  });
}

/**
 * Back can return a document just as it was left, filled in and all. Show it
 * only to the account it was left by; anyone else gets the page loaded afresh.
 * With nobody signed in, what the account typed stays kept for its next
 * sign-in, as it does whenever a session expires.
 *
 * A check that fails says nothing about who is signed in, and loading afresh
 * would lose text that is kept nowhere else. So the document stays covered and
 * asks again, for a while: a blank page must not last for good.
 */
async function onPageShow({ persisted }: PageTransitionEvent): Promise<void> {
  if (!persisted || tabAccount === null) return;
  leaving = false;
  const mine = (returns += 1);
  const giveUpAt = Date.now() + RETURN_PATIENCE_MS;
  let answer = await askAfresh();
  while (answer === "unknown" && mine === returns && Date.now() < giveUpAt) {
    await pause(RETURN_RETRY_MS);
    if (mine === returns) answer = await askAfresh();
  }
  // Left again meanwhile: its next return asks for itself.
  if (mine !== returns) return;
  const account = answer === "unknown" ? null : accountOf(answer.session);
  if (account === tabAccount) {
    resetAuthRedirect();
    cover(false);
  } else if (account === null) {
    reloadDocument(sameOriginHref(currentHref()));
  } else {
    void leaveAccount(currentHref());
  }
}

/**
 * Listen for the other tabs' announcements, once per page. `reload` loads an
 * absolute URL on this origin as a new document; the router passes one that
 * skips the unsaved-changes prompt, since those edits belong to the account
 * that is no longer signed in.
 */
export function installTabAccountSync(reload?: (href: string) => void): void {
  if (typeof window === "undefined" || channel) return;
  if (reload) reloadDocument = reload;
  window.addEventListener("pagehide", onPageHide);
  window.addEventListener("pageshow", onPageShow);
  if (typeof BroadcastChannel === "undefined") return;
  channel = new BroadcastChannel(CHANNEL);
  channel.onmessage = onAnnouncement;
}

/**
 * Check the browser's session against this tab's account before `href`
 * renders. The first account a tab sees becomes its own and is announced to
 * the other tabs. A signed-out answer keeps it, since the route guards send a
 * signed-out tab to sign-in and what it holds is still that account's. Another
 * account reloads `href`, and the returned promise then never resolves.
 */
export function holdTabToAccount(
  session: Session | null | undefined,
  href: string,
): Promise<void> {
  if (typeof window === "undefined") return Promise.resolve();
  const account = accountOf(session);
  if (account === null || account === tabAccount) return Promise.resolve();
  if (tabAccount === null) {
    tabAccount = account;
    // A sign-in after an expired session: what the same account left here is
    // still its own, and anything of another account's goes. The document, the
    // tab and the browser are each asked whose records they hold, since the
    // other account may have signed in through another tab. An invite, a device
    // code and a client's sign-in in progress stay: they belong to whoever is
    // signing in.
    if (shownAccount !== account) forgetDocumentRecords();
    shownAccount = account;
    forgetReauthDrafts(account);
    forgetSqlHistory(account);
    forgetPendingDisplayNames(account);
    holdBrowserToAccount(account);
    announce(account);
    return Promise.resolve();
  }
  return leaveAccount(href);
}

/**
 * This tab cleared its own account-scoped state, before a sign-in here: the
 * next account it shows becomes its own without a reload.
 */
export function forgetTabAccount(): void {
  tabAccount = null;
}

/** This browser signed out: the tab holds nothing, and the others reload. */
export function announceSignOut(): void {
  if (typeof window === "undefined") return;
  tabAccount = null;
  announce(null);
}

/** Test-only: close the channel and forget the account between cases. */
export function resetTabAccountForTests(): void {
  channel?.close();
  channel = null;
  tabAccount = null;
  shownAccount = null;
  leaving = false;
  reloadDocument = replaceDocument;
  window.removeEventListener("pagehide", onPageHide);
  window.removeEventListener("pageshow", onPageShow);
  cover(false);
}
