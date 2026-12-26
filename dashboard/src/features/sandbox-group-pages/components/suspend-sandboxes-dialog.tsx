import { useState } from "react";
import { Loader2 } from "lucide-react";
import { toast } from "sonner";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { Alert, AlertDescription } from "@/common/components/ui/alert";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  aroundPlaceholder,
  PLACEHOLDER_SENTINEL,
} from "@/common/lib/i18n-placeholder";
import type { SuspendOutcome } from "@/features/sandbox-group-pages/hooks/use-group-pages";

/** A sandbox the dialog names: its id, and its name when it has one. */
export interface SuspendTarget {
  id: string;
  name: string | null;
}

/**
 * Render's suspend confirmation (w3/m749), shared by the Sandboxes page's
 * selection bar and row menus and by the sandbox drawer. Confirming sends one
 * suspendSandbox per sandbox. The ones bex-api accepts are counted in a toast
 * and leave the dialog; the ones it refuses stay in it, under the first
 * refusal's reason, to be tried again, and the dialog closes once none is
 * left.
 *
 * Its second sentence is bex's own. A suspended sandbox keeps its files, not
 * its memory or its processes (ADR018, w2/m322), so Render's "Each sandbox's
 * state is saved" would promise more than bex keeps.
 *
 * The caller holds `open` and `targets`, and keeps the targets while the
 * dialog closes, so its words do not change on the way out.
 */
export function SuspendSandboxesDialog({
  open,
  targets,
  suspend,
  pending,
  onOpenChange,
  onTargetsChange,
  onSettled,
}: {
  open: boolean;
  /** The sandboxes asked for, then only the ones whose suspension failed. */
  targets: SuspendTarget[];
  /** `useSuspendSandboxes`' two halves. */
  suspend: (ids: string[]) => Promise<SuspendOutcome>;
  pending: boolean;
  onOpenChange: (open: boolean) => void;
  onTargetsChange: (targets: SuspendTarget[]) => void;
  /** Every attempt's end, whatever it came to: the caller re-reads. */
  onSettled: () => void;
}) {
  const { t } = useTranslations();
  // The last attempt's failures, until the next attempt or the dialog closes.
  const [failure, setFailure] = useState<{
    count: number;
    reason: string;
  } | null>(null);
  const count = targets.length;
  const only = count === 1 ? targets[0] : null;
  const title = t("sandboxGroupPages.suspendTitle", { count });

  const run = async () => {
    setFailure(null);
    const { failed, reason } = await suspend(targets.map((s) => s.id));
    const accepted = count - failed.length;
    if (accepted > 0) {
      toast.success(
        t("sandboxGroupPages.suspendRequested", { count: accepted }),
      );
    }
    onSettled();
    if (failed.length === 0) {
      onOpenChange(false);
      return;
    }
    onTargetsChange(targets.filter((s) => failed.includes(s.id)));
    setFailure({ count: failed.length, reason });
  };

  const [before, after] = aroundPlaceholder(
    t("sandboxGroupPages.suspendDescriptionNamed", {
      name: PLACEHOLDER_SENTINEL,
    }),
  );
  return (
    <ConfirmDialog
      open={open}
      onOpenChange={(next) => {
        // Mid-flight it stays: closing would hide suspensions still going out.
        if (next || pending) return;
        setFailure(null);
        onOpenChange(false);
      }}
      title={title}
      description={
        only ? (
          <>
            {before}
            <strong className="text-foreground font-semibold break-all">
              {only.name ?? only.id}
            </strong>
            {after}
          </>
        ) : (
          t("sandboxGroupPages.suspendDescription", { count })
        )
      }
      confirmLabel={
        <>
          {pending ? (
            <Loader2 className="animate-spin" aria-hidden="true" />
          ) : null}
          {title}
        </>
      }
      // Suspending loses nothing a sandbox keeps on disk, and its next
      // connection resumes it: Render's button is its primary one.
      destructive={false}
      pending={pending}
      closeOnConfirm={false}
      onConfirm={() => void run()}
    >
      {only ? null : (
        <ul className="max-h-40 space-y-1 overflow-y-auto rounded-md border px-3 py-2 text-sm">
          {targets.map((s) => (
            <li key={s.id} className="break-all">
              {s.name
                ? t("sandboxGroupPages.sandboxNameWithId", {
                    name: s.name,
                    id: s.id,
                  })
                : s.id}
            </li>
          ))}
        </ul>
      )}
      {failure ? (
        <Alert variant="destructive">
          <AlertDescription>
            {failure.reason === t("common.outcomeUnknown")
              ? failure.reason
              : t("sandboxGroupPages.suspendFailed", {
                  count: failure.count,
                  reason:
                    failure.reason ||
                    t("sandboxGroupPages.suspendErrorFallback"),
                })}
          </AlertDescription>
        </Alert>
      ) : null}
    </ConfirmDialog>
  );
}
