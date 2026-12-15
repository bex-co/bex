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
});

// w3/m678: a sync's page reads its sync, each action with the state the
// server gives it, and approves a waiting plan with its sync:false values,
// bound to this sync's id. Real client and hooks; only the network is
// scripted.
describe("useBlueprintSync", () => {
  it("keeps service keys with the original sync action", async () => {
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
          changedFields: [{ path: "envVars", envChanges }],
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
          ],
        },
      },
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

      await act(() => result.current.approve({ "api/API_TOKEN": "s3cret" }));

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

    await act(() => result.current.approve({ "api/API_TOKEN": "s3cret" }));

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

    await act(() => result.current.approve({ "api/API_TOKEN": "s3cret" }));
    expect(result.current.approveError).toBe(
      'Another Blueprint named "app" was approved in this workspace',
    );
    await act(() => result.current.approve({ "api/API_TOKEN": "s3cret" }));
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
              new GraphQLError("blueprint_sync not found", {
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
            new GraphQLError("not found: blueprint_sync", {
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
  const planned = (outcome: string, syncId: string | null) => ({
    data: {
      planBlueprintSync: {
        __typename: "BlueprintPlanResult",
        planningOutcome: outcome,
        notices: [],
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
    [planned("no_changes", null), { status: "no_changes" }],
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
