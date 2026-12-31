import { stubWatches, Watch } from "./blueprint-watch";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { act, renderHook, waitFor } from "@testing-library/react";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { MockLink } from "@apollo/client/testing";
import { GraphQLError } from "graphql";
import {
  ApproveBlueprintDocument,
  BlueprintSyncDocument,
  PlanBlueprintSyncDocument,
} from "@/graphql/definitions";
import { RESOURCE_POLL_INTERVAL_MS } from "@/common/lib/polling";
import { manualEnvVarKey } from "@/features/blueprints/lib/manual-env-var";
import { useBlueprintSync } from "../use-blueprint-sync";
import { usePlanBlueprintSync } from "../use-plan-blueprint-sync";

const ID = "exs-db136288mmqc73d4hpug";
const SYNC = "exe-waiting";

function sync(state: string, overrides: Record<string, unknown> = {}) {
  return {
    __typename: "BlueprintSyncDetail",
    id: SYNC,
    commitId: "0123456789abcdef",
    commitMessage: "Serve the api",
    state,
    startedAt: "2026-11-26T10:00:00Z",
    completedAt: null,
    errorMessage: null,
    note: null,
    failureReason: "",
    actionsRecorded: true,
    actions: [
      {
        __typename: "BlueprintPlanAction",
        operation: "create",
        kind: "service",
        name: "api",
        sourcePath: "#/services/0",
        resourceId: null,
        changedFields: [],
        message: null,
      },
      {
        __typename: "BlueprintPlanAction",
        operation: "noop",
        kind: "service",
        name: "web",
        sourcePath: "#/services/1",
        resourceId: "srv-web",
        changedFields: [],
        message: null,
      },
    ],
    actionStates: [
      { __typename: "BlueprintSyncActionState", state, message: "" },
      { __typename: "BlueprintSyncActionState", state, message: "" },
    ],
    errors: [],
    warnings: [],
    requiredManualEnvVars:
      state === "created"
        ? [
            {
              __typename: "BlueprintManualEnvVar",
              serviceType: "web",
              serviceName: "api",
              key: "API_TOKEN",
            },
          ]
        : [],
    ...overrides,
  };
}

/** What the form holds for a variable of the plan's service `api`. */
const typed = (key: string, value: string) => ({
  [manualEnvVarKey({ serviceType: "web", serviceName: "api", key })]: value,
});

const syncQuery = {
  query: BlueprintSyncDocument,
  variables: { id: ID, syncId: SYNC },
};
const approveRequest = {
  query: ApproveBlueprintDocument,
  variables: {
    id: ID,
    syncId: SYNC,
    manualEnvVars: [
      {
        serviceType: "web",
        serviceName: "api",
        key: "API_TOKEN",
        value: "s3cret",
      },
    ],
  },
};

function render<T>(link: ApolloLink, hook: () => T) {
  const client = new ApolloClient({ link, cache: new InMemoryCache() });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <ApolloProvider client={client}>{children}</ApolloProvider>
  );
  return renderHook(hook, { wrapper });
}

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

// w3/m678: a sync's page reads its sync, each action with the state the
// server gives it, and approves a waiting plan with its sync:false values,
// bound to this sync's id. Real client and hooks; only the network is
// scripted.
describe("useBlueprintSync", () => {
  it("keeps service keys, a cleared maintenance page and a grown disk with the original sync action", async () => {
    const maintenance = {
      path: "maintenanceMode",
      from: "disabled",
      to: "enabled",
      maintenanceUriChange: { from: "https://status.example.com/old", to: "" },
    };
    const disk = {
      path: "disk",
      diskChange: {
        from: { name: "d", mountPath: "/data", sizeGB: 5 },
        to: { name: "d", mountPath: "/data", sizeGB: 500 },
      },
    };
    const envChanges = {
      addedGroups: ["shared"],
      created: ["ADDED", null, "TOKEN"],
      updated: ["APP_ENV"],
      released: null,
      partial: false,
    };
    const data = sync("created", {
      actions: [
        {
          ...sync("created").actions[0],
          operation: "update",
          changedFields: [{ path: "envVars", envChanges }, maintenance, disk],
        },
      ],
    });
    const link = new MockLink([
      { request: syncQuery, result: { data: { blueprintSync: data } } },
    ]);
    const { result } = render(link, () => useBlueprintSync(ID, SYNC));
    await waitFor(() => expect(result.current.sync?.id).toBe(SYNC));
    expect(result.current.sync!.actions).toMatchObject([
      {
        action: {
          changedFields: [
            {
              path: "envVars",
              envChanges: {
                ...envChanges,
                created: ["ADDED", "TOKEN"],
                released: [],
              },
            },
            maintenance,
            disk,
          ],
        },
      },
    ]);
  });

  it("reads the plan's warnings apart from its errors", async () => {
    const notice = (message: string, line: number) => ({
      __typename: "BlueprintNotice",
      message,
      path: "services[0].plan",
      line,
      column: 5,
    });
    const data = sync("error", {
      errors: [{ ...notice("requires a paid plan", 4), severity: "error" }],
      warnings: [notice("does nothing here", 13)],
    });
    const link = new MockLink([
      { request: syncQuery, result: { data: { blueprintSync: data } } },
    ]);
    const { result } = render(link, () => useBlueprintSync(ID, SYNC));
    await waitFor(() => expect(result.current.sync?.id).toBe(SYNC));
    const at = { code: "", path: "services[0].plan", column: 5 };
    expect(result.current.sync!.errors).toEqual([
      { ...at, error: "requires a paid plan", line: 4 },
    ]);
    expect(result.current.sync!.warnings).toEqual([
      { ...at, error: "does nothing here", line: 13 },
    ]);
  });

  it("keeps the named replica change on the original action state", async () => {
    const replicaChanges = { removed: ["east"], added: ["reporting"] };
    const data = sync("error", {
      actions: [
        {
          ...sync("error").actions[0],
          operation: "update",
          kind: "postgres",
          name: "orders",
          changedFields: [{ path: "readReplicas", replicaChanges }],
        },
      ],
      actionStates: [{ state: "error", message: "update failed" }],
    });
    const link = new MockLink([
      { request: syncQuery, result: { data: { blueprintSync: data } } },
    ]);
    const { result } = render(link, () => useBlueprintSync(ID, SYNC));
    await waitFor(() => expect(result.current.sync?.id).toBe(SYNC));
    expect(result.current.sync!.actions).toMatchObject([
      {
        state: "error",
        message: "update failed",
        action: { changedFields: [{ path: "readReplicas", replicaChanges }] },
      },
    ]);
  });

  it("reads each action with its state and the values approving needs", async () => {
    const link = new MockLink([
      {
        request: syncQuery,
        result: { data: { blueprintSync: sync("created") } },
      },
    ]);
    const { result } = render(link, () => useBlueprintSync(ID, SYNC));

    await waitFor(() => expect(result.current.sync?.id).toBe(SYNC));
    const view = result.current.sync!;
    expect(view.commitMessage).toBe("Serve the api");
    expect(
      view.actions.map(
        (a) => `${a.action.operation} ${a.action.name} ${a.state}`,
      ),
    ).toEqual(["create api created", "noop web created"]);
    expect(view.requiredManualEnvVars).toEqual([
      { serviceType: "web", serviceName: "api", key: "API_TOKEN" },
    ]);
  });

  it.each([
    {
      plan: "initial",
      prompts: sync("created").requiredManualEnvVars,
      answers: approveRequest.variables.manualEnvVars,
    },
    // w8-routine/606: blank or never typed in, it is left unset, not sent as "".
    {
      plan: "partly answered",
      prompts: [
        ...sync("created").requiredManualEnvVars,
        ...["CLEARED", "UNTOUCHED"].map((key) => ({
          ...sync("created").requiredManualEnvVars[0],
          key,
        })),
      ],
      answers: [
        ...approveRequest.variables.manualEnvVars,
        ...["CLEARED", "UNTOUCHED"].map((key) => ({
          serviceType: "web",
          serviceName: "api",
          key,
          leaveUnset: true,
        })),
      ],
    },
    // w8-routine/607: a build source of the service's name asks for the same
    // variable. The value typed for the service is not sent for it.
    {
      plan: "same-named",
      prompts: ["buildSource", "web"].map((serviceType) => ({
        ...sync("created").requiredManualEnvVars[0],
        serviceType,
      })),
      answers: [
        {
          serviceType: "buildSource",
          serviceName: "api",
          key: "API_TOKEN",
          leaveUnset: true,
        },
        ...approveRequest.variables.manualEnvVars,
      ],
    },
    { plan: "update", prompts: [], answers: [] },
  ])(
    "approves the $plan plan with only the requested values",
    async ({ prompts, answers }) => {
      const link = new MockLink([
        {
          request: syncQuery,
          result: {
            data: {
              blueprintSync: sync("created", {
                requiredManualEnvVars: prompts,
              }),
            },
          },
        },
        {
          request: {
            ...approveRequest,
            variables: { ...approveRequest.variables, manualEnvVars: answers },
          },
          result: {
            data: {
              approveBlueprint: {
                __typename: "BlueprintApprovedSync",
                id: SYNC,
                state: "success",
              },
            },
          },
        },
        {
          request: syncQuery,
          result: { data: { blueprintSync: sync("success") } },
        },
      ]);
      const { result } = render(link, () => useBlueprintSync(ID, SYNC));
      await waitFor(() => expect(result.current.sync?.state).toBe("created"));

      await act(() =>
        result.current.approve({
          ...typed("API_TOKEN", "s3cret"),
          ...typed("CLEARED", ""),
        }),
      );

      expect(result.current.approveError).toBeNull();
      await waitFor(() => expect(result.current.sync?.state).toBe("success"));
      expect(result.current.sync?.actions[0].state).toBe("success");
    },
  );

  it("says when someone planned again before the approval", async () => {
    const link = new MockLink([
      {
        request: syncQuery,
        result: { data: { blueprintSync: sync("created") } },
      },
      {
        request: approveRequest,
        result: {
          errors: [
            new GraphQLError(
              "sync exe-waiting is no longer this Blueprint's newest plan",
              {
                extensions: { code: "BLUEPRINT_PLAN_CHANGED" },
              },
            ),
          ],
        },
      },
    ]);
    const { result } = render(link, () => useBlueprintSync(ID, SYNC));
    await waitFor(() => expect(result.current.sync?.state).toBe("created"));

    await act(() => result.current.approve(typed("API_TOKEN", "s3cret")));

    expect(result.current.approveError).toBe(
      "Someone planned this Blueprint again. Review the newest plan, then approve it.",
    );
    expect(result.current.approving).toBe(false);
  });

  it("relays the server's reason, else Render's retry line", async () => {
    const link = new MockLink([
      {
        request: syncQuery,
        result: { data: { blueprintSync: sync("created") } },
      },
      {
        request: approveRequest,
        result: {
          errors: [
            new GraphQLError(
              'conflict: another Blueprint named "app" was approved in this workspace',
              {
                extensions: { code: "BLUEPRINT_NAME_TAKEN" },
              },
            ),
          ],
        },
      },
      { request: approveRequest, error: new Error("Failed to fetch") },
    ]);
    const { result } = render(link, () => useBlueprintSync(ID, SYNC));
    await waitFor(() => expect(result.current.sync?.state).toBe("created"));

    await act(() => result.current.approve(typed("API_TOKEN", "s3cret")));
    expect(result.current.approveError).toBe(
      'Another Blueprint named "app" was approved in this workspace',
    );
    await act(() => result.current.approve(typed("API_TOKEN", "s3cret")));
    expect(result.current.approveError).toBe(
      "Couldn't approve this sync. Try again.",
    );
  });

  it("reads each action's own state and failure reason on a failed sync", async () => {
    const link = new MockLink([
      {
        request: syncQuery,
        result: {
          data: {
            blueprintSync: sync("error", {
              errorMessage: "service quota reached",
              actions: [
                {
                  __typename: "BlueprintPlanAction",
                  operation: "create",
                  kind: "service",
                  name: "api",
                  sourcePath: "#/services/0",
                  resourceId: null,
                  changedFields: [],
                  message: null,
                },
                {
                  __typename: "BlueprintPlanAction",
                  operation: "create",
                  kind: "service",
                  name: "worker",
                  sourcePath: "#/services/1",
                  resourceId: null,
                  changedFields: [],
                  message: null,
                },
                {
                  __typename: "BlueprintPlanAction",
                  operation: "create",
                  kind: "service",
                  name: "cron",
                  sourcePath: "#/services/2",
                  resourceId: null,
                  changedFields: [],
                  message: null,
                },
              ],
              actionStates: [
                {
                  __typename: "BlueprintSyncActionState",
                  state: "success",
                  message: "",
                },
                {
                  __typename: "BlueprintSyncActionState",
                  state: "error",
                  message: "service quota reached",
                },
                {
                  __typename: "BlueprintSyncActionState",
                  state: "created",
                  message: "",
                },
              ],
            }),
          },
        },
      },
    ]);
    const { result } = render(link, () => useBlueprintSync(ID, SYNC));

    await waitFor(() => expect(result.current.sync?.state).toBe("error"));
    expect(
      result.current.sync?.actions.map((a) => ({
        name: a.action.name,
        state: a.state,
        message: a.message,
      })),
    ).toEqual([
      { name: "api", state: "success", message: "" },
      { name: "worker", state: "error", message: "service quota reached" },
      { name: "cron", state: "created", message: "" },
    ]);
  });

  // w34-routine/245: a re-plan made elsewhere (or 24 hours passing) leaves
  // the plan on screen gone, and bex-api then answers it not found. The next
  // poll reads it as none, so the page shows its not-found state, and polling
  // stops instead of asking forever for values to approve a plan approve
  // refuses.
  it("reads a plan replaced while it is open as none, and stops polling", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    let reads = 0;
    const link = ApolloLink.from([
      new ApolloLink((operation, forward) => {
        reads++;
        return forward(operation);
      }),
      new MockLink([
        {
          request: syncQuery,
          result: { data: { blueprintSync: sync("created") } },
        },
        {
          request: syncQuery,
          result: {
            data: { blueprintSync: null },
            errors: [
              new GraphQLError("Blueprint sync not found", {
                extensions: { code: "NOT_FOUND" },
              }),
            ],
          },
        },
      ]),
    ]);
    const { result } = render(link, () => useBlueprintSync(ID, SYNC));
    await waitFor(() => expect(result.current.sync?.state).toBe("created"));

    await act(() => vi.advanceTimersByTimeAsync(RESOURCE_POLL_INTERVAL_MS));
    await waitFor(() => expect(result.current.sync).toBeNull());
    expect(result.current.error).toBeDefined();
    expect(reads).toBe(2);

    await act(() => vi.advanceTimersByTimeAsync(4 * RESOURCE_POLL_INTERVAL_MS));
    expect(reads).toBe(2);
  });

  it("reads a sync that is not this Blueprint's as none", async () => {
    const link = new MockLink([
      {
        request: syncQuery,
        result: {
          data: { blueprintSync: null },
          errors: [
            new GraphQLError("Blueprint sync not found", {
              extensions: { code: "NOT_FOUND" },
            }),
          ],
        },
      },
    ]);
    const { result } = render(link, () => useBlueprintSync(ID, SYNC));

    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current.sync).toBeNull();
    expect(result.current.error).toBeDefined();
  });
});

// Manual sync's plan (w3/m678): a plan that saved a sync names it, one with
// no changes saved none, and a refusal carries the server's reason.
describe("usePlanBlueprintSync", () => {
  const planRequest = {
    query: PlanBlueprintSyncDocument,
    variables: { id: ID },
  };
  const planned = (
    outcome: string,
    syncId: string | null,
    notices: object[] = [],
  ) => ({
    data: {
      planBlueprintSync: {
        __typename: "BlueprintPlanResult",
        planningOutcome: outcome,
        notices,
        sync: syncId
          ? { __typename: "BlueprintPlannedSync", id: syncId, state: "created" }
          : null,
      },
    },
  });

  it.each([
    [planned("planned", "exe-new"), { status: "planned", syncId: "exe-new" }],
    [
      planned("failed", "exe-failed"),
      { status: "planned", syncId: "exe-failed" },
    ],
    [
      planned("no_changes", null, [
        {
          __typename: "BlueprintNotice",
          message: '"prefix" does nothing here',
          path: "services[1].envVars[0].fromService.prefix",
          line: 13,
          column: 11,
        },
        // One about the whole file has no place in it.
        {
          __typename: "BlueprintNotice",
          message: "only the first 50 of 60 keys that do nothing are listed",
          path: null,
          line: null,
          column: null,
        },
      ]),
      {
        status: "no_changes",
        warnings: [
          {
            code: "",
            error: '"prefix" does nothing here',
            path: "services[1].envVars[0].fromService.prefix",
            line: 13,
            column: 11,
          },
          {
            code: "",
            error: "only the first 50 of 60 keys that do nothing are listed",
            path: "",
            line: 0,
            column: 0,
          },
        ],
      },
    ],
    [
      {
        errors: [
          new GraphQLError(
            "bad request: Blueprint file not found on branch main",
            {
              extensions: { code: "BAD_REQUEST" },
            },
          ),
        ],
      },
      { status: "error", reason: "Blueprint file not found on branch main" },
    ],
  ])("answers %j as %j", async (answer, want) => {
    const link = new MockLink([{ request: planRequest, result: answer }]);
    const { result } = render(link, () => usePlanBlueprintSync());

    let got: unknown;
    await act(async () => {
      got = await result.current.plan(ID);
    });
    expect(got).toEqual(want);
  });
});

describe("following an open review", () => {
  it("follows remote approval, coalesces bursts, and stops after partial failure", async () => {
    const watches = stubWatches();
    const states = (state: string) => [
      { __typename: "BlueprintSyncActionState", state: "success", message: "" },
      {
        __typename: "BlueprintSyncActionState",
        state,
        message: state === "error" ? "quota" : "",
      },
    ];
    const snapshots = [
      sync("created"),
      sync("running"),
      sync("running", { actionStates: states("running") }),
      sync("error", { actionStates: states("error"), errorMessage: "quota" }),
    ];
    let reads = 0;
    const link = new MockLink(
      snapshots.map((blueprintSync) => ({
        request: syncQuery,
        delay: 10,
        result: () => {
          reads++;
          return { data: { blueprintSync } };
        },
      })),
    );
    const { result } = render(link, () => useBlueprintSync(ID, SYNC));
    await waitFor(() => expect(result.current.sync?.state).toBe("created"));
    expect(watches).toHaveLength(1);
    const watch = watches[0]!;
    expect(watch.url).toContain(
      "/v1/blueprints/" + ID + "/syncs/subscribe?syncId=" + SYNC,
    );
    expect(watch.options.withCredentials).toBe(true);
    act(() => {
      for (let i = 0; i < 100; i++) watch.onmessage?.();
    });
    await waitFor(() =>
      expect(result.current.sync?.actions[0]?.state).toBe("success"),
    );
    expect(result.current.sync?.state).toBe("running");
    expect(reads).toBe(3);
    act(() => watch.onmessage?.());
    await waitFor(() => expect(result.current.sync?.state).toBe("error"));
    expect(
      result.current.sync?.actions.map((a) => [a.state, a.message]),
    ).toEqual([
      ["success", ""],
      ["error", "quota"],
    ]);
    expect(watch.close).toHaveBeenCalledTimes(1);
    expect(watches).toHaveLength(1);
  });

  it("reads again when a replacement beats the connection and stops retrying", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const watches = stubWatches();
    const link = new MockLink([
      {
        request: syncQuery,
        result: { data: { blueprintSync: sync("created") } },
      },
      {
        request: syncQuery,
        result: {
          data: { blueprintSync: null },
          errors: [
            new GraphQLError("gone", { extensions: { code: "NOT_FOUND" } }),
          ],
        },
      },
    ]);
    const { result } = render(link, () => useBlueprintSync(ID, SYNC));
    await waitFor(() => expect(result.current.sync?.state).toBe("created"));
    expect(watches).toHaveLength(1);
    act(() => {
      watches[0]!.readyState = Watch.CLOSED;
      watches[0]!.onerror?.();
    });
    await waitFor(() => expect(result.current.sync).toBeNull());
    await act(() => vi.advanceTimersByTimeAsync(RESOURCE_POLL_INTERVAL_MS * 2));
    expect(watches).toHaveLength(1);
  });

  it("closes while hidden and follows the new connection to success", async () => {
    const watches = stubWatches();
    const link = new MockLink(
      ["running", "success"].map((state) => ({
        request: syncQuery,
        result: { data: { blueprintSync: sync(state) } },
      })),
    );
    const { result } = render(link, () => useBlueprintSync(ID, SYNC));
    await waitFor(() => expect(result.current.sync?.state).toBe("running"));
    const hidden = vi.spyOn(document, "hidden", "get");
    try {
      hidden.mockReturnValue(true);
      act(() => {
        document.dispatchEvent(new Event("visibilitychange"));
      });
      expect(watches[0]?.close).toHaveBeenCalled();
      hidden.mockReturnValue(false);
      act(() => {
        document.dispatchEvent(new Event("visibilitychange"));
      });
      expect(watches).toHaveLength(2);
      act(() => watches[1]!.onmessage?.());
      await waitFor(() => expect(result.current.sync?.state).toBe("success"));
      expect(watches[1]?.close).toHaveBeenCalled();
    } finally {
      hidden.mockRestore();
    }
  });
});

it("recovers a failed hint read without retaining an actionable waiting plan", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  const watches = stubWatches();
  const { result } = render(
    new MockLink([
      {
        request: syncQuery,
        result: { data: { blueprintSync: sync("created") } },
      },
      { request: syncQuery, error: new Error("offline") },
      {
        request: syncQuery,
        result: { data: { blueprintSync: sync("success") } },
      },
    ]),
    () => useBlueprintSync(ID, SYNC),
  );
  await waitFor(() => expect(result.current.sync?.state).toBe("created"));
  act(() => watches[0]!.onmessage?.());
  await waitFor(() => expect(result.current.error).toBeDefined());
  expect(result.current.sync).toBeNull();
  await act(() => vi.advanceTimersByTimeAsync(RESOURCE_POLL_INTERVAL_MS));
  await waitFor(() => expect(result.current.sync?.state).toBe("success"));
  expect(watches[0]?.close).toHaveBeenCalledTimes(1);
});

it("does not pass an in-flight approval or its late rejection to another review", async () => {
  const next = "exe-other";
  const link = new MockLink([
    {
      request: syncQuery,
      result: { data: { blueprintSync: sync("created") } },
    },
    { request: approveRequest, delay: 180, error: new Error("old refusal") },
    {
      request: { ...syncQuery, variables: { id: ID, syncId: next } },
      result: { data: { blueprintSync: sync("created", { id: next }) } },
    },
  ]);
  let target = SYNC;
  const { result, rerender } = render(link, () => useBlueprintSync(ID, target));
  await waitFor(() => expect(result.current.sync?.id).toBe(SYNC));
  let pending: Promise<void>;
  act(() => {
    pending = result.current.approve(typed("API_TOKEN", "s3cret"));
  });
  expect(result.current.approving).toBe(true);
  target = next;
  rerender();
  await waitFor(() => expect(result.current.sync?.id).toBe(next));
  expect(result.current.approving).toBe(false);
  await act(async () => {
    await pending;
  });
  expect(result.current.approveError).toBeNull();
});
