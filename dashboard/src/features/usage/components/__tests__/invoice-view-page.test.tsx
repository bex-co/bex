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

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import type { ReactNode } from "react";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import {
  useUsage,
  type BillingInvoice,
  type UsageSummary,
} from "@/features/usage/hooks/use-usage";
import { InvoiceViewPage } from "@/features/usage/components/invoice-view-page";
import { InvoiceViewPageSkeleton } from "@/features/usage/components/invoice-view-skeleton";

vi.mock("@/features/usage/hooks/use-usage", async (importOriginal) => {
  const actual =
    await importOriginal<typeof import("@/features/usage/hooks/use-usage")>();
  return { ...actual, useUsage: vi.fn() };
});

vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: ReactNode }) => <>{children}</>,
}));

const PDF = "https://pay.stripe.com/invoice/acct_1/oct/pdf";
const HOSTED = "https://invoice.stripe.com/i/acct_1/oct";

function makeInvoice(over: Partial<BillingInvoice> = {}): BillingInvoice {
  return {
    id: "in_oct",
    status: "PAID",
    kind: "cycle",
    amountUsd: "25.00",
    creditsAppliedUsd: "0.00",
    amountDueUsd: "25.00",
    currency: "USD",
    periodStart: "2026-10-01T00:00:00Z",
    periodEnd: "2026-11-01T00:00:00Z",
    hostedInvoiceUrl: HOSTED,
    invoicePdfUrl: PDF,
    ...over,
  };
}

function makeSummary(over: Partial<UsageSummary> = {}): UsageSummary {
  return {
    workspaceId: "tea-1",
    period: "2026-11",
    coverage: { state: "complete", through: "", degradedSources: [] },
    freeInstanceHours: { used: 0, included: 750 },
    buildMinutes: { used: 0, included: 500 },
    includedBandwidth: { used: 0, included: 100 },
    customDomains: null,
    agentModel: null,
    estimatedCost: {
      totalUsd: "25.00",
      resources: [
        {
          serviceId: "srv-api",
          serviceName: "orders-api",
          deleted: false,
          resourceKind: "service",
          costUsd: "25.00",
          charges: [
            {
              kind: "instance_seconds",
              tier: "standard",
              unit: "hr",
              rateUsd: "0.0347",
              quantity: "720",
              costUsd: "25.00",
            },
          ],
        },
      ],
    },
    billing: {
      currentCost: {
        amountUsd: "12.50",
        creditsAppliedUsd: "0.00",
        amountDueUsd: "12.50",
        currency: "USD",
        periodStart: "2026-11-01T00:00:00Z",
        periodEnd: "2026-12-01T00:00:00Z",
      },
      invoices: [makeInvoice()],
      credits: null,
    },
    ...over,
  };
}

async function renderView(ui: ReactNode, initialPath = "/i/in_oct/view") {
  const rootRoute = createRootRoute();
  const billingRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/billing",
    component: () => null,
  });
  const targetRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "$",
    component: () => ui,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([billingRoute, targetRoute]),
    history: createMemoryHistory({ initialEntries: [initialPath] }),
    context: { client: {} as never, session: null },
  });
  await router.load();
  return render(<RouterProvider router={router} />);
}

describe("InvoiceViewPage (w3/149)", () => {
  const mockedUseUsage = vi.mocked(useUsage);
  const now = new Date(2026, 10, 29); // Nov 29, 2026

  beforeEach(() => {
    mockedUseUsage.mockReset();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("renders a finalized invoice at /i/<id>/view with Download CSV and PDF", async () => {
    const summary = makeSummary();
    mockedUseUsage.mockReturnValue({
      summary,
      loading: false,
      error: undefined,
    });

    await renderView(
      <InvoiceViewPage mode="invoice" invoiceId="in_oct" now={now} />,
      "/i/in_oct/view",
    );

    expect(
      screen.getByRole("heading", { name: "Invoice for October 2026" }),
    ).toBeInTheDocument();
    expect(screen.getByText("Paid")).toBeInTheDocument();
    expect(screen.getByText("$25.00 USD")).toBeInTheDocument();
    expect(
      screen.queryByTestId("unpaid-invoice-banner"),
    ).not.toBeInTheDocument();

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Download" }));
    const items = within(await screen.findByRole("menu")).getAllByRole(
      "menuitem",
    );
    expect(items.map((item) => item.textContent)).toEqual([
      "Download as CSV",
      "Download as PDF",
    ]);
    expect(items[1]).toHaveAttribute("href", PDF);
  });

  it("renders /usage/<id>/view with Render's Usage title and overdue Pay Invoice banner", async () => {
    const unpaid = makeInvoice({
      id: "in_due",
      status: "OPEN",
      amountUsd: "74.78",
      creditsAppliedUsd: "20.00",
      amountDueUsd: "54.78",
    });
    mockedUseUsage.mockReturnValue({
      summary: makeSummary({
        billing: {
          currentCost: null,
          invoices: [unpaid],
          credits: null,
        },
      }),
      loading: false,
      error: undefined,
    });

    await renderView(
      <InvoiceViewPage mode="usage" invoiceId="in_due" now={now} />,
      "/usage/in_due/view",
    );

    expect(
      screen.getByRole("heading", { name: "Usage for October 2026" }),
    ).toBeInTheDocument();
    const banner = screen.getByTestId("unpaid-invoice-banner");
    expect(within(banner).getByText("Unpaid Invoice")).toBeInTheDocument();
    expect(
      within(banner).getByText("Your invoice for October 2026 is overdue."),
    ).toBeInTheDocument();
    expect(
      within(banner).getByRole("link", { name: "Pay Invoice" }),
    ).toHaveAttribute("href", HOSTED);

    // Subtotal, credits applied link, and amount due are all shown.
    expect(screen.getByText("$74.78 USD")).toBeInTheDocument();
    expect(screen.getByText("−$20.00 USD")).toBeInTheDocument();
    expect(screen.getByText("$54.78 USD")).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Credits applied" }),
    ).toHaveAttribute("href", "/billing#credit-balance");
  });

  it("renders PageNotFound with an Invoice History link for a missing invoice id", async () => {
    mockedUseUsage.mockReturnValue({
      summary: makeSummary(),
      loading: false,
      error: undefined,
    });

    const { container } = await renderView(
      <InvoiceViewPage mode="invoice" invoiceId="in_missing" now={now} />,
      "/i/in_missing/view",
    );

    expect(
      container.querySelector('[data-resource-state="page-not-found"]'),
    ).not.toBeNull();
    expect(screen.getByText("in_missing")).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Invoice History" }),
    ).toHaveAttribute("href", "/billing#invoice-history");
  });

  it("renders /pending-invoice/<month>/<year>/view with CSV download only", async () => {
    mockedUseUsage.mockReturnValue({
      summary: makeSummary({ period: "2026-11" }),
      loading: false,
      error: undefined,
    });

    await renderView(
      <InvoiceViewPage
        mode="pending"
        month="November"
        year="2026"
        now={now}
      />,
      "/pending-invoice/November/2026/view",
    );

    expect(mockedUseUsage).toHaveBeenCalledWith("2026-11", { skip: false });
    expect(
      screen.getByRole("heading", { name: "Invoice for November 2026" }),
    ).toBeInTheDocument();

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Download" }));
    const items = within(await screen.findByRole("menu")).getAllByRole(
      "menuitem",
    );
    expect(items.map((item) => item.textContent)).toEqual(["Download as CSV"]);
  });

  it.each([
    ["invalid month", "Bogus", "2026"],
    ["future month", "December", "2026"],
  ])(
    "renders PageNotFound without querying for a pending invoice with %s",
    async (_label, month, year) => {
      mockedUseUsage.mockReturnValue({
        summary: null,
        loading: false,
        error: undefined,
      });

      const { container } = await renderView(
        <InvoiceViewPage mode="pending" month={month} year={year} now={now} />,
        `/pending-invoice/${month}/${year}/view`,
      );

      expect(mockedUseUsage).toHaveBeenCalledWith(undefined, { skip: true });
      expect(
        container.querySelector('[data-resource-state="page-not-found"]'),
      ).not.toBeNull();
      expect(screen.getByText("pending invoice")).toBeInTheDocument();
      expect(
        screen.getByRole("link", { name: "Invoice History" }),
      ).toHaveAttribute("href", "/billing#invoice-history");
    },
  );

  it("denies access without querying when can_view_billing is denied", async () => {
    vi.mocked(useCapabilities).mockReturnValue({
      ...useCapabilities(),
      canViewBilling: false,
      denied: (cap: string) => cap === "can_view_billing",
    });

    await renderView(
      <InvoiceViewPage mode="invoice" invoiceId="in_oct" now={now} />,
      "/i/in_oct/view",
    );

    expect(mockedUseUsage).not.toHaveBeenCalled();
    expect(
      screen.getByText("Billing details aren’t available to your role"),
    ).toBeInTheDocument();
  });

  it("renders the tailored pending skeleton while loading", async () => {
    mockedUseUsage.mockReturnValue({
      summary: null,
      loading: true,
      error: undefined,
    });

    const { container } = await renderView(
      <InvoiceViewPage mode="invoice" invoiceId="in_oct" now={now} />,
      "/i/in_oct/view",
    );
    const { container: standalone } = render(<InvoiceViewPageSkeleton />);

    expect(
      container.querySelector('[data-route-skeleton="invoice-view"]'),
    ).not.toBeNull();
    expect(
      standalone.querySelector('[data-skeleton-region="charges"]'),
    ).not.toBeNull();
  });
});
