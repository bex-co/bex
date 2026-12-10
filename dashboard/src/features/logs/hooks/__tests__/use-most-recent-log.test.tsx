import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import {
  ApolloClient,
  ApolloLink,
  InMemoryCache,
  Observable,
} from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import type { ProjectLogScope } from "../../types";
import { useMostRecentLog } from "../use-most-recent-log";

vi.unmock("@/features/logs/hooks/use-most-recent-log");

// w4/m884: an empty explorer asks Render's `mostRecentLog` through bex's
// `logs`: one line, 30 days back from the empty read's end (bex-api floors it
// at the plan's window), in the explorer's scope and log type; and the plan's
// window, which "No logs in the past N days" names.

const END = "2026-12-09T12:00:00.000Z";
const THIRTY_DAYS_BEFORE = "2026-11-09T12:00:00.000Z";

interface Answers {
  newest?: string | null;
  fail?: boolean;
  retention?: { days: number; upgradePlan: string | null } | null;
}

function client(answers: Answers, asked: Record<string, unknown>[]) {
  return new ApolloClient({
    cache: new InMemoryCache(),
    link: new ApolloLink(
      (operation) =>
        new Observable<ApolloLink.Result>((observer) => {
          if (operation.operationName === "MostRecentLog") {
            asked.push(operation.variables);
            if (answers.fail) {
              observer.error(new Error("store down"));
              return;
            }
            observer.next({
              data: {
                logs: {
                  __typename: "LogList",
                  logs: answers.newest
                    ? [
                        {
                          __typename: "LogEntry",
                          id: "l1",
                          timestamp: answers.newest,
                        },
                      ]
                    : [],
                },
              },
            });
          } else {
            const retention = answers.retention;
            observer.next({
              data: {
                logRetention: retention && {
                  __typename: "LogRetention",
                  plan: "hobby",
                  visibleFrom: null,
                  upgradeDays: retention.upgradePlan ? 14 : null,
                  ...retention,
                },
              },
            });
          }
          observer.complete();
        }),
    ),
  });
}

function Probe(props: {
  resource?: string;
  project?: ProjectLogScope;
  type?: string;
  skip?: boolean;
}) {
  const answer = useMostRecentLog(
    {
      resource: props.resource ?? "",
      project: props.project,
      type: props.type ?? "all",
      retentionResource: props.resource ?? "srv-web",
    },
    { endTime: END, skip: props.skip ?? false },
  );
  return (
    <p data-testid="probe">
      {[
        answer.status,
        answer.timestamp ?? "-",
        answer.retention
          ? `${answer.retention.days}/${answer.retention.upgradePlan ?? "-"}`
          : "-",
      ].join("|")}
    </p>
  );
}

function mount(answers: Answers, props: Parameters<typeof Probe>[0]) {
  const asked: Record<string, unknown>[] = [];
  render(
    <ApolloProvider client={client(answers, asked)}>
      <Probe {...props} />
    </ApolloProvider>,
  );
  return asked;
}

const probe = () => screen.getByTestId("probe").textContent;

afterEach(cleanup);

describe("useMostRecentLog", () => {
  it("reads one line 30 days back from the empty read's end, in the explorer's type", async () => {
    const asked = mount(
      {
        newest: "2026-12-09T09:00:00Z",
        retention: { days: 7, upgradePlan: "pro" },
      },
      { resource: "srv-web", type: "app" },
    );
    expect(probe()).toBe("loading|-|-");
    await waitFor(() =>
      expect(probe()).toBe("found|2026-12-09T09:00:00Z|7/pro"),
    );
    expect(asked).toEqual([
      {
        resource: "srv-web",
        type: "app",
        startTime: THIRTY_DAYS_BEFORE,
        endTime: END,
      },
    ]);
  });

  it("asks every type for All logs, and a project view's scope in place of a resource", async () => {
    const scope = {
      project: "prj-1",
      filterDocument: { filters: [], version: 1 },
      region: "oregon",
    };
    const asked = mount(
      { newest: null, retention: { days: 14, upgradePlan: "scale" } },
      { project: scope },
    );
    await waitFor(() => expect(probe()).toBe("none|-|14/scale"));
    expect(asked).toEqual([
      {
        project: "prj-1",
        filterDocument: { filters: [], version: 1 },
        region: "oregon",
        startTime: THIRTY_DAYS_BEFORE,
        endTime: END,
      },
    ]);
  });

  it("answers none with no plan where none applies, and idle for a failed read", async () => {
    mount({ newest: null, retention: null }, { resource: "srv-web" });
    await waitFor(() => expect(probe()).toBe("none|-|-"));
    cleanup();
    mount({ fail: true }, { resource: "srv-web" });
    await waitFor(() => expect(probe()).toBe("idle|-|-"));
  });

  it("asks nothing while skipped", async () => {
    const asked = mount({ newest: "2026-12-09T09:00:00Z" }, { skip: true });
    expect(probe()).toBe("idle|-|-");
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(asked).toEqual([]);
  });
});
