// Copyright 2026 Tian Pan
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

import type { ReactNode } from "react";
import { CreditCard, TriangleAlert } from "lucide-react";
import { Alert, AlertDescription } from "@/common/components/ui/alert";
import { Badge } from "@/common/components/ui/badge";
import { Button } from "@/common/components/ui/button";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { Skeleton } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import {
  useBillingOnboarding,
  type BillingReadiness,
  type UseBillingOnboardingResult,
} from "../hooks/use-billing-onboarding";
import { useCardWait } from "../hooks/use-card-wait";
import { BillingStatusAlerts } from "./billing-lifecycle-alert";
import { RemoveCard } from "./remove-card";

/**
 * The payment method on file, plus the two hosted actions that change it.
 *
 * This replaced a five-row readiness checklist (Customer / Metered
 * subscription / Payment method / Automatic tax / Collection lifecycle) that
 * exposed bex's Stripe object graph to end users: of those five rows exactly
 * one — is there a card — is a fact a customer can act on, and the other four
 * read as broken setup on a perfectly healthy workspace. The full checklist
 * still exists where it earns its place: the paid-intent dialog
 * (`BillingOnboardingView`), which has to explain precisely why a create was
 * refused. Anything genuinely wrong here surfaces as the lifecycle alert.
 */

/** Stripe brand ids are lowercase slugs; these are their display names. */
const BRAND_LABELS: Record<string, string> = {
  amex: "American Express",
  diners: "Diners Club",
  discover: "Discover",
  eftpos_au: "Eftpos Australia",
  jcb: "JCB",
  mastercard: "Mastercard",
  unionpay: "UnionPay",
  visa: "Visa",
};

function brandLabel(brand: string): string {
  if (!brand) return "";
  return (
    BRAND_LABELS[brand] ??
    // Unknown brand: title-case the slug rather than print "cartes_bancaires".
    brand.replace(/_/g, " ").replace(/\b\w/g, (c) => c.toUpperCase())
  );
}

export interface PaymentMethodCardViewProps {
  readiness: BillingReadiness | null;
  loading: boolean;
  checkoutBusy: boolean;
  portalBusy: boolean;
  onCheckout: () => void;
  onPortal: () => void;
  /** Fail-closed; false disables checkout/portal. */
  canManageBilling: boolean;
  /** Disable-with-reason copy (role denial or grant recovery). */
  billingReason?: string;
  /** Remove card, shown beside the other actions while a card is on file. */
  removeCard?: ReactNode;
  /** Heading element for the card title; defaults to "h2" for top-level /billing. */
  titleAs?: "h2" | "h3" | "div";
}

export function PaymentMethodCardView({
  readiness,
  loading,
  checkoutBusy,
  portalBusy,
  onCheckout,
  onPortal,
  canManageBilling,
  billingReason,
  removeCard,
  titleAs = "h2",
}: PaymentMethodCardViewProps) {
  const { t } = useTranslations();
  const cardWait = useCardWait(readiness);
  const reason =
    billingReason ??
    (canManageBilling ? cardWait : t("capabilities.reasonCanManageBilling"));
  const canAddCard = canManageBilling && !cardWait;
  const testMode = readiness?.mode === "test";
  const brand = brandLabel(readiness?.paymentMethodBrand ?? "");
  const last4 = readiness?.paymentMethodLast4 ?? "";

  return (
    <Card>
      <CardHeader>
        <div className="flex flex-wrap items-center gap-2">
          <CardTitle as={titleAs}>{t("usage.paymentMethodTitle")}</CardTitle>
          {testMode && (
            <Badge variant="secondary">{t("usage.billingTestMode")}</Badge>
          )}
        </div>
      </CardHeader>
      <CardContent className="space-y-4">
        {loading && !readiness ? (
          <Skeleton className="h-10 w-64" />
        ) : !readiness ? (
          <Alert variant="destructive">
            <TriangleAlert aria-hidden="true" />
            <AlertDescription>{t("usage.billingUnavailable")}</AlertDescription>
          </Alert>
        ) : (
          <>
            <div className="flex items-center gap-3 text-sm">
              <CreditCard
                aria-hidden="true"
                className="size-5 shrink-0 text-muted-foreground"
              />
              {!readiness.paymentMethodReady ? (
                <span className="text-muted-foreground">
                  {t("usage.paymentMethodNone")}
                </span>
              ) : brand && last4 ? (
                <span>{t("usage.paymentMethodCard", { brand, last4 })}</span>
              ) : (
                // A non-card method, or a read that could not expand it.
                <span>{t("usage.paymentMethodOnFile")}</span>
              )}
            </div>
            <BillingStatusAlerts
              readiness={readiness}
              update={{
                onUpdatePayment: onCheckout,
                busy: checkoutBusy,
                canManageBilling: canAddCard,
                reason,
              }}
            />
            <div className="flex flex-wrap gap-2">
              <PermissionTooltip reason={reason}>
                <Button
                  loading={checkoutBusy}
                  disabled={!canAddCard}
                  onClick={onCheckout}
                  variant={readiness.paymentMethodReady ? "outline" : "default"}
                >
                  {readiness.paymentMethodReady
                    ? t("usage.billingUpdatePayment")
                    : t("usage.billingAddPayment")}
                </Button>
              </PermissionTooltip>
              <PermissionTooltip reason={reason}>
                <Button
                  variant="outline"
                  loading={portalBusy}
                  disabled={
                    !canAddCard ||
                    !readiness.customerReady ||
                    !readiness.subscriptionReady
                  }
                  onClick={onPortal}
                >
                  {t("usage.billingOpenPortal")}
                </Button>
              </PermissionTooltip>
              {readiness.paymentMethodReady ? removeCard : null}
            </div>
            <p className="text-xs text-muted-foreground">
              {t("usage.billingHostedNote")}
            </p>
          </>
        )}
      </CardContent>
    </Card>
  );
}

export function PaymentMethodCard() {
  return <PaymentMethodCardFor billing={useBillingOnboarding()} removable />;
}

/** The card over a billing state its page already holds (Render's plan pages,
 *  whose Stripe sessions come back to the plan page; w3/m708). */
export function PaymentMethodCardFor({
  billing: state,
  removable = false,
  titleAs,
}: {
  billing: UseBillingOnboardingResult;
  /** Offers Remove card: the Billing page only, as on Render. */
  removable?: boolean;
  titleAs?: "h2" | "h3" | "div";
}) {
  const { t } = useTranslations();
  const capabilities = useCapabilities();
  const reasonKey = capabilities.reasonKey("can_manage_billing");
  const reason = reasonKey ? t(reasonKey) : undefined;
  return (
    <PaymentMethodCardView
      readiness={state.readiness}
      loading={state.loading}
      checkoutBusy={state.checkoutBusy}
      portalBusy={state.portalBusy}
      onCheckout={() => void state.openCheckout()}
      onPortal={() => void state.openPortal()}
      canManageBilling={capabilities.canManageBilling}
      billingReason={reason}
      removeCard={
        removable && state.readiness ? (
          <RemoveCard
            workspaceId={state.readiness.workspaceId}
            reason={
              capabilities.canManageBilling
                ? undefined
                : (reason ?? t("capabilities.reasonCanManageBilling"))
            }
            onRemoved={() => void state.refetch()}
          />
        ) : undefined
      }
      titleAs={titleAs}
    />
  );
}
