import { Zap } from "lucide-react";
import { Badge } from "@/common/components/ui/badge";
import { ReservedBadge } from "@/common/components/reserved-skeleton";

/**
 * Render's Paid badge (its `Badge` chunk's `Paid` export, w1/285): the bolt and
 * the word in the `pro` tier's colours, in small monospace capitals. Every
 * paid-only notice draws this one: a Free service's paid-only Settings
 * sections and the Free metrics banners.
 */
export function PaidBadge({ children }: { children: string }) {
  return (
    <Badge variant="paid" data-paid-badge="">
      <Zap aria-hidden="true" />
      {children}
    </Badge>
  );
}

/** {@link PaidBadge}'s footprint in a loading frame. */
export function PaidBadgeSkeleton({ children }: { children: string }) {
  return (
    <ReservedBadge variant="paid">
      <Zap aria-hidden="true" />
      {children}
    </ReservedBadge>
  );
}
