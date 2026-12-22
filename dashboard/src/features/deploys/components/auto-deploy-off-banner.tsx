import { CirclePause } from "lucide-react";

import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@/common/components/ui/alert";
import { useTranslations } from "@/common/hooks/use-translations";

/**
 * Deploys-page manual-only banner (w10/m375, kept in w35/m1083): for a repo
 * whose pushes can't reach bex (`pushDeliveryMethod: "unavailable"`), deploys
 * are manual, as Render's are for a public Git URL, and no Auto-Deploy setting
 * can change that, so none is linked. Services whose owner turned Auto-Deploy
 * Off show no Deploys banner, matching Render's Deploys page (`HW`). A cron job
 * has no Deploy Hook, so its text names Manual Build (w3-routine/264).
 */
export function AutoDeployOffBanner({ cron }: { cron: boolean }) {
  const { t } = useTranslations();
  return (
    <Alert data-testid="auto-deploy-off-banner">
      <CirclePause aria-hidden="true" />
      <AlertTitle>{t("deploys.deploysManualTitle")}</AlertTitle>
      <AlertDescription>
        <p>
          {t(
            cron
              ? "deploys.deploysManualBodyCron"
              : "deploys.deploysManualBody",
          )}
        </p>
      </AlertDescription>
    </Alert>
  );
}
