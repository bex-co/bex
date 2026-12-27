import { forgetTwoFactorSetupDismissal } from "@/features/workspaces/lib/two-factor-setup-dismissal";
import { forgetInviteDismissals } from "@/features/invites/invite-dismissal";
import { forgetSessionPanes } from "@/features/agent-sessions/hooks/use-session-pane";
import { forgetUpgradeClones } from "@/features/databases/lib/version-upgrade";
import { forgetSectionFilters } from "@/features/environments/lib/section-filter";
import { clearPersistedWorkspaceShape } from "@/features/workspaces/lib/selection";

/** The account that last signed in to this browser: what the browser keeps
 *  by an account's own ids and names is that account's. */
const LAST_ACCOUNT_KEY = "bex.lastAccount";

/**
 * Forget what this browser keeps, for all its tabs, by the ids and names of
 * the account last signed in here (docs/ADR012-auth.md § 8c-2): on its
 * sign-out, and on another account's sign-in after a session that expired.
 * The keys that stay are listed, each with its reason, in
 * __tests__/sign-out-storage.test.ts.
 */
export function forgetBrowserRecords(): void {
  // The dismissed 2FA setup reminder (w1/259) and invites (w10/m1104), as
  // Render's sign-out forgets them: the next account is reminded afresh and
  // offered its own invites.
  forgetTwoFactorSetupDismissal();
  forgetInviteDismissals();
  // The sheets of its agent sessions, its environments' filters and its
  // databases' upgrade clones.
  forgetSessionPanes();
  forgetSectionFilters();
  forgetUpgradeClones();
  // Its workspace's shape, which names the organization. The selection itself
  // stays, so the same person returns to the same workspace.
  clearPersistedWorkspaceShape();
  try {
    window.localStorage.removeItem(LAST_ACCOUNT_KEY);
  } catch {
    // Storage blocked: nothing was kept.
  }
}

/**
 * `account` is signed in to this browser now. The same account finds what the
 * browser kept for it, since a session that only expired costs a person
 * nothing; another account's records go first. With no last account named, the
 * records may be this one's, so they stay.
 */
export function holdBrowserToAccount(account: string): void {
  try {
    const last = window.localStorage.getItem(LAST_ACCOUNT_KEY);
    if (last === account) return;
    if (last) forgetBrowserRecords();
    window.localStorage.setItem(LAST_ACCOUNT_KEY, account);
  } catch {
    // Storage blocked: the browser keeps nothing for anyone.
  }
}
