import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { Zap } from "lucide-react";
import { Badge } from "@/common/components/ui/badge";
import { Button } from "@/common/components/ui/button";
import { CardContent } from "@/common/components/ui/card";
import {
  ReservedBadge,
  ReservedButton,
  ReservedText,
} from "@/common/components/reserved-skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import { TOUCH_TARGET_HEIGHT } from "@/common/lib/touch-target";
import { cn } from "@/common/lib/utils/utils";

/**
 * Render's paid-only Settings section on a Free service (w1/m1126): its
 * `Block` drawn `disabled`, so the rows under the heading are dimmed and inert,
 * with a `BillingPaywallFooter` as `renderEnd`, a strip along the card's
 * bottom edge holding the Paid badge, the section's sentence ("Edge Caching
 * is only available for paid instances.") and Upgrade, which opens the
 * service's Compute page (Render's `${service}/plan`; bex's `/plan` lands on
 * Compute). A section that is not gated draws its rows as they are and no
 * strip. Edge Caching and Maintenance Mode share it, and the Settings loading
 * frame draws {@link PaidOnlyFooterSkeleton} in the strip's place.
 */
export function PaidOnlyCardContent({
  gated,
  className,
  children,
}: {
  gated: boolean;
  className?: string;
  children: ReactNode;
}) {
  return (
    <CardContent
      className={cn(
        className,
        gated && "pointer-events-none opacity-50 select-none",
      )}
      inert={gated}
      aria-disabled={gated || undefined}
      data-paid-only={gated ? "body" : undefined}
    >
      {children}
    </CardContent>
  );
}

// Render's footer stacks below its container's small width and is one row
// above it; it runs edge to edge under the card's last row, its padding
// cancelled.
const FOOTER_CLASS =
  "bg-muted/40 -mb-5 flex flex-col items-start gap-4 rounded-b-xl border-t px-5 py-4 sm:flex-row sm:items-center sm:justify-between sm:py-3";
const FOOTER_TEXT_CLASS =
  "flex min-w-0 flex-col items-start gap-4 sm:flex-row sm:items-center";
const BADGE_CLASS = "uppercase";

/** The strip itself: drawn under a gated section's rows, never otherwise. */
export function PaidOnlyFooter({
  serviceId,
  message,
}: {
  serviceId: string;
  message: string;
}) {
  const { t } = useTranslations();
  return (
    <div role="note" data-paid-only="footer" className={FOOTER_CLASS}>
      <span className={FOOTER_TEXT_CLASS}>
        <Badge variant="secondary" className={BADGE_CLASS}>
          <Zap aria-hidden="true" />
          {t("services.paidOnlyBadge")}
        </Badge>
        <span className="text-sm">{message}</span>
      </span>
      <Button asChild size="sm" className={cn("shrink-0", TOUCH_TARGET_HEIGHT)}>
        <Link to="/services/$serviceId/compute" params={{ serviceId }}>
          {t("services.paidOnlyUpgrade")}
        </Link>
      </Button>
    </div>
  );
}

/** PaidOnlyFooter's loading frame: the same strip with its badge, sentence
 *  and button laid out invisibly, so it wraps where the ready one does. */
export function PaidOnlyFooterSkeleton({ message }: { message: string }) {
  const { t } = useTranslations();
  return (
    <div data-skeleton-item="paid-only-footer" className={FOOTER_CLASS}>
      <span className={FOOTER_TEXT_CLASS}>
        <ReservedBadge variant="secondary" className={BADGE_CLASS}>
          <Zap aria-hidden="true" />
          {t("services.paidOnlyBadge")}
        </ReservedBadge>
        <span className="relative text-sm">
          <ReservedText>{message}</ReservedText>
        </span>
      </span>
      <ReservedButton
        variant="default"
        size="sm"
        className={cn("shrink-0", TOUCH_TARGET_HEIGHT)}
      >
        {t("services.paidOnlyUpgrade")}
      </ReservedButton>
    </div>
  );
}
