import type { FrontendApi } from "@ory/client-fetch";
import { createFrontendApi } from "@/common/lib/ory/frontend";
import { invalidateSessionCache } from "@/common/server-fn/session";
import { getClient } from "@/common/apollo/client";
import { reportSignOut } from "@/common/lib/ory/report-sign-out";
import { clearLoginBlocks } from "@/features/workspaces/lib/workspace-login-block";
import { forgetTwoFactorSetupDismissal } from "@/features/workspaces/lib/two-factor-setup-dismissal";
import { forgetInviteDismissals } from "@/features/invites/invite-dismissal";
import { dropBrowserPush } from "@/features/notifications/lib/browser-push";
import { forgetReportedSession } from "@/common/lib/telemetry-router";
import { forgetSessionPanes } from "@/features/agent-sessions/hooks/use-session-pane";
import { forgetUpgradeClones } from "@/features/databases/lib/version-upgrade";
import { forgetSectionFilters } from "@/features/environments/lib/section-filter";
import { forgetHandedEnvGroupContents } from "@/features/env-groups/hooks/use-handed-env-group-contents";
import { clearPersistedWorkspaceShape } from "@/features/workspaces/lib/selection";
import {
  announceSignOut,
  forgetTabRecords,
} from "@/common/lib/ory/tab-account";

/**
 * True when Kratos refuses the logout flow because there is already no
 * session (unsigned visitor clicked Sign out). A 401/403 here is not a
 * provider outage — the cookie is already gone — so callers should treat it
 * as success rather than the red "you may still be signed in" error.
 */
function isAlreadySignedOut(err: unknown): boolean {
  const response = (err as { response?: Response })?.response;
  if (response) {
    return response.status === 401 || response.status === 403;
  }
  return false;
}

export async function clearBrowserAccountState(): Promise<void> {
  // The CSR Apollo client is a module singleton that survives logout, so
  // without this the next account could read the previous one's cached
  // workspaces/resources (codex-security #24).
  invalidateSessionCache();
  // So are the login refusals it recorded: the next sign-in, the very one a
  // "Sign in with … to access this team" dialog asked for (w1/219), must not
  // find the workspace still walled. Its own queries decide again.
  clearLoginBlocks();
  // And the dismissed 2FA setup reminder, as Render's sign-out forgets it
  // (w1/259): the next account is reminded afresh.
  forgetTwoFactorSetupDismissal();
  // And the invites it dismissed (w10/m1104): Render's sign-out clears its
  // render-team-invite-dismissed-<id> keys too, so the next account is
  // offered its own invites afresh.
  forgetInviteDismissals();
  // And what this account left in the tab: unsaved editor drafts (secret
  // values included), SQL console history, the client sign-in its sign-up was
  // to go on to and the workspace it was creating stay with it, never with
  // the next account signed in here.
  forgetTabRecords();
  // And what this browser keeps by the account's own ids and names: its last
  // reported session, the sheets of its agent sessions, its environments'
  // filters and its databases' upgrade clones. The keys a sign-out leaves are
  // listed, each with its reason, in __tests__/sign-out-storage.test.ts.
  forgetReportedSession();
  forgetSessionPanes();
  forgetSectionFilters();
  forgetUpgradeClones();
  // And the variables and secret files it handed to New Environment Group,
  // which Back would open again.
  forgetHandedEnvGroupContents();
  // And its workspace's shape, which names the organization. The selection
  // itself stays, so the same person returns to the same workspace.
  clearPersistedWorkspaceShape();
  // And the browser's other tabs: each one still showing this account reloads
  // as signed out (tab-account.ts).
  announceSignOut();
  // And the browser alerts this account turned on: they would go on showing
  // here, to whoever uses the browser next. They resume when it signs in here
  // again (browser-push.ts).
  await Promise.all([dropBrowserPush(), getClient().clearStore()]);
}

/**
 * Ask Kratos whether the session still exists. The logout fetch's own result
 * is not trustworthy (see `endBrowserSession`), so ground truth is `whoami`:
 * 401/403 means the session is gone — logout actually succeeded.
 */
async function sessionIsGone(api: FrontendApi): Promise<boolean> {
  try {
    await api.toSession();
    return false;
  } catch (err) {
    return isAlreadySignedOut(err);
  }
}

/**
 * End the browser's Kratos session and drop locally cached account-scoped
 * data. Does not navigate — callers decide where to send the user.
 *
 * Treats the flow as done when Kratos returns a successful response
 * (codex #6), OR when Kratos reports there is already no session (401/403
 * on createBrowserLogoutFlow / the logout URL). Presenting failure while
 * the cookie is already gone was the live `/auth/logout` bug. Real
 * provider failures (5xx, network) still throw so callers keep the retry UI.
 *
 * The logout GET's own response can't be trusted either: Kratos deletes the
 * session and then 303-redirects to `return_to` (the dashboard origin), and
 * fetch's CORS mode rejects that redirect because the dashboard doesn't send
 * Access-Control-Allow-Origin — so a *successful* logout surfaced as a
 * network error on the first attempt, and the retry "worked" only because
 * createBrowserLogoutFlow then 401'd. Any failure of the logout fetch is
 * therefore confirmed against `whoami` before reporting an error.
 *
 * The sign-out is reported to bex-api first, while the session still
 * authenticates the report (`reportSignOut`, w9/m452).
 */
export async function endBrowserSession(): Promise<void> {
  await reportSignOut();
  const api = createFrontendApi();
  let logoutUrl: string;
  try {
    const flow = await api.createBrowserLogoutFlow({
      returnTo: `${window.location.origin}/`,
    });
    logoutUrl = flow.logout_url;
  } catch (err) {
    if (isAlreadySignedOut(err)) {
      await clearBrowserAccountState();
      return;
    }
    throw err;
  }

  try {
    const response = await fetch(logoutUrl, { credentials: "include" });
    if (!response.ok && response.status !== 401 && response.status !== 403) {
      throw new Error(`logout request failed: ${response.status}`);
    }
  } catch (err) {
    if (!(await sessionIsGone(api))) {
      throw err;
    }
  }

  await clearBrowserAccountState();
}
