import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import {
  BillingPaywallFooter,
  BillingPaywallFooterSkeleton,
  PaywallCardContent,
} from "@/common/components/billing-paywall";
import { Button } from "@/common/components/ui/button";
import { PaidBadge, PaidBadgeSkeleton } from "@/common/components/paid-badge";
import { ReservedButton } from "@/common/components/reserved-skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import { TOUCH_TARGET_HEIGHT } from "@/common/lib/touch-target";
import { cn } from "@/common/lib/utils/utils";
import { usePaymentMethodRemoved } from "@/features/usage/hooks/use-payment-method-removed";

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
    <PaywallCardContent
      gated={gated}
      className={className}
      data-paid-only={gated ? "body" : undefined}
    >
      {children}
    </PaywallCardContent>
  );
}

/**
 * The strip itself: drawn under a gated section's rows, never otherwise. As on
 * Render, it is live whatever the workspace's billing state, except that a
 * removed payment method dims it and stops Upgrade (w1/295).
 */
export function PaidOnlyFooter({
  serviceId,
  message,
}: {
  serviceId: string;
  message: string;
}) {
  const { t } = useTranslations();
  const disabled = usePaymentMethodRemoved();
  return (
    <BillingPaywallFooter
      disabled={disabled}
      data-paid-only="footer"
      badge={<PaidBadge>{t("services.paidOnlyBadge")}</PaidBadge>}
      message={message}
      action={
        <Button
          asChild
          size="sm"
          className={cn("shrink-0", TOUCH_TARGET_HEIGHT)}
        >
          <Link to="/services/$serviceId/compute" params={{ serviceId }}>
            {t("services.paidOnlyUpgrade")}
          </Link>
        </Button>
      }
    />
  );
}

/** PaidOnlyFooter's loading frame: the same strip with its badge, sentence
 *  and button laid out invisibly, so it wraps where the ready one does, and
 *  dimmed when that one will be. */
export function PaidOnlyFooterSkeleton({ message }: { message: string }) {
  const { t } = useTranslations();
  const disabled = usePaymentMethodRemoved();
  return (
    <BillingPaywallFooterSkeleton
      disabled={disabled}
      data-skeleton-item="paid-only-footer"
      badge={
        <PaidBadgeSkeleton>{t("services.paidOnlyBadge")}</PaidBadgeSkeleton>
      }
      message={message}
      action={
        <ReservedButton
          variant="default"
          size="sm"
          className={cn("shrink-0", TOUCH_TARGET_HEIGHT)}
        >
          {t("services.paidOnlyUpgrade")}
        </ReservedButton>
      }
    />
  );
}
