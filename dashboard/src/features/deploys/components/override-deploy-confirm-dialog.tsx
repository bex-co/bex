import { Link } from "@tanstack/react-router";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { useTranslations } from "@/common/hooks/use-translations";
import { withNodes } from "@/common/lib/i18n-placeholder";
import type { ServiceBase } from "@/features/services/lib/service-base";

export interface OverrideDeployConfirmDialogProps {
  open: boolean;
  /** Route base of the target service (`/services` or `/static`). */
  serviceBase: ServiceBase;
  serviceId: string;
  /** The in-progress deploy that confirming will cancel. */
  deployId: string;
  onClose: () => void;
  onConfirm: () => void;
}

/**
 * Render's "Cancel in-progress deploy?" confirmation modal (bundle `Qle` /
 * `confirmThenDeploy`, w4/m993, w35/m1082): shown under the Override
 * Overlapping Deploy Policy whenever a deploy click would cancel a running
 * deploy, both in a service's Manual Deploy menu and in a Build Source's
 * Services tab row actions.
 */
export function OverrideDeployConfirmDialog({
  open,
  serviceBase,
  serviceId,
  deployId,
  onClose,
  onConfirm,
}: OverrideDeployConfirmDialogProps) {
  const { t } = useTranslations();
  return (
    <ConfirmDialog
      open={open}
      onOpenChange={(next) => !next && onClose()}
      title={t("services.deployCancelTitle")}
      description={
        <span className="block space-y-2">
          <span className="block">
            {withNodes(
              {
                deploy: (
                  <Link
                    to={`${serviceBase}/$serviceId/deploys/$deployId`}
                    params={{ serviceId, deployId }}
                    className="underline underline-offset-2"
                  >
                    {t("services.deployCancelDeployLink")}
                  </Link>
                ),
              },
              (values) => t("services.deployCancelBody", values),
            )}
          </span>
          <span className="block">
            {withNodes(
              {
                policy: (
                  <Link
                    to="/workspace/settings"
                    hash="overlapping-deploy-policy"
                    className="underline underline-offset-2"
                  >
                    {t("services.deployCancelPolicyLink")}
                  </Link>
                ),
              },
              (values) => t("services.deployCancelPolicy", values),
            )}
          </span>
        </span>
      }
      cancelLabel={t("services.deployCancelNeverMind")}
      confirmLabel={t("services.deployCancelConfirm")}
      destructive={false}
      onConfirm={onConfirm}
    />
  );
}
