import type { getClient } from "@/common/apollo/client";
import type { Session } from "@ory/client-fetch";

export type RouterContext = {
  client: ReturnType<typeof getClient>;
  session?: Session | null;
  /** Workspace selection persisted in a cookie so SSR and hydration agree. */
  workspaceId?: string | null;
  /** The root's session fetch found a live aal1 session owing a second factor
   * (`session_aal2_required`) — `requireAuth` sends those users to the login
   * page's step-up rather than to a sign-in form (docs/ADR012-auth.md § MFA). */
  aal2Required?: boolean;
  /** The root's session fetch could not tell whether anyone is signed in.
   * `session` is null then, and `requireAuth` shows a retry page instead of
   * reading that as signed out (w39/m3). */
  sessionUnknown?: boolean;
};
