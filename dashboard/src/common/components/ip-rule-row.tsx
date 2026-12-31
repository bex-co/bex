import { Skeleton } from "@/common/components/ui/skeleton";
import {
  TOUCH_TARGET_HEIGHT,
  TOUCH_TARGET_SIZE,
} from "@/common/lib/touch-target";
import { cn } from "@/common/lib/utils/utils";

/**
 * A rule row's layout, shared with its loading frame: the fields shrink to
 * 12rem before anything wraps, and the three buttons wrap as one group.
 */
export const RULE_ROW =
  "flex flex-wrap items-center gap-2 rounded-md border p-2";
export const RULE_FIELD = "min-w-48 max-w-xs flex-1";
export const RULE_ACTIONS = "flex shrink-0 gap-2";

/**
 * One editable rule row of the editor (two inputs, three icon buttons) at the
 * ready row's geometry, for a list that has not loaded yet. `touch` is for a
 * row inside a `data-touch-region`, where the ready inputs and buttons take
 * the 44px target below the desktop layout (style.css).
 */
export function RuleRowSkeleton({ touch = false }: { touch?: boolean }) {
  const input = cn("h-9", RULE_FIELD, touch && TOUCH_TARGET_HEIGHT);
  const icon = cn("size-8", touch && TOUCH_TARGET_SIZE);
  return (
    <div className={RULE_ROW}>
      <Skeleton className={input} />
      <Skeleton className={input} />
      <div className={RULE_ACTIONS}>
        <Skeleton className={icon} />
        <Skeleton className={icon} />
        <Skeleton className={icon} />
      </div>
    </div>
  );
}
