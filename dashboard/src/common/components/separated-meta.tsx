import type { ReactNode } from "react";
import { cn } from "@/common/lib/utils/utils";

/**
 * A meta line's items with a muted "·" between neighbours (the Deploys list's
 * and the Events feed's detail lines). Every item carries its separator in
 * front; the line is shifted left by one separator's width and clipped there,
 * so the separator of whichever item starts a line — the first, or one that
 * wrapped — falls outside and is never drawn. A wrapped line never starts
 * with a dangling "·". Clipped across only, so a link's taller tap area and
 * focus ring still show. Items keep to one line each.
 *
 * An item marked `data-meta-join` reads on from the item before it after a
 * word space, with no "·" (a Deploys row's byline after its time, as Render's
 * row reads "Deployed 3 hours ago by …", w4/854). It keeps the separator's
 * width in front, blank, and the item before it gives all of that back but
 * the word space, so where the joined item wraps it starts its line flush
 * like any other item. The lines end that much short of the edge, so the item
 * before it, which counts that much narrower, is still placed by its own
 * width and never cut off at the end of its line.
 */
export function SeparatedMeta({
  className,
  children,
}: {
  /** The line's place in its parent, and its type and colour (inherited). */
  className?: string;
  children: ReactNode;
}) {
  return (
    <div className={cn("min-w-0 overflow-x-clip", className)}>
      <div className="-ml-4 flex flex-wrap items-center gap-y-0.5 [&>*]:whitespace-nowrap [&>*]:before:inline-block [&>*]:before:w-4 [&>*]:before:shrink-0 [&>*]:before:text-center [&>*]:before:text-muted-foreground [&>*]:before:content-['·'] has-[>[data-meta-join]]:mr-3 [&>:has(+[data-meta-join])]:-mr-3 [&>[data-meta-join]]:before:content-['']">
        {children}
      </div>
    </div>
  );
}
