import { readFileSync } from "node:fs";
import { afterEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import i18n from "@/i18n/init";
import { PlainLink } from "@/test/mocks/router-link";
import { a11yViolations } from "@/test/axe";
import {
  FreeApplicationMetricsCard,
  METRICS_DOCS_URL,
} from "@/features/metrics/components/free-application-metrics-card";
import {
  FREE_PLAN_CPU_CORES,
  FREE_PLAN_MEMORY_BYTES,
  showsFreeMetricsCard,
} from "@/features/metrics/lib/free-plan";
import { usePaymentMethodRemoved } from "@/features/usage/hooks/use-payment-method-removed";

vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: PlainLink,
}));

afterEach(async () => {
  await i18n.changeLanguage("en");
});

// w4/m728: Render's ServiceMetrics draws this card for a Free service in
// place of its Application Metrics (its free-tier upgrade banner).
describe("FreeApplicationMetricsCard (w4/m728)", () => {
  it("is Render's greyed card: the banner, Upgrade to Compute, and mock Memory and CPU", () => {
    // No ApolloProvider: a query would throw, so the card reads no metric.
    render(<FreeApplicationMetricsCard serviceId="srv-1" />);

    expect(
      screen.getByRole("heading", { name: "Application Metrics" }),
    ).toBeInTheDocument();
    const banner = screen.getByRole("note");
    expect(banner).toHaveTextContent(
      "PaidUpgrade to any paid compute plan to view application metrics like memory and CPU usage.Upgrade",
    );
    // Render's Paid badge, the one every paid-only notice draws (w1/285).
    expect(banner.querySelector("[data-paid-badge]")).toHaveTextContent("Paid");
    // Live unless the workspace's payment method is removed (w1/295).
    expect(banner).not.toHaveClass("opacity-50");
    const docs = within(banner).getByRole("link", {
      name: "application metrics",
    });
    expect(docs).toHaveAttribute("href", METRICS_DOCS_URL);
    expect(docs).toHaveAttribute("target", "_blank");
    expect(
      within(banner).getByRole("link", { name: "Upgrade" }),
    ).toHaveAttribute("href", "/services/srv-1/compute");

    // The charts are a picture of what Free lacks: inert, so neither the
    // keyboard nor assistive tech reaches them, and they name the Free
    // plan's limits instead of reading the service's.
    const mock = document.querySelector('[data-free-metrics="mock"]')!;
    expect(mock).toHaveAttribute("inert");
    expect(mock).toHaveClass("opacity-50", "pointer-events-none");
    expect(mock).toHaveTextContent(
      "PercentageTotalMemoryLimit 512 MiBCPULimit 0.100 cores",
    );
    expect(mock.querySelectorAll("svg")).toHaveLength(2);
    expect(mock.querySelectorAll("a")).toHaveLength(0);
  });

  // Render's banner is its BillingPaywallFooter, which PAYMENT_METHOD_REMOVED
  // dims (w1/295).
  it("dims the banner and stops Upgrade while the payment method is removed", async () => {
    vi.mocked(usePaymentMethodRemoved).mockReturnValue(true);
    const { container } = render(
      <FreeApplicationMetricsCard serviceId="srv-1" />,
    );
    const banner = screen.getByRole("note");
    expect(banner).toHaveClass("opacity-50", "pointer-events-none");
    expect(
      within(banner).getByText("Upgrade").closest("[inert]"),
    ).not.toBeNull();
    expect(await a11yViolations(container)).toEqual([]);
  });

  it("passes the accessibility checks", async () => {
    const { container } = render(
      <FreeApplicationMetricsCard serviceId="srv-1" />,
    );
    expect(await a11yViolations(container)).toEqual([]);
  });

  it("keeps the docs link inside the sentence where Chinese puts it", async () => {
    await i18n.changeLanguage("zh");
    render(<FreeApplicationMetricsCard serviceId="srv-1" />);

    const sentence = screen.getByRole("link", {
      name: "应用指标",
    }).parentElement!;
    expect(sentence).toHaveTextContent(
      "升级到任意付费计算套餐，即可查看内存和 CPU 使用率等应用指标。",
    );
    expect(screen.getByRole("link", { name: "升级" })).toHaveAttribute(
      "href",
      "/services/srv-1/compute",
    );
  });
});

describe("showsFreeMetricsCard (w4/m728)", () => {
  it.each([
    ["web_service", "free", true],
    // Render's isFree is the plan's name alone, so a service still on Free
    // from before Free was withdrawn from its type gets the card too.
    ["private_service", "free", true],
    ["background_worker", "free", true],
    ["web_service", "starter", false],
    ["web_service", null, false],
    ["web_service", undefined, false],
    // A static site keeps its own page; a cron job's is CronJobMetrics,
    // which has no Free branch.
    ["static_site", "free", false],
    ["cron_job", "free", false],
  ])("%s on %s: %s", (type, plan, expected) => {
    expect(showsFreeMetricsCard({ type, plan })).toBe(expected);
  });

  it("is false until the service is known", () => {
    expect(showsFreeMetricsCard(null)).toBe(false);
    expect(showsFreeMetricsCard(undefined)).toBe(false);
  });

  // w5/m928: the page describes the instances, which run their running plan
  // until the deploy that applies a saved one.
  it("follows the plan the instances run during a saved plan change", () => {
    expect(
      showsFreeMetricsCard({
        type: "web_service",
        plan: "starter",
        runningPlan: "free",
      }),
    ).toBe(true);
    expect(
      showsFreeMetricsCard({
        type: "web_service",
        plan: "free",
        runningPlan: "starter",
      }),
    ).toBe(false);
  });
});

// The greyed charts name the Free tier's limits, which must be the ones the
// operator gives a Free service.
describe("Free plan limits (w4/m728)", () => {
  it("match the free compute tier in tiers.yaml", () => {
    const yaml = readFileSync(
      `${process.cwd()}/../lego/types/tiers/tiers.yaml`,
      "utf8",
    );
    const free = yaml.slice(
      yaml.indexOf("    - id: free"),
      yaml.indexOf("    - id: starter"),
    );
    expect(free).toMatch(/^\s+cpu: 100m$/m);
    expect(free).toMatch(/^\s+memory: 512Mi$/m);
    expect(FREE_PLAN_CPU_CORES).toBe(100 / 1000);
    expect(FREE_PLAN_MEMORY_BYTES).toBe(512 * 1024 * 1024);
  });
});
