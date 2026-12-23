import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { act, renderHook } from "@testing-library/react";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { BatchHttpLink } from "@apollo/client/link/batch-http";
import { ApolloProvider } from "@apollo/client/react";
import type { DocumentNode } from "graphql";
import { apolloCacheConfig } from "@/common/apollo/cache";
import { apolloDefaultOptions } from "@/common/apollo/default-options";
import { RESOURCE_POLL_INTERVAL_MS } from "@/common/lib/polling";
import { useAgentSession } from "@/features/agent-sessions/hooks/use-agent-session";
import { useBlueprint } from "@/features/blueprints/hooks/use-blueprint";
import { useDatabase } from "@/features/databases/hooks/use-database";
import { useEnvGroup } from "@/features/env-groups/hooks/use-env-groups";
import { useKeyValue } from "@/features/keyvalue/hooks/use-key-value";
import { useServer } from "@/features/services/hooks/use-server";
import { useWebhook } from "@/features/webhooks/hooks/use-webhook";
import {
  AgentSessionDocument,
  BlueprintDocument,
  DatabaseDocument,
  EnvGroupDocument,
  KeyValueDocument,
  ServerDocument,
  WebhookEndpointDocument,
} from "@/graphql/definitions";
import { respond } from "@/test/fake-bex-api";

/**
 * The seven detail hooks over the browser client's HTTP link, cache and
 * defaults, a fake `fetch` and the hooks' own poll timers (w39/m1): what one
 * failed poll leaves on the page.
 */

type Outcome = "ok" | "502" | "network" | "401" | "null" | string;

let outcome: Outcome;
let name: string;

const HOOKS: {
  kind: string;
  root: string;
  typename: string;
  doc: DocumentNode;
  more?: Record<string, unknown>;
  use: (id: string) => {
    resource: { id: string; name?: string | null } | null;
    error: unknown;
    stale: boolean;
    refetch: () => unknown;
  };
}[] = [
  {
    kind: "service",
    root: "server",
    typename: "Service",
    doc: ServerDocument,
    use: (id) => {
      const { service, ...rest } = useServer(id);
      return { resource: service, ...rest };
    },
  },
  {
    kind: "Postgres",
    root: "database",
    typename: "Database",
    doc: DatabaseDocument,
    use: (id) => {
      const { database, ...rest } = useDatabase(id);
      return { resource: database, ...rest };
    },
  },
  {
    kind: "Key Value",
    root: "keyValue",
    typename: "KeyValue",
    doc: KeyValueDocument,
    use: (id) => {
      const { keyValue, ...rest } = useKeyValue(id);
      return { resource: keyValue, ...rest };
    },
  },
  {
    kind: "Blueprint",
    root: "blueprint",
    typename: "Blueprint",
    doc: BlueprintDocument,
    use: (id) => {
      const { blueprint, ...rest } = useBlueprint(id);
      return { resource: blueprint, ...rest };
    },
  },
  {
    kind: "webhook",
    root: "webhookEndpoint",
    typename: "WebhookEndpoint",
    doc: WebhookEndpointDocument,
    use: (id) => {
      const { endpoint, ...rest } = useWebhook(id);
      return { resource: endpoint, ...rest };
    },
  },
  {
    kind: "environment group",
    root: "envGroup",
    typename: "EnvGroup",
    doc: EnvGroupDocument,
    use: (id) => {
      const { group, ...rest } = useEnvGroup(id);
      return { resource: group, ...rest };
    },
  },
  {
    kind: "agent session",
    root: "agentSession",
    typename: "AgentSession",
    doc: AgentSessionDocument,
    more: { "agentSession.agentConfig": { __typename: "AgentSessionConfig" } },
    use: (id) => {
      const { session, ...rest } = useAgentSession(id);
      return { resource: session, ...rest };
    },
  },
];

function client(hook: (typeof HOOKS)[number]) {
  const fetch = vi.fn(async (_url: unknown, init?: RequestInit) => {
    if (outcome === "network") throw new TypeError("Failed to fetch");
    if (outcome === "502") return new Response("Bad Gateway", { status: 502 });
    if (outcome === "401") return new Response("{}", { status: 401 });
    const asked = JSON.parse(init?.body as string) as {
      variables: { id: string };
    }[];
    return Response.json(
      asked.map(({ variables }) =>
        outcome === "ok"
          ? {
              data: respond(hook.doc, {
                [hook.root]: {
                  __typename: hook.typename,
                  id: variables.id,
                  name,
                },
                ...hook.more,
              }),
            }
          : {
              data: { [hook.root]: null },
              errors: [
                {
                  message: "refused",
                  path: [hook.root],
                  ...(outcome === "null"
                    ? {}
                    : { extensions: { errorCode: outcome } }),
                },
              ],
            },
      ),
    );
  });
  return new ApolloClient({
    link: ApolloLink.from([
      new BatchHttpLink({ uri: "http://bex.test/graphql", fetch }),
    ]),
    cache: new InMemoryCache(apolloCacheConfig),
    defaultOptions: apolloDefaultOptions,
  });
}

const tick = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));
const nextPoll = () => tick(RESOURCE_POLL_INTERVAL_MS * 3);

async function loaded(hook: (typeof HOOKS)[number], secondary = false) {
  const apollo = client(hook);
  const wrapper = ({ children }: { children: ReactNode }) => (
    <ApolloProvider client={apollo}>{children}</ApolloProvider>
  );
  const view = renderHook(({ id }) => hook.use(id), {
    wrapper,
    initialProps: { id: "a" },
  });
  await tick(100);
  expect(view.result.current.resource?.id).toBe("a");
  expect(view.result.current.stale).toBe(false);
  return { ...view, apollo, wrapper, secondary };
}

beforeEach(() => {
  vi.useFakeTimers();
  outcome = "ok";
  name = "first";
});
afterEach(() => {
  vi.useRealTimers();
});

describe.each(HOOKS)("a failed poll of a loaded $kind", (hook) => {
  it.each(["502", "network", "null", "INTERNAL", "rate_limited"])(
    "keeps it through %s, says so, and clears on the next good poll",
    async (failure) => {
      const { result } = await loaded(hook);
      outcome = failure;
      await nextPoll();
      expect(result.current.resource?.id).toBe("a");
      expect(result.current.error).toBeDefined();
      expect(result.current.stale).toBe(true);

      outcome = "ok";
      name = "second";
      await nextPoll();
      expect(result.current.stale).toBe(false);
      expect(result.current.error).toBeUndefined();
      expect(result.current.resource?.id).toBe("a");
    },
  );

  it.each(["NOT_FOUND", "FORBIDDEN", "401", "WORKSPACE_2FA_REQUIRED"])(
    "drops it on %s, and a later outage does not bring it back",
    async (refusal) => {
      const { result, apollo } = await loaded(hook);
      outcome = refusal;
      await nextPoll();
      expect(result.current.resource).toBeNull();
      expect(result.current.error).toBeDefined();
      expect(result.current.stale).toBe(false);
      // Nor does the cache hold it for another reader or a later mount.
      expect(
        apollo.readQuery({ query: hook.doc, variables: { id: "a" } }),
      ).toBeNull();

      outcome = "502";
      await nextPoll();
      expect(result.current.resource).toBeNull();

      outcome = "ok";
      await nextPoll();
      expect(result.current.resource?.id).toBe("a");
    },
  );

  it("never shows it under another id", async () => {
    const { result, rerender } = await loaded(hook);
    outcome = "502";
    await nextPoll();
    rerender({ id: "b" });
    expect(result.current.resource).toBeNull();
    await tick(100);
    expect(result.current.resource).toBeNull();
    expect(result.current.error).toBeDefined();
  });

  it("keeps a reader mounted during the outage on the cached answer", async () => {
    const { wrapper } = await loaded(hook);
    outcome = "null";
    await nextPoll();
    const late = renderHook(() => hook.use("a"), { wrapper });
    expect(late.result.current.resource?.id).toBe("a");
  });

  it("resolves a failed refetch instead of rejecting", async () => {
    const { result } = await loaded(hook);
    outcome = "502";
    await act(async () => {
      const refetched = Promise.resolve(result.current.refetch());
      await vi.advanceTimersByTimeAsync(100);
      await expect(refetched).resolves.not.toThrow();
    });
    expect(result.current.resource?.id).toBe("a");
  });
});
