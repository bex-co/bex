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

import { useState } from "react";
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

const billingMock = vi.hoisted(() => ({
  setPaymentReady: null as null | ((ready: boolean) => void),
  openCheckout: vi.fn(),
  openPortal: vi.fn(),
  refetch: vi.fn().mockResolvedValue(undefined),
  options: [] as { active?: boolean; pollInterval?: number }[],
}));

vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: "tea-a" }),
}));

vi.mock("@/features/usage/hooks/use-billing-onboarding", async () => {
  const React = await import("react");
  return {
    useBillingOnboarding: (options: {
      active?: boolean;
      pollInterval?: number;
    }) => {
      billingMock.options.push(options);
      const [paymentMethodReady, setPaymentMethodReady] = React.useState(false);
      billingMock.setPaymentReady = setPaymentMethodReady;
      return {
        readiness: {
          workspaceId: "tea-a",
          mode: "test",
          customerReady: true,
          subscriptionReady: true,
          paymentMethodReady,
          paymentMethodBrand: "",
          paymentMethodLast4: "",
          paymentMethodRequired: false,
          paymentMethodOnboardingRequired: false,
          lifecycle: {
            status: "healthy",
            reason: "",
            graceDeadline: "",
            enforcementOwned: false,
            recoveryPending: false,
            allowedActions: ["update_payment_method", "open_portal"],
            updatedAt: "",
            overdueInvoice: null,
          },
          tax: {
            configured: true,
            enabled: true,
            reason: "",
            productTaxCode: "txcd_test",
            taxBehavior: "exclusive",
            registrationCount: 1,
          },
        },
        loading: false,
        error: undefined,
        checkoutBusy: false,
        portalBusy: false,
        openCheckout: billingMock.openCheckout,
        openPortal: billingMock.openPortal,
        refetch: billingMock.refetch,
      };
    },
  };
});

import { PaymentRequiredProvider } from "../payment-required";
import { usePaymentRequiredGate } from "../payment-required-context";
import { isPaymentOnboardingCancelled } from "../payment-required-error";

function paymentRequiredError() {
  return new CombinedGraphQLErrors({
    data: null,
    errors: [
      {
        message:
          "You must enter payment information to perform this request. Add a payment method on the Billing page of the bex dashboard, then retry.",
        extensions: {
          code: "PAYMENT_REQUIRED",
          errorCode: "payment_info_required",
        },
      },
    ],
  });
}

function PaidAction({ action }: { action: () => Promise<string> }) {
  const paymentGate = usePaymentRequiredGate();
  const [status, setStatus] = useState("idle");
  const run = async () => {
    try {
      await paymentGate.run(action);
      setStatus("complete");
    } catch (error) {
      setStatus(isPaymentOnboardingCancelled(error) ? "cancelled" : "error");
    }
  };
  return (
    <>
      <button onClick={() => void run()}>Run paid action</button>
      <span>{status}</span>
    </>
  );
}

beforeEach(() => {
  billingMock.setPaymentReady = null;
  billingMock.openCheckout.mockReset();
  billingMock.openPortal.mockReset();
  billingMock.refetch.mockReset().mockResolvedValue(undefined);
  billingMock.options.length = 0;
});

describe("PaymentRequiredProvider", () => {
  it("opens hosted onboarding, polls readiness, and resumes the exact interrupted action", async () => {
    const action = vi
      .fn<() => Promise<string>>()
      .mockRejectedValueOnce(paymentRequiredError())
      .mockResolvedValueOnce("created");
    billingMock.openCheckout.mockImplementation(async () => {
      billingMock.setPaymentReady?.(true);
    });
    render(
      <PaymentRequiredProvider>
        <PaidAction action={action} />
      </PaymentRequiredProvider>,
    );

    fireEvent.click(screen.getByRole("button", { name: "Run paid action" }));
    expect(
      await screen.findByRole("dialog", {
        name: "Add a payment method to continue",
      }),
    ).toBeInTheDocument();
    fireEvent.click(
      screen.getByRole("button", { name: "Add test payment method" }),
    );

    await waitFor(() => expect(action).toHaveBeenCalledTimes(2));
    await waitFor(() =>
      expect(screen.getByText("complete")).toBeInTheDocument(),
    );
    expect(billingMock.openCheckout).toHaveBeenCalledOnce();
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("reads readiness every 25 s until Checkout opens, then every 2 s while the card binds (w22/101)", async () => {
    const action = vi
      .fn<() => Promise<string>>()
      .mockRejectedValue(paymentRequiredError());
    render(
      <PaymentRequiredProvider>
        <PaidAction action={action} />
      </PaymentRequiredProvider>,
    );
    // Closed, the dialog reads nothing.
    expect(billingMock.options.at(-1)).toMatchObject({ active: false });

    fireEvent.click(screen.getByRole("button", { name: "Run paid action" }));
    await screen.findByRole("dialog");
    // Each read waits on Stripe, and nothing can bind a card before Checkout.
    expect(billingMock.options.at(-1)).toMatchObject({
      active: true,
      pollInterval: 25_000,
    });

    fireEvent.click(
      screen.getByRole("button", { name: "Add test payment method" }),
    );
    expect(billingMock.openCheckout).toHaveBeenCalledOnce();
    expect(billingMock.options.at(-1)).toMatchObject({
      active: true,
      pollInterval: 2_000,
    });

    // Bound: the dialog stops reading altogether (w9/m62 t003).
    act(() => billingMock.setPaymentReady?.(true));
    await waitFor(() =>
      expect(billingMock.options.at(-1)).toMatchObject({ active: false }),
    );
  });

  it("cancels without retrying or leaking a generic error", async () => {
    const action = vi
      .fn<() => Promise<string>>()
      .mockRejectedValue(paymentRequiredError());
    render(
      <PaymentRequiredProvider>
        <PaidAction action={action} />
      </PaymentRequiredProvider>,
    );

    fireEvent.click(screen.getByRole("button", { name: "Run paid action" }));
    await screen.findByRole("dialog");
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));

    await waitFor(() =>
      expect(screen.getByText("cancelled")).toBeInTheDocument(),
    );
    expect(action).toHaveBeenCalledOnce();
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });
});
