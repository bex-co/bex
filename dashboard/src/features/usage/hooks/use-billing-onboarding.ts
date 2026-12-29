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

import { useCallback, useEffect, useMemo, useState } from "react";
import { useApolloClient, useQuery } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import {
  RESOURCE_POLL_INTERVAL_MS,
  skipPollWhenHidden,
} from "@/common/lib/polling";
import { toast } from "sonner";
import { BillingReadinessDocument } from "@/graphql/definitions";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { useTranslations } from "@/common/hooks/use-translations";
import type { PaymentMethodRejection } from "@/graphql/schema-types";
import {
  createCheckoutSession,
  createPortalSession,
} from "../lib/billing-sessions";

export interface BillingTaxReadiness {
  configured: boolean;
  enabled: boolean;
  reason: string;
  productTaxCode: string;
  taxBehavior: string;
  registrationCount: number;
}

export interface BillingReadiness {
  workspaceId: string;
  mode: string;
  customerReady: boolean;
  subscriptionReady: boolean;
  paymentMethodReady: boolean;
  /** Card brand + last four of the method Stripe will charge; both empty for a
   *  non-card method or a degraded read, in which case only the flag is known. */
  paymentMethodBrand: string;
  paymentMethodLast4: string;
  paymentMethodRequired: boolean;
  /** This workspace cannot use any resource until a payment method is bound —
   *  the `all` gate mode refuses it right now (not bound, not excluded, not
   *  comped). Server-derived from the create gate itself (ADR075 D7), so the
   *  sign-up wall (`/setup/payment`) mirrors exactly what the API enforces. */
  paymentMethodOnboardingRequired: boolean;
  /** Why the last card offered was refused at binding (ADR091 D10.5–D10.6):
   *  a PaymentMethodRejection ("PREPAID_CARD", "UNPAID_BALANCE"), or "" when
   *  none is pending. */
  paymentMethodRejection: PaymentMethodRejection | "";
  /** When a payment method can be added again after the workspace removed its
   *  own (RFC 3339, the 1st of the next month); "" when one can be added now. */
  paymentMethodLockedUntil: string;
  lifecycle: BillingLifecycle;
  tax: BillingTaxReadiness;
}

export interface BillingLifecycle {
  status: string;
  reason: string;
  graceDeadline: string;
  enforcementOwned: boolean;
  recoveryPending: boolean;
  allowedActions: string[];
  updatedAt: string;
  /** The invoice owed while the workspace is in grace or enforcement, with
   *  Stripe's hosted page to pay it (w6/m626); null otherwise. */
  overdueInvoice: BillingOverdueInvoice | null;
}

export interface BillingOverdueInvoice {
  id: string;
  /** Stripe's hosted invoice page; "" when Stripe gave none. */
  hostedInvoiceUrl: string;
}

export interface UseBillingOnboardingResult {
  readiness: BillingReadiness | null;
  loading: boolean;
  error: Error | undefined;
  checkoutBusy: boolean;
  portalBusy: boolean;
  openCheckout: () => Promise<void>;
  openPortal: () => Promise<void>;
  refetch: () => Promise<unknown>;
}

export interface UseBillingOnboardingOptions {
  active?: boolean;
  pollInterval?: number;
  checkoutTarget?: "same-tab" | "new-tab";
  /** Root-relative path (query allowed) Stripe sends the browser back to after
   *  Checkout/Portal; `?billing=success|cancelled` is appended for Checkout.
   *  Defaults to the billing page; the sign-up wall passes its own URL so a
   *  new user lands back on the wall, not in the product. */
  returnPath?: string;
}

/** The billing page is the default hosted-session return target. */
export const DEFAULT_BILLING_RETURN_PATH = "/billing";

export function billingReturnURL(
  returnPath: string,
  state?: "success" | "cancelled",
  origin: string = window.location.origin,
): string {
  const url = new URL(returnPath, origin);
  if (state) url.searchParams.set("billing", state);
  return url.toString();
}

export function useBillingOnboarding({
  active = true,
  // The billing and plan pages' baseline; a surface waiting on a card binds
  // passes useBillingConfirmPoll's cadence (w22/101). Each read waits on
  // Stripe (w36/m1148).
  pollInterval = RESOURCE_POLL_INTERVAL_MS,
  checkoutTarget = "same-tab",
  returnPath = DEFAULT_BILLING_RETURN_PATH,
}: UseBillingOnboardingOptions = {}): UseBillingOnboardingResult {
  const client = useApolloClient();
  const { t } = useTranslations();
  const { currentWorkspaceId } = useWorkspace();
  const resolved = currentWorkspaceId != null;
  const { data, loading, error, refetch } = useKeptAnswer(
    useQuery(BillingReadinessDocument, {
      variables: { workspaceId: currentWorkspaceId ?? "" },
      skip: !active || !resolved,
      fetchPolicy: "cache-and-network",
      pollInterval: active ? pollInterval : 0,
      skipPollAttempt: skipPollWhenHidden,
      errorPolicy: "none",
    }),
  );
  // Beside the readiness read, before the buttons that send them show.
  useEffect(() => {
    if (!active) return;
    createCheckoutSession.preload();
    createPortalSession.preload();
  }, [active]);
  const [checkoutBusy, setCheckoutBusy] = useState(false);
  const [portalBusy, setPortalBusy] = useState(false);

  const readiness = useMemo<BillingReadiness | null>(() => {
    const raw = data?.workspaceBillingReadiness;
    if (!raw) return null;
    return {
      workspaceId: raw.workspaceId ?? "",
      mode: raw.mode ?? "",
      customerReady: raw.customerReady ?? false,
      subscriptionReady: raw.subscriptionReady ?? false,
      paymentMethodReady: raw.paymentMethodReady ?? false,
      paymentMethodBrand: raw.paymentMethodBrand ?? "",
      paymentMethodLast4: raw.paymentMethodLast4 ?? "",
      paymentMethodRequired: raw.paymentMethodRequired ?? false,
      paymentMethodOnboardingRequired:
        raw.paymentMethodOnboardingRequired ?? false,
      paymentMethodRejection: raw.paymentMethodRejection ?? "",
      paymentMethodLockedUntil: raw.paymentMethodLockedUntil ?? "",
      lifecycle: {
        status: raw.lifecycle?.status ?? "healthy",
        reason: raw.lifecycle?.reason ?? "",
        graceDeadline: raw.lifecycle?.graceDeadline ?? "",
        enforcementOwned: raw.lifecycle?.enforcementOwned ?? false,
        recoveryPending: raw.lifecycle?.recoveryPending ?? false,
        allowedActions: raw.lifecycle?.allowedActions?.filter(
          (action): action is string => action != null,
        ) ?? ["update_payment_method", "open_portal"],
        updatedAt: raw.lifecycle?.updatedAt ?? "",
        overdueInvoice: raw.lifecycle?.overdueInvoice?.id
          ? {
              id: raw.lifecycle.overdueInvoice.id,
              hostedInvoiceUrl:
                raw.lifecycle.overdueInvoice.hostedInvoiceUrl ?? "",
            }
          : null,
      },
      tax: {
        configured: raw.tax?.configured ?? false,
        enabled: raw.tax?.enabled ?? false,
        reason: raw.tax?.reason ?? "",
        productTaxCode: raw.tax?.productTaxCode ?? "",
        taxBehavior: raw.tax?.taxBehavior ?? "",
        registrationCount: raw.tax?.registrationCount ?? 0,
      },
    };
  }, [data]);

  const openCheckout = useCallback(async () => {
    if (!currentWorkspaceId) return;
    // Preserve the click's user activation while the GraphQL request is in
    // flight. Browsers commonly block a tab first opened after the await.
    const checkoutWindow =
      checkoutTarget === "new-tab"
        ? window.open("about:blank", "_blank")
        : null;
    if (checkoutWindow) checkoutWindow.opener = null;
    setCheckoutBusy(true);
    try {
      const result = await createCheckoutSession.send(client, {
        fetchPolicy: "no-cache",
        variables: {
          workspaceId: currentWorkspaceId,
          successUrl: billingReturnURL(returnPath, "success"),
          cancelUrl: billingReturnURL(returnPath, "cancelled"),
        },
      });
      const url = result.data?.createBillingCheckoutSession?.url;
      if (!url) throw new Error("Checkout returned no hosted URL");
      if (checkoutTarget === "new-tab") {
        if (checkoutWindow) checkoutWindow.location.assign(url);
        else window.location.assign(url);
        setCheckoutBusy(false);
      } else {
        window.location.assign(url);
      }
    } catch (error) {
      checkoutWindow?.close();
      // The server already sends a precise, redacted reason (e.g. a Stripe
      // catalog gap), but the toast is generic — log the real cause so a
      // dead-ended checkout is diagnosable from the browser console, not lost.
      console.error("createBillingCheckoutSession failed", error);
      toast.error(t("usage.billingCheckoutError"));
      setCheckoutBusy(false);
    }
  }, [checkoutTarget, client, currentWorkspaceId, returnPath, t]);

  const openPortal = useCallback(async () => {
    if (!currentWorkspaceId) return;
    setPortalBusy(true);
    try {
      const result = await createPortalSession.send(client, {
        fetchPolicy: "no-cache",
        variables: {
          workspaceId: currentWorkspaceId,
          returnUrl: billingReturnURL(returnPath),
        },
      });
      const url = result.data?.createBillingPortalSession?.url;
      if (!url) throw new Error("Portal returned no hosted URL");
      window.location.assign(url);
    } catch (error) {
      console.error("createBillingPortalSession failed", error);
      toast.error(t("usage.billingPortalError"));
      setPortalBusy(false);
    }
  }, [client, currentWorkspaceId, returnPath, t]);

  return {
    readiness,
    loading: active && (!resolved || loading),
    error,
    checkoutBusy,
    portalBusy,
    openCheckout,
    openPortal,
    refetch,
  };
}
