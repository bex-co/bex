import { useTranslations } from "@/common/hooks/use-translations";
import { MetadataList } from "@/common/components/metadata-list";
import { dataCenterLabel } from "@/common/lib/data-center";
import { StatusWithReason } from "@/common/components/status-with-reason";
import { RelativeAge } from "@/common/components/relative-time";
import { DatabaseConnectionPoolField } from "@/features/databases/components/database-connection-pool-field";
import { DatabaseDatadogField } from "@/features/databases/components/database-datadog";
import { DatabaseExpiryValue } from "@/features/databases/components/database-expiry";
import { DatabaseNameRow } from "@/features/databases/components/database-name-row";
import {
  DatabasePrimaryField,
  DatabaseReadReplicas,
} from "@/features/databases/components/database-read-replicas";
import { DatabaseVersionValue } from "@/features/databases/components/database-upgrade-notices";
import {
  isSuspendedReason,
  statusLabel,
  statusReasonLabel,
} from "@/features/databases/lib/labels";
import { useDatabaseInstanceTypes } from "@/features/databases/hooks/use-database-instance-types";
import { deriveStatus } from "@/features/databases/lib/status";
import type { DatabaseDetailView } from "@/features/databases/types";

/**
 * The Info page's General card, titled as Render's (w6/m1096). It lives beside
 * the database's other building blocks (name row, version value, status
 * badge, panels) rather than inline in the route, so it can be rendered on its
 * own in a test — mirrors keyvalue's KeyValueMetadataCard. Its facts are
 * followed by the read replicas (w3/116), the Datadog API Key switch
 * (w6/m1098) and then the Connection Pool switch, as Render's General card
 * ends with Read Replicas, …, Datadog API Key and Connection Pool.
 *
 * A read replica's General is Render's for a replica (w6/m1158): its name is
 * a fact, since it is part of the replica's id; its plan is on the Postgres
 * Instance card and it has no standby of its own; **Primary** links its
 * Postgres where a primary lists its replicas; there is no Datadog API Key;
 * and its Connection Pool switch shows the primary's setting, read only.
 */
export function DatabaseMetadataCard({
  database,
  primaryName,
  onRenamed,
  onChanged,
}: {
  database: DatabaseDetailView;
  /** A read replica's Postgres's name, once read. */
  primaryName?: string | null;
  onRenamed: () => void;
  /** Called after a connection-pool or Datadog change is accepted, to re-read
   *  the page. */
  onChanged: () => void;
}) {
  const { t } = useTranslations();
  const primaryId = database.primaryPostgresId ?? null;
  const { instanceTypes } = useDatabaseInstanceTypes();
  // Cache-first catalog: fall back to the plan id while it is empty.
  const planName =
    instanceTypes.find((it) => it.id === database.plan)?.name ?? database.plan;
  // Only beside "Unavailable" and "Recovery Failed" (w6/m731): the list query
  // refreshes the cached status without the reason, so a recovered database
  // could still hold a stale one. The shrink refusal names the allocated
  // size, which diskSizeGB reports.
  const reasonKey = statusReasonLabel(database.statusReasonCode);
  // An expired free database (w8/m126) and a full one (w6/m730) are
  // suspended with their own reasons.
  const statusKey = deriveStatus(database).key;
  const reason =
    statusKey === "unavailable" ||
    statusKey === "recoveryFailed" ||
    (statusKey === "suspended" && isSuspendedReason(database.statusReasonCode))
      ? reasonKey
        ? t(reasonKey, { size: database.diskSizeGB ?? "" })
        : database.statusReason
      : null;
  return (
    <MetadataList
      title={t("databases.metaTitle")}
      lead={
        primaryId ? undefined : (
          <DatabaseNameRow database={database} onRenamed={onRenamed} />
        )
      }
      footer={
        <>
          {primaryId ? (
            <DatabasePrimaryField id={primaryId} name={primaryName} />
          ) : (
            <>
              <DatabaseReadReplicas database={database} />
              <DatabaseDatadogField database={database} onChanged={onChanged} />
            </>
          )}
          <DatabaseConnectionPoolField
            database={database}
            onChanged={onChanged}
          />
        </>
      }
      rows={[
        ...(primaryId
          ? [{ label: t("databases.fieldName"), value: database.name }]
          : []),
        // The same label the header badge shows: a suspended instance still
        // reports status "available", so the raw value contradicted the badge
        // beside it (w1/m159, from w1/085).
        {
          label: t("databases.metaStatus"),
          value: (
            <StatusWithReason
              status={t(statusLabel(database))}
              reason={reason}
            />
          ),
        },
        ...(primaryId
          ? []
          : [{ label: t("databases.metaPlan"), value: planName ?? "—" }]),
        {
          label: t("databases.metaVersion"),
          // Render's version value links its guided upgrade page (w3/m676).
          value: <DatabaseVersionValue database={database} />,
        },
        {
          label: t("databases.metaDatabaseName"),
          value: database.databaseName ?? "—",
        },
        {
          label: t("databases.metaDatabaseUser"),
          // The user to connect as: the current default login, which a
          // credential rotation moves off the create-time owner (w4/610).
          value: database.defaultUser ?? database.databaseUser ?? "—",
        },
        {
          label: t("databases.metaStorage"),
          value: database.diskSizeGB ? `${database.diskSizeGB} GB` : "—",
        },
        ...(primaryId
          ? []
          : [
              {
                label: t("databases.metaHighAvailability"),
                value: database.highAvailabilityEnabled
                  ? t("databases.yes")
                  : t("databases.no"),
              },
            ]),
        {
          label: t("databases.metaPublic"),
          value: database.public ? t("databases.yes") : t("databases.no"),
        },
        // Render shows external connection details only when public access is
        // on; the backend sends "" (not null) for a private database (w6/052),
        // so gate on truthiness and omit the row entirely — the data-center-row
        // pattern below.
        ...(database.externalHost
          ? [
              {
                label: t("databases.metaExternalHost"),
                value: database.externalHost,
              },
            ]
          : []),
        // Where it runs (ADR128), in place of Render's Region row: every
        // region maps to bex's one data center (w10/m1021).
        ...(database.dataCenter
          ? [
              {
                label: t("common.dataCenterLabel"),
                value: dataCenterLabel(database.dataCenter, t),
              },
            ]
          : []),
        {
          label: t("databases.metaCreated"),
          value: <RelativeAge value={database.createdAt} />,
        },
        // Free databases only: paid plans never expire (w8/m126).
        ...(database.expiresAt
          ? [
              {
                label: t("databases.metaExpires"),
                value: (
                  <DatabaseExpiryValue
                    databaseId={database.id}
                    expiresAt={database.expiresAt}
                  />
                ),
              },
            ]
          : []),
      ]}
    />
  );
}
