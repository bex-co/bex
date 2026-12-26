import { Link } from "@tanstack/react-router";
import { ArrowRight } from "lucide-react";
import { Badge } from "@/common/components/ui/badge";
import { Skeleton } from "@/common/components/ui/skeleton";
import {
  DatastoreConnectMenu,
  DatastoreHeaderActions,
} from "@/common/components/datastore-connect-menu";
import {
  DATASTORE_UPGRADE_LINK_CLASS,
  isFreeDatastorePlan,
} from "@/common/lib/datastore-plan";
import { useTranslations } from "@/common/hooks/use-translations";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { useConnectionRevealGate } from "@/features/capabilities/hooks/use-connection-reveal-gate";
import { fetchConnectionInfo } from "@/features/databases/hooks/use-connection-info";
import { useDatabaseInstanceTypes } from "@/features/databases/hooks/use-database-instance-types";
import type { DatabaseDetailView } from "@/features/databases/types";

/** bex's Postgres docs, where Render's View docs opens its own. */
const DOCS_HREF = "https://bex.co/docs/platform/postgres";

/**
 * A database's plan in its header, opening the Plan page, as Render's plan
 * badge opens `/plan` (w3/m675). Its name comes from the plan catalogue. On a
 * Free plan, Render adds "Upgrade your instance" with a forward arrow going to
 * the same Plan page (w3/133).
 */
export function DatabasePlanBadge({
  database,
}: {
  database: Pick<DatabaseDetailView, "id" | "plan">;
}) {
  const { t } = useTranslations();
  const { instanceTypes, error } = useDatabaseInstanceTypes();
  if (!database.plan) return null;
  const name = instanceTypes.find((it) => it.id === database.plan)?.name;
  const isFree = isFreeDatastorePlan(database.plan, name);
  const badge =
    // Until the catalogue answers, the badge holds its place: the server
    // render and the first paint have no catalogue yet, and the raw id would
    // flash. A failed catalogue, or a plan missing from it, shows the id.
    !name && instanceTypes.length === 0 && !error ? (
      <Skeleton aria-hidden="true" className="h-[22px] w-14 rounded-full" />
    ) : (
      <Link
        to="/databases/$databaseId/plan"
        params={{ databaseId: database.id }}
        // A 46 px target around the 22 px badge, as the service header's.
        className="relative flex shrink-0 after:absolute after:-inset-x-1 after:-inset-y-3 after:content-['']"
      >
        <Badge variant="outline" className="hover:bg-accent">
          {name ?? database.plan}
        </Badge>
      </Link>
    );
  return (
    <>
      {badge}
      {isFree ? (
        <Link
          to="/databases/$databaseId/plan"
          params={{ databaseId: database.id }}
          className={DATASTORE_UPGRADE_LINK_CLASS}
        >
          {t("common.datastoreUpgradeInstance")}
          <ArrowRight className="size-3.5 shrink-0" aria-hidden="true" />
        </Link>
      ) : null}
    </>
  );
}

/**
 * A database header's View docs and Connect, Render's two actions. A read
 * replica's Connect reveals the replica's own URLs; its IP rules are its
 * Postgres's, on the Postgres's Info (w6/m1158).
 */
export function DatabaseHeaderActions({
  database,
}: {
  database: Pick<DatabaseDetailView, "id" | "public" | "primaryPostgresId">;
}) {
  const { t } = useTranslations();
  const gate = useConnectionRevealGate("database", database.id);
  // The CA download is on Info's Connections card, not in the menu.
  const connectionsLink = (
    <Link
      to="/databases/$databaseId/info"
      params={{ databaseId: database.id }}
      hash="connection"
      className="text-foreground underline underline-offset-2"
    >
      {t("databases.connTitle")}
    </Link>
  );
  return (
    <DatastoreHeaderActions docsHref={DOCS_HREF}>
      <DatastoreConnectMenu
        id={database.id}
        // The Info card's own read, never another.
        readValues={fetchConnectionInfo}
        copy={{
          internalTitle: t("databases.connectInternalTitle"),
          externalTitle: t("databases.connectExternalTitle"),
          cliTitle: t("databases.connectCliTitle"),
          internalDocsHref: `${DOCS_HREF}#retrieve-connection-details`,
          externalDocsHref: `${DOCS_HREF}#restrict-access-and-manage-capacity`,
          copied: t("databases.copied"),
          copyError: t("databases.copyError"),
        }}
        externalOpen={database.public}
        certificateNotes={{
          pending: {
            title: t("databases.connCertPendingTitle"),
            body: withNodes({ link: connectionsLink }, (values) =>
              t("databases.connectCertPendingBody", values),
            ),
          },
          failed: {
            title: t("databases.connCertFailedTitle"),
            body: withNodes({ link: connectionsLink }, (values) =>
              t("databases.connectCertFailedBody", values),
            ),
          },
        }}
        cliCommand={`bex psql ${database.id}`}
        networkingLink={
          // The IP rules are on Info's Networking card, which Render's note
          // links as `#networking` too (w6/m1096).
          <Link
            to="/databases/$databaseId/info"
            params={{ databaseId: database.primaryPostgresId ?? database.id }}
            hash="networking"
            className="text-foreground underline underline-offset-2"
          >
            {t("databases.networkingTitle")}
          </Link>
        }
        disabled={gate.disabled}
        disabledReason={gate.reason}
      />
    </DatastoreHeaderActions>
  );
}
