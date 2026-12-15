import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { EnvGroupMetadata } from "@/features/env-groups/components/env-group-metadata";
import type { EnvGroupView } from "@/features/env-groups/types";

const workspaceState = {
  workspaces: [{ id: "tea-known", name: "Test" }],
  loading: false,
};

vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({
    currentWorkspaceId: "tea-known",
    workspaces: workspaceState.workspaces,
    currentWorkspace: workspaceState.workspaces[0] ?? null,
    setCurrentWorkspaceId: () => undefined,
    loading: workspaceState.loading,
    error: undefined,
    refetch: async () => undefined,
  }),
}));

const group = (ownerId: string) =>
  ({
    id: "evg-1",
    name: "grp",
    ownerId,
    createdAt: null,
    updatedAt: null,
  }) as unknown as EnvGroupView;

beforeEach(() => {
  workspaceState.workspaces = [{ id: "tea-known", name: "Test" }];
  workspaceState.loading = false;
});

// w4/514: the Owner row showed the raw `tea-…` id instead of the workspace name.
// w3/168: while the workspace list is still loading, hold a placeholder instead
// of flashing the raw `tea-…` id before the name arrives.
describe("EnvGroupMetadata owner", () => {
  it("names the owning workspace and keeps its id in the tooltip", () => {
    render(<EnvGroupMetadata group={group("tea-known")} />);
    const owner = screen.getByText("Test");
    expect(owner).toHaveAttribute("title", "tea-known");
    expect(screen.queryByText("tea-known")).not.toBeInTheDocument();
  });

  it("shows a placeholder instead of the raw id while workspaces are still loading", () => {
    workspaceState.workspaces = [];
    workspaceState.loading = true;
    const { container, rerender } = render(
      <EnvGroupMetadata group={group("tea-known")} />,
    );
    expect(screen.queryByText("tea-known")).not.toBeInTheDocument();
    const pendingValue = container.querySelector(
      'dd[data-lookup-status="loading"]',
    );
    expect(pendingValue).not.toBeNull();
    expect(
      pendingValue!.querySelector('[data-slot="skeleton"]'),
    ).not.toBeNull();

    workspaceState.workspaces = [{ id: "tea-known", name: "Test" }];
    workspaceState.loading = false;
    rerender(<EnvGroupMetadata group={group("tea-known")} />);
    expect(screen.getByText("Test")).toBeInTheDocument();
    expect(
      container.querySelector('dd[data-lookup-status="loading"]'),
    ).toBeNull();
  });

  it("falls back to the id once workspaces finish loading without a match", () => {
    render(<EnvGroupMetadata group={group("tea-other")} />);
    expect(screen.getByText("tea-other")).toBeInTheDocument();
  });
});

// w2/m1124: an environment group that needs recovery says to contact support
// as a link, and keeps the plain sentence for its hover title.
describe("EnvGroupMetadata availability", () => {
  it("links support when recovery is needed", () => {
    const repair = {
      ...group("tea-known"),
      availability: "repair_required",
    } as unknown as EnvGroupView;
    render(<EnvGroupMetadata group={repair} />);
    const value = screen.getByText(/Recovery needed/);
    expect(value).toHaveTextContent(
      "Recovery needed — contact support if this persists",
    );
    expect(value).toHaveAttribute(
      "title",
      "Recovery needed — contact support if this persists",
    );
    expect(
      screen.getByRole("link", { name: "contact support" }),
    ).toHaveAttribute("href", "mailto:support@bex.co");
  });

  it("has no link while the group is only busy", () => {
    const busy = {
      ...group("tea-known"),
      availability: "busy",
    } as unknown as EnvGroupView;
    render(<EnvGroupMetadata group={busy} />);
    expect(screen.queryByRole("link")).toBeNull();
  });
});
