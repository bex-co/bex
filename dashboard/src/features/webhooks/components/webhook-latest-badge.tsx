import { Badge } from "@/common/components/ui/badge";
import { useTranslations } from "@/common/hooks/use-translations";
import type { WebhookEndpointView } from "@/features/webhooks/types";

/** How an endpoint's newest completed delivery attempt went. */
export function WebhookLatestBadge({
  entry: { latestStatus, latestParentStatus },
}: {
  entry: Pick<WebhookEndpointView, "latestStatus" | "latestParentStatus">;
}) {
  const { t } = useTranslations();
  if (latestStatus === "delivered")
    return <Badge variant="success">{t("webhooks.latestDelivered")}</Badge>;
  if (latestStatus !== "failed")
    return <Badge variant="secondary">{t("webhooks.latestNever")}</Badge>;
  return latestParentStatus === "pending" ? (
    <Badge variant="secondary">{t("webhooks.latestRetrying")}</Badge>
  ) : (
    <Badge variant="destructive">{t("webhooks.latestFailed")}</Badge>
  );
}
