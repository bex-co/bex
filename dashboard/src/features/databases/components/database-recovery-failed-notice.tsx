import { OctagonAlert } from "lucide-react";
import { useTranslations } from "@/common/hooks/use-translations";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { statusReasonLabel } from "@/features/databases/lib/labels";
import { deriveStatus } from "@/features/databases/lib/status";
import type { DatabaseDetailView } from "@/features/databases/types";

/**
 * Why a point-in-time recovery failed (w6/m731), at the top of its Info
 * page: the reason bex-api names, and Delete Database (the danger zone's
 * button at the bottom of the page), since a failed recovery never becomes
 * available and is removed to try again.
 */
export function DatabaseRecoveryFailedNotice({
  database,
}: {
  database: DatabaseDetailView;
}) {
  const { t } = useTranslations();
  if (deriveStatus(database).key !== "recoveryFailed") return null;
  const reasonKey = statusReasonLabel(database.statusReasonCode);
  const reason = reasonKey ? t(reasonKey) : database.statusReason;
  return (
    <div
      role="alert"
      className="flex items-start gap-3 rounded-lg border border-destructive/40 bg-destructive/10 px-4 py-3 text-sm"
    >
      <OctagonAlert
        aria-hidden="true"
        className="mt-0.5 size-4 shrink-0 text-destructive"
      />
      <div className="space-y-1">
        <p className="font-medium">{t("databases.recoveryFailedTitle")}</p>
        {reason ? <p>{reason}</p> : null}
        <p>
          {withNodes(
            {
              delete: (
                <a
                  href="#danger-zone"
                  className="font-medium underline underline-offset-2"
                >
                  {t("databases.dangerDelete")}
                </a>
              ),
            },
            (values) => t("databases.recoveryFailedDelete", values),
          )}
        </p>
      </div>
    </div>
  );
}
