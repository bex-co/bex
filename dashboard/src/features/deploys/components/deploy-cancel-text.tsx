import { Link } from "@tanstack/react-router";
import { useTranslations } from "@/common/hooks/use-translations";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { cn } from "@/common/lib/utils/utils";
import type { ServiceBase } from "@/features/services/lib/service-base";
import type { DeployUser } from "../hooks/use-deploy";
import type { DeployReasonTemplate } from "../lib/deploy-reason";
import { CanceledBy } from "./deploy-notices";
import { DeployFailureReason } from "./deploy-failure-reason";

/**
 * Render's CancelReasonText under a canceled Deploys row (w4/m994): the person
 * who canceled it ("Canceled by you", or their avatar and email, "via API" for
 * a key), "Canceled when [the deploy] started" naming the newer deploy that
 * superseded it, and the suspended sentence. A cancel that names none of
 * these keeps the reason's own sentence.
 */
export function DeployCancelText({
  serviceId,
  base,
  canceledBy,
  viaApi,
  reason,
  template,
  className,
}: {
  serviceId: string;
  /** The service tab's route base (useServiceBase). */
  base: ServiceBase;
  canceledBy: DeployUser | null;
  viaApi: boolean;
  reason: string;
  template: DeployReasonTemplate | null;
  className?: string;
}) {
  const { t } = useTranslations();
  if (canceledBy) {
    return (
      <div className={cn("text-xs text-muted-foreground", className)}>
        <CanceledBy user={canceledBy} viaApi={viaApi} />
      </div>
    );
  }
  const newer = template?.params.deploy;
  if (template?.code === "superseded_by" && newer) {
    return (
      <p className={cn("text-xs text-muted-foreground", className)}>
        {withNodes(
          {
            deploy: (
              <Link
                to={`${base}/$serviceId/deploys/$deployId`}
                params={{ serviceId, deployId: newer }}
                className="relative z-10 font-mono underline underline-offset-2 hover:text-foreground"
              >
                {newer}
              </Link>
            ),
          },
          (values) => t("deploys.listCanceledWhenStarted", values),
        )}
      </p>
    );
  }
  if (template?.code === "superseded_by_newer_release") {
    return (
      <p className={cn("text-xs text-muted-foreground", className)}>
        {t("deploys.listCanceledWhenNewerStarted")}
      </p>
    );
  }
  return (
    <DeployFailureReason
      reason={reason}
      template={template}
      tone="neutral"
      className={className}
    />
  );
}
