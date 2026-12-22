import { lazy, Suspense } from "react";
import { createFileRoute } from "@tanstack/react-router";
import { DatabasePlanSkeleton } from "@/common/components/route-skeletons";
import { DatastorePlanPreview } from "@/common/components/datastore-plan-preview";
import { DatabaseHighAvailabilityPreview } from "@/common/components/datastore-overview-previews";
import { databasePageHead } from "@/features/databases/lib/database-page-head";
import { useDatabaseDetail } from "@/features/databases/lib/database-detail";
import { isFreeDatastorePlan } from "@/common/lib/datastore-plan";
import { ReadReplicaPlanNotice } from "@/features/databases/components/read-replica-pages";

const DatabasePlanSection = lazy(() =>
  import("@/features/databases/components/database-plan-section").then((m) => ({
    default: m.DatabasePlanSection,
  })),
);
const HAPanel = lazy(() =>
  import("@/features/databases/components/ha-panel").then((m) => ({
    default: m.HAPanel,
  })),
);

/**
 * A Postgres database's Plan page, Render's `/d/<id>/plan` (w3/m641): the
 * compute plan with Storage and Storage Autoscaling under it, then High
 * Availability (the switch and failover; the read replicas are on Info, as on
 * Render, w3/116), in Render's order. Render's `/upgrade` and
 * `/high-availability-upgrade` land here (databases.$databaseId.$.tsx). A read
 * replica runs its primary's plan: its `/plan` says so and links the
 * primary's, as Render's does (w6/m1158).
 */
export const Route = createFileRoute("/databases/$databaseId/plan")({
  head: databasePageHead("databases.navPlan"),
  component: RouteComponent,
  pendingComponent: DatabasePlanSkeleton,
});

function RouteComponent() {
  const { database, refetch } = useDatabaseDetail();
  if (database.primaryPostgresId) {
    return <ReadReplicaPlanNotice primaryId={database.primaryPostgresId} />;
  }
  return (
    <>
      <section id="plan" className="scroll-mt-6">
        <Suspense
          fallback={
            <DatastorePlanPreview
              kind="postgres"
              free={isFreeDatastorePlan(database.plan)}
            />
          }
        >
          <DatabasePlanSection
            database={database}
            onChanged={() => void refetch()}
          />
        </Suspense>
      </section>
      <section id="high-availability" className="scroll-mt-6">
        <Suspense fallback={<DatabaseHighAvailabilityPreview />}>
          <HAPanel database={database} refetch={refetch} />
        </Suspense>
      </section>
    </>
  );
}
