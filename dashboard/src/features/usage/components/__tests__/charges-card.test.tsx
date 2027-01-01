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

import i18n, { ensureLanguage } from "@/i18n/init";
import { describe, expect, it, vi } from "vitest";
import { act, type ReactElement } from "react";
import { hydrateRoot } from "react-dom/client";
import { renderToString } from "react-dom/server";
import { fireEvent, render, screen } from "@testing-library/react";
import { ChargesCard } from "@/features/usage/components/charges-card";
import {
  billingWindow,
  groupByCategory,
  projectMonthEnd,
  projectPeriodEnd,
} from "@/features/usage/lib/charges";
import type {
  EstimatedCost,
  ResourceEstimate,
} from "@/features/usage/hooks/use-usage";

function resource(over: Partial<ResourceEstimate> = {}): ResourceEstimate {
  return {
    serviceId: "srv-a",
    serviceName: "api",
    deleted: false,
    resourceKind: "service",
    costUsd: "4.90",
    charges: [
      {
        kind: "instance_seconds",
        tier: "starter",
        unit: "hr",
        rateUsd: "0.006713",
        quantity: "730.00",
        included: "",
        costUsd: "4.90",
      },
    ],
    ...over,
  };
}

function estimate(
  resources: ResourceEstimate[],
  totalUsd = "4.90",
): EstimatedCost {
  return { totalUsd, resources };
}

// Mid-month, so the projection is exercised: 15 days into a 31-day July.
const MID_JULY = new Date(2026, 6, 16, 0, 0, 0);

describe("groupByCategory", () => {
  it("orders known categories and sorts resources by cost within one", () => {
    const groups = groupByCategory([
      resource({
        serviceId: "kv-1",
        resourceKind: "key_value",
        costUsd: "7.00",
      }),
      resource({ serviceId: "srv-cheap", costUsd: "1.00" }),
      resource({ serviceId: "srv-dear", costUsd: "9.00" }),
    ]);

    expect(groups.map((g) => g.key)).toEqual(["service", "key_value"]);
    expect(groups[0]!.resources.map((r) => r.serviceId)).toEqual([
      "srv-dear",
      "srv-cheap",
    ]);
    expect(groups[0]!.totalUsd).toBeCloseTo(10);
  });

  it("keeps a resource kind the frontend does not know yet", () => {
    // It still bills, so hiding it would make the categories disagree with the
    // total printed underneath them.
    const groups = groupByCategory([
      resource({ serviceId: "x-1", resourceKind: "quantum_widget" }),
    ]);
    expect(groups.map((g) => g.key)).toEqual(["quantum_widget"]);
  });
});

describe("projectMonthEnd", () => {
  it("scales month-to-date spend by the fraction of the month elapsed", () => {
    // 15 of 31 days gone with $10 spent ⇒ about $20.67 by month end.
    expect(projectMonthEnd(10, MID_JULY)).toBeCloseTo(20.67, 1);
  });

  it("returns null before anything has been spent", () => {
    expect(projectMonthEnd(0, MID_JULY)).toBeNull();
  });

  it("returns null at the very start of a month, where the ratio explodes", () => {
    expect(projectMonthEnd(10, new Date(2026, 6, 1, 0, 0, 0))).toBeNull();
  });
});

describe("projectPeriodEnd", () => {
  // The w6/050 live shape: a subscription period anchored on the 16th. $30.01
  // over 11 of its 31 days projects to ~$84.57 — the calendar-month math
  // (26 of 31 August days elapsed) said $35.78, understating it ~2.4×.
  const AUG_16 = new Date(2026, 7, 16);
  const SEP_16 = new Date(2026, 8, 16);

  it("scales spend by the elapsed fraction of the given window", () => {
    expect(
      projectPeriodEnd(30.01, new Date(2026, 7, 27), AUG_16, SEP_16),
    ).toBeCloseTo(84.57, 1);
  });

  it("handles a window spanning two months with now in the second", () => {
    // Sep 5 is 20 days into the Aug 16 → Sep 16 window.
    expect(
      projectPeriodEnd(30.01, new Date(2026, 8, 5), AUG_16, SEP_16),
    ).toBeCloseTo(46.52, 1);
  });

  it("matches the calendar-month projection when the window is the month", () => {
    expect(
      projectPeriodEnd(
        10,
        MID_JULY,
        new Date(2026, 6, 1),
        new Date(2026, 7, 1),
      ),
    ).toBe(projectMonthEnd(10, MID_JULY));
  });

  it("returns null at or before the window start, where the ratio explodes", () => {
    expect(projectPeriodEnd(30.01, AUG_16, AUG_16, SEP_16)).toBeNull();
    expect(
      projectPeriodEnd(30.01, new Date(2026, 7, 10), AUG_16, SEP_16),
    ).toBeNull();
  });

  it("returns null once the window has closed — nothing left to project", () => {
    expect(projectPeriodEnd(30.01, SEP_16, AUG_16, SEP_16)).toBeNull();
    expect(
      projectPeriodEnd(30.01, new Date(2026, 8, 20), AUG_16, SEP_16),
    ).toBeNull();
  });

  it("returns null for an empty or inverted window", () => {
    expect(
      projectPeriodEnd(30.01, new Date(2026, 7, 27), AUG_16, AUG_16),
    ).toBeNull();
    expect(
      projectPeriodEnd(30.01, new Date(2026, 7, 27), SEP_16, AUG_16),
    ).toBeNull();
  });
});

describe("billingWindow", () => {
  it("parses a valid RFC3339 pair", () => {
    const w = billingWindow("2026-08-16T00:00:00Z", "2026-09-16T00:00:00Z");
    expect(w).not.toBeNull();
    expect(w!.start.toISOString()).toBe("2026-08-16T00:00:00.000Z");
    expect(w!.end.toISOString()).toBe("2026-09-16T00:00:00.000Z");
  });

  it("returns null when either bound is missing or unparseable", () => {
    expect(billingWindow("", "2026-09-16T00:00:00Z")).toBeNull();
    expect(billingWindow("2026-08-16T00:00:00Z", "")).toBeNull();
    expect(billingWindow(null, null)).toBeNull();
    expect(billingWindow("not-a-date", "2026-09-16T00:00:00Z")).toBeNull();
  });
});

describe("ChargesCard total while loading (w21/040)", () => {
  it("shows no figure for an empty tree that is still loading, then the real total", () => {
    const { container, rerender } = render(
      <ChargesCard
        estimatedCost={null}
        invoicedUsd={null}
        loading
        period="2026-06"
        now={MID_JULY}
      />,
    );
    expect(screen.queryByText(/\$0\.00 USD/)).toBeNull();
    expect(container.querySelector("dd .animate-pulse")).not.toBeNull();

    // A month that truly has no usage still reads $0.00 once loaded.
    rerender(
      <ChargesCard
        estimatedCost={estimate([], "0.00")}
        invoicedUsd={null}
        loading={false}
        period="2026-06"
        now={MID_JULY}
      />,
    );
    expect(screen.getByText("$0.00 USD")).toBeInTheDocument();
    expect(container.querySelector("dd .animate-pulse")).toBeNull();
  });
});

describe("ChargesCard", () => {
  it("shows categories collapsed, and drills to resource then charge line", () => {
    render(
      <ChargesCard
        estimatedCost={estimate([resource()])}
        invoicedUsd={null}
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );

    // Collapsed: the category and its total, nothing below it.
    expect(screen.getByText("Services")).toBeInTheDocument();
    expect(screen.queryByText("api")).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: /Services/ }));
    expect(screen.getByText("api")).toBeInTheDocument();
    expect(screen.queryByText("Compute")).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: /api/ }));
    expect(screen.getByText("Compute")).toBeInTheDocument();
    // Rate and quantity share a unit so the arithmetic reads correctly.
    expect(screen.getByText("$0.006713/hr")).toBeInTheDocument();
    expect(screen.getByText("730.00 hr")).toBeInTheDocument();
  });

  it("says how much of a build line the plan's included minutes covered", () => {
    render(
      <ChargesCard
        estimatedCost={estimate([
          resource({
            costUsd: "0.35",
            charges: [
              {
                kind: "build_seconds",
                tier: "",
                unit: "min",
                rateUsd: "0.0035",
                quantity: "600.00",
                included: "500.00",
                costUsd: "0.35",
              },
            ],
          }),
        ])}
        invoicedUsd={null}
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: /Services/ }));
    fireEvent.click(screen.getByRole("button", { name: /api/ }));
    expect(screen.getByText("500.00 included")).toBeInTheDocument();
  });

  it("expands and collapses every category at once", () => {
    render(
      <ChargesCard
        estimatedCost={estimate([resource()])}
        invoicedUsd={null}
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: "Expand all" }));
    expect(screen.getByText("api")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Collapse all" }));
    expect(screen.queryByText("api")).not.toBeInTheDocument();
  });

  it("marks a nameless deleted resource while keeping a nameless live resource unmarked", () => {
    render(
      <ChargesCard
        estimatedCost={estimate([
          resource({ serviceId: "srv-gone", serviceName: "", deleted: true }),
          resource({ serviceId: "srv-live", serviceName: "" }),
        ])}
        invoicedUsd={null}
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: /Services/ }));
    const deleted = screen.getByText("srv-gone");
    expect(deleted).toHaveTextContent("(deleted)");
    expect(deleted).toHaveAttribute("title", "srv-gone");
    const live = screen.getByText("srv-live");
    expect(live).not.toHaveTextContent("(deleted)");
    expect(live).toHaveAttribute("title", "srv-live");
  });

  it("shows a sandbox's synthesized tier name and retained compute charge", () => {
    render(
      <ChargesCard
        estimatedCost={estimate([
          resource({
            serviceId: "sbx-gone",
            serviceName: "basic sandbox",
            resourceKind: "sandbox",
            deleted: true,
            charges: [
              {
                kind: "sandbox_compute_seconds",
                tier: "basic",
                unit: "hr",
                rateUsd: "0.10",
                quantity: "49.00",
                costUsd: "4.90",
              },
            ],
          }),
        ])}
        invoicedUsd={null}
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: /Sandboxes/ }));
    const label = screen.getByText("basic sandbox");
    expect(label).toHaveTextContent("(deleted)");
    expect(label).toHaveAttribute("title", "basic sandbox (sbx-gone)");
    fireEvent.click(screen.getByRole("button", { name: /basic sandbox/ }));
    expect(screen.getByText("49.00 hr")).toBeInTheDocument();
    expect(screen.getByText("basic")).toBeInTheDocument();
  });

  // w2/m96 t003: a charge outlives its resource. A deleted resource keeps the
  // name its charges accrued under, marked so nobody mistakes it for a live
  // one; the bare id survives only for pre-retention rows that have no name.
  it("says the id once for a name that shows nothing (w6/465)", () => {
    render(
      <ChargesCard
        estimatedCost={estimate([
          resource({ serviceId: "srv-a", serviceName: " " }),
          resource({ serviceId: "srv-b", serviceName: " " }),
        ])}
        invoicedUsd={null}
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: /Services/ }));
    for (const id of ["srv-a", "srv-b"]) {
      const label = screen.getByText(id);
      expect(label).toHaveAttribute("title", id);
      expect(label.parentElement).toHaveTextContent(new RegExp(`^${id}$`));
    }
  });

  it("names a deleted resource and marks it, without touching a live one", () => {
    render(
      <ChargesCard
        estimatedCost={estimate([
          resource({
            serviceId: "srv-gone",
            serviceName: "checkout-api",
            deleted: true,
          }),
          resource({ serviceId: "srv-live", serviceName: "api" }),
        ])}
        invoicedUsd={null}
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: /Services/ }));

    const deleted = screen.getByText("checkout-api");
    expect(deleted).toBeInTheDocument();
    expect(deleted).toHaveTextContent("(deleted)");
    // The id stays reachable on the row so it is still readable and copyable.
    expect(deleted).toHaveAttribute("title", "checkout-api (srv-gone)");

    const live = screen.getByText("api");
    expect(live).not.toHaveTextContent("(deleted)");
    expect(live).toHaveAttribute("title", "api (srv-live)");
  });

  // w4/588: the deleted marker is part of the row's name with a real space,
  // and two rows sharing a name show their ids; a unique name shows none.
  it.each([
    ["en", "(deleted)"],
    ["zh", "（已删除）"],
  ])(
    "reads a deleted row as one name and tells same-named rows apart (%s)",
    async (lng) => {
      await i18n.changeLanguage(lng);
      try {
        render(
          <ChargesCard
            estimatedCost={estimate([
              resource({
                serviceId: "srv-gitea-1",
                serviceName: "gitea",
                deleted: true,
                costUsd: "1.48",
              }),
              resource({
                serviceId: "srv-gitea-2",
                serviceName: "gitea",
                deleted: true,
                costUsd: "0.01",
              }),
              resource({
                serviceId: "srv-api",
                serviceName: "api",
                deleted: true,
                costUsd: "1.10",
              }),
            ])}
            invoicedUsd={null}
            loading={false}
            period=""
            now={MID_JULY}
          />,
        );
        fireEvent.click(screen.getByRole("button", { name: /Services|服务/ }));
        const marker = i18n.t("usage.resourceDeleted");
        expect(
          screen.getByRole("button", { name: `api ${marker}$1.10` }),
        ).toBeInTheDocument();
        expect(screen.getByText(/· srv-gitea-1/)).toBeInTheDocument();
        expect(screen.getByText(/· srv-gitea-2/)).toBeInTheDocument();
        expect(screen.queryByText(/· srv-api/)).toBeNull();
      } finally {
        await i18n.changeLanguage("en");
      }
    },
  );

  it("labels a zero rate as included rather than as $0/hr", () => {
    render(
      <ChargesCard
        estimatedCost={estimate([
          resource({
            costUsd: "0.00",
            charges: [
              {
                kind: "instance_seconds",
                tier: "free",
                unit: "hr",
                rateUsd: "0",
                quantity: "730.00",
                costUsd: "0.00",
              },
            ],
          }),
        ])}
        invoicedUsd={null}
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: "Expand all" }));
    fireEvent.click(screen.getByRole("button", { name: /api/ }));
    expect(screen.getByText("Included")).toBeInTheDocument();
  });

  // w10/011: an agent session's platform model usage reads as a bill, not as
  // meter identifiers. The model id is the tier and must render verbatim, and
  // token breakdown lines never claim an allowance the plan does not include.
  it("labels agent-session model usage and keeps the model id verbatim", () => {
    render(
      <ChargesCard
        estimatedCost={estimate([
          resource({
            serviceId: "ags-one",
            serviceName: "",
            resourceKind: "agent_session",
            costUsd: "0.13",
            charges: [
              {
                kind: "agent_model_cost_microusd",
                tier: "deepseek/deepseek-v4.1-flash-1017",
                unit: "USD",
                rateUsd: "1",
                quantity: "0.13",
                costUsd: "0.13",
              },
              {
                kind: "agent_model_input_tokens",
                tier: "deepseek/deepseek-v4.1-flash-1017",
                unit: "1M tokens",
                rateUsd: "0",
                quantity: "0.0205",
                costUsd: "0.00",
              },
            ],
          }),
        ])}
        invoicedUsd={null}
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: /Agent sessions/ }));
    fireEvent.click(screen.getByRole("button", { name: /ags-one/ }));
    expect(screen.getByText("Model usage")).toBeInTheDocument();
    expect(screen.getByText("Input tokens")).toBeInTheDocument();
    expect(screen.getByText("Provider cost + 30%")).toBeInTheDocument();
    expect(screen.queryByText("Included")).not.toBeInTheDocument();
    expect(screen.queryByText(/agent_model_/)).not.toBeInTheDocument();
    const models = screen.getAllByText("deepseek/deepseek-v4.1-flash-1017");
    expect(models).toHaveLength(2);
    for (const model of models) expect(model).not.toHaveClass("capitalize");
  });

  // w9/m448: a cron job whose runs cost less than the cron job minimum in a
  // month gets the difference as its own line, labeled and rated as a minimum.
  it.each([
    ["en", "Cron job minimum", "$0.70/month minimum"],
    ["zh", "定时任务最低收费", "每月最低 $0.70"],
  ])("labels the cron job minimum line (%s)", async (lng, line, rate) => {
    const category = lng === "en" ? /Services/ : /服务/;
    await ensureLanguage(lng);
    await i18n.changeLanguage(lng);
    try {
      render(
        <ChargesCard
          estimatedCost={estimate(
            [
              resource({
                serviceId: "crn-nightly",
                serviceName: "nightly",
                costUsd: "0.70",
                charges: [
                  {
                    kind: "instance_seconds",
                    tier: "starter",
                    unit: "hr",
                    rateUsd: "0.0067",
                    quantity: "0.10",
                    costUsd: "0.00",
                  },
                  {
                    kind: "cron_minimum_microusd",
                    tier: "",
                    unit: "USD",
                    rateUsd: "0.000001",
                    quantity: "0.70",
                    costUsd: "0.70",
                  },
                ],
              }),
            ],
            "0.70",
          )}
          invoicedUsd={null}
          loading={false}
          period=""
          now={MID_JULY}
        />,
      );
      fireEvent.click(screen.getByRole("button", { name: category }));
      fireEvent.click(screen.getByRole("button", { name: /nightly/ }));
      expect(screen.getByText(line)).toBeInTheDocument();
      expect(screen.getByText(rate)).toBeInTheDocument();
      expect(screen.queryByText(/cron_minimum/)).not.toBeInTheDocument();
      expect(screen.queryByText(/0\.000001/)).not.toBeInTheDocument();
    } finally {
      await i18n.changeLanguage("en");
    }
  });

  // w4/m689: an idle month carries the plan's fee and the line that takes it
  // off, both on the workspace's plan.
  it.each([
    [
      "en",
      /Workspace plan/,
      "Monthly fee",
      "Fee waived: no services or activity",
      "By time on the plan",
    ],
    [
      "zh",
      /工作区套餐/,
      "月费",
      "已免除月费：无服务且无活动",
      "按套餐使用时长",
    ],
  ] as const)(
    "shows the plan fee and its waiver (%s)",
    async (lng, category, feeLabel, waivedLabel, rate) => {
      await ensureLanguage(lng);
      await i18n.changeLanguage(lng);
      try {
        const line = {
          tier: "pro",
          unit: "USD",
          quantity: "17.50",
        };
        render(
          <ChargesCard
            estimatedCost={estimate(
              [
                resource({
                  serviceId: "tea-acme",
                  serviceName: "Workspace plan",
                  resourceKind: "workspace_plan",
                  costUsd: "0.00",
                  charges: [
                    {
                      ...line,
                      kind: "plan_fee_microusd",
                      rateUsd: "0.000001",
                      costUsd: "17.50",
                    },
                    {
                      ...line,
                      kind: "plan_fee_waived_microusd",
                      rateUsd: "-0.000001",
                      costUsd: "-17.50",
                    },
                  ],
                }),
              ],
              "0.00",
            )}
            invoicedUsd={null}
            loading={false}
            period="2026-06"
            now={MID_JULY}
          />,
        );
        // The category opens straight onto its lines: the plan has no name.
        fireEvent.click(screen.getByRole("button", { name: category }));
        expect(screen.getByText(feeLabel)).toBeInTheDocument();
        expect(screen.getByText(waivedLabel)).toBeInTheDocument();
        expect(screen.getByText(rate)).toBeInTheDocument();
        expect(screen.getAllByText("pro")).toHaveLength(2);
        expect(screen.getByText(/^-.*17\.50$/)).toBeInTheDocument();
        expect(screen.queryByText(/plan_fee|0\.000001/)).toBeNull();
      } finally {
        await i18n.changeLanguage("en");
      }
    },
  );

  // w4/m715: post-cutover cron runs bill as cron_instance_seconds in minutes
  // at Render's per-minute price × 0.70 and render localized beside the minimum.
  it.each([
    ["en", /Services/, "Cron job compute", "Cron job minimum"],
    ["zh", /服务/, "定时任务计算", "定时任务最低收费"],
    ["ja", /サービス/, "Cron Job コンピュート", "Cron Job の最低料金"],
  ] as const)(
    "renders cron_instance_seconds localized beside cron_minimum_microusd in %s",
    async (lng, category, computeLabel, minimumLabel) => {
      await ensureLanguage(lng);
      await i18n.changeLanguage(lng);
      try {
        render(
          <ChargesCard
            estimatedCost={estimate(
              [
                resource({
                  serviceId: "crn-nightly",
                  serviceName: "nightly",
                  costUsd: "0.70",
                  charges: [
                    {
                      kind: "cron_instance_seconds",
                      tier: "standard",
                      unit: "min",
                      rateUsd: "0.000406",
                      quantity: "100.00",
                      costUsd: "0.04",
                    },
                    {
                      kind: "cron_minimum_microusd",
                      tier: "",
                      unit: "USD",
                      rateUsd: "0.000001",
                      quantity: "0.66",
                      costUsd: "0.66",
                    },
                  ],
                }),
              ],
              "0.70",
            )}
            invoicedUsd={null}
            loading={false}
            period=""
            now={MID_JULY}
          />,
        );
        fireEvent.click(screen.getByRole("button", { name: category }));
        fireEvent.click(screen.getByRole("button", { name: /nightly/ }));
        expect(screen.getByText(computeLabel)).toBeInTheDocument();
        expect(screen.getByText(minimumLabel)).toBeInTheDocument();
        expect(screen.getByText("$0.000406/min")).toBeInTheDocument();
        expect(screen.getByText("100.00 min")).toBeInTheDocument();
        expect(
          screen.queryByText(/cron_instance_seconds/),
        ).not.toBeInTheDocument();
      } finally {
        await i18n.changeLanguage("en");
      }
    },
  );

  it("labels a service disk charge instead of its meter name", () => {
    render(
      <ChargesCard
        estimatedCost={estimate([
          resource({
            charges: [
              {
                kind: "disk_gb_seconds",
                tier: "",
                unit: "GB-mo",
                rateUsd: "0.175",
                quantity: "1.11",
                costUsd: "0.19",
              },
            ],
          }),
        ])}
        invoicedUsd={null}
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: "Expand all" }));
    fireEvent.click(screen.getByRole("button", { name: /api/ }));
    expect(screen.getByText("Disk")).toBeInTheDocument();
    expect(screen.queryByText("disk_gb_seconds")).not.toBeInTheDocument();
  });

  // w22/m313: a suspended sandbox pays retained-image storage and no compute, and
  // the memory meter is shown beside compute at no charge.
  it("labels sandbox snapshot storage and the unbilled memory line", () => {
    render(
      <ChargesCard
        estimatedCost={estimate([
          resource({
            charges: [
              {
                kind: "sandbox_snapshot_gb_seconds",
                tier: "",
                unit: "GB-mo",
                rateUsd: "0.056",
                quantity: "10.00",
                costUsd: "0.56",
              },
              {
                kind: "sandbox_memory_gb_seconds",
                tier: "",
                unit: "GiB-hr",
                rateUsd: "0",
                quantity: "2.00",
                costUsd: "0.00",
                unbilled: true,
              },
            ],
          }),
        ])}
        invoicedUsd={null}
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: "Expand all" }));
    fireEvent.click(screen.getByRole("button", { name: /api/ }));
    expect(screen.getByText("Sandbox snapshot storage")).toBeInTheDocument();
    expect(
      screen.getByText("Sandbox memory (included in compute)"),
    ).toBeInTheDocument();
    expect(
      screen.queryByText("sandbox_snapshot_gb_seconds"),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByText("sandbox_memory_gb_seconds"),
    ).not.toBeInTheDocument();
  });

  // w22/m314: from the switch a running sandbox is billed for the CPU it used
  // and the memory it was allocated. A month that spans the switch shows what
  // was recorded before it as lines the compute charge already covered, the
  // billed lines beside them, and when the switch happened.
  it("tells billed sandbox CPU and memory from what compute already covered", () => {
    const line = (
      kind: string,
      unit: string,
      rateUsd: string,
      costUsd: string,
      unbilled: boolean,
    ) => ({
      kind,
      tier: "1c-2g",
      unit,
      rateUsd,
      quantity: "2.00",
      costUsd,
      unbilled,
    });
    render(
      <ChargesCard
        estimatedCost={{
          ...estimate([
            resource({
              resourceKind: "sandbox",
              costUsd: "0.15",
              charges: [
                line(
                  "sandbox_compute_seconds",
                  "vCPU-hr",
                  "0.0895",
                  "0.11",
                  false,
                ),
                line("sandbox_cpu_seconds", "CPU-hr", "0", "0.00", true),
                line("sandbox_cpu_seconds", "CPU-hr", "0.084", "0.01", false),
                line("sandbox_memory_gb_seconds", "GiB-hr", "0", "0.00", true),
                line(
                  "sandbox_memory_gb_seconds",
                  "GiB-hr",
                  "0.0133",
                  "0.03",
                  false,
                ),
              ],
            }),
          ]),
          sandboxUsageBilledFrom: "2026-11-18T00:00:00Z",
        }}
        invoicedUsd={null}
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: "Expand all" }));
    fireEvent.click(screen.getByRole("button", { name: /api/ }));
    // Five lines, none swallowed by a shared key.
    expect(screen.getByText("Sandbox compute")).toBeInTheDocument();
    expect(screen.getByText("Sandbox CPU")).toBeInTheDocument();
    expect(screen.getByText("Sandbox memory")).toBeInTheDocument();
    expect(
      screen.getByText("Sandbox CPU (included in compute)"),
    ).toBeInTheDocument();
    expect(
      screen.getByText("Sandbox memory (included in compute)"),
    ).toBeInTheDocument();
    expect(screen.getByText("$0.084/CPU-hr")).toBeInTheDocument();
    expect(screen.getByText("$0.0133/GiB-hr")).toBeInTheDocument();
    expect(screen.queryByText("sandbox_cpu_seconds")).not.toBeInTheDocument();
    expect(
      screen.getByText(
        "Since Nov 18, 2026, 12:00 AM UTC, a running sandbox is billed for the CPU it uses and the memory it is allocated. Sandbox usage before then was billed as sandbox compute.",
      ),
    ).toBeInTheDocument();
  });

  it("says nothing about the sandbox switch in a period with no sandbox usage", () => {
    render(
      <ChargesCard
        estimatedCost={estimate([resource()])}
        invoicedUsd={null}
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );
    expect(screen.queryByText(/a running sandbox is billed/)).toBeNull();
  });

  // w4/m713: from the switch a Postgres database is billed for the storage it
  // has, as on Render: a billed "Storage" line beside a "Storage used" reading
  // at $0. A Key Value's storage is not charged, so it shows only the reading.
  // The note names the instant, and before it the capacity says it is not
  // billed yet.
  it("names a Postgres's billed storage and the storage used at $0", () => {
    const storage = (
      kind: string,
      rateUsd: string,
      quantity: string,
      costUsd: string,
      unbilled: boolean,
    ) => ({
      kind,
      tier: "basic-1gb",
      unit: "GB-mo",
      rateUsd,
      quantity,
      costUsd,
      unbilled,
    });
    const datastores = (capacityBilled: boolean) =>
      estimate(
        [
          resource({
            serviceId: "dpg-db",
            serviceName: "orders-db",
            resourceKind: "postgres",
            costUsd: capacityBilled ? "2.10" : "0.42",
            charges: [
              storage(
                "storage_capacity_gb_seconds",
                capacityBilled ? "0.21" : "0",
                "10.00",
                capacityBilled ? "2.10" : "0.00",
                !capacityBilled,
              ),
              storage(
                "storage_gb_seconds",
                capacityBilled ? "0" : "0.21",
                "2.00",
                capacityBilled ? "0.00" : "0.42",
                capacityBilled,
              ),
            ],
          }),
          resource({
            serviceId: "red-kv",
            serviceName: "sessions-kv",
            resourceKind: "key_value",
            costUsd: "0.00",
            charges: [storage("storage_gb_seconds", "0", "1.00", "0.00", true)],
          }),
        ],
        capacityBilled ? "2.10" : "0.42",
      );
    const { rerender } = render(
      <ChargesCard
        estimatedCost={{
          ...datastores(true),
          storageCapacityBilledFrom: "2026-12-01T00:00:00Z",
        }}
        invoicedUsd={null}
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: "Expand all" }));
    fireEvent.click(screen.getByRole("button", { name: /orders-db/ }));
    fireEvent.click(screen.getByRole("button", { name: /sessions-kv/ }));
    // The Postgres's two lines and the Key Value's one.
    expect(screen.getAllByText("Storage")).toHaveLength(1);
    expect(screen.getAllByText("Storage used")).toHaveLength(2);
    expect(screen.getByText("$0.21/GB-mo")).toBeInTheDocument();
    expect(screen.getAllByText("Included")).toHaveLength(2);
    expect(screen.getByText("10.00 GB-mo")).toBeInTheDocument();
    expect(
      screen.queryByText("storage_capacity_gb_seconds"),
    ).not.toBeInTheDocument();
    expect(
      screen.getByText(
        "From Dec 1, 2026, 12:00 AM UTC, a Postgres database is billed for the storage it has, as on Render, and the storage it uses is shown at $0; a Key Value’s storage is not charged. Before then, both were billed for the storage they used.",
      ),
    ).toBeInTheDocument();

    // A period before the switch: the used storage bills, and the capacity is
    // shown as not billed yet.
    rerender(
      <ChargesCard
        estimatedCost={{
          ...datastores(false),
          storageCapacityBilledFrom: "2026-12-01T00:00:00Z",
        }}
        invoicedUsd={null}
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );
    expect(screen.getByText("Storage (not yet billed)")).toBeInTheDocument();
    expect(screen.queryByText("Storage")).toBeNull();
    expect(screen.getAllByText("Storage used")).toHaveLength(2);
  });

  it("says nothing about the storage switch in a period with no datastore storage", () => {
    render(
      <ChargesCard
        estimatedCost={estimate([resource()])}
        invoicedUsd={null}
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );
    expect(screen.queryByText(/a Postgres database is billed/)).toBeNull();
  });

  // zh reads the lines and the note in Chinese, never as raw meter names.
  it("translates the storage lines and the note", async () => {
    await ensureLanguage("zh");
    await i18n.changeLanguage("zh");
    try {
      render(
        <ChargesCard
          estimatedCost={{
            ...estimate(
              [
                resource({
                  serviceId: "red-kv",
                  serviceName: "sessions-kv",
                  resourceKind: "key_value",
                  costUsd: "0.00",
                  charges: [
                    {
                      kind: "storage_gb_seconds",
                      tier: "starter",
                      unit: "GB-mo",
                      rateUsd: "0",
                      quantity: "1.00",
                      costUsd: "0.00",
                      unbilled: true,
                    },
                  ],
                }),
              ],
              "0.00",
            ),
            storageCapacityBilledFrom: "2026-12-01T00:00:00Z",
          }}
          invoicedUsd={null}
          loading={false}
          period=""
          now={MID_JULY}
        />,
      );
      fireEvent.click(
        screen.getByRole("button", { name: i18n.t("usage.expandAll") }),
      );
      fireEvent.click(screen.getByRole("button", { name: /sessions-kv/ }));
      expect(screen.getByText("已用存储")).toBeInTheDocument();
      expect(screen.queryByText("storage_gb_seconds")).toBeNull();
      expect(
        screen.getByText(/Postgres 数据库按其拥有的存储容量计费/),
      ).toBeInTheDocument();
    } finally {
      await i18n.changeLanguage("en");
    }
  });

  // w6/m566: an agent session's sandbox switches at its own, later instant,
  // and the note names it beside the first. Without it the note keeps one
  // sentence.
  it("names the instant an agent session's sandbox is billed on use", () => {
    const sandbox = resource({
      resourceKind: "sandbox",
      costUsd: "0.11",
      charges: [
        {
          kind: "sandbox_memory_gb_seconds",
          tier: "agent-4c-8g",
          unit: "GiB-hr",
          rateUsd: "0.0133",
          quantity: "8.00",
          costUsd: "0.11",
        },
      ],
    });
    const { rerender } = render(
      <ChargesCard
        estimatedCost={{
          ...estimate([sandbox]),
          sandboxUsageBilledFrom: "2026-11-18T00:00:00Z",
          agentSandboxUsageBilledFrom: "2026-11-26T00:00:00Z",
        }}
        invoicedUsd={null}
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );
    expect(
      screen.getByText(
        "Since Nov 18, 2026, 12:00 AM UTC, a running sandbox is billed for the CPU it uses and the memory it is allocated. Sandbox usage before then was billed as sandbox compute. An agent session's sandbox is billed this way from Nov 26, 2026, 12:00 AM UTC; before then, its usage is billed as sandbox compute.",
      ),
    ).toBeInTheDocument();
    rerender(
      <ChargesCard
        estimatedCost={{
          ...estimate([sandbox]),
          sandboxUsageBilledFrom: "2026-11-18T00:00:00Z",
          agentSandboxUsageBilledFrom: "",
        }}
        invoicedUsd={null}
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );
    expect(screen.getByText(/a running sandbox is billed/)).toBeInTheDocument();
    expect(screen.queryByText(/agent session's sandbox/)).toBeNull();
  });

  // w21/086: a workspace's object storage (ADR112 D8) is one resource whose id
  // is the workspace's, with three shadow meters at no charge. The shape is the
  // one `GET /v1/usage` returned on production. bex-api names it "Object
  // storage" because it has no name of its own (`usage/service.go`).
  function objectStorage(over: Partial<ResourceEstimate> = {}) {
    return resource({
      serviceId: "tea-d0a1b2c3d4e5f6a7b8c9",
      serviceName: "Object storage",
      resourceKind: "object_storage",
      costUsd: "0.00",
      charges: [
        {
          kind: "object_storage_gb_seconds",
          tier: "",
          unit: "GB-mo",
          rateUsd: "0",
          quantity: "0.00187",
          costUsd: "0.00",
        },
        {
          kind: "object_storage_ingress_bytes",
          tier: "",
          unit: "GB",
          rateUsd: "0",
          quantity: "1.29",
          costUsd: "0.00",
        },
        {
          kind: "object_storage_egress_bytes",
          tier: "",
          unit: "GB",
          rateUsd: "0",
          quantity: "0.61",
          costUsd: "0.00",
        },
      ],
      ...over,
    });
  }

  function renderObjectStorage(over: Partial<ResourceEstimate> = {}) {
    render(
      <ChargesCard
        estimatedCost={estimate([objectStorage(over)], "0.00")}
        invoicedUsd={null}
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );
  }

  // w21/092: the category opens onto the three lines, in the page's language.
  // The resource row bex-api names "Object storage" would repeat the category's
  // words one level down, and in English whatever the language.
  it.each([
    [
      "en",
      "Object storage",
      ["Storage", "Inbound bandwidth", "Outbound bandwidth"],
    ],
    ["zh", "对象存储", ["存储", "入站带宽", "出站带宽"]],
    [
      "de",
      "Objektspeicher",
      ["Speicher", "Eingehende Bandbreite", "Ausgehende Bandbreite"],
    ],
  ])(
    "opens object storage's category straight onto its three meters (%s)",
    async (lng, category, lines) => {
      await ensureLanguage(lng);
      await i18n.changeLanguage(lng);
      try {
        renderObjectStorage();
        expect(i18n.t("usage.categoryObjectStorage")).toBe(category);
        const named = new RegExp(`^${category}`);
        fireEvent.click(screen.getByRole("button", { name: named }));

        // One button carries the name: the category. No resource row under it.
        const buttons = screen.getAllByRole("button", { name: named });
        expect(buttons).toHaveLength(1);
        expect(buttons[0]).toHaveAttribute("aria-expanded", "true");
        for (const line of lines) {
          expect(screen.getByText(line)).toBeInTheDocument();
        }
        // The unit and quantity are bex-api's; an unpriced meter reads Included.
        expect(screen.getByText("0.00187 GB-mo")).toBeInTheDocument();
        expect(screen.getByText("1.29 GB")).toBeInTheDocument();
        expect(screen.getByText("0.61 GB")).toBeInTheDocument();
        expect(screen.getAllByText(i18n.t("usage.chargeFree"))).toHaveLength(3);
        expect(screen.queryByText(/object_storage/)).not.toBeInTheDocument();
        // The placeholder is bex-api's English; it never reaches a reader in
        // another language.
        if (lng !== "en") {
          expect(screen.queryByText(/Object storage/)).not.toBeInTheDocument();
        }
      } finally {
        await i18n.changeLanguage("en");
      }
    },
  );

  // ADR112 D8: downloads bill as the workspace's bandwidth, on the object storage
  // resource, with the part the plan includes on the line as for a service.
  it("shows object storage downloads as billed bandwidth", () => {
    renderObjectStorage({
      costUsd: "1.50",
      charges: [
        {
          kind: "egress_bytes",
          tier: "",
          unit: "GB",
          rateUsd: "0.015",
          quantity: "105.00",
          included: "5.00",
          costUsd: "1.50",
        },
      ],
    });
    fireEvent.click(screen.getByRole("button", { name: /^Object storage/ }));
    expect(screen.getByText("Bandwidth")).toBeInTheDocument();
    expect(screen.getByText(/105\.00 GB/)).toBeInTheDocument();
    expect(screen.getByText(/\$0\.015\/GB/)).toBeInTheDocument();
    expect(screen.getAllByText("$1.50").length).toBeGreaterThan(0);
  });

  it("opens object storage whose name is empty the same way", () => {
    renderObjectStorage({ serviceName: "" });
    fireEvent.click(screen.getByRole("button", { name: /\$0\.00$/ }));
    expect(screen.getAllByRole("button", { name: /\$0\.00$/ })).toHaveLength(1);
    expect(screen.getByText("Outbound bandwidth")).toBeInTheDocument();
    expect(
      screen.queryByText("tea-d0a1b2c3d4e5f6a7b8c9"),
    ).not.toBeInTheDocument();
  });

  // A deleted object storage keeps its row: it carries the "(deleted)" marker.
  // The row reads in the page's language, not as the placeholder or the id.
  it.each([
    ["en", "Object storage", "(deleted)"],
    ["zh", "对象存储", "（已删除）"],
  ])(
    "keeps a deleted object storage's row, named in the page's language (%s)",
    async (lng, name, marker) => {
      await ensureLanguage(lng);
      await i18n.changeLanguage(lng);
      try {
        for (const serviceName of ["Object storage", ""]) {
          const { unmount } = render(
            <ChargesCard
              estimatedCost={estimate(
                [objectStorage({ serviceName, deleted: true })],
                "0.00",
              )}
              invoicedUsd={null}
              loading={false}
              period=""
              now={MID_JULY}
            />,
          );
          fireEvent.click(screen.getByRole("button", { name: `${name}$0.00` }));
          const row = screen.getByRole("button", {
            name: `${name} ${marker}$0.00`,
          });
          expect(row).toBeInTheDocument();
          expect(row.querySelector("[title]")).toHaveAttribute(
            "title",
            `${name} (tea-d0a1b2c3d4e5f6a7b8c9)`,
          );
          if (lng !== "en") {
            expect(
              screen.queryByText(/Object storage/),
            ).not.toBeInTheDocument();
          }
          unmount();
        }
      } finally {
        await i18n.changeLanguage("en");
      }
    },
  );

  // w7/m429: a workspace's custom domains beyond its plan are one line keyed by
  // the workspace id, which bex-api names "Custom domains". Like object storage,
  // the category opens straight onto its priced line, in the page's language.
  it.each([
    ["en", "Custom domains", "Custom domains beyond the plan"],
    ["zh", "自定义域名", "超出套餐的自定义域名"],
  ])(
    "opens the custom domain category straight onto its priced line (%s)",
    async (lng, category, line) => {
      await ensureLanguage(lng);
      await i18n.changeLanguage(lng);
      try {
        render(
          <ChargesCard
            estimatedCost={estimate(
              [
                resource({
                  serviceId: "tea-d0a1b2c3d4e5f6a7b8c9",
                  serviceName: "Custom domains",
                  resourceKind: "custom_domains",
                  costUsd: "0.18",
                  charges: [
                    {
                      kind: "custom_domain_seconds",
                      tier: "",
                      unit: "domain-mo",
                      rateUsd: "0.175",
                      quantity: "1.00",
                      costUsd: "0.18",
                    },
                  ],
                }),
              ],
              "0.18",
            )}
            invoicedUsd={null}
            loading={false}
            period=""
            now={MID_JULY}
          />,
        );
        const named = new RegExp(`^${category}`);
        fireEvent.click(screen.getByRole("button", { name: named }));
        const buttons = screen.getAllByRole("button", { name: named });
        expect(buttons).toHaveLength(1);
        expect(screen.getByText(line)).toBeInTheDocument();
        expect(screen.getByText("$0.175/domain-mo")).toBeInTheDocument();
        expect(screen.getByText("1.00 domain-mo")).toBeInTheDocument();
        expect(
          screen.queryByText("tea-d0a1b2c3d4e5f6a7b8c9"),
        ).not.toBeInTheDocument();
        expect(screen.queryByText(/custom_domain/)).not.toBeInTheDocument();
      } finally {
        await i18n.changeLanguage("en");
      }
    },
  );

  it("totals the estimate and projects month end when there is no invoice", () => {
    render(
      <ChargesCard
        estimatedCost={estimate([resource()], "10.00")}
        invoicedUsd={null}
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );

    expect(screen.getByText("Total month to date")).toBeInTheDocument();
    expect(screen.getByText(/Projected total for July/)).toBeInTheDocument();
    expect(
      screen.getByText(/priced from the bex rate sheet/),
    ).toBeInTheDocument();
  });

  it("sums the estimate total from the categories shown, not totalUsd", () => {
    // The backend rounds the raw total once and the tree rounds per resource,
    // so the two disagree by a cent. Whatever the card prints must equal what
    // a reader gets by adding up the rows above it.
    render(
      <ChargesCard
        estimatedCost={estimate(
          [
            resource({ serviceId: "srv-a", costUsd: "1.23" }),
            resource({
              serviceId: "db-a",
              resourceKind: "postgres",
              costUsd: "2.65",
            }),
          ],
          // Deliberately inconsistent with the parts, as real rounding is.
          "3.87",
        )}
        invoicedUsd={null}
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );

    expect(screen.getByText("$3.88 USD")).toBeInTheDocument();
    expect(screen.queryByText("$3.87 USD")).not.toBeInTheDocument();
  });

  it("prefers Stripe's real amount over the estimate when one exists", () => {
    // The invoice is authoritative; the estimate is only a stand-in for
    // workspaces that have no subscription to price them.
    render(
      <ChargesCard
        estimatedCost={estimate([resource()], "10.00")}
        invoicedUsd="12.34"
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );

    expect(screen.getByText("$12.34 USD")).toBeInTheDocument();
    expect(screen.queryByText("$10.00 USD")).not.toBeInTheDocument();
    expect(screen.getByText(/as rated by Stripe/)).toBeInTheDocument();
  });

  // w6/m98: the production shape. A $1,000 credit grant absorbed the whole
  // period, so Stripe's invoice total was $0.00 while the tree summed to
  // $74.78 — and the headline reported the $0.00.
  it("shows the gross charge as the total and the credited amount due beneath it", () => {
    render(
      <ChargesCard
        estimatedCost={estimate([resource({ costUsd: "74.74" })], "74.74")}
        invoicedUsd="74.78"
        amountDueUsd="0.00"
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );

    expect(screen.getByText("$74.78 USD")).toBeInTheDocument();
    expect(screen.getByText("Amount due after credits")).toBeInTheDocument();
    expect(screen.getByText("$0.00 USD")).toBeInTheDocument();
  });

  it("does not repeat the total as an amount due when nothing was credited", () => {
    render(
      <ChargesCard
        estimatedCost={estimate([resource()], "4.90")}
        invoicedUsd="12.34"
        amountDueUsd="12.34"
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );

    expect(screen.getByText("$12.34 USD")).toBeInTheDocument();
    expect(
      screen.queryByText("Amount due after credits"),
    ).not.toBeInTheDocument();
  });

  // w4/m139: Stripe's figure covers the subscription period (here Jul 6 –
  // Aug 6), the tree the calendar month. The production shape was "$75.30
  // month to date" over a $292.85 tree; each figure must name its window.
  it("labels a rated total by its billing period and gives the tree its own month-to-date sum", () => {
    render(
      <ChargesCard
        estimatedCost={estimate([resource({ costUsd: "292.85" })], "292.85")}
        invoicedUsd="75.30"
        ratedPeriodStart="2026-07-06T00:00:00Z"
        ratedPeriodEnd="2026-08-06T00:00:00Z"
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );

    expect(
      screen.getByText("Total this billing period (Jul 6 – Aug 6)"),
    ).toBeInTheDocument();
    expect(screen.getByText("$75.30 USD")).toBeInTheDocument();
    expect(screen.queryByText("Total month to date")).not.toBeInTheDocument();
    expect(
      screen.getByText("Breakdown above: July to date"),
    ).toBeInTheDocument();
    expect(screen.getAllByText("$292.85 USD").length).toBeGreaterThan(0);
  });

  // w4/763: production's Billing page read "Breakdown above: November to
  // date" over December's data for a viewer west of UTC, three hours into
  // bex-api's UTC December.
  it("names bex-api's UTC month, not the viewer's, just after a UTC month boundary", () => {
    const previous = process.env.TZ;
    process.env.TZ = "America/Los_Angeles";
    try {
      const now = new Date("2026-12-01T03:00:00Z");
      const { unmount } = render(
        <ChargesCard
          estimatedCost={estimate([resource({ costUsd: "1.00" })], "1.00")}
          invoicedUsd="12.34"
          ratedPeriodStart="2026-11-16T00:00:00Z"
          ratedPeriodEnd="2026-12-16T00:00:00Z"
          loading={false}
          period="2026-12"
          now={now}
        />,
      );
      // period "2026-12" is the live month, so Stripe's figure heads it.
      expect(screen.getByText("$12.34 USD")).toBeInTheDocument();
      expect(
        screen.getByText("Breakdown above: December to date"),
      ).toBeInTheDocument();
      unmount();

      render(
        <ChargesCard
          estimatedCost={estimate([resource({ costUsd: "1.00" })], "1.00")}
          invoicedUsd={null}
          loading={false}
          period=""
          now={now}
        />,
      );
      // $1 over 3 of December's 744 hours ⇒ $248.00.
      expect(
        screen.getByText(/Projected total for December/),
      ).toBeInTheDocument();
      expect(screen.getByText("$248.00 USD")).toBeInTheDocument();
    } finally {
      if (previous === undefined) delete process.env.TZ;
      else process.env.TZ = previous;
    }
  });

  it("never heads a past month's tree with the current period's Stripe figure", () => {
    render(
      <ChargesCard
        estimatedCost={estimate([resource({ costUsd: "40.00" })], "40.00")}
        invoicedUsd="75.30"
        ratedPeriodStart="2026-07-06T00:00:00Z"
        ratedPeriodEnd="2026-08-06T00:00:00Z"
        loading={false}
        period="2026-06"
        now={MID_JULY}
      />,
    );

    expect(screen.getByText("Total for the period")).toBeInTheDocument();
    expect(screen.queryByText("$75.30 USD")).not.toBeInTheDocument();
    expect(screen.queryByText(/Breakdown above/)).not.toBeInTheDocument();
  });

  it("keeps the estimate as the total while Stripe has rated nothing", () => {
    // A zero from Stripe means its meter events have not landed yet, not that
    // the period was free. Printing that zero over a nonzero tree is the
    // contradiction the page must never show.
    render(
      <ChargesCard
        estimatedCost={estimate([resource({ costUsd: "74.74" })], "74.74")}
        invoicedUsd="0.00"
        amountDueUsd="0.00"
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );

    expect(screen.getByText("$74.74 USD")).toBeInTheDocument();
    expect(screen.queryByText("$0.00 USD")).not.toBeInTheDocument();
    expect(
      screen.getByText(/priced from the bex rate sheet/),
    ).toBeInTheDocument();
  });

  // w6/050: Stripe's rated total covers the subscription period (anchored on
  // the subscription's day-of-month), not the calendar month, so its
  // projection must use that window.
  it("projects a rated total over its subscription period, not the calendar month", () => {
    render(
      <ChargesCard
        estimatedCost={estimate([resource()], "10.00")}
        invoicedUsd="12.34"
        ratedPeriodStart={new Date(2026, 6, 6).toISOString()}
        ratedPeriodEnd={new Date(2026, 7, 6).toISOString()}
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );

    // July 6 → Aug 6 is 31 days with 10 elapsed: $12.34 × 31/10 ⇒ $38.25.
    expect(
      screen.getByText("Projected for this billing period"),
    ).toBeInTheDocument();
    expect(screen.getByText("$38.25 USD")).toBeInTheDocument();
    // The calendar-month math (15 of July's 31 days) would have said $25.50
    // and named a month the window only partly covers.
    expect(screen.queryByText("$25.50 USD")).not.toBeInTheDocument();
    expect(
      screen.queryByText(/Projected total for July/),
    ).not.toBeInTheDocument();
  });

  it("does not project a rated total whose period bounds are unknown", () => {
    // Projecting over the calendar month would be wrong by construction, so
    // an unknowable window means no projection at all.
    render(
      <ChargesCard
        estimatedCost={estimate([resource()], "10.00")}
        invoicedUsd="12.34"
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );

    expect(screen.queryByText(/Projected/)).not.toBeInTheDocument();
  });

  it("keeps the calendar-month window and label for the estimate fallback", () => {
    // The category sum accrues from the 1st, so the month is its right
    // window even when Stripe period bounds happen to be present.
    render(
      <ChargesCard
        estimatedCost={estimate([resource()], "10.00")}
        invoicedUsd={null}
        ratedPeriodStart={new Date(2026, 6, 6).toISOString()}
        ratedPeriodEnd={new Date(2026, 7, 6).toISOString()}
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );

    // $4.90 (the category sum) × 31/15 ⇒ $10.13.
    expect(screen.getByText(/Projected total for July/)).toBeInTheDocument();
    expect(screen.getByText("$10.13 USD")).toBeInTheDocument();
    expect(
      screen.queryByText("Projected for this billing period"),
    ).not.toBeInTheDocument();
  });

  it("does not project a month that has already ended", () => {
    render(
      <ChargesCard
        estimatedCost={estimate([resource()], "10.00")}
        invoicedUsd={null}
        loading={false}
        period="2026-05"
        now={MID_JULY}
      />,
    );

    expect(screen.getByText("Total for the period")).toBeInTheDocument();
    expect(screen.queryByText(/Projected total/)).not.toBeInTheDocument();
  });

  it("shows an empty state, still with a total, when nothing was metered", () => {
    render(
      <ChargesCard
        estimatedCost={estimate([], "0.00")}
        invoicedUsd={null}
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );

    expect(screen.getByText("No usage in this period.")).toBeInTheDocument();
    expect(screen.getByText("$0.00 USD")).toBeInTheDocument();
  });

  // The Charges card is the trust surface for real money, so it must never
  // assert one claim about a dollar figure and then contradict it. Before
  // w10/m11/t001, `invoicedUsd == null` conflated "this workspace has no Stripe
  // pricing" with "the number has not arrived yet", so the first paint read
  // "An estimate, not an invoice." and then swapped to "the amount Stripe will
  // invoice." moments later.
  it("does not claim estimate-or-invoice while the invoiced total is still loading", () => {
    render(
      <ChargesCard
        estimatedCost={estimate([resource()])}
        invoicedUsd={null}
        loading
        period=""
        now={MID_JULY}
      />,
    );

    expect(
      screen.queryByText(/an estimate, not an invoice/i),
    ).not.toBeInTheDocument();
    expect(screen.queryByText(/as rated by Stripe/i)).not.toBeInTheDocument();
    // It still says the one thing that is already true.
    expect(screen.getByText(/accrued so far this period/i)).toBeInTheDocument();
  });

  it("settles on the estimate wording once loading finishes with no invoiced total", () => {
    render(
      <ChargesCard
        estimatedCost={estimate([resource()])}
        invoicedUsd={null}
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );
    expect(
      screen.getByText(/an estimate, not an invoice/i),
    ).toBeInTheDocument();
  });

  it("settles on the invoiced wording once an invoiced total resolves", () => {
    render(
      <ChargesCard
        estimatedCost={estimate([resource()])}
        invoicedUsd="12.34"
        loading={false}
        period=""
        now={MID_JULY}
      />,
    );
    expect(screen.getByText(/as rated by Stripe/i)).toBeInTheDocument();
    expect(
      screen.queryByText(/an estimate, not an invoice/i),
    ).not.toBeInTheDocument();
  });
});

/**
 * SSR-render `serverNode`, then hydrate that exact markup as `clientNode`, and
 * report the server HTML, the settled DOM text, and any React #418s
 * (`recovered`). Distinct nodes simulate `now = new Date()` being evaluated
 * independently in each pass — the production path every test above bypasses
 * by injecting a fixed `now` (w6/049).
 */
function ssrThenHydrate(
  serverNode: ReactElement,
  clientNode: ReactElement = serverNode,
) {
  const html = renderToString(serverNode);
  const container = document.createElement("div");
  container.innerHTML = html;
  document.body.appendChild(container);
  const recovered: unknown[] = [];
  // React logs the mismatch as well; onRecoverableError is the assertable
  // channel, so keep the console quiet.
  const errSpy = vi.spyOn(console, "error").mockImplementation(() => {});
  let root: ReturnType<typeof hydrateRoot> | undefined;
  act(() => {
    root = hydrateRoot(container, clientNode, {
      onRecoverableError: (e) => recovered.push(e),
    });
  });
  const afterHydrate = container.textContent ?? "";
  act(() => root?.unmount());
  container.remove();
  errSpy.mockRestore();
  return { html, afterHydrate, recovered };
}

describe("ChargesCard coverage caveat (w4/048)", () => {
  const baseProps = {
    estimatedCost: estimate([resource()]),
    invoicedUsd: null,
    loading: false,
    period: "",
    now: MID_JULY,
  };

  it("caveats a partial estimate, naming the coverage boundary and degraded meters", () => {
    render(
      <ChargesCard
        {...baseProps}
        coverage={{
          state: "partial",
          through: "2026-09-01T00:00:00Z",
          degradedSources: ["direct", "future_source", "http", "instance"],
        }}
      />,
    );

    expect(screen.getByText("Partial data")).toBeInTheDocument();
    // The visible explanation (not a hover-only title, w4/495) discloses the date
    // the meters have recorded through and the degraded meters, so the dollar
    // figure isn't presented as authoritative.
    const detail = screen.getByText(/may undercount/);
    expect(detail).toHaveTextContent("2026-09-01");
    expect(detail).toHaveTextContent(
      "Degraded metering sources: Compute, HTTP Responses, Service-Initiated, Other sources.",
    );
    expect(detail).toBeVisible();
    expect(screen.getByText("Partial data")).not.toHaveAttribute("title");
  });

  it("shows no caveat when metering is complete", () => {
    render(
      <ChargesCard
        {...baseProps}
        coverage={{ state: "complete", through: "", degradedSources: [] }}
      />,
    );
    expect(screen.queryByText("Partial data")).not.toBeInTheDocument();
  });

  it("stays silent for an indeterminate read with nothing to disclose", () => {
    render(
      <ChargesCard
        {...baseProps}
        coverage={{ state: "unknown", through: "", degradedSources: [] }}
      />,
    );
    expect(screen.queryByText("Partial data")).not.toBeInTheDocument();
  });

  it("omits the caveat entirely when coverage is not provided (back-compat)", () => {
    render(<ChargesCard {...baseProps} />);
    expect(screen.queryByText("Partial data")).not.toBeInTheDocument();
  });
});

describe("ChargesCard across the SSR/hydration boundary (w6/049)", () => {
  const props = {
    estimatedCost: estimate([resource()]),
    invoicedUsd: null,
    loading: false,
    period: "",
  };

  it("emits no projection during SSR and hydrates cleanly across two clock reads", () => {
    const { html, afterHydrate, recovered } = ssrThenHydrate(
      <ChargesCard {...props} now={MID_JULY} />,
      <ChargesCard {...props} now={new Date(2026, 6, 16, 1, 0, 0)} />,
    );

    // The SSR pass bakes no clock-derived projection into the markup…
    expect(html).not.toContain("Projected");
    // …so the hour between the two clock reads — which would price the
    // projection at $10.13 server-side vs $10.10 client-side — cannot
    // mismatch as text (React error #418).
    expect(recovered).toHaveLength(0);
    // The row appears after hydration, priced from the client's clock only.
    expect(afterHydrate).toContain("Projected total for July");
    expect(afterHydrate).toContain("$10.10 USD");
  });

  it("covers the real default-clock path: each pass reads its own new Date()", () => {
    // No `now` prop at all — the default parameter runs twice, at genuinely
    // different instants, exactly as in production.
    const { html, afterHydrate, recovered } = ssrThenHydrate(
      <ChargesCard {...props} />,
    );

    expect(html).not.toContain("Projected");
    expect(recovered).toHaveLength(0);
    expect(afterHydrate).toContain("Projected total for");
  });

  it("tolerates a month boundary between the SSR and hydration clock reads", () => {
    // The total-row label flips from "month to date" to "for the period" at
    // the boundary. It carries suppressHydrationWarning rather than a mount
    // gate (gating would flash the wrong label on every load to guard a
    // sub-second once-a-month race that the real page — which always hydrates
    // with period="" — cannot even reach), so the divergence must not raise a
    // #418. Under suppression React keeps the server's label rather than
    // patching it, so no exact-label assertion here — the absence of a
    // recoverable error is the guarantee.
    const juneProps = { ...props, period: "2026-06" };
    const { afterHydrate, recovered } = ssrThenHydrate(
      <ChargesCard {...juneProps} now={new Date(2026, 5, 30, 23, 59, 59)} />,
      <ChargesCard {...juneProps} now={new Date(2026, 6, 1, 0, 0, 1)} />,
    );

    expect(recovered).toHaveLength(0);
    expect(afterHydrate).toMatch(/Total (month to date|for the period)/);
    expect(afterHydrate).not.toContain("Projected");
  });
});
