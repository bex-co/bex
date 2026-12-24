import { config } from "@/config/config";
import { releaseBrowserPush } from "@/features/notifications/lib/browser-push";

/** How long a sign-out waits for its audit report before going ahead. */
export const SIGN_OUT_REPORT_TIMEOUT_MS = 2000;

const RECORD_SIGN_OUT = "mutation RecordSignOut { recordSignOut }";
// The browser goes last, so a refusal to unregister it costs no audit row.
const RECORD_SIGN_OUT_AND_UNREGISTER =
  "mutation RecordSignOut($browserId: String!) { recordSignOut unregisterNotificationWebPushSubscription(browserId: $browserId) }";

/**
 * Tell bex-api the member is signing out, while the session still exists, so
 * each of their workspaces' audit logs records Render's `LogoutEvent`
 * (w9/m452). Kratos ends the session without telling bex-api, so this report
 * is the only record of it. The same request unregisters a browser that gets
 * the account's alerts, which also needs the session.
 *
 * Best effort: it never throws and never waits past
 * `SIGN_OUT_REPORT_TIMEOUT_MS`, so a failing report never keeps anyone signed
 * in. A plain request, not the Apollo client, whose 401 handling would
 * redirect a deleted account mid-sign-out and whose cache is about to be
 * cleared.
 */
export async function reportSignOut(): Promise<void> {
  const browserId = releaseBrowserPush();
  try {
    const res = await fetch(config.apiUrl, {
      method: "POST",
      credentials: "include",
      headers: { "content-type": "application/json" },
      body: JSON.stringify(
        browserId === null
          ? { query: RECORD_SIGN_OUT }
          : {
              query: RECORD_SIGN_OUT_AND_UNREGISTER,
              variables: { browserId },
            },
      ),
      signal: AbortSignal.timeout(SIGN_OUT_REPORT_TIMEOUT_MS),
    });
    await res.body?.cancel();
  } catch {
    // The sign-out goes ahead without its row.
  }
}
