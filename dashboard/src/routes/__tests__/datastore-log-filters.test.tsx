import { beforeEach, describe, expect, it, vi } from "vitest";
import userEvent from "@testing-library/user-event";
import {
  act,
  cleanup,
  fireEvent,
  screen,
  waitFor,
} from "@testing-library/react";
import { Route as DatabaseLogsRoute } from "../databases.$databaseId.logs";
import { Route as KeyValueLogsRoute } from "../keyvalue.$keyValueId.logs";
import {
  renderDatabasePages,
  renderKeyValuePages,
} from "@/test/datastore-pages";
import { setupVirtualGeometry } from "@/test/virtual-geometry";

// w4/228: the datastore Logs tab's text and instance filters lived in local
// state, so a reload or a copied link silently dropped them while the range
// survived. Both production mounts are exercised through their real route
// components and validators. Since w4/824 the level and a linked instance are
// chips in Render's search box, which offers `level:` alone.

const queries = vi.hoisted(
  () => [] as { resource: string; text: string; instance: string }[],
);
const historyCalls = vi.hoisted(
  () =>
    [] as {
      resource: string;
      text: string;
      instance: string;
      level: string;
      startTime: string;
      endTime: string;
    }[],
);
const labels = vi.hoisted(() => ({ values: [] as string[] }));

// The datastore lifecycle gate reads its projection through Apollo (w4/m578).

// The header's plan badge names the plan from the catalogue (w3/m675), an
// Apollo read this tree has no provider for.
vi.mock("@/features/databases/hooks/use-database-instance-types", () => ({
  useDatabaseInstanceTypes: () => ({
    instanceTypes: [],
    loading: false,
    error: undefined,
    retry: vi.fn(),
    retrying: false,
  }),
}));
vi.mock("@/features/keyvalue/hooks/use-key-value-instance-types", () => ({
  useKeyValueInstanceTypes: () => ({
    instanceTypes: [],
    loading: false,
    error: undefined,
    retry: vi.fn(),
    retrying: false,
  }),
}));

vi.mock("@/features/capabilities/hooks/use-lifecycle-gate", async () => {
  const { mockAllowedLifecycleGate } =
    await import("@/test/mocks/lifecycle-gate");
  return mockAllowedLifecycleGate();
});

vi.mock("@/features/logs/hooks/use-log-history", () => ({
  useLogHistory: (
    resource: string,
    filters: { text: string; instance: string; level: string },
    win: { startTime: string; endTime: string },
  ) => {
    queries.push({ resource, text: filters.text, instance: filters.instance });
    historyCalls.push({
      resource,
      text: filters.text,
      instance: filters.instance,
      level: filters.level,
      startTime: win.startTime,
      endTime: win.endTime,
    });
    return {
      lines: [],
      loading: false,
      error: undefined,
      storeUnavailable: false,
      hasMore: false,
      loadingOlder: false,
      loadOlder: () => undefined,
    };
  },
}));
// The plan's log window (w9/m389) is its own query; this route test has no
// ApolloProvider, so the range picker stays unbounded.
vi.mock("@/features/logs/hooks/use-log-retention", () => ({
  useLogRetentionBound: () => undefined,
}));
vi.mock("@/features/logs/hooks/use-log-label-values", () => ({
  useLogLabelValues: () => labels.values,
}));
vi.mock("@/features/databases/hooks/use-database", () => ({
  useDatabase: () => ({
    database: {
      id: "dpg-main",
      name: "primary-db",
      status: "available",
      suspended: false,
    },
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
}));
vi.mock("@/features/databases/hooks/use-database-lifecycle", () => ({
  useDatabaseLifecycle: () => ({ pending: null, run: vi.fn() }),
}));
vi.mock("@/features/databases/hooks/use-delete-database", () => ({
  useDeleteDatabase: () => ({ remove: vi.fn(), deleting: null }),
}));
vi.mock("@/features/keyvalue/hooks/use-key-value", () => ({
  useKeyValue: () => ({
    keyValue: {
      id: "red-cache",
      name: "session-cache",
      status: "available",
      plan: "free",
      version: "8",
      createdAt: null,
      externalHost: null,
      public: false,
      suspended: false,
      region: null,
    },
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
}));
vi.mock("@/features/keyvalue/hooks/use-key-value-lifecycle", () => ({
  useKeyValueLifecycle: () => ({ pending: null, run: vi.fn() }),
}));
vi.mock("@/features/keyvalue/hooks/use-delete-key-value", () => ({
  useDeleteKeyValue: () => ({ remove: vi.fn(), deleting: null }),
}));
vi.mock("@/features/projects/hooks/use-projects", () => ({
  useProjects: () => ({ projects: [], loading: false, error: undefined }),
}));
vi.mock("@/features/environments/hooks/use-environments", () => ({
  useEnvironments: () => ({
    environments: [],
    loading: false,
    error: undefined,
  }),
}));

setupVirtualGeometry();

// Each datastore's Logs is its own page (w3/m641, w3/m649).
const MOUNTS = [
  {
    name: "Postgres",
    logs: "/databases/dpg-main/logs?",
    resource: "dpg-main",
    instance: "dpg-main-0",
  },
  {
    name: "Key Value",
    logs: "/keyvalue/red-cache/logs?",
    resource: "red-cache",
    instance: "red-cache-931irt8468joti9ne4fj",
  },
] as const;

type Mount = (typeof MOUNTS)[number];

function renderAt(mount: Mount, href: string) {
  return mount.name === "Postgres"
    ? renderDatabasePages({ "/logs": DatabaseLogsRoute }, href)
    : renderKeyValuePages({ "/logs": KeyValueLogsRoute }, href);
}

const searchBox = () => screen.findByRole("textbox", { name: "Search logs" });
// A chip names its whole value in its title (an instance's text is its slug).
const chip = (label: string, value: string) =>
  screen.queryByTitle(`${label}: ${value}`);

beforeEach(() => {
  queries.length = 0;
  historyCalls.length = 0;
  labels.values = [];
});

describe.each(MOUNTS)("$name Logs filter URL state (w4/228)", (mount) => {
  const instanceChip = () => chip("instance", mount.instance);

  it("restores text + instance from a copied link, querying them first, without rewriting the URL", async () => {
    const href = `${mount.logs}range=7d&text=Ready%20to%20accept&instance=${mount.instance}`;
    const router = await renderAt(mount, href);

    expect(await searchBox()).toHaveValue("Ready to accept");
    // The linked instance is its chip, though Add a filter offers none.
    expect(instanceChip()).toBeVisible();
    // The very first history query is the filtered one — no unfiltered flash.
    expect(queries[0]).toEqual({
      resource: mount.resource,
      text: "Ready to accept",
      instance: mount.instance,
    });
    expect(queries.every((q) => q.text === "Ready to accept")).toBe(true);
    expect(router.state.location.search).toMatchObject({
      range: "7d",
      text: "Ready to accept",
      instance: mount.instance,
    });
    expect(router.history.length).toBe(1);
  });

  it("writes typed text and a picked level, and survives a reload", async () => {
    const user = userEvent.setup({ pointerEventsCheck: 0 });
    const router = await renderAt(mount, `${mount.logs}range=7d`);

    fireEvent.change(await searchBox(), { target: { value: "checkpoint" } });
    fireEvent.keyDown(await searchBox(), { key: "Enter" });
    await waitFor(() =>
      expect(router.state.location.search).toMatchObject({
        text: "checkpoint",
      }),
    );
    await user.click(await searchBox());
    await user.keyboard(" level:");
    await user.click(screen.getByRole("option", { name: "warning" }));
    await waitFor(() =>
      expect(router.state.location.search).toMatchObject({
        range: "7d",
        text: "checkpoint",
        level: "warning",
      }),
    );

    // Reload: a fresh router at the written URL restores both.
    const href = router.state.location.href;
    cleanup();
    historyCalls.length = 0;
    await renderAt(mount, href);
    expect(await searchBox()).toHaveValue("checkpoint");
    expect(chip("level", "warning")).toBeVisible();
    expect(historyCalls[0]).toMatchObject({
      text: "checkpoint",
      level: "warning",
    });
  });

  it("clearing a filter removes only its key", async () => {
    const user = userEvent.setup({ pointerEventsCheck: 0 });
    const router = await renderAt(
      mount,
      `${mount.logs}range=custom&rangeStart=2026-10-03T07:00:00.000Z&rangeEnd=2026-10-03T08:00:00.000Z&text=x&instance=${mount.instance}`,
    );

    fireEvent.change(await searchBox(), { target: { value: "" } });
    fireEvent.keyDown(await searchBox(), { key: "Enter" });
    await user.click(
      screen.getByRole("button", { name: "Remove instance filter" }),
    );
    await waitFor(() => {
      const search = router.state.location.search as Record<string, unknown>;
      expect(search.text).toBeUndefined();
      expect(search.instance).toBeUndefined();
    });
    expect(router.state.location.searchStr).not.toMatch(/text|instance/);
    expect(router.state.location.search).toMatchObject({
      range: "custom",
      rangeStart: "2026-10-03T07:00:00.000Z",
      rangeEnd: "2026-10-03T08:00:00.000Z",
    });
  });

  it("round-trips numeric-looking text as a string", async () => {
    const router = await renderAt(mount, `${mount.logs}text=404`);
    expect(await searchBox()).toHaveValue("404");
    expect(queries[0]).toMatchObject({ text: "404" });

    fireEvent.change(await searchBox(), { target: { value: "500" } });
    fireEvent.keyDown(await searchBox(), { key: "Enter" });
    await waitFor(() =>
      expect(router.state.location.search).toMatchObject({ text: "500" }),
    );
    const href = router.state.location.href;
    cleanup();
    queries.length = 0;
    await renderAt(mount, href);
    expect(await searchBox()).toHaveValue("500");
    expect(queries[0]).toMatchObject({ text: "500" });
  });

  it("adopts a URL change it did not write (back/forward)", async () => {
    const router = await renderAt(mount, `${mount.logs}text=first`);
    expect(await searchBox()).toHaveValue("first");

    await act(async () => {
      await router.navigate({
        to: ".",
        search: (prev: Record<string, unknown>) => ({
          ...prev,
          text: "second",
          instance: mount.instance,
        }),
      });
    });
    await waitFor(() =>
      expect(screen.getByRole("textbox")).toHaveValue("second"),
    );
    expect(instanceChip()).toBeVisible();
    expect(queries.at(-1)).toMatchObject({
      text: "second",
      instance: mount.instance,
    });

    queries.length = 0;
    await act(async () => {
      router.history.back();
    });
    await waitFor(() =>
      expect(screen.getByRole("textbox")).toHaveValue("first"),
    );
    expect(instanceChip()).toBeNull();
    // Adopted straight away — never re-querying the value being left.
    expect(queries.at(-1)).toMatchObject({ text: "first", instance: "" });
    expect(queries.some((q) => q.text === "second" && q.instance === "")).toBe(
      false,
    );
    expect(router.state.location.search).toMatchObject({ text: "first" });
  });

  it("Back before submission drops the typed text rather than re-writing it", async () => {
    const router = await renderAt(mount, `${mount.logs}text=first`);
    expect(await searchBox()).toHaveValue("first");
    await act(async () => {
      await router.navigate({
        to: ".",
        search: (prev: Record<string, unknown>) => ({
          ...prev,
          text: "second",
        }),
      });
    });
    await waitFor(() =>
      expect(screen.getByRole("textbox")).toHaveValue("second"),
    );

    fireEvent.change(screen.getByRole("textbox"), {
      target: { value: "typed" },
    });
    await act(async () => {
      router.history.back();
    });
    await waitFor(() =>
      expect(screen.getByRole("textbox")).toHaveValue("first"),
    );
    await act(() => new Promise((resolve) => setTimeout(resolve, 400)));
    expect(screen.getByRole("textbox")).toHaveValue("first");
    expect(router.state.location.search).toMatchObject({ text: "first" });
    expect(queries.some((q) => q.text === "typed")).toBe(false);
  });

  // w3/163: Render-shaped log links carry `l` (LEVEL, INSTANCE), `q` (search
  // text) and `r` (custom window, preset, or live); bex's own keys win and
  // Render's keys leave the URL on the first write.
  it("reads Render's l, q and custom r on entry and clears them on the first write (w3/163)", async () => {
    const l = encodeURIComponent(
      JSON.stringify([
        ["LEVEL", "warning"],
        ["INSTANCE", mount.instance],
        ["METHOD", "GET"],
      ]),
    );
    const href = `${mount.logs}l=${l}&q=checkpoint&r=2026-11-27@09:00:00~2026-11-27@10:01:00`;
    const router = await renderAt(mount, href);

    expect(await searchBox()).toHaveValue("checkpoint");
    expect(instanceChip()).toBeVisible();
    expect(chip("level", "warning")).toBeVisible();
    expect(historyCalls[0]).toEqual({
      resource: mount.resource,
      text: "checkpoint",
      instance: mount.instance,
      level: "warning",
      startTime: "2026-11-27T09:00:00.000Z",
      endTime: "2026-11-27T10:01:00.000Z",
    });
    // No navigation rewrite on mount.
    expect(router.history.length).toBe(1);

    // First write replaces Render's keys with bex's canonical ones.
    fireEvent.change(await searchBox(), { target: { value: "vacuum" } });
    fireEvent.keyDown(await searchBox(), { key: "Enter" });
    await waitFor(() =>
      expect(router.state.location.search).toMatchObject({
        text: "vacuum",
      }),
    );
    const params = new URLSearchParams(router.state.location.searchStr);
    expect(params.has("l")).toBe(false);
    expect(params.has("q")).toBe(false);
    expect(params.has("r")).toBe(false);
    expect(router.state.location.search).toMatchObject({
      range: "custom",
      rangeStart: "2026-11-27T09:00:00.000Z",
      rangeEnd: "2026-11-27T10:01:00.000Z",
      text: "vacuum",
      instance: mount.instance,
      level: "warning",
    });
  });

  it("lets bex's own keys win over Render's l, q and r (w3/163)", async () => {
    const l = encodeURIComponent(
      JSON.stringify([
        ["LEVEL", "warning"],
        ["INSTANCE", "other-instance"],
      ]),
    );
    const href = `${mount.logs}range=7d&r=2026-11-27@09:00:00~2026-11-27@10:01:00&text=mine&q=theirs&instance=${mount.instance}&level=info&l=${l}`;
    await renderAt(mount, href);

    expect(await searchBox()).toHaveValue("mine");
    expect(instanceChip()).toBeVisible();
    expect(chip("level", "info")).toBeVisible();
    expect(historyCalls[0]).toMatchObject({
      resource: mount.resource,
      text: "mine",
      instance: mount.instance,
      level: "info",
    });
  });
});
