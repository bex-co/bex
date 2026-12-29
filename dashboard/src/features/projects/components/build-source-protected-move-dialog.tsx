import { AlertTriangle, Loader2 } from "lucide-react";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { useTranslations } from "@/common/hooks/use-translations";
import type { ResourceRow } from "@/features/projects/types";
import { shownName } from "@/common/lib/utils/shown-name";

export interface BuildSourceProtectedMoveDialogProps {
  open: boolean;
  /** Build-Source-linked services included in the pending move. */
  services: readonly ResourceRow[];
  /** Total resources in the move (drives "Move service" vs "Move N services"). */
  totalCount: number;
  environmentName: string;
  busy?: boolean;
  onCancel: () => void;
  onConfirm: () => void | Promise<void>;
}

/**
 * Render's confirmation dialog before moving one or more Build-Source-linked
 * services into a protected environment (`docs/render-artifacts/project-environments.md:118`,
 * w2/m814): names the services and target protected environment, and warns that
 * they can't be fully protected because they use a Build Source.
 */
export function BuildSourceProtectedMoveDialog({
  open,
  services,
  totalCount,
  environmentName,
  busy = false,
  onCancel,
  onConfirm,
}: BuildSourceProtectedMoveDialogProps) {
  const { t } = useTranslations();
  const buildSourceCount = Math.max(1, services.length);
  const moveCount = Math.max(1, totalCount);

  return (
    <ConfirmDialog
      open={open}
      onOpenChange={(next) => {
        if (!next && !busy) onCancel();
      }}
      title={t("projects.buildSourceProtectedMoveTitle")}
      description={t("projects.buildSourceProtectedMoveDescription", {
        count: buildSourceCount,
        environment: environmentName,
      })}
      confirmLabel={
        <>
          {busy ? <Loader2 className="animate-spin" /> : null}
          {t("projects.moveService", { count: moveCount })}
        </>
      }
      destructive={false}
      pending={busy}
      closeOnConfirm={false}
      onCancel={onCancel}
      onConfirm={() => void onConfirm()}
    >
      <ul className="max-h-40 list-disc space-y-1 overflow-y-auto pl-5 text-sm font-medium text-foreground">
        {services.map((service) => {
          const label = shownName(service.name, service.id);
          return (
            <li key={service.id} className="truncate" title={label}>
              {label}
            </li>
          );
        })}
      </ul>

      <div
        role="note"
        className="flex items-start gap-2.5 rounded-md border border-amber-500/30 bg-amber-500/10 px-3 py-2.5 text-sm text-foreground"
      >
        <AlertTriangle
          aria-hidden="true"
          className="mt-0.5 size-4 shrink-0 text-amber-600 dark:text-amber-400"
        />
        <p>
          {t("projects.buildSourceProtectedMoveWarning", {
            count: buildSourceCount,
          })}
        </p>
      </div>
    </ConfirmDialog>
  );
}
