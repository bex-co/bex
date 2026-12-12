import { describe, expect, it } from "vitest";
import type { ReactNode } from "react";
import { renderHook } from "@testing-library/react";
import {
  ApolloClient,
  ApolloLink,
  InMemoryCache,
  Observable,
} from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { useSandboxDetails } from "@/features/sandbox-group-pages/hooks/use-group-pages";
import { Route } from "../sandbox-groups_.$sandboxGroupId.index";

// w1/m757 t009, production: a direct load of an ended sandbox's Logs tab drew
// the drawer's frame (a running sandbox's Live tail toolbar) until the
// sandbox's read landed, then the tab opened on the sandbox's run, whose wider
// range and Edit custom range took the toolbar a row taller at 390 px and
// moved the log panel 44 px down. The route's loader now reads the sandbox
// into the cache the SSR pass dehydrates and the drawer reads from, with the
// group's own owner, as the drawer reads it (w1/227).

const SANDBOX = "sbx-d0000000000000000006";
const GROUP = "sbg-d0000000000000000001";
const OWNER = "tea-d0000000000000000001";
const OTHER = "tea-d0000000000000000002";

const ENDED = {
  __typename: "Sandbox",
  id: SANDBOX,
  name: "old-run",
  status: "terminated",
  createdAt: "2026-12-04T03:16:03Z",
  startedAt: "2026-12-04T03:16:03Z",
  endedAt: "2026-12-04T03:29:34Z",
  errorReason: null,
  timeoutSeconds: 3600,
  timeoutAt: null,
  idleTimeoutSeconds: 900,
  dataCenter: {
    __typename: "DataCenter",
    id: "fsn1",
    name: "Falkenstein, Germany",
  },
  image: null,
  plan: "starter",
  planSpec: {
    __typename: "SandboxPlanSpec",
    name: "starter",
    cpus: 0.5,
    memoryGb: 0.5,
  },
  networkPolicy: {
    __typename: "SandboxNetworkPolicy",
    type: "allow-all",
    rules: null,
  },
  sourceSnapshotId: null,
  sourceBuildId: null,
  sourceBuild: null,
  source: null,
  trigger: "API",
  sandboxGroupId: GROUP,
  cost: null,
};

type Loader = (args: unknown) => Promise<void> | void;
const loader = Route.options.loader as unknown as Loader;

/** A client whose SandboxGroup read answers the group in `owner`'s
 *  workspace (not found for null), and whose SandboxDetails reads answer
 *  `ENDED` while `answering` and never answer otherwise (a read held in
 *  flight). */
function setup(owner: string | null = OWNER) {
  const asked: Record<string, unknown>[] = [];
  const control = { answering: true };
  const client = new ApolloClient({
    cache: new InMemoryCache(),
    link: new ApolloLink(
      (operation) =>
        new Observable<ApolloLink.Result>((observer) => {
          asked.push({ op: operation.operationName, ...operation.variables });
          if (operation.operationName === "SandboxGroup") {
            observer.next(
              owner
                ? { data: { sandboxGroup: group(owner) } }
                : {
                    data: { sandboxGroup: null },
                    errors: [
                      {
                        message: "sandbox group not found",
                        extensions: { code: "SANDBOX_GROUP_NOT_FOUND" },
                      },
                    ],
                  },
            );
            observer.complete();
            return;
          }
          if (!control.answering) return;
          observer.next({ data: { sandbox: ENDED } });
          observer.complete();
        }),
    ),
  });
  return { client, asked, control };
}

function group(ownerId: string) {
  return {
    __typename: "SandboxGroup",
    id: GROUP,
    name: "agents",
    region: "frankfurt",
    dataCenter: {
      __typename: "DataCenter",
      id: "fsn1",
      name: "Falkenstein, Germany",
    },
    isDefault: false,
    environmentId: null,
    concurrencyLimit: 20,
    ownerId,
    createdAt: "2026-12-01T10:00:00Z",
    updatedAt: "2026-12-01T10:00:00Z",
  };
}

const load = (
  client: ApolloClient,
  {
    search = { sandbox: SANDBOX, tab: "logs" } as Record<string, unknown>,
    cause = "enter",
    workspaceId = OWNER as string | null,
  } = {},
) =>
  loader({
    context: { client, workspaceId },
    params: { sandboxGroupId: GROUP },
    location: { search },
    cause,
  });

describe("the sandbox group page's loader warms an open drawer's sandbox", () => {
  it("reads the sandbox the drawer reads, so the drawer paints it at once", async () => {
    const { client, asked, control } = setup();
    await load(client);
    expect(asked).toEqual([
      { op: "SandboxGroup", id: GROUP },
      { op: "SandboxDetails", id: SANDBOX, ownerId: OWNER },
    ]);

    // The drawer's own read is held, as on a cold load whose request has not
    // answered: it still has the ended sandbox, so the Logs tab opens on its
    // run with no frame first.
    control.answering = false;
    const wrapper = ({ children }: { children: ReactNode }) => (
      <ApolloProvider client={client}>{children}</ApolloProvider>
    );
    const { result } = renderHook(() => useSandboxDetails(SANDBOX, OWNER), {
      wrapper,
    });
    expect(result.current.loading).toBe(false);
    expect(result.current.sandbox?.status).toBe("terminated");
    expect(result.current.sandbox?.endedAt).toBe(ENDED.endedAt);
  });

  // w1/227: the layout selects the group's workspace, and the drawer then
  // reads with it.
  it("warms a group of another of the user's workspaces with its owner", async () => {
    const { client, asked } = setup(OTHER);
    await load(client, { workspaceId: OWNER });
    expect(asked).toEqual([
      { op: "SandboxGroup", id: GROUP },
      { op: "SandboxDetails", id: SANDBOX, ownerId: OTHER },
    ]);
  });

  it("leaves in-page changes (a row, a tab, a range) to the drawer's read", async () => {
    const { client, asked } = setup();
    await load(client, { cause: "stay" });
    expect(asked).toEqual([]);
  });

  it("reads nothing without an open drawer", async () => {
    const { client, asked } = setup();
    await load(client, { search: {} });
    await load(client, { search: { sandbox: "sbx-short", tab: "logs" } });
    await load(client, { search: { sandbox: [SANDBOX], tab: "logs" } });
    expect(asked).toEqual([]);
  });

  // A group the caller cannot read draws the layout's state, not a drawer.
  it("reads no sandbox for a group that is not found", async () => {
    const { client, asked } = setup(null);
    await load(client);
    expect(asked).toEqual([{ op: "SandboxGroup", id: GROUP }]);
  });

  it("does not fail the page when the read fails", async () => {
    const client = new ApolloClient({
      cache: new InMemoryCache(),
      link: new ApolloLink(
        () =>
          new Observable<ApolloLink.Result>((observer) => {
            observer.error(new Error("bex-api is unreachable"));
          }),
      ),
    });
    await expect(Promise.resolve(load(client))).resolves.toBeUndefined();
  });
});
