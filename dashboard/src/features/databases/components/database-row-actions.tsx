import { shownName } from "@/common/lib/utils/shown-name";
import { useState } from "react";
import { Loader2, MoreHorizontal, Pause, Play } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import { useTranslations } from "@/common/hooks/use-translations";
import { isSuspended } from "@/features/databases/lib/status";
import { DatabaseLifecycleConfirmDialog } from "@/features/databases/components/database-confirm-dialogs";
import {
  useDatabaseLifecycle,
  type UseDatabaseLifecycleResult,
} from "@/features/databases/hooks/use-database-lifecycle";
import { MoveResourceMenu } from "@/features/projects/components/move-resource-menu";
import { useResourceMoveController } from "@/features/projects/hooks/use-resource-move-controller";
import { toDatabaseRow } from "@/features/projects/hooks/use-grouped-resources";
import { ResourceRowNavItems } from "@/features/projects/components/resource-row-nav-items";
import { GenerateBlueprintMenuItem } from "@/features/blueprints/components/generate-blueprint-menu-item";
import type { DatabaseView } from "@/features/databases/types";
import { ProtectedConfirmationDialog } from "@/common/components/protected-confirmation-dialog";
import { PermissionMenuItem } from "@/features/capabilities/components/permission-menu-item";
import {
  useLifecycleGate,
  type LifecycleVerb,
} from "@/features/capabilities/hooks/use-lifecycle-gate";

export interface DatabaseRowActionsProps {
  database: DatabaseView;
  /** Optional external lifecycle hook (e.g. tests); defaults to row-local mutations. */
  lifecycle?: UseDatabaseLifecycleResult;
}

const noop = () => undefined;

/**
 * Render's Postgres table row menu (`yxe`, w3/m721): Metrics and Settings
 * (base Info/Settings route), divider, Move (omitted on Blueprint Resources)
 * and Generate Blueprint, divider, then Suspend or Resume gated by
 * `databaseActions` (admin-only in protected environments).
 */
export function DatabaseRowActions({
  database,
  lifecycle: externalLifecycle,
}: DatabaseRowActionsProps) {
  const { t } = useTranslations();
  const internalLifecycle = useDatabaseLifecycle({ refetch: noop });
  const lifecycle = externalLifecycle ?? internalLifecycle;
  const suspended = isSuspended(database);
  const [menuOpen, setMenuOpen] = useState(false);
  // Asked only while the menu is open (w22/135): the Suspend dialog and
  // Resume dispatch through the gate's own fresh check.
  const gate = useLifecycleGate("database", database.id, suspended, menuOpen);
  const move = useResourceMoveController({
    onClosePanel: () => setMenuOpen(false),
  });
  const [suspendConfirmOpen, setSuspendConfirmOpen] = useState(false);
  const [protectedConfirm, setProtectedConfirm] = useState<{
    action: LifecycleVerb;
    confirmation: string;
  } | null>(null);

  const busy =
    lifecycle.pending?.id === database.id || gate.checking || move.busy;
  const verb: LifecycleVerb = suspended ? "resume" : "suspend";
  const permissionReason = gate.reason(verb);

  async function runLifecycle(action: LifecycleVerb, confirmation?: string) {
    const run = () =>
      confirmation
        ? lifecycle.run(action, database, confirmation)
        : lifecycle.run(action, database);
    const result = await gate.dispatch(action, run);
    if (result?.status === "confirmation_required") {
      setSuspendConfirmOpen(false);
      setProtectedConfirm({ action, confirmation: result.confirmation });
    } else if (result?.status === "success") {
      setSuspendConfirmOpen(false);
      setProtectedConfirm(null);
    }
  }

  return (
    <>
      <DropdownMenu open={menuOpen} onOpenChange={setMenuOpen}>
        <DropdownMenuTrigger asChild>
          <Button
            variant="ghost"
            size="icon-sm"
            disabled={busy}
            aria-label={t("databases.actionsMenu", {
              name: shownName(database.name, database.id),
            })}
          >
            {busy ? <Loader2 className="animate-spin" /> : <MoreHorizontal />}
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          <ResourceRowNavItems
            target={{ kind: "database", id: database.id }}
            disabled={busy}
          />
          <MoveResourceMenu
            row={toDatabaseRow(database)}
            disabled={busy}
            controller={move}
          />
          <GenerateBlueprintMenuItem
            disabled={busy}
            handed={{
              resources: [
                { kind: "database", id: database.id, name: database.name },
              ],
              source: "table row menu",
            }}
          />
          <DropdownMenuSeparator />
          <PermissionMenuItem
            disabled={busy}
            permissionReason={permissionReason}
            variant={verb === "suspend" ? "destructive" : "default"}
            onSelect={() => {
              if (permissionReason) return;
              if (verb === "suspend") setSuspendConfirmOpen(true);
              else void runLifecycle("resume");
            }}
          >
            {verb === "suspend" ? <Pause /> : <Play />}
            {t(
              verb === "suspend"
                ? "projects.rowActionSuspend"
                : "projects.rowActionResume",
            )}
          </PermissionMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>

      <DatabaseLifecycleConfirmDialog
        database={database}
        verb={suspendConfirmOpen ? "suspend" : null}
        busy={busy}
        onClose={() => setSuspendConfirmOpen(false)}
        onConfirm={() => void runLifecycle("suspend")}
      />

      <ProtectedConfirmationDialog
        key={
          protectedConfirm ? `open:${protectedConfirm.confirmation}` : "closed"
        }
        open={protectedConfirm !== null}
        resourceName={shownName(database.name, database.id)}
        requiredConfirmation={protectedConfirm?.confirmation ?? ""}
        actionLabel={
          protectedConfirm?.action === "resume"
            ? t("projects.rowActionResume")
            : t("projects.rowActionSuspend")
        }
        busy={busy}
        onOpenChange={(open) => !open && setProtectedConfirm(null)}
        onConfirm={(confirmation) =>
          protectedConfirm
            ? runLifecycle(protectedConfirm.action, confirmation)
            : Promise.resolve()
        }
      />

      {move.modals}
    </>
  );
}
