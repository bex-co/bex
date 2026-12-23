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

import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { BillingReadiness } from "../../hooks/use-billing-onboarding";
import { BillingOnboardingView } from "../billing-onboarding";
import { PaymentMethodCardView } from "../payment-method-card";

function readiness(overrides: Partial<BillingReadiness>): BillingReadiness {
  return {
    workspaceId: "tea-a",
    mode: "live",
    customerReady: true,
    subscriptionReady: true,
    paymentMethodReady: false,
    paymentMethodBrand: "",
    paymentMethodLast4: "",
    paymentMethodRequired: true,
    paymentMethodOnboardingRequired: false,
    paymentMethodRejection: "",
    paymentMethodLockedUntil: "",
    lifecycle: {
      status: "healthy",
      reason: "",
      graceDeadline: "",
      enforcementOwned: false,
      recoveryPending: false,
      allowedActions: [],
      updatedAt: "",
      overdueInvoice: null,
    },
    tax: {
      configured: false,
      enabled: false,
      reason: "",
      productTaxCode: "",
      taxBehavior: "",
      registrationCount: 0,
    },
    ...overrides,
  };
}

const actions = {
  loading: false,
  checkoutBusy: false,
  portalBusy: false,
  onCheckout: vi.fn(),
  onPortal: vi.fn(),
  canManageBilling: true,
};

// Both surfaces that offer Add payment method (w10/m1209).
describe.each([
  ["the Billing page's card", PaymentMethodCardView],
  ["the paid-intent dialog", BillingOnboardingView],
])("%s after the card was removed", (_, View) => {
  it("says when a card can be added and offers none before", () => {
    render(
      <View
        {...actions}
        readiness={readiness({
          paymentMethodLockedUntil: "2027-01-01T00:00:00Z",
        })}
      />,
    );
    expect(screen.getByTestId("card-wait-alert")).toHaveTextContent(
      "This workspace’s card was removed. You can add a payment method from January 1, 2027.",
    );
    expect(
      screen.getByRole("button", { name: "Add payment method" }),
    ).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "Open billing portal" }),
    ).toBeDisabled();
  });

  it("offers one once the wait is over", () => {
    render(<View {...actions} readiness={readiness({})} />);
    expect(screen.queryByTestId("card-wait-alert")).toBeNull();
    expect(
      screen.getByRole("button", { name: "Add payment method" }),
    ).toBeEnabled();
  });
});

describe("PaymentMethodCardView Remove card", () => {
  it("shows only while a card is on file", () => {
    const { rerender } = render(
      <PaymentMethodCardView
        {...actions}
        readiness={readiness({ paymentMethodReady: true })}
        removeCard={<button type="button">remove</button>}
      />,
    );
    expect(screen.getByRole("button", { name: "remove" })).toBeInTheDocument();
    rerender(
      <PaymentMethodCardView
        {...actions}
        readiness={readiness({})}
        removeCard={<button type="button">remove</button>}
      />,
    );
    expect(screen.queryByRole("button", { name: "remove" })).toBeNull();
  });
});
