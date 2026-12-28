import type { ReactNode } from "react";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import {
  act,
  cleanup,
  render,
  renderHook,
  screen,
  waitFor,
} from "@testing-library/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { GraphQLError, type DocumentNode } from "graphql";
import { Observable } from "rxjs";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  DatabaseActionsDocument,
  EnvGroupActionsDocument,
  KeyValueActionsDocument,
  ServerActionsDocument,
} from "@/graphql/definitions";
import { apolloCacheConfig } from "@/common/apollo/cache";
import type { ProjectionField } from "@/features/capabilities/api/query-projection";
import {
  useAdminOnlyProjection,
  useDatastoreActions,
  useServerActions,
  useDeployActions,
} from "@/features/capabilities/hooks/use-resource-actions";
import { useBoundActionConfirm } from "@/features/capabilities/hooks/use-bound-action-confirm";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import {
  bumpAccessGeneration,
  getAccessGeneration,
  resetAccessGenerationForTests,
} from "@/features/capabilities/lib/access-generation";
import { mockCapabilities } from "@/test/mocks/capabilities";
import type { Capabilities } from "@/features/capabilities/hooks/use-capabilities";
import { RESOURCE_POLL_INTERVAL_MS } from "@/common/lib/polling";
import { CAPABILITY_FRESHNESS_MS } from "@/features/capabilities/lib/capability-policy";
import { decisionForSelectedRollback } from "@/features/capabilities/lib/resource-actions";
import { DeploysListPage } from "@/features/deploys/components/deploys-list-page";
import type { DeployRow } from "@/features/deploys/hooks/use-deploys";

let workspaceId: string | null = "tea-first";
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: workspaceId }),
}));
vi.mock("sonner", () => ({ toast: { error: vi.fn(), success: vi.fn() } }));
let deployRows: DeployRow[] = [];
vi.mock("@/features/deploys/hooks/use-deploys", () => ({
  useDeploys: () => ({
    deploys: deployRows,
    loading: false,
    loadingMore: false,
    hasMore: false,
    loadMore: vi.fn(),
  }),
}));
vi.mock("@/features/services/hooks/use-server", () => ({
  useServer: () => ({ service: { repo: null } }),
}));
// The shared capability check's receipt, which every successful check renews.
let capabilityReceipt: number | null = 1;
vi.mock("@/features/capabilities/hooks/use-capability-receipt", () => ({
  useCapabilityReceipt: () => capabilityReceipt,
}));

type Pending = {
  answer: (response: ApolloLink.Result) => void;
  fail: (error: Error) => void;
  field: ProjectionField;
  signal: AbortSignal;
};

let client: ApolloClient;
let mode: "allowed" | "hold" | "network-error" | "partial-error";
let pending: Pending[];
let capabilityOverrides: Partial<Capabilities>;
let requests: { name: string; variables: Record<string, unknown> }[];

function response(field: Pending["field"]): ApolloLink.Result {
  return {
    data: {
      [field]: (field === "deployActions"
        ? ["deploy", "cancel_deploy", "rollback"]
        : ["suspend", "resume", "restart"]
      ).map((action) => ({
        __typename: "ActionDecision",
        action,
        outcome: "allowed",
        reason: null,
        precondition: null,
      })),
    },
  };
}

function Wrapper({ children }: { children: ReactNode }) {
  return <ApolloProvider client={client}>{children}</ApolloProvider>;
}

beforeEach(() => {
  workspaceId = "tea-first";
  resetAccessGenerationForTests();
  capabilityOverrides = {};
  capabilityReceipt = 1;
  requests = [];
  vi.mocked(useCapabilities).mockImplementation(() =>
    mockCapabilities({
      generation: getAccessGeneration(),
      ...capabilityOverrides,
    }),
  );
  mode = "allowed";
  pending = [];
  client = new ApolloClient({
    cache: new InMemoryCache(apolloCacheConfig),
    link: new ApolloLink(
      (operation) =>
        new Observable<ApolloLink.Result>((observer) => {
          requests.push({
            name: operation.operationName ?? "",
            variables: operation.variables,
          });
          const field =
            (
              {
                ServerActions: "serverActions",
                DatabaseActions: "databaseActions",
                KeyValueActions: "keyValueActions",
                EnvGroupActions: "envGroupActions",
              } as const
            )[operation.operationName ?? ""] ?? "deployActions";
          const request: Pending = {
            field,
            signal: operation.getContext().fetchOptions.signal,
            answer: (result) => {
              observer.next(result);
              observer.complete();
            },
            fail: (error) => observer.error(error),
          };
          if (mode === "hold") {
            pending.push(request);
          } else {
            const currentMode = mode;
            queueMicrotask(() => {
              if (currentMode === "network-error") {
                request.fail(new Error("permission transport unavailable"));
              } else {
                request.answer({
                  ...response(field),
                  ...(currentMode === "partial-error"
                    ? {
                        errors: [
                          new GraphQLError("permission evaluation failed"),
                        ],
                      }
                    : {}),
                });
              }
            });
          }
        }),
    ),
  });
});

afterEach(() => {
  cleanup();
  client.stop();
});

describe("resource action projection freshness", () => {
  it("shares one service permission request across a full deploy-history page", async () => {
    deployRows = Array.from({ length: 20 }, (_, index) => ({
      id: `dep-${index}`,
      status: "deactivated",
      trigger: "api",
      image: "",
      imageSha: "",
      rollbackOf: "",
      buildAvailable: null,
      runtimeChanged: null,
      settingsAvailable: null,
      commitId: "",
      commitMessage: "",
      commitCreatedAt: null,
      createdAt: null,
      updatedAt: null,
      startedAt: null,
      finishedAt: null,
      preDeployStatus: "",
      failureReason: "",
      cancelReason: "",
      stallReason: "",
      failureReasonTemplate: null,
      stallReasonTemplate: null,
      cancelReasonTemplate: null,
      triggerUser: null,
      canceledBy: null,
      canceledWithApiKey: false,
      triggerType: "",
      triggerUserAgent: null,
    }));
    const root = createRootRoute();
    const route = createRoute({
      getParentRoute: () => root,
      path: "/services/$serviceId/deploys",
      component: () => <DeploysListPage serviceId="srv-first" />,
    });
    const router = createRouter({
      routeTree: root.addChildren([route]),
      history: createMemoryHistory({
        initialEntries: ["/services/srv-first/deploys"],
      }),
      context: { client: {} as never, session: null },
    });
    render(
      <Wrapper>
        <RouterProvider router={router} />
      </Wrapper>,
    );
    await waitFor(() => {
      // An allowed Rollback is a link to its Confirm Rollback page (w1/m646).
      const links = screen.getAllByRole("link", {
        name: /^Rollback to dep-/,
      });
      expect(links).toHaveLength(20);
    });
    expect(requests).toEqual([
      {
        name: "DeployActions",
        variables: { serviceId: "srv-first", ownerId: "tea-first" },
      },
    ]);
  });
  // The Settings frame (w1/302) and a Postgres's Info (w6/448) draw their
  // no-permission cards from it, and an editor keeps its fields off for a
  // refused member (w3-routine/285).
  it.each([
    ["a service", "serverActions", ServerActionsDocument, useServerActions],
    [
      "a Postgres",
      "databaseActions",
      DatabaseActionsDocument,
      (id: string) => useAdminOnlyProjection("database", id),
    ],
    [
      "a Key Value",
      "keyValueActions",
      KeyValueActionsDocument,
      (id: string) => useAdminOnlyProjection("keyValue", id),
    ],
    [
      "an environment group",
      "envGroupActions",
      EnvGroupActionsDocument,
      (id: string) => useAdminOnlyProjection("envGroup", id),
    ],
  ] as const)(
    "asks the server each time and leaves %s's answer in the cache",
    async (_, field, query, useActions) => {
      const read = () =>
        client.cache.readQuery({
          query: query as DocumentNode,
          variables: { id: "res-first", ownerId: "tea-first" },
        });
      for (const asked of [1, 2]) {
        const hook = renderHook(() => useActions("res-first"), {
          wrapper: Wrapper,
        });
        await waitFor(() => expect(hook.result.current.status).toBe("ready"));
        expect(requests).toHaveLength(asked);
        expect(read()).toEqual(response(field).data);
        hook.unmount();
      }
    },
  );
  it("holds its answer while a shared capability receipt asks again, and takes the new one", async () => {
    const { result, rerender } = renderHook(
      () => useServerActions("srv-first"),
      { wrapper: Wrapper },
    );
    await waitFor(() => expect(result.current.status).toBe("ready"));
    const snapshot =
      result.current.status === "ready" ? result.current.snapshot : null;
    rerender();
    expect(result.current.status === "ready" && result.current.snapshot).toBe(
      snapshot,
    );
    expect(requests).toEqual([
      {
        name: "ServerActions",
        variables: { id: "srv-first", ownerId: "tea-first" },
      },
    ]);
    mode = "hold";
    capabilityReceipt = 2;
    await act(async () => rerender());
    // One more request, and the answer it renews still stands
    // (w3-routine/285).
    expect(pending).toHaveLength(1);
    expect(requests).toHaveLength(2);
    expect(result.current.status === "ready" && result.current.snapshot).toBe(
      snapshot,
    );
    const denied = response("serverActions");
    denied.data!.serverActions = denied.data!.serverActions.map(
      (row: { outcome: string }) => ({ ...row, outcome: "denied" }),
    );
    await act(async () => pending[0].answer(denied));
    expect(
      result.current.status === "ready" &&
        result.current.snapshot.decisions.suspend?.outcome,
    ).toBe("denied");
  });

  it("withdraws a held answer once a re-check that runs on outlives it", async () => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "Date"] });
    try {
      const { result, rerender } = renderHook(
        () => useServerActions("srv-first"),
        { wrapper: Wrapper },
      );
      await act(async () => undefined);
      expect(result.current.status).toBe("ready");
      await act(async () => vi.advanceTimersByTime(RESOURCE_POLL_INTERVAL_MS));
      mode = "hold";
      capabilityReceipt = 2;
      await act(async () => rerender());
      const left = CAPABILITY_FRESHNESS_MS - RESOURCE_POLL_INTERVAL_MS;
      await act(async () => vi.advanceTimersByTime(left - 1));
      expect(result.current.status).toBe("ready");
      // Nothing else renders by then: the expiry is the projection's own.
      await act(async () => vi.advanceTimersByTime(1));
      expect(result.current.status).toBe("checking");
      await act(async () => pending[0].answer(response("serverActions")));
      expect(result.current.status).toBe("ready");
    } finally {
      vi.useRealTimers();
    }
  });

  it("drops a held answer when its re-check fails", async () => {
    const { result, rerender } = renderHook(
      () => useServerActions("srv-first"),
      { wrapper: Wrapper },
    );
    await waitFor(() => expect(result.current.status).toBe("ready"));
    mode = "hold";
    capabilityReceipt = 2;
    await act(async () => rerender());
    expect(result.current.status).toBe("ready");
    await act(async () => pending[0].fail(new Error("no permission service")));
    expect(result.current.status).toBe("unavailable");

    // Nor does the next re-check bring it back.
    capabilityReceipt = 3;
    await act(async () => rerender());
    expect(result.current.status).toBe("checking");
  });

  // The same receipt that renews an answer may come with a change of what the
  // answer was about.
  it.each(["resource", "state", "workspace", "generation"] as const)(
    "holds nothing across a change of %s",
    async (change) => {
      const { result, rerender } = renderHook(
        ({ id, suspended }) => useServerActions(id, suspended),
        {
          wrapper: Wrapper,
          initialProps: { id: "srv-first", suspended: false },
        },
      );
      await waitFor(() => expect(result.current.status).toBe("ready"));
      mode = "hold";
      capabilityReceipt = 2;
      await act(async () => {
        if (change === "workspace") workspaceId = "tea-second";
        if (change === "generation") bumpAccessGeneration();
        rerender({
          id: change === "resource" ? "srv-second" : "srv-first",
          suspended: change === "state",
        });
      });
      expect(result.current.status).toBe("checking");
    },
  );

  it.each(["stale", "unavailable"] as const)(
    "drops an allowed projection when the shared capability check becomes %s",
    async (failure) => {
      const { result, rerender } = renderHook(
        () => useServerActions("srv-first"),
        { wrapper: Wrapper },
      );
      await waitFor(() => expect(result.current.status).toBe("ready"));
      capabilityOverrides = { loaded: false, [failure]: true };
      capabilityReceipt = null;
      rerender();
      expect(result.current.status).toBe("unavailable");
    },
  );
  it.each([
    ["server", useServerActions],
    ["deploy", useDeployActions],
  ] as const)(
    "drops a warm allowed %s projection when refresh fails",
    async (_name, useActions) => {
      const { result } = renderHook(() => useActions("srv-first"), {
        wrapper: Wrapper,
      });
      await waitFor(() => expect(result.current.status).toBe("ready"));

      mode = "network-error";
      await act(async () => {
        await result.current.refresh();
      });
      expect(result.current.status).toBe("unavailable");
    },
  );

  // w4/m578: a decision's precondition reads the resource's state (Resume is
  // not_suspended on a running one), so a state change must withdraw the old
  // answer and ask again rather than explain the new state's action with the
  // old state's reason until the next poll.
  it("asks again when the resource's lifecycle state changes", async () => {
    const { result, rerender } = renderHook(
      ({ suspended }) => useServerActions("srv-first", suspended),
      { wrapper: Wrapper, initialProps: { suspended: false } },
    );
    await waitFor(() => expect(result.current.status).toBe("ready"));
    mode = "hold";
    await act(async () => rerender({ suspended: true }));
    expect(result.current.status).toBe("checking");
    expect(pending).toHaveLength(1);
    await act(async () => pending[0].answer(response("serverActions")));
    expect(result.current.status).toBe("ready");
    rerender({ suspended: true });
    expect(requests).toHaveLength(2);
  });

  it.each([
    ["database", "DatabaseActions", "dpg-first"],
    ["keyValue", "KeyValueActions", "red-first"],
  ] as const)(
    "reads a %s's own projection in the selected workspace",
    async (kind, name, id) => {
      const { result } = renderHook(
        () => useDatastoreActions(kind, id, false),
        { wrapper: Wrapper },
      );
      await waitFor(() => expect(result.current.status).toBe("ready"));
      expect(requests).toEqual([
        { name, variables: { id, ownerId: "tea-first" } },
      ]);
    },
  );

  // w4/724: a Delete control reads its resource's own projection, a
  // service's serverActions included.
  it.each([
    ["service", "ServerActions", "srv-first"],
    ["database", "DatabaseActions", "dpg-first"],
    ["keyValue", "KeyValueActions", "red-first"],
  ] as const)(
    "reads a %s's admin-only decisions from its own projection",
    async (kind, name, id) => {
      const { result } = renderHook(() => useAdminOnlyProjection(kind, id), {
        wrapper: Wrapper,
      });
      await waitFor(() => expect(result.current.status).toBe("ready"));
      expect(requests).toEqual([
        { name, variables: { id, ownerId: "tea-first" } },
      ]);
    },
  );

  it("asks nothing for a datastore surface that offers no lifecycle", async () => {
    const { result } = renderHook(
      () => useDatastoreActions("database", null, false),
      { wrapper: Wrapper },
    );
    await act(async () => undefined);
    expect(result.current.status).toBe("checking");
    expect(requests).toEqual([]);
  });

  it("withdraws a ready answer while a manual refresh of the same lease is pending", async () => {
    const { result } = renderHook(() => useServerActions("srv-first"), {
      wrapper: Wrapper,
    });
    await waitFor(() => expect(result.current.status).toBe("ready"));

    mode = "hold";
    let completion!: Promise<void>;
    act(() => {
      completion = result.current.refresh();
    });
    expect(result.current.status).toBe("checking");
    await act(async () => {
      pending[0].answer(response("serverActions"));
      await completion;
    });
    expect(result.current.status).toBe("ready");
  });

  it("does not grant from a partial GraphQL response that also reports an error", async () => {
    const { result } = renderHook(() => useServerActions("srv-first"), {
      wrapper: Wrapper,
    });
    await waitFor(() => expect(result.current.status).toBe("ready"));
    mode = "partial-error";
    await act(async () => {
      await result.current.refresh();
    });
    expect(result.current.status).toBe("unavailable");
  });

  it.each(["workspace", "generation"])(
    "invalidates cached decisions immediately after a %s change",
    async (change) => {
      const { result, rerender } = renderHook(
        () => useServerActions("srv-first"),
        { wrapper: Wrapper },
      );
      await waitFor(() => expect(result.current.status).toBe("ready"));
      mode = "hold";
      await act(async () => {
        if (change === "workspace") workspaceId = "tea-second";
        bumpAccessGeneration();
        rerender();
      });
      expect(result.current.status).not.toBe("ready");
    },
  );

  it("does not bind an obsolete in-flight response to the next access generation", async () => {
    mode = "hold";
    const { result, rerender } = renderHook(
      () => useDeployActions("srv-first"),
      { wrapper: Wrapper },
    );
    await waitFor(() => expect(pending.length).toBeGreaterThan(0));
    const obsolete = pending.splice(0);
    act(() => {
      bumpAccessGeneration();
      rerender();
    });
    await act(async () => {
      for (const request of obsolete) request.answer(response(request.field));
    });
    expect(result.current.status).not.toBe("ready");
  });
});

// A page's controls each read the projection; the whole Key Value Info page is
// page-shared-check.test.tsx (w3-routine/296).
describe("readers of one resource's projection", () => {
  beforeEach(() => {
    mode = "hold";
  });

  /** A control that knows whether the service is suspended, and one that does
   *  not, on one page. */
  function renderPair() {
    return renderHook(
      ({ suspended }) => ({
        lifecycle: useServerActions("srv-first", suspended),
        other: useServerActions("srv-first"),
      }),
      { wrapper: Wrapper, initialProps: { suspended: false } },
    );
  }
  const answer = (request: Pending) =>
    act(async () => request.answer(response(request.field)));

  it("share one request, and its failure", async () => {
    const { result } = renderPair();
    expect(pending).toHaveLength(1);
    await act(async () => pending[0].fail(new Error("no permission service")));
    expect(result.current.lifecycle.status).toBe("unavailable");
    expect(result.current.other.status).toBe("unavailable");
    expect(requests).toHaveLength(1);
  });

  it("join a request that is running, and send one after it answered", async () => {
    renderHook(() => useServerActions("srv-first"), { wrapper: Wrapper });
    const late = renderHook(() => useServerActions("srv-first"), {
      wrapper: Wrapper,
    });
    expect(pending).toHaveLength(1);
    await answer(pending[0]);
    expect(late.result.current.status).toBe("ready");

    renderHook(() => useServerActions("srv-first"), { wrapper: Wrapper });
    expect(pending).toHaveLength(2);
  });

  it("send a new one for a changed state, and leave the older to the rest", async () => {
    const page = renderPair();
    const twin = renderHook(
      ({ suspended }) => useServerActions("srv-first", suspended),
      { wrapper: Wrapper, initialProps: { suspended: false } },
    );
    expect(pending).toHaveLength(1);

    await act(async () => page.rerender({ suspended: true }));
    // Another control that comes to the same state joins the newer request.
    await act(async () => twin.rerender({ suspended: true }));
    expect(pending).toHaveLength(2);
    expect(pending[0].signal.aborted).toBe(false);

    await answer(pending[0]);
    expect(page.result.current.other.status).toBe("ready");
    expect(page.result.current.lifecycle.status).toBe("checking");
    expect(twin.result.current.status).toBe("checking");

    await answer(pending[1]);
    expect(page.result.current.lifecycle.status).toBe("ready");
    expect(twin.result.current.status).toBe("ready");
  });

  // Resume mounts once a suspend is through. A check sent before that answers
  // for the running service, which Resume would read as "not suspended".
  it("never answer a control that mounts in a state from a request older than it", async () => {
    renderHook(() => useServerActions("srv-first"), { wrapper: Wrapper });
    // The request is on its way, not one these two send together.
    await act(async () => undefined);
    const resume = renderHook(() => useServerActions("srv-first", true), {
      wrapper: Wrapper,
    });
    expect(pending).toHaveLength(2);
    await answer(pending[0]);
    expect(resume.result.current.status).toBe("checking");
    await answer(pending[1]);
    expect(resume.result.current.status).toBe("ready");
  });

  it("send a new one for refresh(), which withdraws only its own answer", async () => {
    const { result } = renderPair();
    act(() => void result.current.lifecycle.refresh());
    expect(pending).toHaveLength(2);
    await answer(pending[0]);
    expect(result.current.other.status).toBe("ready");
    expect(result.current.lifecycle.status).toBe("checking");

    // A refresh is asked in its turn, never answered by one still running.
    act(() => void result.current.other.refresh());
    expect(pending).toHaveLength(3);
    expect(pending[1].signal.aborted).toBe(false);
    await answer(pending[1]);
    expect(result.current.lifecycle.status).toBe("ready");
    expect(result.current.other.status).toBe("checking");
  });

  it("abort the request once the last of them leaves", () => {
    const first = renderHook(() => useServerActions("srv-first"), {
      wrapper: Wrapper,
    });
    const second = renderHook(() => useServerActions("srv-first"), {
      wrapper: Wrapper,
    });
    first.unmount();
    expect(pending[0].signal.aborted).toBe(false);
    second.unmount();
    expect(pending[0].signal.aborted).toBe(true);

    // And nobody joins what was aborted.
    const third = renderHook(() => useServerActions("srv-first"), {
      wrapper: Wrapper,
    });
    expect(pending).toHaveLength(2);
    act(() => void third.result.current.refresh());
    expect(pending.map((request) => request.signal.aborted)).toEqual([
      true,
      true,
      false,
    ]);
  });

  it.each([
    "projection",
    "resource",
    "workspace",
    "generation",
    "receipt",
  ] as const)("never join one asked for another %s", (other) => {
    renderHook(() => useServerActions("srv-first"), { wrapper: Wrapper });
    if (other === "workspace") workspaceId = "tea-second";
    if (other === "generation") bumpAccessGeneration();
    if (other === "receipt") capabilityReceipt = 2;
    const useActions =
      other === "projection" ? useDeployActions : useServerActions;
    renderHook(
      () => useActions(other === "resource" ? "srv-second" : "srv-first"),
      { wrapper: Wrapper },
    );
    expect(pending).toHaveLength(2);
  });

  it("take no part in the recheck before a dispatch, which asks for itself", async () => {
    renderHook(() => useServerActions("srv-first"), { wrapper: Wrapper });
    const confirm = renderHook(
      () => useBoundActionConfirm({ resourceId: "srv-first" }),
      { wrapper: Wrapper },
    );
    let checked!: ReturnType<
      typeof confirm.result.current.recheckBeforeDispatch
    >;
    act(() => {
      const binding = confirm.result.current.openConfirm("suspend");
      checked = confirm.result.current.recheckBeforeDispatch(binding);
    });
    expect(pending).toHaveLength(2);
    // Nor does a control that asks meanwhile join the recheck.
    renderHook(() => useServerActions("srv-first"), { wrapper: Wrapper });
    expect(pending).toHaveLength(2);
    act(() => confirm.unmount());
    expect(pending.map((request) => request.signal.aborted)).toEqual([
      false,
      true,
    ]);
    await answer(pending[1]);
    expect((await checked).ok).toBe(false);
  });
});

describe("confirmation recheck leases", () => {
  it("preserves selected-target rollback eligibility when rechecking the service summary", async () => {
    mode = "hold";
    const { result } = renderHook(
      () =>
        useBoundActionConfirm({
          resourceId: "srv-first",
          deployId: "dep-first",
          adjustDecision: (_action, decision) =>
            decisionForSelectedRollback(decision),
        }),
      { wrapper: Wrapper },
    );
    let completion!: ReturnType<typeof result.current.recheckBeforeDispatch>;
    act(() => {
      const binding = result.current.openConfirm("rollback");
      completion = result.current.recheckBeforeDispatch(binding);
    });
    await waitFor(() => expect(pending).toHaveLength(1));
    let allowed = false;
    await act(async () => {
      pending[0].answer({
        data: {
          deployActions: [
            {
              __typename: "ActionDecision",
              action: "rollback",
              outcome: "allowed",
              reason: null,
              precondition: "no_eligible_rollback_target",
            },
          ],
        },
      });
      allowed = (await completion).ok;
    });
    expect(allowed).toBe(true);
  });
  it("checks an explicitly captured binding before the open state has rerendered", async () => {
    const { result } = renderHook(
      () => useBoundActionConfirm({ resourceId: "srv-first" }),
      { wrapper: Wrapper },
    );
    let allowed = false;
    await act(async () => {
      const binding = result.current.openConfirm("deploy");
      allowed = (await result.current.recheckBeforeDispatch(binding)).ok;
    });
    expect(allowed).toBe(true);
    expect(requests).toEqual([
      {
        name: "DeployActions",
        variables: { serviceId: "srv-first", ownerId: "tea-first" },
      },
    ]);
  });

  it.each(["cancel", "unmount", "replace"])(
    "refuses an in-flight recheck after %s",
    async (change) => {
      mode = "hold";
      const { result, unmount } = renderHook(
        () => useBoundActionConfirm({ resourceId: "srv-first" }),
        { wrapper: Wrapper },
      );
      let completion!: ReturnType<typeof result.current.recheckBeforeDispatch>;
      act(() => {
        const binding = result.current.openConfirm("suspend");
        completion = result.current.recheckBeforeDispatch(binding);
      });
      await waitFor(() => expect(pending).toHaveLength(1));
      act(() => {
        if (change === "unmount") unmount();
        else if (change === "replace") result.current.openConfirm("resume");
        else result.current.clearConfirm();
      });
      let allowed = true;
      await act(async () => {
        pending[0].answer(response("serverActions"));
        allowed = (await completion).ok;
      });
      expect(allowed).toBe(false);
      if (change === "replace")
        expect(result.current.pending?.action).toBe("resume");
    },
  );

  it("keeps an open binding through an ordinary poll while shared grants are fresh", async () => {
    const { result, rerender } = renderHook(
      () => useBoundActionConfirm({ resourceId: "srv-first" }),
      { wrapper: Wrapper },
    );
    act(() => result.current.openConfirm("rollback"));
    const binding = result.current.pending;
    capabilityOverrides = { loading: true, loaded: true };
    rerender();
    expect(result.current.pending).toBe(binding);
    expect(result.current.isBindingCurrent(binding)).toBe(true);
  });

  it.each(["stale", "unavailable", "checking"] as const)(
    "keeps same-context intent but refuses dispatch while access is %s",
    async (gap) => {
      const { result, rerender } = renderHook(
        () => useBoundActionConfirm({ resourceId: "srv-first" }),
        { wrapper: Wrapper },
      );
      act(() => result.current.openConfirm("suspend"));
      const binding = result.current.pending;
      capabilityOverrides = {
        loaded: false,
        ...(gap === "checking" ? { loading: true } : { [gap]: true }),
      };
      capabilityReceipt = null;
      rerender();
      expect(result.current.pending).toBe(binding);
      expect(result.current.isIntentCurrent(binding)).toBe(true);
      expect(result.current.isBindingCurrent(binding)).toBe(false);
      expect(result.current.blockedReason).toBe(
        gap === "unavailable"
          ? "Permissions could not be refreshed. Try again — this is not a role change."
          : "Checking whether you can perform this action…",
      );
      let allowed = true;
      await act(async () => {
        allowed = (await result.current.recheckBeforeDispatch(binding)).ok;
      });
      expect(allowed).toBe(false);
      expect(requests).toEqual([]);
      expect(result.current.pending).toBe(binding);

      capabilityOverrides = {};
      rerender();
      expect(result.current.blockedReason).toBeUndefined();
      expect(result.current.isBindingCurrent(binding)).toBe(true);
    },
  );
  it.each(["workspace", "generation", "resource", "deploy"])(
    "refuses dispatch if the %s changes while the recheck is pending",
    async (change) => {
      mode = "hold";
      const { result, rerender } = renderHook(
        ({ resourceId, deployId }) =>
          useBoundActionConfirm({ resourceId, deployId }),
        {
          initialProps: { resourceId: "srv-first", deployId: "dep-first" },
          wrapper: Wrapper,
        },
      );
      act(() => result.current.openConfirm("rollback"));
      expect(result.current.pending).not.toBeNull();
      const dispatch = vi.fn();
      let completion!: Promise<void>;
      act(() => {
        completion = result.current.recheckBeforeDispatch().then(({ ok }) => {
          if (ok) dispatch();
        });
      });
      await waitFor(() => expect(pending.length).toBe(1));
      act(() => {
        if (change === "workspace") workspaceId = "tea-second";
        if (change === "workspace" || change === "generation")
          bumpAccessGeneration();
        rerender({
          resourceId: change === "resource" ? "srv-second" : "srv-first",
          deployId: change === "deploy" ? "dep-second" : "dep-first",
        });
      });
      expect(result.current.pending).toBeNull();
      await act(async () => {
        pending[0].answer(response(pending[0].field));
        await completion;
      });
      expect(dispatch).not.toHaveBeenCalled();
    },
  );

  it("closes the dialog once the access generation moves, even before the shared generation rerenders", () => {
    capabilityOverrides = { generation: 0 };
    const { result, rerender } = renderHook(
      () => useBoundActionConfirm({ resourceId: "srv-first" }),
      { wrapper: Wrapper },
    );
    act(() => result.current.openConfirm("suspend"));
    expect(result.current.pending).not.toBeNull();
    act(() => {
      bumpAccessGeneration();
      rerender();
    });
    expect(result.current.pending).toBeNull();
  });

  it("refuses a recheck with both allowed rows and a GraphQL error", async () => {
    mode = "partial-error";
    const { result } = renderHook(
      () => useBoundActionConfirm({ resourceId: "srv-first" }),
      { wrapper: Wrapper },
    );
    act(() => result.current.openConfirm("suspend"));
    let allowed = false;
    await act(async () => {
      allowed = (await result.current.recheckBeforeDispatch()).ok;
    });
    expect(allowed).toBe(false);
    expect(result.current.pending).toBeNull();
  });

  it("keeps the valid same-context confirmation usable", async () => {
    const { result } = renderHook(
      () =>
        useBoundActionConfirm({
          resourceId: "srv-first",
          deployId: "dep-first",
        }),
      { wrapper: Wrapper },
    );
    act(() => result.current.openConfirm("rollback"));
    let checked:
      | Awaited<ReturnType<typeof result.current.recheckBeforeDispatch>>
      | undefined;
    await act(async () => {
      checked = await result.current.recheckBeforeDispatch();
    });
    expect(checked).toMatchObject({
      ok: true,
      binding: {
        resourceId: "srv-first",
        deployId: "dep-first",
        workspaceId: "tea-first",
      },
    });
  });

  it.each([
    ["database", "DatabaseActions", "dpg-first"],
    ["keyValue", "KeyValueActions", "red-first"],
  ] as const)(
    "rechecks a %s's Suspend against its own projection",
    async (kind, name, id) => {
      const { result } = renderHook(
        () => useBoundActionConfirm({ resourceId: id, kind }),
        { wrapper: Wrapper },
      );
      let checked:
        | Awaited<ReturnType<typeof result.current.recheckBeforeDispatch>>
        | undefined;
      await act(async () => {
        checked = await result.current.recheckBeforeDispatch(
          result.current.openConfirm("suspend"),
        );
      });
      expect(checked).toMatchObject({ ok: true });
      expect(requests).toEqual([
        { name, variables: { id, ownerId: "tea-first" } },
      ]);
    },
  );
});
