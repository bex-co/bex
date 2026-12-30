import { shownName } from "@/common/lib/utils/shown-name";
import { useState } from "react";
import { Loader2 } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { SudoCommandField } from "@/common/components/sudo-command-field";
import { useTranslations } from "@/common/hooks/use-translations";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { sudoCommandMatches } from "@/common/lib/sudo-command";
import { BlueprintManagedWarning } from "@/features/blueprints/components/blueprint-managed-warning";
import type {
  DatabaseDetailView,
  DatabaseView,
} from "@/features/databases/types";

export interface DeleteDatabaseDialogProps {
  database: DatabaseView;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  busy: boolean;
  onConfirm: () => void | Promise<void>;
}

/**
 * Render's Delete Database (its dashboard bundle, read 2026-12-30): the button
 * waits for `sudo delete database <name>` (w6/522). Irreversible: the volume
 * goes, and the backups and exports with it.
 */
export function DeleteDatabaseDialog({
  database,
  open,
  onOpenChange,
  busy,
  onConfirm,
}: DeleteDatabaseDialogProps) {
  const { t } = useTranslations();
  const [typed, setTyped] = useState("");
  const confirmPhrase = `sudo delete database ${database.name}`;
  const label = t("databases.dangerDelete");
  const canDelete = sudoCommandMatches(typed, confirmPhrase) && !busy;

  function handleOpenChange(next: boolean) {
    onOpenChange(next);
    if (!next) setTyped("");
  }

  return (
    // AlertDialog via ConfirmDialog (w7/053): a typed-phrase delete announces
    // as `alertdialog` so assistive tech reads the description as an alert,
    // and Radix refuses outside-click dismissal so a stray click cannot
    // discard a half-typed sudo phrase. The gate stays the caller's shared
    // SudoCommandField, riding confirmDisabled.
    <ConfirmDialog
      open={open}
      onOpenChange={handleOpenChange}
      title={label}
      notice={<BlueprintManagedWarning blueprintId={database.blueprintId} />}
      description={
        <>
          <span className="block">{t("databases.deleteConfirmBody")}</span>
          <span className="mt-2 block">
            {withNodes(
              {
                noBackups: (
                  <strong className="font-semibold text-foreground">
                    {t("databases.deleteConfirmNoBackups")}
                  </strong>
                ),
              },
              (values) => t("databases.deleteConfirmBackups", values),
            )}
          </span>
        </>
      }
      cancelLabel={t("databases.deleteCancel")}
      confirmLabel={
        <>
          {busy ? <Loader2 className="animate-spin" /> : null}
          {label}
        </>
      }
      confirmDisabled={!canDelete}
      pending={busy}
      onConfirm={() => void onConfirm()}
    >
      <SudoCommandField
        id="db-delete-confirm"
        promptKey="databases.deleteConfirmPrompt"
        phrase={confirmPhrase}
        value={typed}
        onValueChange={setTyped}
      />
    </ConfirmDialog>
  );
}

export interface DeleteReplicaDialogProps {
  name: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  busy: boolean;
  onConfirm: () => void;
}

/**
 * Render's Delete Replica, which is its Delete Database on a replica: the same
 * command, `sudo delete database <replica name>` (w6/522). The body is bex's
 * own, because the data stays on the primary. The dialog stays open until the
 * delete is accepted, so the caller closes it.
 */
export function DeleteReplicaDialog({
  name,
  open,
  onOpenChange,
  busy,
  onConfirm,
}: DeleteReplicaDialogProps) {
  const { t } = useTranslations();
  const [typed, setTyped] = useState("");
  const phrase = `sudo delete database ${name}`;
  const label = t("databases.replicaDelete");
  if (!open && typed) setTyped("");

  return (
    <ConfirmDialog
      open={open}
      onOpenChange={onOpenChange}
      title={label}
      description={withNodes(
        {
          name: (
            <strong className="font-semibold text-foreground">{name}</strong>
          ),
        },
        (values) => t("databases.replicaDeleteBody", values),
      )}
      confirmLabel={
        <>
          {busy ? <Loader2 className="animate-spin" /> : null}
          {label}
        </>
      }
      confirmDisabled={!sudoCommandMatches(typed, phrase)}
      pending={busy}
      closeOnConfirm={false}
      onConfirm={onConfirm}
    >
      <SudoCommandField
        id="replica-delete-confirm"
        promptKey="databases.deleteConfirmPrompt"
        phrase={phrase}
        value={typed}
        onValueChange={setTyped}
      />
    </ConfirmDialog>
  );
}

export interface SuspendDatabaseDialogProps {
  /** Only Info's read has the replicas; a list row's dialog leaves them out. */
  database: DatabaseView & Partial<Pick<DatabaseDetailView, "readReplicas">>;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  busy: boolean;
  onConfirm: () => void;
}

/**
 * Render's Suspend Database (its dashboard bundle, read 2026-12-29): the same
 * dialog on Info and in a list row, whose confirm waits for `sudo suspend
 * database <name>` (w6/491). On Info it adds that the read replicas suspend
 * with their database.
 */
export function SuspendDatabaseDialog({
  database,
  open,
  onOpenChange,
  busy,
  onConfirm,
}: SuspendDatabaseDialogProps) {
  const { t } = useTranslations();
  const [typed, setTyped] = useState("");
  const phrase = `sudo suspend database ${database.name}`;
  const replicas = database.readReplicas?.length ?? 0;
  const label = t("databases.dangerSuspend");

  function handleOpenChange(next: boolean) {
    onOpenChange(next);
    if (!next) setTyped("");
  }

  return (
    <ConfirmDialog
      open={open}
      onOpenChange={handleOpenChange}
      title={label}
      description={
        <>
          <span className="block">{t("databases.suspendConfirmBody")}</span>
          <span className="mt-2 block">
            {withNodes(
              {
                name: (
                  <strong className="font-semibold text-foreground">
                    {shownName(database.name, database.id)}
                  </strong>
                ),
              },
              (values) => t("databases.suspendConfirmDetail", values),
            )}
          </span>
          {replicas > 0 ? (
            <span className="mt-2 block">
              {t("databases.suspendConfirmReplicas", { count: replicas })}
            </span>
          ) : null}
        </>
      }
      confirmLabel={label}
      confirmDisabled={busy || !sudoCommandMatches(typed, phrase)}
      onConfirm={onConfirm}
    >
      <SudoCommandField
        id="db-suspend-confirm"
        promptKey="databases.deleteConfirmPrompt"
        phrase={phrase}
        value={typed}
        onValueChange={setTyped}
        hideLabel
      />
    </ConfirmDialog>
  );
}

export interface RestartDatabaseDialogProps {
  database: DatabaseView;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  busy: boolean;
  onConfirm: () => void;
}

/**
 * Restart: one click confirms, with no command to type, because Render's
 * Restart Database asks nothing at all (w6/491).
 */
export function RestartDatabaseDialog({
  database,
  open,
  onOpenChange,
  busy,
  onConfirm,
}: RestartDatabaseDialogProps) {
  const { t } = useTranslations();
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>
            {t("databases.restartConfirmTitle", {
              name: shownName(database.name, database.id),
            })}
          </DialogTitle>
          <DialogDescription>
            {t("databases.restartConfirmBody")}
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button
            variant="outline"
            onClick={() => onOpenChange(false)}
            disabled={busy}
          >
            {t("databases.deleteCancel")}
          </Button>
          <Button
            onClick={() => {
              onOpenChange(false);
              onConfirm();
            }}
            disabled={busy}
          >
            {busy ? <Loader2 className="animate-spin" /> : null}
            {t("databases.actionRestart")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
