import type { ReactNode } from "react";
import { act, renderHook, waitFor } from "@testing-library/react";
import { ApolloProvider } from "@apollo/client/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { RESOURCE_POLL_INTERVAL_MS } from "@/common/lib/polling";
import { FirstProjectServer } from "@/test/first-project-server";
import { uncodedGraphQLError } from "@/test/mocks/apollo";
import { useFirstResource } from "../use-first-resource";

// w1/m686: the one rule the create forms, their loading frames and the shell
// read, over a real client and cache.
vi.unmock("@/features/projects/hooks/use-first-resource");
const OWNER = "tea-new";
const workspace = vi.hoisted(() => ({ id: null as string | null }));
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: workspace.id }),
}));

let server: FirstProjectServer;
beforeEach(() => {
  workspace.id = OWNER;
  server = new FirstProjectServer(OWNER);
});
afterEach(() => vi.useRealTimers());

function render(options?: { poll?: boolean }) {
  const client = server.client();
  return renderHook(() => useFirstResource(options), {
    wrapper: ({ children }: { children: ReactNode }) => (
      <ApolloProvider client={client}>{children}</ApolloProvider>
    ),
  });
}

describe("useFirstResource", () => {
  it("holds for a workspace that created nothing and has no project", async () => {
    const { result } = render();
    // Nothing is known yet, so a form shows its row.
    expect(result.current).toBe(false);
    await waitFor(() => expect(result.current).toBe(true));
  });

  it("asks a workspace that created a resource for nothing more", async () => {
    server.completed = true;
    const { result } = render();
    await waitFor(() =>
      expect(server.log).toEqual(["FirstServiceCreationCompleted"]),
    );
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 5));
    });
    expect(result.current).toBe(false);
    expect(server.count("Projects")).toBe(0);
  });

  it("does not hold for a workspace that created nothing but has a project", async () => {
    server.addProject("Site");
    const { result } = render();
    await waitFor(() => expect(server.log).toContain("Projects"));
    await waitFor(() => expect(result.current).toBe(false));
  });

  it.each(["FirstServiceCreationCompleted", "Projects"])(
    "does not hold when %s fails",
    async (operation) => {
      server.failOnce.set(operation, uncodedGraphQLError("internal error"));
      const { result } = render();
      await waitFor(() => expect(server.log).toContain(operation));
      await waitFor(() => expect(result.current).toBe(false));
    },
  );

  it("asks for nothing before the workspace is known", async () => {
    workspace.id = null;
    const { result } = render({ poll: true });
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 5));
    });
    expect(result.current).toBe(false);
    expect(server.log).toEqual([]);
  });

  // The shell's copy: a first resource from a Blueprint, the CLI or a teammate
  // reaches an open form and the next loading frame without a reload.
  it("polls until the workspace has created a resource, then stops", async () => {
    vi.useFakeTimers();
    const { result } = render({ poll: true });
    const tick = (ms: number) =>
      act(async () => {
        await vi.advanceTimersByTimeAsync(ms);
      });
    await tick(10);
    expect(result.current).toBe(true);
    expect(server.count("FirstServiceCreationCompleted")).toBe(1);

    await tick(RESOURCE_POLL_INTERVAL_MS + 10);
    expect(server.count("FirstServiceCreationCompleted")).toBe(2);
    expect(result.current).toBe(true);

    server.completed = true;
    await tick(RESOURCE_POLL_INTERVAL_MS + 10);
    expect(server.count("FirstServiceCreationCompleted")).toBe(3);
    expect(result.current).toBe(false);

    await tick(RESOURCE_POLL_INTERVAL_MS * 4);
    expect(server.count("FirstServiceCreationCompleted")).toBe(3);
  });

  // A project made elsewhere ends the first-resource state too: the forms get
  // their row back without a reload, and the shell stops polling. The record
  // never flips for a bare project, so only a projects poll notices it.
  it("notices a project made elsewhere, then stops", async () => {
    vi.useFakeTimers();
    const { result } = render({ poll: true });
    const tick = (ms: number) =>
      act(async () => {
        await vi.advanceTimersByTimeAsync(ms);
      });
    await tick(10);
    expect(result.current).toBe(true);
    const projectsReads = server.count("Projects");
    expect(projectsReads).toBe(1);

    server.addProject("Site", ["Prod"]);
    await tick(RESOURCE_POLL_INTERVAL_MS + 10);
    expect(server.count("Projects")).toBeGreaterThan(projectsReads);
    expect(result.current).toBe(false);

    const recordReads = server.count("FirstServiceCreationCompleted");
    const projectReads = server.count("Projects");
    await tick(RESOURCE_POLL_INTERVAL_MS * 4);
    expect(server.count("FirstServiceCreationCompleted")).toBe(recordReads);
    expect(server.count("Projects")).toBe(projectReads);
  });

  it("does not poll once the workspace has a project, whose forms have their row", async () => {
    vi.useFakeTimers();
    server.addProject("Site");
    const { result } = render({ poll: true });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(RESOURCE_POLL_INTERVAL_MS * 3);
    });
    expect(result.current).toBe(false);
    expect(server.count("FirstServiceCreationCompleted")).toBe(1);
  });

  it("never polls for a workspace that has, nor from a form or a frame", async () => {
    vi.useFakeTimers();
    const form = render();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(RESOURCE_POLL_INTERVAL_MS * 3);
    });
    expect(form.result.current).toBe(true);
    expect(server.count("FirstServiceCreationCompleted")).toBe(1);
    form.unmount();

    server.completed = true;
    render({ poll: true });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(RESOURCE_POLL_INTERVAL_MS * 3);
    });
    expect(server.count("FirstServiceCreationCompleted")).toBe(2);
  });
});
