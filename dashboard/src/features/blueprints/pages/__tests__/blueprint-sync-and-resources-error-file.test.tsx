import { beforeEach, describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { render, screen, within } from "@testing-library/react";
import { BlueprintSyncPage } from "@/features/blueprints/pages/blueprint-sync-page";
import { BlueprintResourcesPage } from "@/features/blueprints/pages/blueprint-resources-page";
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
  status: "error",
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

const syncDetail: BlueprintSyncDetailView = {
  id: "exe-fail",
  commitId: "1234567890abcdef1234567890abcdef12345678",
  commitMessage: "Break runtime",
  state: "error",
  startedAt: "2026-11-29T10:00:00Z",
  completedAt: "2026-11-29T10:00:05Z",
  errorMessage: "unsupported runtime",
  note: null,
  actionsRecorded: true,
  actions: [],
  errors: [
    {
      code: "",
      error: "unsupported runtime",
      line: 3,
      column: 14,
      path: "#/services/0/runtime",
    },
  ],
  requiredManualEnvVars: [],
};

vi.mock("@/features/blueprints/hooks/use-blueprint-sync", () => ({
  manualEnvVarKey: (v: { serviceName: string; key: string }) =>
    `${v.serviceName}/${v.key}`,
  useBlueprintSync: () => ({
    sync: syncDetail,
    loading: false,
    error: undefined,
    refetch: vi.fn(),
    approving: false,
    approveError: null,
    approve: vi.fn(),
  }),
}));

vi.mock("@/features/blueprints/hooks/use-blueprint-syncs", () => ({
  useBlueprintSyncHead: () => ({
    syncs: [syncDetail],
    loading: false,
    loadingMore: false,
    loadMoreError: false,
    error: undefined,
    hasMore: false,
    loadMore: vi.fn(),
  }),
}));

const MANIFEST = "services:\n  - name: api\n    runtime: rocket\n";

vi.mock("@/features/blueprints/hooks/use-blueprint-file-at-commit", () => ({
  useBlueprintFileAtCommit: () => ({ manifest: MANIFEST, loading: false }),
}));

describe("inline Blueprint error file on Sync and Resources pages (w3/m719)", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("renders the inline Blueprint error file on a failed sync page", () => {
    render(<BlueprintSyncPage syncId="exe-fail" />);
    const card = screen.getByTestId("blueprint-sync-errors");
    const viewer = within(card).getByTestId("blueprint-error-file");
    const line3 = viewer.querySelector('tr[data-line="3"]');
    expect(line3).toHaveAttribute("data-error-line", "true");
    expect(
      within(line3 as HTMLElement).getByText("unsupported runtime"),
    ).toBeInTheDocument();
  });

  it("renders the inline Blueprint error file on Resources when the newest sync failed on the file", () => {
    render(<BlueprintResourcesPage />);
    const card = screen.getByTestId("blueprint-file-problems");
    const viewer = within(card).getByTestId("blueprint-error-file");
    const line3 = viewer.querySelector('tr[data-line="3"]');
    expect(line3).toHaveAttribute("data-error-line", "true");
    expect(
      within(line3 as HTMLElement).getByText("unsupported runtime"),
    ).toBeInTheDocument();
  });
});
