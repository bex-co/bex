import { Link } from "@tanstack/react-router";
import { useTranslations } from "@/common/hooks/use-translations";
import { withNodes } from "@/common/lib/i18n-placeholder";

const LINK_CLASS = "text-foreground underline underline-offset-2";

/**
 * A read replica's `/plan` (and `/high-availability-upgrade`, which lands
 * there), Render's one centred line for a replica (w6/m1158): a replica runs
 * its primary's plan, so the line sends the reader to the primary's Plan.
 */
export function ReadReplicaPlanNotice({ primaryId }: { primaryId: string }) {
  const { t } = useTranslations();
  const link = (
    <Link
      to="/databases/$databaseId/plan"
      params={{ databaseId: primaryId }}
      className={LINK_CLASS}
    >
      {t("databases.replicaPlanNoticeLink")}
    </Link>
  );
  return (
    <p className="text-center text-sm text-muted-foreground">
      {withNodes({ link }, (values) =>
        t("databases.replicaPlanNotice", values),
      )}
    </p>
  );
}

/** A read replica's `/recovery`, Render's line for a replica (w6/m1158). */
export function ReadReplicaRecoveryNotice() {
  const { t } = useTranslations();
  return (
    <p className="text-center text-sm text-muted-foreground">
      {t("databases.replicaRecoveryNotice")}
    </p>
  );
}
