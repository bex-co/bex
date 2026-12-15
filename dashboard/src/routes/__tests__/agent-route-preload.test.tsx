import { afterEach, describe, expect, it, vi } from "vitest";
import {
  conversationChunk,
  mentionEditorChunk,
  preloadAgentPage,
} from "@/features/agent-sessions/lib/client-chunks";
import { Route as agents } from "../agents";
import { Route as detail } from "../agents_.$agentSessionId";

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

it("leaves composer rows to the rail and still prefetches exact filtered pages", async () => {
  vi.spyOn(mentionEditorChunk, "preload").mockReturnValue(undefined);
  const query = vi.fn(async (_options: { variables: unknown }) => ({
    data: { agentSessions: [] },
  }));
  const context = { workspaceId: "tea-1", client: { query } };
  await listLoader({ ...input, context });
  expect(query).not.toHaveBeenCalled();
  await listLoader({ ...input, context, deps: { archived: "archived" } });
  await listLoader({ ...input, context, deps: { prState: "open" } });
  expect(query.mock.calls.map(([call]) => call.variables)).toEqual([
    expect.objectContaining({ limit: 50, archived: "true", prStates: null }),
    expect.objectContaining({ limit: 50, archived: null, prStates: ["open"] }),
  ]);
});
