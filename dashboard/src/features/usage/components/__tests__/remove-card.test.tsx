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

import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { CombinedGraphQLErrors } from "@apollo/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { nextCardDate } from "../../hooks/use-card-wait";
import { RemoveCard } from "../remove-card";

const mutate = vi.hoisted(() => vi.fn());
const toastSuccess = vi.hoisted(() => vi.fn());

vi.mock("@apollo/client/react", () => ({ useMutation: () => [mutate] }));
vi.mock("sonner", () => ({ toast: { success: toastSuccess } }));

function refusal(code: string, extensions: Record<string, unknown> = {}) {
  return new CombinedGraphQLErrors({
    errors: [{ message: "refused", extensions: { code, ...extensions } }],
  });
}

const done = {
  data: {
    removeWorkspacePaymentMethod: {
      paymentMethodLockedUntil: "2027-01-01T00:00:00Z",
    },
  },
};

const sentence =
  "I understand that removing my card means that I cannot create / restore my paid services and features until after January 1, 2027";

function openDialog(reason?: string) {
  const onRemoved = vi.fn();
  render(
    <RemoveCard workspaceId="tea-a" reason={reason} onRemoved={onRemoved} />,
  );
  fireEvent.click(screen.getByRole("button", { name: "Remove card" }));
  return onRemoved;
}

/** The dialog's own submit, which hides the page's button behind it. */
const submitButton = () => screen.getByRole("button", { name: "Remove card" });

function confirmAndSubmit() {
  fireEvent.click(screen.getByRole("checkbox", { name: sentence }));
  fireEvent.click(submitButton());
}

describe("RemoveCard (w10/m1209)", () => {
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ["Date"], now: Date.UTC(2026, 11, 23) });
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.clearAllMocks();
  });

  it("waits for Render's confirmation, then removes the card", async () => {
    mutate.mockResolvedValue(done);
    const onRemoved = openDialog();
    expect(submitButton()).toBeDisabled();
    expect(
      screen.getByText(/You can add a card again from January 1, 2027\./),
    ).toBeInTheDocument();
    confirmAndSubmit();
    await waitFor(() => expect(onRemoved).toHaveBeenCalledOnce());
    expect(mutate).toHaveBeenCalledWith({
      variables: { workspaceId: "tea-a" },
    });
    expect(toastSuccess).toHaveBeenCalledWith(
      "Card removed. You can add another from January 1, 2027.",
    );
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("names what is still billed, and why suspending it is not enough", async () => {
    mutate.mockRejectedValue(
      refusal("PAYMENT_METHOD_IN_USE", {
        resources: [
          { kind: "service", id: "srv-1", name: "api" },
          { kind: "postgres", id: "dpg-1", name: "orders" },
        ],
      }),
    );
    const onRemoved = openDialog();
    confirmAndSubmit();
    const alert = await screen.findByTestId("card-in-use-alert");
    expect(alert).toHaveTextContent(
      "To remove your card, you must downgrade, suspend, or delete your paid services.",
    );
    expect(alert).toHaveTextContent("api Service");
    expect(alert).toHaveTextContent("orders Postgres");
    expect(alert).toHaveTextContent("even while suspended");
    expect(onRemoved).not.toHaveBeenCalled();
  });

  it("asks for the Hobby plan when the plan is all that is paid", async () => {
    mutate.mockRejectedValue(
      refusal("PAYMENT_METHOD_IN_USE", {
        resources: [{ kind: "workspace_plan", id: "tea-a", name: "pro" }],
      }),
    );
    openDialog();
    confirmAndSubmit();
    const alert = await screen.findByTestId("card-in-use-alert");
    expect(alert).toHaveTextContent(
      "To remove your card, change this workspace to the Hobby plan.",
    );
    expect(alert).not.toHaveTextContent("even while suspended");
  });

  it("links the invoice a declined charge left unpaid", async () => {
    mutate.mockRejectedValue(
      refusal("BILLING_BALANCE_DUE", {
        workspaceId: "tea-a",
        amountDueCents: 300,
        currency: "usd",
        hostedInvoiceUrl: "https://invoice.stripe.com/i/acct_1/test_1",
      }),
    );
    openDialog();
    confirmAndSubmit();
    expect(await screen.findByTestId("balance-due-alert")).toHaveTextContent(
      "This workspace has an unpaid balance of $3.00. Pay the invoice, then try again.",
    );
    expect(screen.getByRole("link", { name: /Pay invoice/ })).toHaveAttribute(
      "href",
      "https://invoice.stripe.com/i/acct_1/test_1",
    );
  });

  it("retries while the final usage is still counted", async () => {
    vi.useFakeTimers({
      shouldAdvanceTime: true,
      now: Date.UTC(2026, 11, 23),
    });
    mutate
      .mockRejectedValueOnce(refusal("BILLING_SETTLING"))
      .mockResolvedValue(done);
    const onRemoved = openDialog();
    confirmAndSubmit();
    expect(
      await screen.findByTestId("billing-settling-alert"),
    ).toBeInTheDocument();
    await vi.advanceTimersByTimeAsync(15_000);
    await waitFor(() => expect(onRemoved).toHaveBeenCalledOnce());
    expect(mutate).toHaveBeenCalledTimes(2);
  });

  it("says so when the removal failed", async () => {
    mutate.mockRejectedValue(new TypeError("Failed to fetch"));
    openDialog();
    confirmAndSubmit();
    expect(
      await screen.findByText("Could not remove the card. Try again."),
    ).toBeInTheDocument();
    expect(submitButton()).toBeEnabled();
  });

  it("is disabled with a reason for a member who cannot manage billing", () => {
    openDialog("Only billing managers can do this.");
    expect(screen.getByRole("button", { name: "Remove card" })).toBeDisabled();
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});

describe("nextCardDate", () => {
  it.each([
    ["2026-12-23T10:00:00Z", "2027-01-01T00:00:00.000Z"],
    ["2026-01-31T23:59:59Z", "2026-02-01T00:00:00.000Z"],
    ["2026-05-31T22:00:00-07:00", "2026-07-01T00:00:00.000Z"],
  ])("after %s is %s", (now, want) => {
    expect(nextCardDate(new Date(now))).toBe(want);
  });
});
