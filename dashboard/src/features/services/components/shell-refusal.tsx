import { Lock } from "lucide-react";
import { ShellFrame } from "@/common/components/shell-frame";
import { Separator } from "@/common/components/ui/separator";
import { Skeleton } from "@/common/components/ui/skeleton";
import { TOUCH_TARGET_HEIGHT } from "@/common/lib/touch-target";
import { cn } from "@/common/lib/utils/utils";

/**
 * Why the caller may not open a shell, in the terminal's box with no status
 * bar: the Web Shell's refusal, and a Free service's (w1/m693), where Render
 * also names the permission before the plan. On a Free page (`sample`) the
 * box is the sample terminal's 300 px, so the two match (w1/m763). With no
 * `reason` yet, a bar holds its place (w1/201). It imports no xterm.js, so
 * the loading frames draw it too.
 */
export function ShellRefusal({
  reason,
  sample = false,
}: {
  /** Undefined while the shell decision has not said why. */
  reason?: string;
  sample?: boolean;
}) {
  return (
    <ShellFrame testId="web-shell-refused" size={sample ? "sample" : "page"}>
      <ShellRefusalReason reason={reason} />
    </ShellFrame>
  );
}

/**
 * A refusal's sentence behind a lock, centred in the terminal's box: the
 * shell decision's, or a refused ticket's (w1/203). With no `reason` yet, a
 * bar holds its place (w1/201).
 */
export function ShellRefusalReason({
  reason,
  testId,
}: {
  reason?: string;
  testId?: string;
}) {
  return (
    <div
      data-testid={testId}
      className="absolute inset-0 flex items-center justify-center gap-2 px-4 text-center text-sm text-neutral-400"
    >
      {reason === undefined ? (
        <Skeleton className="h-4 w-48 max-w-full bg-zinc-800" />
      ) : (
        <>
          <Lock className="size-4 shrink-0" aria-hidden />
          <span>{reason}</span>
        </>
      )}
    </div>
  );
}

/**
 * The Web Shell panel of a caller who may not open a shell (w4/726): the
 * picker's row, empty but at its height, as Render draws no picker for them
 * (w1/199), and the divider under it (w1/235), over the refusal, with no
 * Maximize. The panel draws it once the shell decision refuses, and, for a
 * service no release of which has gone live, while it waits for that
 * decision; the loading frames draw it for that service too, so nothing
 * moves when the decision arrives (w1/201).
 */
export function ShellRefusalPanel({ reason }: { reason?: string }) {
  return (
    <div className="space-y-3">
      <div className={cn("flex h-8 items-center gap-2", TOUCH_TARGET_HEIGHT)} />
      <Separator />
      <ShellRefusal reason={reason} />
    </div>
  );
}
