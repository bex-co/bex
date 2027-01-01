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

import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen } from "@testing-library/react";
import i18n from "@/i18n/init";
import { codedGraphQLError, uncodedGraphQLError } from "@/test/mocks/apollo";
import { UsagePage } from "../usage-page";
import { BillingPageSkeleton } from "../billing-page-skeleton";
import { expectSameSections } from "@/test/page-sections";
import { useUsage, type UsageSummary } from "@/features/usage/hooks/use-usage";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import {
  billingCapabilities,
  contributorCapabilities,
  mockCapabilities,
  viewerCapabilities,
} from "@/test/mocks/capabilities";

vi.mock("@/features/usage/hooks/use-usage", () => ({
  useUsage: vi.fn(),
}));

// The page composes cards; each card's own behaviour has its own test file, so
// stub the ones that reach for their own data source.
vi.mock("@/features/usage/components/resource-caps", () => ({
  WorkspaceResourceCaps: () => (
    <div data-slot="card" data-testid="included-usage" />
  ),
}));

vi.mock("@/features/usage/components/plan-card", () => ({
  PlanCard: ({ fee }: { fee: { chargedFrom: string } | null }) => (
    <div data-testid="plan-card">{fee?.chargedFrom}</div>
  ),
}));

vi.mock("@/features/usage/components/payment-method-card", () => ({
  PaymentMethodCard: () => <div data-testid="payment-method-card" />,
}));

vi.mock("@/features/usage/components/billing-email-card", () => ({
  BillingEmailCard: () => <div data-testid="billing-email-card" />,
}));

vi.mock("@/features/usage/components/billing-info-card", () => ({
  BillingInfoCard: () => <div data-testid="billing-info-card" />,
}));

// The page mounts the section nav twice (mobile bar + desktop rail), and its
// labels are the card titles, so leaving it in makes every title query
// ambiguous. It has its own test.
vi.mock("@/features/usage/components/usage-navigation", () => ({
  UsageNavigation: () => <nav data-testid="usage-navigation" />,
}));

vi.mock("@/features/usage/lib/period", () => ({
  periodFor: vi.fn((n: number) => {
    const d = new Date(2026, 6, 15); // fixed: July 2026
    d.setMonth(d.getMonth() - n);
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}`;
  }),
  periodLabel: vi.fn((period: string) => period),
}));

// The page scrolls Render's anchors to their cards through the router's hash;
// these tests render it without a router (the anchors have their own test,
// routes/__tests__/render-section-anchors.test.tsx).
vi.mock("@/common/hooks/use-scroll-to-hashed-card", () => ({
  useScrollToHashedCard: () => {},
}));

// DashboardLayout brings in the router and sidebar — stub it to a wrapper, and
// stub Link so InvoiceHistoryCard's `/usage/<id>/view` row links render without
// a router provider here (billing-summary-cards.test.tsx exercises the real Link).
vi.mock("@tanstack/react-router", () => ({
  Link: ({
    children,
    to,
    className,
  }: {
    children?: React.ReactNode;
    to?: string;
    className?: string;
  }) => (
    <a href={to} className={className}>
      {children}
    </a>
  ),
}));

vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: React.ReactNode }) => (
    <div data-testid="dashboard-layout">{children}</div>
  ),
}));

const mockUseUsage = vi.mocked(useUsage);

function summary(over: Partial<UsageSummary> = {}): UsageSummary {
  return {
    workspaceId: "ws",
    period: "2026-07",
    coverage: { state: "complete", through: "", degradedSources: [] },
    freeInstanceHours: { used: 0, included: 750 },
    buildMinutes: { used: 0, included: 500 },
    includedBandwidth: { used: 0, included: 5 },
    customDomains: null,
    planFee: null,
    agentModel: { monthToDateUsd: "0.00", models: [] },
    estimatedCost: { totalUsd: "0.00", resources: [] },
    billing: null,
    ...over,
  };
}

function state(over: Partial<UsageSummary> = {}) {
  return { summary: summary(over), loading: false, error: undefined };
}

describe("UsagePage", () => {
  beforeEach(() => {
    mockUseUsage.mockReset();
    mockUseUsage.mockReturnValue(state());
  });

  it("renders the page heading and subtitle", () => {
    render(<UsagePage />);

    expect(
      screen.getByRole("heading", { level: 1, name: "Billing" }),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        "Payment, invoices, and month-to-date workspace consumption",
      ),
    ).toBeInTheDocument();
  });

  it("renders the billing cards in order, money before consumption detail", () => {
    render(<UsagePage />);

    const order = [
      "plan-card",
      "payment-method-card",
      "billing-email-card",
      "billing-info-card",
      "included-usage",
    ].map((id) => screen.getByTestId(id));
    for (let i = 1; i < order.length; i++) {
      expect(
        order[i - 1].compareDocumentPosition(order[i]) &
          Node.DOCUMENT_POSITION_FOLLOWING,
      ).toBeTruthy();
    }
    expect(screen.getByText("Charges")).toBeInTheDocument();
  });

  // w7/m429: the included custom domains sit with the other included usage.
  it("shows the custom domains against the plan's included count", () => {
    mockUseUsage.mockReturnValue(
      state({ customDomains: { used: 3, included: 2, unlimited: false } }),
    );
    render(<UsagePage />);

    expect(
      screen.getByText("3 of 2 included custom domains in use"),
    ).toBeInTheDocument();
  });

  // w4/m689: the plan card says what the plan costs and from when.
  it("hands the plan card the plan's monthly fee", () => {
    const chargedFrom = "2027-02-01T00:00:00Z";
    mockUseUsage.mockReturnValue(
      state({ planFee: { plan: "pro", usdPerMonth: "17.50", chargedFrom } }),
    );
    render(<UsagePage />);

    expect(screen.getByTestId("plan-card")).toHaveTextContent(chargedFrom);
  });

  it("no longer renders the four per-meter usage tables it replaced", () => {
    render(<UsagePage />);

    // These were separate cards listing the same resources four times over.
    // The charge tree carries the same numbers with a price attached.
    for (const heading of [
      "Compute",
      "Bandwidth",
      "Build Minutes",
      "Storage",
      "3-Month Trend",
      "Estimated Cost",
    ]) {
      expect(screen.queryByText(heading)).not.toBeInTheDocument();
    }
  });

  it("renders a month-picker select defaulting to the current month", () => {
    render(<UsagePage />);

    const picker = screen.getByLabelText("Select month");
    expect(picker).toBeInTheDocument();
    expect(screen.getByText("Current month")).toBeInTheDocument();
  });

  it("shows an error alert when the query fails and no summary is available", () => {
    mockUseUsage.mockReturnValue({
      summary: null,
      loading: false,
      error: new Error("network exploded"),
    });

    render(<UsagePage />);

    expect(screen.getByText("Could not load usage")).toBeInTheDocument();
    expect(
      screen.getByText(
        "Something went wrong while loading. Refresh the page to try again.",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText("network exploded")).toBeNull();
  });

  // w5/167: the panel's own copy follows the UI language; a refusal still
  // reads as the server's sentence.
  it("explains a failed read in Chinese and relays a refusal", async () => {
    mockUseUsage.mockReturnValue({
      summary: null,
      loading: false,
      error: new TypeError("Failed to fetch"),
    });
    await i18n.changeLanguage("zh");
    try {
      const { unmount } = render(<UsagePage />);
      expect(
        screen.getByText("加载时出错，请刷新页面重试。"),
      ).toBeInTheDocument();
      unmount();
    } finally {
      await i18n.changeLanguage("en");
    }

    // bex-api's redacted resolver failure reads as the panel's copy (w5/168).
    mockUseUsage.mockReturnValue({
      summary: null,
      loading: false,
      error: codedGraphQLError("INTERNAL", {}, "internal error"),
    });
    const internal = render(<UsagePage />);
    expect(
      screen.getByText(
        "Something went wrong while loading. Refresh the page to try again.",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText("Internal error")).toBeNull();
    internal.unmount();

    mockUseUsage.mockReturnValue({
      summary: null,
      loading: false,
      error: uncodedGraphQLError("forbidden: billing is not enabled"),
    });
    render(<UsagePage />);
    expect(
      screen.getByText("Forbidden: billing is not enabled"),
    ).toBeInTheDocument();
  });

  it("shows the invoice history only once there are finalized invoices", () => {
    expect(screen.queryByText("Invoice history")).not.toBeInTheDocument();

    mockUseUsage.mockReturnValue(
      state({
        billing: {
          currentCost: null,
          credits: null,
          invoices: [
            {
              id: "inv_1",
              kind: "cycle",
              status: "PAID",
              amountUsd: "75.48",
              creditsAppliedUsd: "0.00",
              amountDueUsd: "75.48",
              currency: "USD",
              periodStart: "2026-07-01T00:00:00Z",
              periodEnd: "2026-08-01T00:00:00Z",
              hostedInvoiceUrl: null,
              invoicePdfUrl: null,
            },
          ],
        },
      }),
    );
    render(<UsagePage />);

    expect(screen.getByText("Invoice history")).toBeInTheDocument();
    expect(screen.getByText("$75.48")).toBeInTheDocument();
    expect(screen.getByText("Paid")).toBeInTheDocument();
  });
});

// w9/m620: billing details are Render's "View billing details" — Admin,
// Developer and Billing. A Contributor or a Viewer sees the page's title and
// the role's reason, no card and no figure, and the usage read never runs.
describe("billing details per role (w9/m620)", () => {
  beforeEach(() => {
    mockUseUsage.mockReset();
    mockUseUsage.mockReturnValue(
      state({ estimatedCost: { totalUsd: "123.45", resources: [] } }),
    );
  });
  afterEach(() => {
    vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  });

  it.each(["CONTRIBUTOR", "VIEWER"])(
    "a %s sees why, and no billing figure",
    (role) => {
      vi.mocked(useCapabilities).mockReturnValue(
        mockCapabilities({
          role,
          canViewBilling: false,
          canManageBilling: false,
        }),
      );
      render(<UsagePage />);

      expect(
        screen.getByRole("heading", { level: 1, name: "Billing" }),
      ).toBeInTheDocument();
      expect(
        screen.getByText("Billing details aren’t available to your role"),
      ).toBeInTheDocument();
      expect(
        screen.getByText(
          "Your role can’t view billing details. Ask a workspace admin.",
        ),
      ).toBeInTheDocument();
      for (const card of [
        "plan-card",
        "payment-method-card",
        "billing-email-card",
        "billing-info-card",
        "included-usage",
      ]) {
        expect(screen.queryByTestId(card)).not.toBeInTheDocument();
      }
      expect(screen.queryByText("Charges")).not.toBeInTheDocument();
      expect(screen.queryByText(/123\.45/)).not.toBeInTheDocument();
      expect(screen.queryByTestId("usage-navigation")).not.toBeInTheDocument();
      expect(mockUseUsage).toHaveBeenCalledWith(undefined, { skip: true });
    },
  );

  it("a Developer reads the page as an Admin does", () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "DEVELOPER", canManageBilling: false }),
    );
    render(<UsagePage />);

    expect(screen.getByTestId("payment-method-card")).toBeInTheDocument();
    expect(screen.getByText("Charges")).toBeInTheDocument();
    expect(
      screen.queryByText("Billing details aren’t available to your role"),
    ).not.toBeInTheDocument();
    expect(mockUseUsage).toHaveBeenCalledWith(undefined, { skip: false });
  });

  it("loads as usual while capabilities are still checking", () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ loading: true, loaded: false, canViewBilling: false }),
    );
    render(<UsagePage />);

    expect(screen.getByTestId("plan-card")).toBeInTheDocument();
    expect(mockUseUsage).toHaveBeenCalledWith(undefined, { skip: false });
  });
});

describe("credits (w5/m70)", () => {
  beforeEach(() => {
    mockUseUsage.mockReset();
  });

  function creditState(overrides?: {
    availableUsd?: string;
    expiresAt?: string;
    creditsAppliedUsd?: string;
    amountDueUsd?: string;
  }) {
    return state({
      billing: {
        // Applied and due are Stripe's figures, not min/max arithmetic over
        // the balance: a grant applies at invoice time, and the page reports
        // what it did rather than what it might do (w6/m98).
        currentCost: {
          amountUsd: "12.34",
          creditsAppliedUsd: overrides?.creditsAppliedUsd ?? "12.34",
          amountDueUsd: overrides?.amountDueUsd ?? "0.00",
          currency: "USD",
          periodStart: "2026-08-16T00:00:00Z",
          periodEnd: "2026-09-16T00:00:00Z",
        },
        invoices: [],
        credits: {
          availableUsd: overrides?.availableUsd ?? "25.00",
          currency: "USD",
          grants: [
            {
              name: "welcome",
              remainingUsd: "20.00",
              expiresAt: overrides?.expiresAt ?? "2026-11-15T00:00:00Z",
            },
          ],
        },
      },
    });
  }

  it("hides every piece of credit chrome when the workspace holds none", () => {
    mockUseUsage.mockReturnValue(state());

    render(<UsagePage />);

    expect(screen.queryByText("Credits remaining")).not.toBeInTheDocument();
    expect(screen.queryByText(/Credits applied/)).not.toBeInTheDocument();
  });

  it("renders balance, earliest expiry, applied line, and card-still-required copy", () => {
    mockUseUsage.mockReturnValue(creditState());

    render(<UsagePage />);

    expect(screen.getByText("Credits remaining")).toBeInTheDocument();
    expect(screen.getByText("$25.00")).toBeInTheDocument();
    expect(
      screen.getByText(/\$20\.00 of it expires 2026-11-15/),
    ).toBeInTheDocument();
    expect(
      screen.getByText(/Credits applied −\$12\.34 → amount due \$0\.00/),
    ).toBeInTheDocument();
    // ADR046: credit never replaces payment onboarding.
    expect(
      screen.getByText(/payment method is still required even with credit/),
    ).toBeInTheDocument();
  });

  it("shows a positive amount due when credit only partially covers the period", () => {
    mockUseUsage.mockReturnValue(
      creditState({
        availableUsd: "10.00",
        creditsAppliedUsd: "10.00",
        amountDueUsd: "2.34",
      }),
    );

    render(<UsagePage />);

    expect(
      screen.getByText(/Credits applied −\$10\.00 → amount due \$2\.34/),
    ).toBeInTheDocument();
  });

  it("omits the expiry note for never-expiring grants", () => {
    mockUseUsage.mockReturnValue(creditState({ expiresAt: "" }));

    render(<UsagePage />);

    expect(screen.getByText("Credits remaining")).toBeInTheDocument();
    expect(screen.queryByText(/of it expires/)).not.toBeInTheDocument();
  });
});

// w27/m1141: the page and its frame draw one list of sections.
describe("the Billing page and its loading frame", () => {
  const CARDS = [
    "page-header",
    "navigation",
    "plan",
    "payment-method",
    "billing-email",
    "billing-info",
    "included-usage (5 cards)",
    "charges",
    "agent-model",
    "credit-balance",
    "invoice-history",
  ];
  beforeEach(() => {
    mockUseUsage.mockReset();
    mockUseUsage.mockReturnValue(
      state({ customDomains: { used: 1, included: 25, unlimited: false } }),
    );
  });
  afterEach(() => {
    vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  });

  it.each([
    ["an Admin", {}, CARDS],
    [
      "a Developer",
      { role: "DEVELOPER", canManage: false, canManageBilling: false },
      CARDS,
    ],
    ["a Billing member", billingCapabilities(), CARDS],
    [
      "a role still being read",
      { loading: true, loaded: false, canViewBilling: false },
      CARDS,
    ],
  ])("draw the same sections for %s", (_, capabilities, sections) => {
    vi.mocked(useCapabilities).mockReturnValue(mockCapabilities(capabilities));
    const page = render(<UsagePage />);
    const frame = render(<BillingPageSkeleton />);
    expect(expectSameSections(page.container, frame.container)).toEqual(
      sections,
    );
  });

  it.each([
    ["Contributor", contributorCapabilities()],
    ["Viewer", viewerCapabilities()],
  ])("draw the same reason, and no card, for a %s", (_, capabilities) => {
    vi.mocked(useCapabilities).mockReturnValue(capabilities);
    const page = render(<UsagePage />);
    const frame = render(<BillingPageSkeleton />);
    expect(expectSameSections(page.container, frame.container)).toEqual([
      "page-header",
      expect.stringContaining("Billing details aren’t available"),
    ]);
  });
});
