import { describe, expect, it } from "vitest";
import { render, screen, within } from "@testing-library/react";
import { PlanChangeEffects } from "@/features/workspaces/components/plan-change-effects";
import type { PlanChangeEffect } from "@/features/workspaces/hooks/use-plan-change-effects";

// Confirm downgrade effects list (w3/165, docs/render-artifacts/
// workspace-plan-change.md § Confirmation): each item opens with a bold lead
// and sentence, in Render's words where Render has them, driven by bex-api's
// workspacePlanChangeEffects.

const PRO_TO_HOBBY_EFFECTS: PlanChangeEffect[] = [
  { kind: "pitr_retention", items: ["prod-db"], from: 7, to: 3 },
  { kind: "logs_metrics_retention", items: [], from: 14, to: 7 },
  { kind: "kept_builds", items: [], from: 15, to: 5 },
  { kind: "autoscaling", items: ["api", "worker"], from: null, to: null },
  { kind: "webhooks", items: ["deploy-hook"], from: 1, to: 0 },
  { kind: "request_logs_and_metrics", items: [], from: null, to: null },
  { kind: "audit_logs", items: [], from: null, to: null },
  { kind: "managed_oidc", items: ["api"], from: null, to: null },
  { kind: "billing_email_reset", items: [], from: null, to: null },
  { kind: "custom_domains_metered", items: [], from: 4, to: 2 },
];

const SCALE_TO_PRO_EFFECTS: PlanChangeEffect[] = [
  { kind: "organization_removed", items: [], from: null, to: null },
  { kind: "organization_login_enforcement", items: [], from: null, to: null },
  { kind: "logs_metrics_retention", items: [], from: 30, to: 14 },
  { kind: "kept_builds", items: [], from: 30, to: 15 },
  {
    kind: "webhooks",
    items: ["audit-sink", "slack-alerts"],
    from: 100,
    to: 1,
  },
];

describe("PlanChangeEffects", () => {
  it("renders nothing when bex-api returns no effects", () => {
    const { container } = render(<PlanChangeEffects effects={[]} customDomainPrice="$0.175" />);
    expect(container).toBeEmptyDOMElement();
  });

  it("pins the Pro to Hobby downgrade list with bold leads and affected resources", () => {
    render(<PlanChangeEffects effects={PRO_TO_HOBBY_EFFECTS} customDomainPrice="$0.175" />);

    expect(
      screen.getByText("To initiate the changes to your plan, including:"),
    ).toBeInTheDocument();
    const items = within(
      screen.getByTestId("plan-change-effects"),
    ).getAllByRole("listitem");
    expect(items.map((el) => el.textContent)).toEqual([
      "Retention period for point-in-time recovery will be reduced from 7 days to 3 days. Affects 1 database (prod-db).",
      "Log and metrics retention will be reduced from 14 days to 7 days. Logs and metrics older than 7 days will no longer be available.",
      "Retained builds for instant rollback will be reduced from 15 to 5. Older builds beyond the 5 most recent per service will be pruned.",
      "Autoscaling will be disabled for 2 active services (api, worker). They will return to their manual instance counts.",
      "New webhooks will be unavailable. Existing webhooks (deploy-hook) keep delivering, but you will not be able to add new ones.",
      "HTTP request logs and response latency metrics will be unavailable. Hobby workspaces include basic application logs and resource metrics only.",
      "Workspace audit logs will be unavailable. Upgrading later starts a new audit log history from the upgrade date.",
      "Managed OIDC tokens will stop being mounted on the next deploy for 1 service (api).",
      "Custom billing email will be reset. Invoices and billing notices will go to the workspace owner’s account email.",
      "Custom domains above 2 will be metered. This workspace currently has 4 custom domains; domains beyond the 2 included are billed at $0.175/domain per month.",
    ]);
    for (const item of items) {
      expect(item.querySelector("span.font-semibold")).not.toBeNull();
    }
  });

  it("pins the Scale to Pro downgrade list for an org primary", () => {
    render(<PlanChangeEffects effects={SCALE_TO_PRO_EFFECTS} customDomainPrice="$0.175" />);

    const items = within(
      screen.getByTestId("plan-change-effects"),
    ).getAllByRole("listitem");
    expect(items.map((el) => el.textContent)).toEqual([
      "The organization will be removed. Its org-level features end, and this workspace continues as a standalone workspace.",
      "Org-level login enforcement will be removed. Team members will be able to use other sign-in methods based on workspace login enforcement settings.",
      "Log and metrics retention will be reduced from 30 days to 14 days. Logs and metrics older than 14 days will no longer be available.",
      "Retained builds for instant rollback will be reduced from 30 to 15. Older builds beyond the 15 most recent per service will be pruned.",
      "Webhook destination limit will be reduced from 100 to 1. Existing webhooks (audit-sink, slack-alerts) keep delivering, but you will not be able to add another until you have fewer than 1.",
    ]);
  });

  it("names each workspace login requirement the downgrade turns off", () => {
    const { rerender } = render(
      <PlanChangeEffects
        effects={[
          {
            kind: "login_enforcement",
            items: ["two-factor", "google"],
            from: null,
            to: null,
          },
        ]}
        customDomainPrice="$0.175"
      />,
    );
    expect(
      within(screen.getByTestId("plan-change-effects")).getByRole("listitem")
        .textContent,
    ).toBe(
      "Workspace login enforcement will be turned off. Members will be able to sign in without two-factor authentication, Google login.",
    );

    rerender(
      <PlanChangeEffects
        effects={[
          {
            kind: "login_enforcement",
            items: ["google"],
            from: null,
            to: null,
          },
        ]}
        customDomainPrice="$0.175"
      />,
    );
    expect(
      within(screen.getByTestId("plan-change-effects")).getByRole("listitem")
        .textContent,
    ).toBe(
      "Workspace login enforcement will be turned off. Members will be able to sign in without Google login.",
    );
  });

  it("uses Render's fallback copy when a plan-gated feature has no active resources", () => {
    const { rerender } = render(
      <PlanChangeEffects
        effects={[
          { kind: "pitr_retention", items: [], from: 7, to: 3 },
          { kind: "autoscaling", items: [], from: null, to: null },
          { kind: "webhooks", items: [], from: 1, to: 0 },
          { kind: "agent_idle_timeout", items: [], from: null, to: null },
        ]}
        customDomainPrice="$0.175"
      />,
    );

    const items = within(
      screen.getByTestId("plan-change-effects"),
    ).getAllByRole("listitem");
    expect(items.map((el) => el.textContent)).toEqual([
      "Retention period for point-in-time recovery will be reduced from 7 days to 3 days. Paid Postgres databases will only be recoverable within the past 3 days.",
      "Autoscaling will be unavailable. Going forward you can configure the number of instances manually.",
      "Webhooks will be unavailable. You will not be able to add webhook destinations on Hobby.",
      "Custom agent session idle timeouts will be unavailable. New agent sessions will use the 5-minute default idle timeout.",
    ]);

    rerender(
      <PlanChangeEffects
        effects={[{ kind: "webhooks", items: [], from: 100, to: 1 }]}
        customDomainPrice="$0.175"
      />,
    );
    expect(
      within(screen.getByTestId("plan-change-effects")).getByRole("listitem")
        .textContent,
    ).toBe(
      "Webhook destination limit will be reduced from 100 to 1. You will be able to configure up to 1 webhook destination.",
    );
  });

  it("folds lists longer than three items the way Render's warning builder does", () => {
    const { rerender } = render(
      <PlanChangeEffects
        effects={[
          {
            kind: "autoscaling",
            items: ["a", "b", "c"],
            from: null,
            to: null,
          },
        ]}
        customDomainPrice="$0.175"
      />,
    );
    expect(
      within(screen.getByTestId("plan-change-effects")).getByRole("listitem")
        .textContent,
    ).toContain("3 active services (a, b, c).");

    rerender(
      <PlanChangeEffects
        effects={[
          {
            kind: "autoscaling",
            items: ["a", "b", "c", "d"],
            from: null,
            to: null,
          },
        ]}
        customDomainPrice="$0.175"
      />,
    );
    expect(
      within(screen.getByTestId("plan-change-effects")).getByRole("listitem")
        .textContent,
    ).toContain("4 active services (a, b, c, and 1 other).");

    rerender(
      <PlanChangeEffects
        effects={[
          {
            kind: "autoscaling",
            items: ["a", "b", "c", "d", "e"],
            from: null,
            to: null,
          },
        ]}
        customDomainPrice="$0.175"
      />,
    );
    expect(
      within(screen.getByTestId("plan-change-effects")).getByRole("listitem")
        .textContent,
    ).toContain("5 active services (a, b, c, and 2 others).");
  });

  it("names affected org workspaces when Enterprise to Scale meters custom domains across workspaces", () => {
    const { rerender } = render(
      <PlanChangeEffects
        effects={[
          {
            kind: "custom_domains_metered",
            items: ["beta"],
            from: 26,
            to: 25,
          },
        ]}
        customDomainPrice="$0.175"
      />,
    );
    expect(
      within(screen.getByTestId("plan-change-effects")).getByRole("listitem")
        .textContent,
    ).toBe(
      "Custom domains above 25 will be metered. 1 workspace (beta) exceeds the 25 included custom domains; domains beyond 25 per workspace are billed at $0.175/domain per month.",
    );

    rerender(
      <PlanChangeEffects
        effects={[
          {
            kind: "custom_domains_metered",
            items: ["acme", "beta"],
            from: 56,
            to: 25,
          },
        ]}
        customDomainPrice="$0.175"
      />,
    );
    expect(
      within(screen.getByTestId("plan-change-effects")).getByRole("listitem")
        .textContent,
    ).toBe(
      "Custom domains above 25 will be metered. 2 workspaces (acme, beta) exceed the 25 included custom domains; domains beyond 25 per workspace are billed at $0.175/domain per month.",
    );
  });
});
