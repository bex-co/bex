import type { ReactNode } from "react";
import { ReservedText } from "@/common/components/reserved-skeleton";
import { Skeleton } from "@/common/components/ui/skeleton";

/**
 * Under a New Postgres switch only some plans offer, why the chosen plan does
 * not: nothing on a plan that does. The page and its loading frame draw the
 * same line, the frame's `reserved`: inkless, under a bar.
 */
export function PlanSwitchNote({
  id,
  pending,
  reserved = false,
  children,
}: {
  /** The note's id, for the switch's `aria-describedby`. */
  id?: string;
  /** No plan yet, and it decides whether a reason follows: hold its line. */
  pending: boolean;
  reserved?: boolean;
  /** The reason, or null on a plan that offers the switch. */
  children: ReactNode;
}) {
  if (pending) {
    return (
      <span aria-hidden className="flex h-5 items-center">
        <Skeleton className="h-3.5 w-3/4" />
      </span>
    );
  }
  if (!children) return null;
  return (
    <p id={id} className="text-muted-foreground relative text-sm">
      {reserved ? <ReservedText>{children}</ReservedText> : children}
    </p>
  );
}
