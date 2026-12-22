/**
 * The translation key for the Auto-Deploy row's source line, chosen by the
 * server's per-repo push-deliverability answer — the same predicate a deploy
 * trigger applies (lego/backend/internal/apps/pushdelivery.go). It replaces a
 * `connection.connected && /github\.com/` heuristic that promised "via the
 * GitHub app" for any github.com URL whenever the workspace had a connection at
 * all, including repos the installation does not grant, where GitHub never
 * sends a push event and no deploy ever fires (w6/m99).
 *
 * Everything else — `unknown` (GitHub unreachable), `none`, and the not-yet-
 * loaded first render — states the uncertainty rather than asserting a
 * mechanism in whichever direction happens to be wrong.
 *
 * A cron job's Settings has no Deploy Hook (w1/m1125), so its `unavailable`
 * line names the Deploys page's Manual Build instead. The row and its loading
 * frame both read this (w3-routine/264).
 */
export function autoDeployHintKey(
  pushDeliveryMethod: string | null | undefined,
  cron: boolean,
) {
  switch (pushDeliveryMethod) {
    case "github_app":
      return "services.autoDeployViaGitHub" as const;
    case "manual_webhook":
      return "services.autoDeployViaWebhook" as const;
    case "unavailable":
      return cron
        ? ("services.autoDeployUnavailableCron" as const)
        : ("services.autoDeployUnavailable" as const);
    default:
      return "services.autoDeployDeliveryUnknown" as const;
  }
}
