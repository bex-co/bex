import { lazy, Suspense } from "react";
import { useNavigate, useRouter } from "@tanstack/react-router";
import { CardSkeleton } from "@/common/components/detail-skeletons";
import { DeferredMount } from "@/common/components/deferred-mount";
import { DatabaseMetadataCard } from "@/features/databases/components/database-metadata-card";
import { ConnectionInfoPanel } from "@/features/databases/components/connection-info-panel";
import { DatabaseDangerActions } from "@/features/databases/components/database-danger-actions";
import { DatastoreLogStreamSections } from "@/features/observability/components/datastore-log-stream-sections";
import { useDatabaseDetail } from "@/features/databases/lib/database-detail";
import { useMovedAnchorRedirect } from "@/features/databases/lib/database-pages";
import { useSettingsDenied } from "@/features/capabilities/hooks/use-settings-denied";
import {
  deriveStatus,
  databaseQueryBlock,
  isAvailable,
} from "@/features/databases/lib/status";
import { ReadReplicaInfoPage } from "@/features/databases/pages/read-replica-info-page";

const DatabaseCredentialsCard = lazy(() =>
  import("@/features/databases/components/database-credentials-card").then(
    (m) => ({ default: m.DatabaseCredentialsCard }),
  ),
);
const DatabaseNetworkingCard = lazy(() =>
  import("@/features/databases/components/database-networking-card").then(
    (m) => ({ default: m.DatabaseNetworkingCard }),
  ),
);
const SQLConsole = lazy(() =>
  import("@/features/databases/components/sql-console").then((m) => ({
    default: m.SQLConsole,
  })),
);

/** The credentials card's own anchor, Render's id for the card, and the
 *  Access control card's old one, which lands on it (w6/m1096). */
const CREDENTIALS_HASHES = [
  "credential-rotation",
  "credentials",
  "access-control",
] as const;

/**
 * A Postgres database's Info page, at its bare URL and at `/info`, as on
 * Render (w3/m641, docs/render-artifacts/postgres-dashboard.md). Render's Info
 * holds General, Connections, Credential Rotation, Networking and the delete
 * card (with Restart and Suspend), in that order; bex's General (its read
 * replicas, Datadog API Key and then its Connection Pool last, as Render's
 * General lists them, w3/116, w6/m1096, w6/m1098), Connections (with the
 * pooled URLs while pooling is on), Credential Rotation and Networking
 * (w6/m1096), its Log Stream section (w2/m1102) and danger zone follow it,
 * and its SQL console, which Render has no counterpart for, sits before the
 * danger zone. General and Connections keep the ids the old Overview gave
 * them, so their anchors still land on them; the two new cards take Render's
 * ids, and the Access control card's old `#access-control` lands on the
 * first (DATABASE_HASH_ALIASES). A read replica's id opens the replica's own
 * Info (ReadReplicaInfoPage, w6/m1158).
 */
export function DatabaseInfoPage() {
  const { database } = useDatabaseDetail();
  // A full load of an old Overview anchor whose card moved off Info
  // (`#recovery`, `#plan`, …), or of a read replica's old section on its
  // Postgres's Info, goes on to that card's page.
  useMovedAnchorRedirect(database.id);
  return database.primaryPostgresId ? (
    <ReadReplicaInfoPage />
  ) : (
    <PrimaryInfoPage />
  );
}

function PrimaryInfoPage() {
  const { database, refetch, lifecycle } = useDatabaseDetail();
  const navigate = useNavigate();
  const router = useRouter();
  const { denied } = useSettingsDenied();

  return (
    <>
      <section id="metadata" className="scroll-mt-6">
        <DatabaseMetadataCard
          database={database}
          onRenamed={() => void router.invalidate()}
          onChanged={() => void refetch()}
        />
      </section>
      <section id="connection" className="scroll-mt-6">
        {/* A revealed snapshot belongs to one pooling and default-credential
            state: when a pool toggle retires or mints the pooled URLs, or a
            credential rotation changes `defaultUser`, remount so the old URLs
            are no longer copyable and a fresh Reveal is required (w2/m307,
            w5/m1056). Renames and status polls keep it, and so does an access
            change: the card itself takes the external strings away with the
            last IP rule, and shows them from the first (w3-routine/288). */}
        <ConnectionInfoPanel
          key={`${database.id}:${database.poolerEnabled}:${database.defaultUser ?? ""}`}
          id={database.id}
          isPublic={database.public}
          poolerEnabled={database.poolerEnabled}
        />
      </section>
      {/* Each card's height for a typical database (its default credential;
          the allow-all pair of rules), measured at a 390 px phone and at
          1440 px, as DatabaseInfoSkeleton reserves them. The credentials turn
          from a stacked list into a table in a 1046 px window. A database not
          available, or a role that may change neither, gets a card of one
          line or none instead (w6/448). */}
      <section id="credential-rotation" className="scroll-mt-6">
        <DeferredMount
          hashId={CREDENTIALS_HASHES}
          minHeight="var(--credentials-reserve)"
          className={
            !isAvailable(database)
              ? "[--credentials-reserve:124px]"
              : denied
                ? "[--credentials-reserve:62px]"
                : "[--credentials-reserve:379px] sm:[--credentials-reserve:359px] min-[65.375rem]:[--credentials-reserve:222px]"
          }
        >
          <Suspense fallback={<CardSkeleton rows={2} />}>
            <DatabaseCredentialsCard
              database={database}
              onChanged={() => void refetch()}
            />
          </Suspense>
        </DeferredMount>
      </section>
      <section id="networking" className="scroll-mt-6">
        <DeferredMount
          hashId="networking"
          minHeight="var(--networking-reserve)"
          className={
            denied
              ? "[--networking-reserve:62px]"
              : "[--networking-reserve:890px] sm:[--networking-reserve:588px]"
          }
        >
          <Suspense fallback={<CardSkeleton rows={3} />}>
            <DatabaseNetworkingCard databaseId={database.id} />
          </Suspense>
        </DeferredMount>
      </section>
      <DatastoreLogStreamSections id={database.id} name={database.name} />
      <section id="sql-console" className="scroll-mt-6">
        {/* The mounted console's height (DatabaseInfoSkeleton's): 439 px
            stacked at a 390 px phone, 375 px from sm. */}
        <DeferredMount
          hashId="sql-console"
          minHeight="var(--sql-reserve)"
          className="[--sql-reserve:439px] sm:[--sql-reserve:375px]"
        >
          <Suspense fallback={<CardSkeleton rows={4} />}>
            <SQLConsole
              key={`sql-${database.id}`}
              id={database.id}
              blocked={databaseQueryBlock(deriveStatus(database).key)}
            />
          </Suspense>
        </DeferredMount>
      </section>
      <section id="danger-zone" className="scroll-mt-6">
        <DatabaseDangerActions
          database={database}
          onDeleted={() => void navigate({ to: "/", replace: true })}
          lifecycle={lifecycle}
        />
      </section>
    </>
  );
}
