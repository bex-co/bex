import { beforeEach, describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { BlueprintSyncPage } from "@/features/blueprints/pages/blueprint-sync-page";
import type { BlueprintSyncDetailView } from "@/features/blueprints/types";

vi.mock("@tanstack/react-router", () => ({
  Link: ({ to, children }: { to: string; children: ReactNode }) => (
    <a href={to}>{children}</a>
  ),
  Navigate: () => null,
  useRouterState: () => false,
}));

const BLUEPRINT = {
  id: "exs-1",
  name: "app",
  ownerId: "tea-1",
  resourceSuffix: "",
  repo: "https://github.com/bex-co/app",
  branch: "main",
  path: "render.yaml",
  autoSync: true,
  manifest: "",
  status: "active",
  lastSync: null,
  resources: [],
  createdAt: null,
  updatedAt: null,
};

vi.mock("@/features/blueprints/lib/blueprint-detail", () => ({
  useBlueprintDetail: () => ({ blueprint: BLUEPRINT, linkId: "exs-1" }),
}));

vi.mock("@/features/capabilities/hooks/use-capability-gate", () => ({
  useCapabilityGate: () => ({ denied: false, reason: undefined }),
}));

const approve = vi.fn(async () => undefined);

const waitingSync: BlueprintSyncDetailView = {
  id: "exe-wait",
  commitId: "1234567890abcdef1234567890abcdef12345678",
  commitMessage: "Add sync:false secrets",
  state: "created",
  startedAt: "2026-11-29T10:00:00Z",
  completedAt: null,
  errorMessage: null,
  note: null,
  actionsRecorded: true,
  actions: [
    {
      action: {
        operation: "create",
        kind: "service",
        name: "api",
        sourcePath: "services[0]",
        resourceId: null,
        changedFields: [],
        message: null,
      },
      state: "created",
    },
  ],
  errors: [],
  requiredManualEnvVars: [
    { serviceType: "web", serviceName: "api", key: "SENTRY_DSN" },
    { serviceType: "web", serviceName: "api", key: "SESSION_SECRET" },
  ],
};

vi.mock("@/features/blueprints/hooks/use-blueprint-sync", () => ({
  manualEnvVarKey: (v: { serviceName: string; key: string }) =>
    `${v.serviceName}/${v.key}`,
  useBlueprintSync: () => ({
    sync: waitingSync,
    loading: false,
    error: undefined,
    refetch: vi.fn(),
    approving: false,
    approveError: null,
    approve,
  }),
}));

describe("BlueprintSyncPage ApproveSync secret inputs (w6/196)", () => {
  beforeEach(() => {
    approve.mockClear();
  });

  it("reveals on focus/hover, masks on blur, toggles visibility, generates random values, and submits them", async () => {
    const user = userEvent.setup();
    render(<BlueprintSyncPage syncId="exe-wait" />);

    const dsnInput = screen.getByLabelText(
      "api: SENTRY_DSN",
    ) as HTMLInputElement;
    const secretInput = screen.getByLabelText(
      "api: SESSION_SECRET",
    ) as HTMLInputElement;
    const approveBtn = screen.getByRole("button", { name: "Approve" });

    expect(dsnInput).toHaveAttribute("type", "password");
    expect(approveBtn).toBeDisabled();

    // Typing reveals while focused, hides Generate, and masks again on blur.
    await user.type(dsnInput, "https://key@sentry.example/1");
    expect(dsnInput).toHaveAttribute("type", "text");
    expect(
      screen.queryByRole("button", {
        name: "Generate value for api: SENTRY_DSN",
      }),
    ).not.toBeInTheDocument();

    await user.tab();
    expect(dsnInput).toHaveAttribute("type", "password");

    // Toggle button focused by Tab: Space reveals and clicking Hide masks.
    const showDsn = screen.getByRole("button", {
      name: "Show api: SENTRY_DSN",
    });
    expect(showDsn).toHaveFocus();
    await user.keyboard(" ");
    expect(dsnInput).toHaveAttribute("type", "text");
    await user.click(
      screen.getByRole("button", { name: "Hide api: SENTRY_DSN" }),
    );
    expect(dsnInput).toHaveAttribute("type", "password");

    // Hovering reveals and unhovering masks.
    await user.hover(dsnInput);
    expect(dsnInput).toHaveAttribute("type", "text");
    await user.unhover(dsnInput);
    expect(dsnInput).toHaveAttribute("type", "password");

    // Clicking Generate fills a non-empty random value and hides Generate.
    const generateSecret = screen.getByRole("button", {
      name: "Generate value for api: SESSION_SECRET",
    });
    await user.click(generateSecret);
    expect(secretInput.value.length).toBeGreaterThanOrEqual(32);
    expect(
      screen.queryByRole("button", {
        name: "Generate value for api: SESSION_SECRET",
      }),
    ).not.toBeInTheDocument();

    // Values remain in component memory only, never in URL or history state.
    expect(window.location.href).not.toContain("sentry.example");
    expect(JSON.stringify(window.history.state)).not.toContain(
      "sentry.example",
    );
    expect(JSON.stringify(window.history.state)).not.toContain(
      secretInput.value,
    );

    expect(approveBtn).toBeEnabled();
    await user.click(approveBtn);
    expect(approve).toHaveBeenCalledWith({
      "api/SENTRY_DSN": "https://key@sentry.example/1",
      "api/SESSION_SECRET": secretInput.value,
    });
  });
});
