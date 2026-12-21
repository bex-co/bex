import { afterEach, describe, expect, it, vi } from "vitest";
import {
  conversationChunk,
  mentionEditorChunk,
  preloadAgentPage,
} from "@/features/agent-sessions/lib/client-chunks";
import { Route as agents } from "../agents";
import { Route as detail } from "../agents_.$agentSessionId";
import { memoryStorage } from "@/test/mocks/storage";

type Loader = (input: unknown) => Promise<unknown> | undefined;
const listLoader = agents.options.loader as Loader;
const detailLoader = detail.options.loader as Loader;
const input = {
  context: {
    workspaceId: null,
    client: { query: async () => ({ data: { agentSession: null } }) },
  },
  params: { agentSessionId: "ags-1" },
  cause: "preload",
  deps: {},
};

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe("agent route intent preloads", () => {
  it("warms just the matched client chunk without awaiting it", async () => {
    const editor = vi
      .spyOn(mentionEditorChunk, "preload")
      .mockReturnValue(new Promise(() => {}));
    const conversation = vi
      .spyOn(conversationChunk, "preload")
      .mockReturnValue(new Promise(() => {}));
    await listLoader({ ...input, deps: { archived: "archived" } });
    expect(editor).not.toHaveBeenCalled();
    await listLoader(input);
    expect(editor).toHaveBeenCalledOnce();
    expect(conversation).not.toHaveBeenCalled();
    await detailLoader(input);
    expect(conversation).toHaveBeenCalledOnce();
    expect(editor).toHaveBeenCalledOnce();
  });

  it("starts the matching client import during hydration, including filtered routes", () => {
    const editor = vi
      .spyOn(mentionEditorChunk, "preload")
      .mockReturnValue(undefined);
    const conversation = vi
      .spyOn(conversationChunk, "preload")
      .mockReturnValue(undefined);
    preloadAgentPage([{ routeId: "/agents", search: { phase: "running" } }]);
    preloadAgentPage([{ routeId: "/", search: {} }]);
    expect(editor).not.toHaveBeenCalled();
    expect(conversation).not.toHaveBeenCalled();
    preloadAgentPage([{ routeId: "/agents", search: {} }]);
    preloadAgentPage([{ routeId: "/agents_/$agentSessionId", search: {} }]);
    expect(editor).toHaveBeenCalledOnce();
    expect(conversation).toHaveBeenCalledOnce();
  });

  it("loads neither chunk during server rendering", async () => {
    vi.stubGlobal("window", undefined);
    const editor = vi.spyOn(mentionEditorChunk, "preload");
    const conversation = vi.spyOn(conversationChunk, "preload");
    await listLoader(input);
    await detailLoader(input);
    expect(editor).not.toHaveBeenCalled();
    expect(conversation).not.toHaveBeenCalled();
  });
});

// w36/m1149: the rail (whose page the composer shares) sits beside every
// `/agents` page, so each warms the rail's own page; a history page warms its
// filtered page too.
it("warms the rail's page on every page, and a history page's own filtered page", async () => {
  vi.spyOn(mentionEditorChunk, "preload").mockReturnValue(undefined);
  const query = vi.fn(async (_options: { variables: unknown }) => ({
    data: { agentSessions: [] },
  }));
  const context = { workspaceId: "tea-1", client: { query } };
  const rail = (mine: true | null) =>
    expect.objectContaining({ ownerId: "tea-1", limit: 20, mine });
  await listLoader({ ...input, context });
  expect(query.mock.calls.map(([call]) => call.variables)).toEqual([
    rail(true),
  ]);
  query.mockClear();
  await listLoader({ ...input, context, deps: { archived: "archived" } });
  await listLoader({ ...input, context, deps: { prState: "open" } });
  expect(query.mock.calls.map(([call]) => call.variables)).toEqual([
    rail(true),
    expect.objectContaining({ limit: 50, archived: "true", prStates: null }),
    rail(true),
    expect.objectContaining({ limit: 50, archived: null, prStates: ["open"] }),
  ]);
  // Everyone, remembered for the workspace, is the rail's page there.
  query.mockClear();
  vi.stubGlobal("localStorage", memoryStorage());
  localStorage.setItem("bex.agentSessions.sidebarOwner.tea-1", "all");
  await listLoader({ ...input, context });
  expect(query.mock.calls.map(([call]) => call.variables)).toEqual([
    rail(null),
  ]);
});
