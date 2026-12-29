import { lazy, Suspense } from "react";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { titleLoaderFetchPolicy } from "@/common/lib/document-head";
import { prefetchInParallel } from "@/common/lib/prefetch";
import { DatabaseRecoverySkeleton } from "@/common/components/route-skeletons";
import { RecoveryPanelSkeleton } from "@/features/databases/components/recovery-panel-skeleton";
import { DatabaseStorageAlert } from "@/features/databases/components/database-storage-alert";
import { databasePageHead } from "@/features/databases/lib/database-page-head";
import { useDatabaseDetail } from "@/features/databases/lib/database-detail";
import { deriveStatus } from "@/features/databases/lib/status";
import { readReplicaPrimaryId } from "@/features/databases/lib/read-replicas";
import { ReadReplicaRecoveryNotice } from "@/features/databases/components/read-replica-pages";

const RecoveryPanel = lazy(() =>
  import("@/features/databases/components/recovery-panel").then((m) => ({
    default: m.RecoveryPanel,
  })),
);

export interface DatabaseRecoverySearch {
  restore?: true;
}

/**
 * A Postgres database's Recovery page, Render's `/d/<id>/recovery`:
 * point-in-time recovery and exports (w3/m641). Render's almost-full warning
 * sits under its title, before Export (w3/m656); bex's one card holds both,
 * so the warning leads it. `?restore=true` (Render's
 * `/d/<id>/recovery/new/database`, w3/148) opens the restore dialog on
 * arrival.
 *
 * The loader reads the recovery window and backups the panel opens on
 * (w36/m1149), which every role that may read the database may read. Not the
 * exports, which need more (`can_view_sensitive`) and which the panel reads
 * only once recovery is known to be enabled. A read replica has no backups of
 * its own: its page says so, as Render's does, and reads nothing (w6/m1158).
 */
export const Route = createFileRoute("/databases/$databaseId/recovery")({
  head: databasePageHead("databases.navRecovery"),
  component: RouteComponent,
  pendingComponent: DatabaseRecoverySkeleton,
  loader: ({ context, params, cause }) =>
    readReplicaPrimaryId(params.databaseId)
      ? undefined
      : prefetchInParallel([
          () =>
            import("@/graphql/documents/DatabaseRecoveryInfoDocument").then(
              ({ DatabaseRecoveryInfoDocument }) =>
                context.client.query({
                  query: DatabaseRecoveryInfoDocument,
                  variables: { id: params.databaseId },
                  fetchPolicy: titleLoaderFetchPolicy(cause),
                  errorPolicy: "none",
                }),
            ),
        ]),
  validateSearch: (
    search: Record<string, unknown>,
  ): DatabaseRecoverySearch => ({
    restore:
      search.restore === true || search.restore === "true" ? true : undefined,
  }),
});

function RouteComponent() {
  const { database } = useDatabaseDetail();
  return database.primaryPostgresId ? (
    <ReadReplicaRecoveryNotice />
  ) : (
    <DatabaseRecovery />
  );
}

function DatabaseRecovery() {
  const { database } = useDatabaseDetail();
  const { restore } = Route.useSearch();
  const navigate = useNavigate();
  const clearRestore = restore
    ? () => {
        void navigate({
          to: "/databases/$databaseId/recovery",
          params: { databaseId: database.id },
          search: {},
          replace: true,
        });
      }
    : undefined;
  return (
    <>
      <DatabaseStorageAlert database={database} />
      <section id="recovery" className="scroll-mt-6">
        <Suspense
          fallback={
            <RecoveryPanelSkeleton
              backupsEnabled={database.backupsEnabled !== false}
              exportScope={database.databaseName ?? null}
            />
          }
        >
          <RecoveryPanel
            id={database.id}
            status={deriveStatus(database).key}
            databaseName={database.databaseName}
            backupsEnabled={database.backupsEnabled}
            statusReasonCode={database.statusReasonCode}
            initialRestoreOpen={restore === true}
            onRestoreClose={clearRestore}
          />
        </Suspense>
      </section>
    </>
  );
}
