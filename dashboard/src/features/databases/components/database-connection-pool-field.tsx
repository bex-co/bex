import { useId, useState } from "react";
import { Switch } from "@/common/components/ui/switch";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { useTranslations } from "@/common/hooks/use-translations";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
import { useDatabaseInstanceTypes } from "@/features/databases/hooks/use-database-instance-types";
import { useUpdateDatabaseConnectionPool } from "@/features/databases/hooks/use-update-database-connection-pool";
import type { DatabaseDetailView } from "@/features/databases/types";

/**
 * Render's Info > General > Connection Pool (w2/m307, w6/m1096): the General
 * card's last field, after the read replicas, as Render's General ends with
 * it. A switch that asks first, because either direction changes which
 * connection strings work. Unlike Render's it restarts nothing and fails
 * nothing over, since bex only creates or deletes PgBouncer beside the
 * instances (ADR009, w6/m1093; see ADR018's bex-ahead-of-render.md). Free
 * plans can't pool, so enabling is refused there; a pooler left on can always
 * be turned off, as bex-api allows. The pooled URLs are on the Connections
 * card, as on Render. A read replica's switch shows its primary's setting,
 * disabled, with Render's tooltip (w6/m1158).
 */
export function DatabaseConnectionPoolField({
  database,
  onChanged,
}: {
  database: Pick<
    DatabaseDetailView,
    "id" | "name" | "plan" | "poolerEnabled" | "primaryPostgresId"
  >;
  /** Called after a change is accepted, to re-read the page. */
  onChanged: () => void;
}) {
  const { id, name, plan, poolerEnabled } = database;
  const replica = !!database.primaryPostgresId;
  const { t } = useTranslations();
  const { instanceTypes } = useDatabaseInstanceTypes();
  const enableRefused =
    !poolerEnabled &&
    instanceTypes.find((it) => it.id === plan)?.supportsConnectionPooling ===
      false;
  // The pooler is a setting PATCH /v1/postgres changes: can_create (w9/m619).
  const { denied, reason } = useCapabilityGate("canCreate");
  const { updateConnectionPool, busy } = useUpdateDatabaseConnectionPool();
  const [target, setTarget] = useState<boolean | null>(null);
  const labelId = useId();

  async function handleToggle(enabled: boolean) {
    if (await updateConnectionPool(id, name, enabled)) {
      setTarget(null);
      onChanged();
    }
  }

  return (
    <div className="mt-4 flex items-center justify-between gap-4 border-t pt-4">
      <div className="min-w-0 space-y-1">
        <span id={labelId} className="block text-sm font-medium">
          {t("databases.poolerToggleLabel")}
        </span>
        <span className="block text-sm text-muted-foreground">
          {t("databases.poolerHint")}
        </span>
        {enableRefused && !replica ? (
          <span className="block text-sm text-muted-foreground">
            {t("databases.poolerPlanUnsupported")}
          </span>
        ) : null}
      </div>
      <PermissionTooltip
        reason={replica ? t("databases.replicaPoolTooltip") : reason}
      >
        <Switch
          aria-labelledby={labelId}
          checked={poolerEnabled}
          disabled={replica || denied || busy || enableRefused}
          onCheckedChange={setTarget}
        />
      </PermissionTooltip>
      <ConfirmDialog
        open={target != null}
        onOpenChange={(open) => {
          if (!open && !busy) setTarget(null);
        }}
        title={t(
          target
            ? "databases.poolerEnableTitle"
            : "databases.poolerDisableTitle",
          { name },
        )}
        description={t(
          target ? "databases.poolerEnableBody" : "databases.poolerDisableBody",
        )}
        confirmLabel={t(
          target
            ? "databases.poolerEnableConfirm"
            : "databases.poolerDisableConfirm",
        )}
        destructive={!target}
        pending={busy}
        closeOnConfirm={false}
        onConfirm={() => {
          if (target != null) void handleToggle(target);
        }}
      />
    </div>
  );
}
