import { withSupport } from "@/common/lib/with-support";
import { useTranslations } from "@/common/hooks/use-translations";

/**
 * Render's logical-replication guidance on the Connections card
 * (render.com/docs/postgresql-logical-replication, w34/m541, m542): off by
 * default, enabled on request for a Pro workspace and a database with at
 * least 10 GB, after which the user publishes with CREATE PUBLICATION … FOR
 * TABLE and subscribers use the external URL, or, enabled as a subscriber,
 * runs CREATE SUBSCRIPTION itself (support creates it on PostgreSQL 15 and
 * older). Static copy, so the route-pending preview renders the same block
 * and the card keeps its height.
 *
 * "contact support" opens a mail to bex's support (w2/m1124): Render asks the
 * request to name the database, the role subscribers use, the schemas they
 * read and whether to publish all tables, so the mail already asks for those
 * four, with the database's `dpg-` id in its subject when the card knows it.
 */
export function LogicalReplicationNote({
  databaseId,
}: {
  databaseId?: string;
}) {
  const { t } = useTranslations();
  const request = databaseId
    ? {
        subject: t("databases.logicalReplicationRequestSubject", {
          id: databaseId,
        }),
        body: t("databases.logicalReplicationRequestBody", { id: databaseId }),
      }
    : {};
  return (
    <div className="space-y-1 border-t pt-4">
      <p className="text-sm font-medium">
        {t("databases.connLogicalReplicationTitle")}
      </p>
      <p className="text-xs text-muted-foreground">
        {withSupport(
          (values) => t("databases.connLogicalReplicationBody", values),
          request,
        )}
      </p>
    </div>
  );
}
