import { useState } from "react";
import { useMutation } from "@apollo/client/react";
import { useNavigate, useRouter } from "@tanstack/react-router";
import { Loader2, RotateCw, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/common/components/ui/button";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { ProtectedConfirmationDialog } from "@/common/components/protected-confirmation-dialog";
import { useTranslations } from "@/common/hooks/use-translations";
import { mutationErrorMessage } from "@/common/lib/graphql-error";
import { SetDatabaseReadReplicasDocument } from "@/graphql/definitions";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
import { ConnectionInfoPanel } from "@/features/databases/components/connection-info-panel";
import { DatabaseMetadataCard } from "@/features/databases/components/database-metadata-card";
import { useDatabase } from "@/features/databases/hooks/use-database";
import type { UseDatabaseLifecycleResult } from "@/features/databases/hooks/use-database-lifecycle";
import { useDatabaseInstanceTypes } from "@/features/databases/hooks/use-database-instance-types";
import { useDatabaseDetail } from "@/features/databases/lib/database-detail";
import { isSuspended } from "@/features/databases/lib/status";
import type { DatabaseDetailView } from "@/features/databases/types";
import { DatastoreLogStreamSections } from "@/features/observability/components/datastore-log-stream-sections";
import {
  formatInstanceCPU,
  formatInstanceMemory,
} from "@/features/services/lib/instance-type";

/**
 * A read replica's Info page, at `/databases/<replica id>` and its `/info`,
 * as Render draws a replica's (w6/m1158,
 * docs/render-artifacts/postgres-dashboard.md § Read replica pages): General
 * (its Name, renamed by its own id (w6/m1160), **Primary** and the read-only
 * Connection Pool switch), the replica's **Postgres Instance** card
 * (`#postgres-instance`), **Connections** with the
 * replica's own URLs, its own **Log Stream** section, and the delete card
 * with Delete Replica and Restart Replica. A replica has no credentials or
 * networking of its own (its Postgres's are on the Postgres's Info), no SQL
 * console and no Suspend.
 */
export function ReadReplicaInfoPage() {
  const { database, refetch, lifecycle } = useDatabaseDetail();
  const router = useRouter();
  const primaryId = database.primaryPostgresId ?? "";
  // The Postgres's name for Primary and its replica set for Delete Replica:
  // the same cache-first read its own pages make, without a second poll.
  const { database: primary } = useDatabase(primaryId, { poll: false });

  return (
    <>
      <section id="metadata" className="scroll-mt-6">
        <DatabaseMetadataCard
          database={database}
          primaryName={primary?.name}
          onRenamed={() => void router.invalidate()}
          onChanged={() => void refetch()}
        />
      </section>
      <section id="postgres-instance" className="scroll-mt-6">
        <ReadReplicaInstanceCard database={database} />
      </section>
      <section id="connection" className="scroll-mt-6">
        <ConnectionInfoPanel
          key={`${database.id}:${database.poolerEnabled}`}
          id={database.id}
          // Its Postgres's: bex-api answers the primary's on the replica.
          isPublic={database.public}
          poolerEnabled={database.poolerEnabled}
        />
      </section>
      <DatastoreLogStreamSections
        id={database.id}
        name={database.name}
        inheritFrom={primaryId}
      />
      <section id="danger-zone" className="scroll-mt-6">
        <ReadReplicaDangerActions
          database={database}
          primary={primary}
          lifecycle={lifecycle}
        />
      </section>
    </>
  );
}

/**
 * Render's replica-only Postgres Instance card: the compute plan the replica
 * runs, which is always its primary's, and why it cannot be changed here.
 */
function ReadReplicaInstanceCard({
  database,
}: {
  database: Pick<DatabaseDetailView, "plan" | "diskSizeGB">;
}) {
  const { t } = useTranslations();
  const { instanceTypes } = useDatabaseInstanceTypes();
  const plan = instanceTypes.find((it) => it.id === database.plan);
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("databases.replicaInstanceTitle")}</CardTitle>
      </CardHeader>
      <CardContent className="space-y-3">
        <div className="flex flex-col gap-2 sm:flex-row sm:items-baseline sm:justify-between">
          <span className="text-sm font-medium">
            {t("databases.replicaComputePlan")}
          </span>
          <span className="flex flex-wrap items-baseline gap-x-3 gap-y-1 text-sm text-muted-foreground">
            <span className="font-semibold text-foreground">
              {plan?.name ?? database.plan ?? "—"}
            </span>
            {plan ? (
              <>
                <span>{formatInstanceMemory(plan.memory)} RAM</span>
                <span>{formatInstanceCPU(plan.cpu)}</span>
              </>
            ) : null}
            {database.diskSizeGB ? (
              <span>
                {database.diskSizeGB} GB {t("databases.metaStorage")}
              </span>
            ) : null}
          </span>
        </div>
        <p className="text-sm text-muted-foreground">
          {t("databases.replicaComputePlanNote")}
        </p>
      </CardContent>
    </Card>
  );
}

/**
 * Render's delete card for a replica: Delete Replica and Restart Replica. A
 * replica is deleted by leaving its Postgres's replica set, the write bex-api
 * takes for it (setDatabaseReadReplicas on the Postgres), after which the page
 * returns to the Postgres, as Render's does. A restart restarts this replica
 * alone (w5/m1055).
 */
function ReadReplicaDangerActions({
  database,
  primary,
  lifecycle,
}: {
  database: DatabaseDetailView;
  primary: DatabaseDetailView | null;
  lifecycle: UseDatabaseLifecycleResult;
}) {
  const { t } = useTranslations();
  const navigate = useNavigate();
  const { denied: createDenied, reason: createReason } =
    useCapabilityGate("canCreate");
  const { denied: operateDenied, reason: operateReason } =
    useCapabilityGate("canOperate");
  const [setReplicas, { loading: deleting }] = useMutation(
    SetDatabaseReadReplicasDocument,
  );
  const [confirm, setConfirm] = useState<"delete" | "restart" | null>(null);
  const [protectedConfirmation, setProtectedConfirmation] = useState<
    string | null
  >(null);
  const restarting = lifecycle.pending?.id === database.id;
  const suspended = isSuspended(database);
  const primaryId = database.primaryPostgresId ?? "";

  async function handleDelete() {
    if (!primary) return;
    try {
      await setReplicas({
        variables: {
          id: primaryId,
          readReplicas: primary.readReplicas
            .filter((r) => r.name !== database.name)
            .map((r) => ({ name: r.name })),
        },
      });
    } catch (err) {
      toast.error(
        mutationErrorMessage(
          err,
          t("databases.haRemoveReplicaError", { name: database.name }),
        ),
      );
      return;
    }
    toast.success(
      t("databases.haRemoveReplicaSuccess", { name: database.name }),
    );
    setConfirm(null);
    void navigate({
      to: "/databases/$databaseId/info",
      params: { databaseId: primaryId },
      replace: true,
    });
  }

  async function handleRestart(confirmation?: string) {
    const result = confirmation
      ? await lifecycle.run("restart", database, confirmation)
      : await lifecycle.run("restart", database);
    setConfirm(null);
    if (result.status === "confirmation_required") {
      setProtectedConfirmation(result.confirmation);
    } else if (result.status === "success") {
      setProtectedConfirmation(null);
    }
  }

  return (
    <div className="flex flex-wrap items-center gap-3">
      <PermissionTooltip reason={createReason}>
        <Button
          variant="destructive"
          disabled={createDenied || deleting || !primary}
          onClick={() => setConfirm("delete")}
        >
          {deleting ? <Loader2 className="animate-spin" /> : <Trash2 />}
          {t("databases.replicaDelete")}
        </Button>
      </PermissionTooltip>
      <PermissionTooltip reason={operateReason}>
        <Button
          variant="ghost"
          className="text-destructive hover:text-destructive"
          disabled={operateDenied || restarting || suspended}
          onClick={() => setConfirm("restart")}
        >
          {restarting ? <Loader2 className="animate-spin" /> : <RotateCw />}
          {t("databases.replicaRestart")}
        </Button>
      </PermissionTooltip>

      <ConfirmDialog
        open={confirm === "delete"}
        onOpenChange={(open) => {
          if (!open && !deleting) setConfirm(null);
        }}
        title={t("databases.replicaDeleteTitle", { name: database.name })}
        description={t("databases.haRemoveReplicaBody")}
        confirmLabel={t("databases.replicaDelete")}
        pending={deleting}
        closeOnConfirm={false}
        onConfirm={() => void handleDelete()}
      />
      <ConfirmDialog
        open={confirm === "restart"}
        onOpenChange={(open) => {
          if (!open && !restarting) setConfirm(null);
        }}
        title={t("databases.restartConfirmTitle", { name: database.name })}
        description={t("databases.replicaRestartBody")}
        confirmLabel={t("databases.replicaRestart")}
        pending={restarting}
        closeOnConfirm={false}
        onConfirm={() => void handleRestart()}
      />
      <ProtectedConfirmationDialog
        key={protectedConfirmation ?? "closed"}
        open={protectedConfirmation !== null && !operateDenied}
        resourceName={database.name}
        requiredConfirmation={protectedConfirmation ?? ""}
        actionLabel={t("databases.replicaRestart")}
        busy={restarting}
        onOpenChange={(open) => !open && setProtectedConfirmation(null)}
        onConfirm={(confirmation) => handleRestart(confirmation)}
      />
    </div>
  );
}
