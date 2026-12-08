import { Lock, LockKeyhole } from "lucide-react";
import { ShellFrame, ShellWindow } from "@/common/components/shell-frame";
import { Skeleton } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import type { ShellGate } from "@/features/services/hooks/use-shell-gate";

/** The shell decision that refused: its gate and its sentence. */
type Refusal = Pick<ShellGate, "gate" | "reason">;

/**
 * Why the caller may not open a shell, in the terminal's box with no status
 * bar: the Web Shell's refusal, and a Free service's (w1/m693), where Render
 * also names the permission before the plan. On a Free page (`sample`) the
 * box is the sample terminal's 300 px, so the two match (w1/m763). With no
 * `refusal` yet, a bar holds its place (w1/201). It imports no xterm.js, so
 * the loading frames draw it too.
 */
export function ShellRefusal({
  refusal,
  sample = false,
}: {
  /** Undefined while the shell decision has not answered. */
  refusal?: Refusal;
  sample?: boolean;
}) {
  return (
    <ShellFrame testId="web-shell-refused" size={sample ? "sample" : "page"}>
      <ShellRefusalContent refusal={refusal} />
    </ShellFrame>
  );
}

/**
 * A caller the decision denies, or could not check, reads Render's permission
 * block (w1/253). A state the shell can't open in, such as no release yet,
 * is not about permission: its sentence stays behind a lock, with no title.
 */
function ShellRefusalContent({ refusal }: { refusal?: Refusal }) {
  const gate = refusal?.gate;
  if (gate?.kind === "denied" || gate?.kind === "unavailable") {
    return (
      <ShellPermissionBlock
        protectedEnvironment={gate.reasonKey === "capabilities.actionAdminOnly"}
        message={refusal?.reason}
      />
    );
  }
  return (
    <div className="absolute inset-0 flex items-center justify-center gap-2 px-4 text-center text-sm text-neutral-400">
      {refusal ? (
        <>
          <Lock className="size-4 shrink-0" aria-hidden />
          <span>{refusal.reason}</span>
        </>
      ) : (
        <Skeleton className="h-4 w-48 max-w-full bg-zinc-800" />
      )}
    </div>
  );
}

/**
 * Render's block for a shell the caller may not open
 * (docs/render-artifacts/shell-page.md § The permission block), centred in
 * the terminal's box: an icon, "Shell access is limited", or "Protected
 * environment" with the dashboard's icon for one, and the sentence under it.
 */
export function ShellPermissionBlock({
  message,
  protectedEnvironment = false,
  testId,
}: {
  message?: string;
  protectedEnvironment?: boolean;
  testId?: string;
}) {
  const { t } = useTranslations();
  const Icon = protectedEnvironment ? LockKeyhole : Lock;
  return (
    <div
      data-testid={testId}
      className="absolute inset-0 flex items-center justify-center overflow-y-auto p-4"
    >
      <div className="flex max-w-sm flex-col items-center gap-2 text-center text-sm">
        <Icon className="size-5 shrink-0 text-neutral-400" aria-hidden />
        <div className="space-y-0.5">
          <p className="font-medium text-neutral-200">
            {t(
              protectedEnvironment
                ? "environments.protectedDescription"
                : "services.shellAccessLimited",
            )}
          </p>
          <p className="text-neutral-400">{message}</p>
        </div>
      </div>
    </div>
  );
}

/**
 * The Web Shell panel of a caller who may not open a shell (w4/726): the
 * Shell's frame with its row empty but at its height, as Render draws no
 * picker for them (w1/199), and the divider under it (w1/235), over the
 * refusal, with no Maximize. The panel draws it once the shell decision
 * refuses, and, for a service no release of which has gone live, while it
 * waits for that decision; the loading frames draw it for that service too,
 * so nothing moves when the decision arrives (w1/201).
 */
export function ShellRefusalPanel({ refusal }: { refusal?: Refusal }) {
  return (
    <ShellWindow>
      <ShellRefusal refusal={refusal} />
    </ShellWindow>
  );
}
