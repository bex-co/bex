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
import {
  deriveStatus,
  databaseQueryBlock,
} from "@/features/databases/lib/status";
import { ReadReplicaInfoPage } from "@/features/databases/pages/read-replica-info-page";

const AccessControlPanel = lazy(() =>
  import("@/features/databases/components/access-control-panel").then((m) => ({
    default: m.AccessControlPanel,
  })),
);
const SQLConsole = lazy(() =>
  import("@/features/databases/components/sql-console").then((m) => ({
    default: m.SQLConsole,
  })),
);

/** `#access-control` plus Render's `#networking` alias (w3/133). */
const ACCESS_CONTROL_HASHES = ["access-control", "networking"] as const;

/**
 * A Postgres database's Info page, at its bare URL and at `/info`, as on
 * Render (w3/m641, docs/render-artifacts/postgres-dashboard.md). Render's Info
 * holds General, Connections, Credentials, Networking and the delete card
 * (with Restart and Suspend), in that order; bex's General (its read replicas,
 * Datadog API Key and then its Connection Pool last, as Render's General lists
 * them, w3/116, w6/m1096, w6/m1098), Connections (with the pooled URLs while pooling is on), Access
 * control (credentials and the IP allow list), its Log Stream section
 * (w2/m1102) and danger zone follow it, and its SQL console, which Render has
 * no counterpart for, sits before the danger zone. Each card keeps the id the
 * old Overview gave it, so its anchor still lands on it. A read replica's id
 * opens the replica's own Info (ReadReplicaInfoPage, w6/m1158).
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
        {/* A revealed snapshot belongs to one publication, pooling and
            default-credential state: when a confirmed access change flips
            `public`, a pool toggle retires or mints the pooled URLs, or a
            credential rotation changes `defaultUser`, remount so the old URLs
            are no longer copyable and a fresh Reveal is required (w4/222,
            w2/m307, w5/m1056). Renames and status polls keep it. */}
        <ConnectionInfoPanel
          key={`${database.id}:${database.public}:${database.poolerEnabled}:${database.defaultUser ?? ""}`}
          id={database.id}
          poolerEnabled={database.poolerEnabled}
        />
      </section>
      <section id="access-control" className="scroll-mt-6">
        <DeferredMount hashId={ACCESS_CONTROL_HASHES} minHeight={240}>
          <Suspense fallback={<CardSkeleton rows={3} />}>
            <AccessControlPanel
              database={database}
              onChanged={() => void refetch()}
            />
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
