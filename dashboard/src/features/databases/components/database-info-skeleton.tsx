import {
  DatastoreConnectionsPreview,
  DatastoreMetadataPreview,
} from "@/common/components/datastore-overview-previews";
import { ReservedCardSkeleton } from "@/common/components/detail-skeletons";
import { PendingFrame, Region } from "@/common/components/skeleton-frame";
import { Skeleton } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import { NoPermissionCard } from "@/features/capabilities/components/no-permission-card";
import { useSettingsDenied } from "@/features/capabilities/hooks/use-settings-denied";

/**
 * A Postgres database's Info page before the database resolves (w3/m641):
 * its cards in its order (General, Connections, Credential Rotation,
 * Networking, the SQL console, then the danger zone's actions), each at the
 * ready card's bounds. For a role known to change neither, the credentials and
 * Networking are the no-permission cards the page draws (w6/448).
 */
export function DatabaseInfoSkeleton() {
  const { t } = useTranslations();
  const { denied } = useSettingsDenied();
  return (
    <PendingFrame route="database-info" className="space-y-6">
      <Region name="metadata">
        <DatastoreMetadataPreview kind="postgres" />
      </Region>
      <Region name="connection">
        <DatastoreConnectionsPreview kind="postgres" />
      </Region>
      {/* Credential Rotation and Networking for a typical database (its
          default credential, a stacked list below 1046 px and a table from
          there; the allow-all pair of rules), measured at a 390 px phone and at
          1440 px. Their deferred slots reserve the same. */}
      <Region name="credential-rotation">
        {denied ? (
          <NoPermissionCard title={t("databases.credentialsUnusableTitle")} />
        ) : (
          <ReservedCardSkeleton className="h-[379px] sm:h-[359px] min-[65.375rem]:h-[222px]" />
        )}
      </Region>
      <Region name="networking">
        {denied ? (
          <NoPermissionCard title={t("databases.networkingTitle")} />
        ) : (
          <ReservedCardSkeleton className="h-[890px] sm:h-[588px]" />
        )}
      </Region>
      {/* The mounted SQL console's height, measured: 439 px stacked at a
          390 px phone, 375 px from sm. Its deferred slot reserves the same. */}
      <Region name="sql-console">
        <ReservedCardSkeleton className="h-[439px] sm:h-[375px]" />
      </Region>
      {/* Delete, Restart and Suspend, at the ready buttons' widths (157,
          162 and 172 px): Suspend wraps to a second row below `sm`. */}
      <Region
        name="danger-zone"
        className="flex min-h-[5.25rem] flex-wrap items-center gap-3 sm:min-h-9"
      >
        <Skeleton className="h-9 w-[9.8125rem]" />
        <Skeleton className="h-9 w-[10.125rem]" />
        <Skeleton className="h-9 w-[10.75rem]" />
      </Region>
    </PendingFrame>
  );
}
