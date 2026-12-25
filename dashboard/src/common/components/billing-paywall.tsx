import type { ComponentProps, ReactNode } from "react";
import { CardContent } from "@/common/components/ui/card";
import { ReservedText } from "@/common/components/reserved-skeleton";
import { cn } from "@/common/lib/utils/utils";

/**
 * Render's paywalled Settings section: its `Block` drawn `disabled`, so what
 * sits under the heading is dimmed and inert (`opacity-50 pointer-events-none`,
 * `aria-disabled`, `inert`), with a `BillingPaywallFooter` as `renderEnd`.
 * A section that is not gated draws its content as it is.
 */
export function PaywallCardContent({
  gated,
  className,
  ...props
}: ComponentProps<typeof CardContent> & { gated: boolean }) {
  return (
    <CardContent
      {...props}
      className={cn(
        className,
        gated && "pointer-events-none opacity-50 select-none",
      )}
      inert={gated}
      aria-disabled={gated || undefined}
    />
  );
}

// Render's footer stacks below its container's small width and is one row
// above it; it runs edge to edge under the card's last row, its padding
// cancelled.
const FOOTER_CLASS =
  "bg-muted/40 -mb-5 flex flex-col items-start gap-4 rounded-b-xl border-t px-5 py-4 sm:flex-row sm:items-center sm:justify-between sm:py-3";
const FOOTER_TEXT_CLASS =
  "flex min-w-0 flex-col items-start gap-4 sm:flex-row sm:items-center";

/** Render's look for an upgrade strip while the workspace's payment method is
 *  removed (w1/295): half opacity, out of the pointer's reach. */
const PAYWALL_DISABLED_CLASS = "pointer-events-none opacity-50";

/**
 * An upgrade strip's button. `disabled` also takes it from the keyboard, which
 * `pointer-events-none` alone does not, and leaves the strip's sentence to
 * assistive tech. The wrapper has no box, so the button stays the strip's own
 * flex item.
 */
function PaywallAction({
  disabled,
  children,
}: {
  disabled: boolean;
  children: ReactNode;
}) {
  return (
    <span className="contents" inert={disabled}>
      {children}
    </span>
  );
}

type PaywallFooterProps = Omit<ComponentProps<"div">, "children"> & {
  badge: ReactNode;
  message: string;
  /** The upgrade button. */
  action: ReactNode;
  /** The workspace's payment method is removed (`usePaymentMethodRemoved`). */
  disabled: boolean;
};

/**
 * Render's `BillingPaywallFooter`: a strip along a gated card's bottom edge
 * holding a plan badge, the section's sentence and its upgrade button.
 */
export function BillingPaywallFooter({
  badge,
  message,
  action,
  disabled,
  className,
  ...props
}: PaywallFooterProps) {
  return (
    <div
      {...props}
      role="note"
      className={cn(
        FOOTER_CLASS,
        disabled && PAYWALL_DISABLED_CLASS,
        className,
      )}
    >
      <span className={FOOTER_TEXT_CLASS}>
        {badge}
        <span className="text-sm">{message}</span>
      </span>
      <PaywallAction disabled={disabled}>{action}</PaywallAction>
    </div>
  );
}

/**
 * The same notice inside a Metrics card, as a bordered row that wraps on a
 * phone: Render's `BillingPaywallFooter` there too.
 */
export function PaywallBanner({
  badge,
  message,
  action,
  disabled,
}: Pick<PaywallFooterProps, "badge" | "action" | "disabled"> & {
  message: ReactNode;
}) {
  return (
    <div
      role="note"
      className={cn(
        "bg-muted/40 flex flex-wrap items-center gap-x-4 gap-y-3 rounded-md border p-3 text-sm",
        disabled && PAYWALL_DISABLED_CLASS,
      )}
    >
      {badge}
      <p className="min-w-0 flex-1 basis-64">{message}</p>
      <PaywallAction disabled={disabled}>{action}</PaywallAction>
    </div>
  );
}

/** {@link BillingPaywallFooter}'s loading frame: the same strip with its
 *  sentence laid out invisibly, so it wraps where the ready one does. The
 *  badge and action are the caller's reserved ones. */
export function BillingPaywallFooterSkeleton({
  badge,
  message,
  action,
  disabled,
  className,
  ...props
}: PaywallFooterProps) {
  return (
    <div
      {...props}
      className={cn(
        FOOTER_CLASS,
        disabled && PAYWALL_DISABLED_CLASS,
        className,
      )}
    >
      <span className={FOOTER_TEXT_CLASS}>
        {badge}
        <span className="relative text-sm">
          <ReservedText>{message}</ReservedText>
        </span>
      </span>
      {action}
    </div>
  );
}
