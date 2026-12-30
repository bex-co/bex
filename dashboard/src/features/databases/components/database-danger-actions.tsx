import { shownName } from "@/common/lib/utils/shown-name";
import { useState } from "react";
import { Loader2, Pause, Play, RotateCw, Trash2 } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { useTranslations } from "@/common/hooks/use-translations";
import { useDeleteDatabase } from "@/features/databases/hooks/use-delete-database";
import { isSuspended } from "@/features/databases/lib/status";
import {
  DeleteDatabaseDialog,
  RestartDatabaseDialog,
  SuspendDatabaseDialog,
  type SuspendDatabaseDialogProps,
} from "@/features/databases/components/database-confirm-dialogs";
import type {
  DatabaseLifecycleAction,
  UseDatabaseLifecycleResult,
} from "@/features/databases/hooks/use-database-lifecycle";
import { ProtectedConfirmationDialog } from "@/common/components/protected-confirmation-dialog";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useAdminOnlyActions } from "@/features/capabilities/hooks/use-admin-only-actions";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useLifecycleGate } from "@/features/capabilities/hooks/use-lifecycle-gate";
import { platformLocked } from "@/features/services/lib/status";

export interface DatabaseDangerActionsProps {
  database: SuspendDatabaseDialogProps["database"];
  /** Called after a successful delete (leave the detail page). */
  onDeleted: (id: string) => void;
  lifecycle: UseDatabaseLifecycleResult;
}

/**
 * The detail page's bottom action row — Render parity: the database Info page
 * ends with "Delete Database" / "Restart Database" / "Suspend Database"
 * (resume replaces suspend while hibernated). Same verbs and confirm gates as
 * the header dropdown (DatabaseRowActions); this is the discoverable placement.
 * Suspend and Resume gate on `databaseActions`, Restart on can_operate
 * (w4/m578), and Delete on `databaseActions` too, which in a protected
 * environment admits only an Admin (w4/724). Neither Suspend nor Resume is
 * drawn while billing holds the database, as on Render, whose Restart stays,
 * disabled (platformLocked, w1/305).
 */
export function DatabaseDangerActions({
  database,
  onDeleted,
  lifecycle,
}: DatabaseDangerActionsProps) {
  const { t } = useTranslations();
  const capabilities = useCapabilities();
  const { canCreate, canOperate } = capabilities;
  const createDenied = !canCreate;
  const operateDenied = !canOperate;
  const operateReasonKey = capabilities.reasonKey("can_operate");
  const operateReason = operateReasonKey ? t(operateReasonKey) : undefined;
  const { remove, deleting } = useDeleteDatabase();
  const deleteReason = useAdminOnlyActions("database", database.id)("delete");
  const suspended = isSuspended(database);
  const gate = useLifecycleGate("database", database.id, suspended);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [confirmVerb, setConfirmVerb] = useState<Extract<
    DatabaseLifecycleAction,
    "suspend" | "restart"
  > | null>(null);
  const [protectedConfirm, setProtectedConfirm] = useState<{
    action: "delete" | DatabaseLifecycleAction;
    confirmation: string;
  } | null>(null);

  const lifecycleBusy = lifecycle.pending?.id === database.id || gate.checking;
  const busy = deleting === database.id || lifecycleBusy;
  const lifecycleDenied = (action: DatabaseLifecycleAction) =>
    action === "restart" ? operateDenied : !!gate.reason(action);

  async function handleDelete(confirmation?: string) {
    if (createDenied) return;
    const result = confirmation
      ? await remove(database.id, database.name, confirmation)
      : await remove(database.id, database.name);
    if (result.status === "confirmation_required") {
      setConfirmOpen(false);
      setProtectedConfirm({
        action: "delete",
        confirmation: result.confirmation,
      });
    } else if (result.status === "success") {
      setConfirmOpen(false);
      setProtectedConfirm(null);
      onDeleted(database.id);
    }
  }

  async function runLifecycle(
    action: DatabaseLifecycleAction,
    confirmation?: string,
  ) {
    if (action === "restart" && operateDenied) return;
    const run = () =>
      confirmation
        ? lifecycle.run(action, database, confirmation)
        : lifecycle.run(action, database);
    const result =
      action === "restart" ? await run() : await gate.dispatch(action, run);
    if (result?.status === "confirmation_required") {
      setProtectedConfirm({ action, confirmation: result.confirmation });
    } else if (result?.status === "success") {
      setProtectedConfirm(null);
    }
  }

  return (
    <div className="flex flex-wrap items-center gap-3">
      <PermissionTooltip reason={deleteReason}>
        <Button
          variant="destructive"
          disabled={busy || !!deleteReason}
          onClick={() => {
            if (!deleteReason) setConfirmOpen(true);
          }}
        >
          {busy && deleting === database.id ? (
            <Loader2 className="animate-spin" />
          ) : (
            <Trash2 />
          )}
          {t("databases.dangerDelete")}
        </Button>
      </PermissionTooltip>
      <PermissionTooltip reason={!suspended ? operateReason : undefined}>
        <Button
          variant="ghost"
          className="text-destructive hover:text-destructive"
          disabled={busy || suspended || operateDenied}
          onClick={() => {
            if (!operateDenied) setConfirmVerb("restart");
          }}
        >
          <RotateCw />
          {t("databases.dangerRestart")}
        </Button>
      </PermissionTooltip>
      {platformLocked(database) ? null : suspended ? (
        <PermissionTooltip reason={gate.reason("resume")}>
          <Button
            variant="ghost"
            disabled={busy || lifecycleDenied("resume")}
            onClick={() => {
              if (!lifecycleDenied("resume")) void runLifecycle("resume");
            }}
          >
            {lifecycleBusy ? <Loader2 className="animate-spin" /> : <Play />}
            {t("databases.dangerResume")}
          </Button>
        </PermissionTooltip>
      ) : (
        <PermissionTooltip reason={gate.reason("suspend")}>
          <Button
            variant="ghost"
            className="text-destructive hover:text-destructive"
            disabled={busy || lifecycleDenied("suspend")}
            onClick={() => {
              if (!lifecycleDenied("suspend")) setConfirmVerb("suspend");
            }}
          >
            <Pause />
            {t("databases.dangerSuspend")}
          </Button>
        </PermissionTooltip>
      )}

      <DeleteDatabaseDialog
        database={database}
        open={confirmOpen && !createDenied}
        onOpenChange={(open) => {
          if (!createDenied) setConfirmOpen(open);
        }}
        busy={busy}
        onConfirm={() => void handleDelete()}
      />

      <SuspendDatabaseDialog
        database={database}
        open={confirmVerb === "suspend"}
        onOpenChange={(open) => !open && setConfirmVerb(null)}
        busy={lifecycleBusy}
        onConfirm={() => void runLifecycle("suspend")}
      />
      <RestartDatabaseDialog
        database={database}
        open={confirmVerb === "restart"}
        onOpenChange={(open) => !open && setConfirmVerb(null)}
        busy={lifecycleBusy}
        onConfirm={() => void runLifecycle("restart")}
      />

      <ProtectedConfirmationDialog
        key={
          protectedConfirm ? `open:${protectedConfirm.confirmation}` : "closed"
        }
        open={
          protectedConfirm !== null &&
          (protectedConfirm.action === "delete"
            ? !createDenied
            : !operateDenied)
        }
        resourceName={shownName(database.name, database.id)}
        requiredConfirmation={protectedConfirm?.confirmation ?? ""}
        actionLabel={
          protectedConfirm?.action === "delete"
            ? t("databases.deleteConfirm")
            : protectedConfirm?.action === "suspend"
              ? t("databases.actionSuspend")
              : protectedConfirm?.action === "resume"
                ? t("databases.actionResume")
                : t("databases.actionRestart")
        }
        busy={busy}
        onOpenChange={(open) => !open && setProtectedConfirm(null)}
        onConfirm={(confirmation) =>
          protectedConfirm?.action === "delete"
            ? handleDelete(confirmation)
            : protectedConfirm
              ? runLifecycle(protectedConfirm.action, confirmation)
              : Promise.resolve()
        }
      />
    </div>
  );
}
