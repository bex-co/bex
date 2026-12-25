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

import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { PaymentMethodRejection } from "@/graphql/schema-types";
import type {
  BillingOverdueInvoice,
  BillingReadiness,
} from "../../hooks/use-billing-onboarding";
import {
  BillingStatusAlerts,
  type BillingUpdatePaymentAction,
} from "../billing-lifecycle-alert";

const overdue: BillingOverdueInvoice = {
  id: "in_overdue",
  hostedInvoiceUrl: "https://invoice.stripe.com/i/acct_1/test_overdue",
};

function readinessIn(
  status: string,
  overdueInvoice: BillingOverdueInvoice | null,
): BillingReadiness {
  const enforcement = status !== "grace" && status !== "healthy";
  return {
    workspaceId: "tea-test",
    mode: "live",
    customerReady: true,
    subscriptionReady: true,
    paymentMethodReady: true,
    paymentMethodBrand: "visa",
    paymentMethodLast4: "0341",
    paymentMethodRequired: false,
    paymentMethodOnboardingRequired: false,
    paymentMethodRejection: "",
    paymentMethodLockedUntil: "",
    lifecycle: {
      status,
      reason: "payment_failed",
      graceDeadline: status === "grace" ? "2026-12-01T00:00:00Z" : "",
      enforcementOwned: enforcement,
      recoveryPending: status === "recovering",
      allowedActions: ["update_payment_method", "open_portal"],
      updatedAt: "2026-11-24T00:00:00Z",
      overdueInvoice,
    },
    tax: {
      configured: false,
      enabled: false,
      reason: "",
      productTaxCode: "",
      taxBehavior: "",
      registrationCount: 0,
    },
  };
}

function renderAlert(
  readiness: BillingReadiness,
  update: Partial<BillingUpdatePaymentAction> = {},
) {
  const onUpdatePayment = vi.fn();
  render(
    <BillingStatusAlerts
      readiness={readiness}
      update={{
        onUpdatePayment,
        busy: false,
        canManageBilling: true,
        ...update,
      }}
    />,
  );
  return onUpdatePayment;
}

describe("BillingStatusAlerts overdue actions (w6/m626)", () => {
  it.each(["grace", "enforcing", "enforced"])(
    "offers Pay Now and Update payment method while %s with an open invoice",
    (status) => {
      const onUpdatePayment = renderAlert(readinessIn(status, overdue));
      const pay = screen.getByRole("link", { name: "Pay Now" });
      expect(pay).toHaveAttribute("href", overdue.hostedInvoiceUrl);
      expect(pay).toHaveAttribute("target", "_blank");
      expect(pay).toHaveAttribute("rel", "noopener noreferrer");
      fireEvent.click(
        screen.getByRole("button", { name: "Update payment method" }),
      );
      expect(onUpdatePayment).toHaveBeenCalledOnce();
    },
  );

  it.each(["grace", "enforced"])(
    "offers neither while %s with no open invoice",
    (status) => {
      renderAlert(readinessIn(status, null));
      expect(screen.getByTestId("billing-lifecycle-alert")).toBeInTheDocument();
      expect(screen.queryByRole("link")).not.toBeInTheDocument();
      expect(screen.queryByRole("button")).not.toBeInTheDocument();
    },
  );

  it("offers nothing once the payment is recovering", () => {
    renderAlert(readinessIn("recovering", overdue));
    expect(screen.queryByRole("link")).not.toBeInTheDocument();
    expect(screen.queryByRole("button")).not.toBeInTheDocument();
  });

  it("keeps Pay Now for a member who cannot change the card", () => {
    renderAlert(readinessIn("enforced", overdue), { canManageBilling: false });
    expect(screen.getByRole("link", { name: "Pay Now" })).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Update payment method" }),
    ).toBeDisabled();
  });

  it("drops a hosted link that is not plain https", () => {
    renderAlert(
      readinessIn("grace", {
        id: "in_overdue",
        hostedInvoiceUrl: "javascript:alert(1)",
      }),
    );
    expect(screen.queryByRole("link")).not.toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Update payment method" }),
    ).toBeEnabled();
  });
});

// w2/m1124: a billing state the dashboard has no words for sends the reader to
// the portal or to support, as a link.
// Without a payment method on file the alert asks for another card; with one,
// it says that one still stands.
describe("BillingStatusAlerts refused card (ADR091 D10.5)", () => {
  it.each([
    [
      PaymentMethodRejection.PrepaidCard,
      false,
      "Prepaid cards aren't accepted; add a credit or debit card.",
    ],
    [
      PaymentMethodRejection.PrepaidCard,
      true,
      "The last card added wasn't accepted because it is prepaid. The payment method on file hasn't changed.",
    ],
    [
      PaymentMethodRejection.UnpaidBalance,
      false,
      "This card is linked to an unpaid balance; add a different card.",
    ],
    [
      PaymentMethodRejection.UnpaidBalance,
      true,
      "The last card added wasn't accepted because it is linked to an unpaid balance. The payment method on file hasn't changed.",
    ],
  ])("%s, payment method on file: %s", (reason, onFile, copy) => {
    renderAlert({
      ...readinessIn("healthy", null),
      paymentMethodReady: onFile,
      paymentMethodRejection: reason,
    });
    expect(screen.getByTestId("payment-method-rejection")).toHaveTextContent(
      copy,
    );
  });

  it("shows nothing once a card is accepted", () => {
    renderAlert(readinessIn("healthy", null));
    expect(screen.queryByTestId("payment-method-rejection")).toBeNull();
  });
});

describe("BillingStatusAlerts unknown lifecycle state", () => {
  it("links support", () => {
    renderAlert(readinessIn("suspended_for_review", null));
    expect(screen.getByTestId("billing-lifecycle-alert")).toHaveTextContent(
      "Billing state is payment_failed. Use the billing portal or contact support.",
    );
    expect(
      screen.getByRole("link", { name: "contact support" }),
    ).toHaveAttribute("href", "mailto:support@bex.co");
  });
});
