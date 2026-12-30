import type { ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { pressLoadMore } from "@/test/press";
import { RunHistoryCard } from "@/features/agent-automations/components/run-history-card";
import type {
  AutomationRunRow,
  UseAutomationRunsResult,
} from "@/features/agent-automations/hooks/use-agent-automation-runs";

vi.mock("@tanstack/react-router", async (importOriginal) => {
  const actual =
    await importOriginal<typeof import("@tanstack/react-router")>();
  return {
    ...actual,
    Link: ({
      children,
      params,
    }: {
      children: ReactNode;
      params?: { agentSessionId?: string };
    }) => <a href={`/agents/${params?.agentSessionId}`}>{children}</a>,
  };
});

function run(over: Partial<AutomationRunRow>): AutomationRunRow {
  return {
    __typename: "AgentAutomationRun",
    automationId: "aut-1",
    fireAt: "2026-11-07T09:00:00Z",
    outcome: "started",
    sessionId: null,
    missedTicks: 0,
    error: null,
    createdAt: "2026-11-07T09:00:00Z",
    settledAt: null,
    session: null,
    ...over,
  } as AutomationRunRow;
}

function runs(
  rows: AutomationRunRow[],
  over: Partial<UseAutomationRunsResult> = {},
): UseAutomationRunsResult {
  return {
    runs: rows,
    loading: false,
    error: undefined,
    refetch: vi.fn(),
    loadMore: vi.fn(async () => undefined),
    loadingMore: false,
    hasMore: false,
    ...over,
  };
}

describe("RunHistoryCard", () => {
  it.each([
    ["the session link of the first run that came", "ags-2"],
    ["that run's row, when it started no session", null],
  ])(
    "takes the keyboard to %s after Load more (w3-routine/343)",
    async (_, sessionId) => {
      const first = [run({ sessionId: "ags-1" })];
      const { rerender } = render(
        <RunHistoryCard runs={runs(first, { hasMore: true })} />,
      );
      await pressLoadMore(
        userEvent.setup(),
        screen.getByRole("button", { name: "Load more" }),
        {
          reads: () =>
            rerender(
              <RunHistoryCard
                runs={runs(first, { hasMore: true, loadingMore: true })}
              />,
            ),
          arrives: () =>
            rerender(
              <RunHistoryCard
                runs={runs([
                  ...first,
                  run({ fireAt: "2026-11-06T09:00:00Z", sessionId }),
                ])}
              />,
            ),
        },
      );
      const row = screen.getAllByRole("row")[2];
      expect(
        sessionId
          ? within(row).getByRole("link", { name: "Open session" })
          : row,
      ).toHaveFocus();
    },
  );

  it("renders each outcome with its badge, session link, missed ticks and error", () => {
    render(
      <RunHistoryCard
        runs={runs([
          run({
            fireAt: "2026-11-07T09:05:00Z",
            outcome: "started",
            sessionId: "ags-1",
            missedTicks: 3,
          }),
          run({ fireAt: "2026-11-07T09:04:00Z", outcome: "claimed" }),
          run({ fireAt: "2026-11-07T09:03:00Z", outcome: "skipped_overlap" }),
          run({
            fireAt: "2026-11-07T09:02:00Z",
            outcome: "failed_create",
            error: "model key missing",
          }),
          run({
            fireAt: "2026-11-07T09:01:00Z",
            outcome: "denied",
            error: "creator lost access",
          }),
          run({ fireAt: "2026-11-07T09:00:00Z", outcome: "reticulated" }),
        ])}
      />,
    );
    const rows = screen.getAllByRole("row").slice(1);
    expect(rows.map((r) => r.getAttribute("data-outcome"))).toEqual([
      "started",
      "claimed",
      "skipped_overlap",
      "failed_create",
      "denied",
      "reticulated",
    ]);
    const badge = (i: number) =>
      within(rows[i]).getByText(/./, { selector: "[data-outcome]" });
    expect(badge(0)).toHaveTextContent("Started");
    expect(badge(1)).toHaveTextContent("In progress");
    expect(badge(2)).toHaveTextContent("Skipped");
    expect(badge(3)).toHaveTextContent("Failed");
    expect(badge(4)).toHaveTextContent("Denied");
    // An outcome this build doesn't know shows the server's word, not a blank.
    expect(badge(5)).toHaveTextContent("reticulated");

    expect(
      within(rows[0]).getByRole("link", { name: "Open session" }),
    ).toHaveAttribute("href", "/agents/ags-1");
    expect(within(rows[0]).getByText("3")).toBeInTheDocument();
    expect(within(rows[3]).getByText("model key missing")).toBeInTheDocument();
    expect(
      within(rows[4]).getByText("creator lost access"),
    ).toBeInTheDocument();
    expect(within(rows[1]).queryByRole("link")).not.toBeInTheDocument();
  });

  // w10/m497: a started run's session that waits for a sandbox machine reads
  // as queued, and one whose sandbox did not start reads apart from a broken
  // template, with the start's cause where the error goes.
  it("shows a waiting session and a start that failed apart from a failed create", () => {
    const session = (
      over: Partial<NonNullable<AutomationRunRow["session"]>>,
    ): AutomationRunRow["session"] => ({
      __typename: "AgentAutomationRunSession",
      state: "working",
      waitingFor: null,
      waitingSince: null,
      failureReasonCode: null,
      failureCause: null,
      ...over,
    });
    render(
      <RunHistoryCard
        runs={runs([
          run({
            fireAt: "2026-11-07T09:03:00Z",
            sessionId: "ags-wait",
            session: session({
              waitingFor: "sandbox_capacity",
              waitingSince: "2026-11-07T09:03:05Z",
            }),
          }),
          run({
            fireAt: "2026-11-07T09:02:00Z",
            sessionId: "ags-pool",
            session: session({
              state: "failed",
              failureReasonCode: "SANDBOX_START_FAILED",
              failureCause: "pool_full",
            }),
          }),
          run({
            fireAt: "2026-11-07T09:01:00Z",
            outcome: "failed_create",
            error: "template invalid",
          }),
          run({
            fireAt: "2026-11-07T09:00:00Z",
            sessionId: "ags-ok",
            session: session({ state: "succeeded" }),
          }),
          run({
            fireAt: "2026-11-07T08:59:00Z",
            sessionId: "ags-limit",
            session: session({
              state: "failed",
              failureReasonCode: "AGENT_SESSION_TURN_LIMIT_REACHED",
              failureCause: "turn_timeout",
            }),
          }),
        ])}
      />,
    );
    const rows = screen.getAllByRole("row").slice(1);
    const badge = (i: number) =>
      within(rows[i]).getByText(/./, { selector: "[data-outcome]" });

    expect(badge(0)).toHaveTextContent("Waiting for a sandbox machine");
    expect(badge(0)).toHaveAttribute("data-run-session", "waiting");
    expect(
      within(rows[0]).getByRole("link", { name: "Open session" }),
    ).toHaveAttribute("href", "/agents/ags-wait");
    expect(within(rows[0]).queryByTestId("run-session-cause")).toBeNull();

    expect(badge(1)).toHaveTextContent("Didn't start");
    expect(badge(1)).toHaveAttribute("data-run-session", "did_not_start");
    expect(within(rows[1]).getByTestId("run-session-cause")).toHaveTextContent(
      "No sandbox machine had room",
    );

    // A broken template keeps its own word, badge and error.
    expect(badge(2)).toHaveTextContent("Failed");
    expect(badge(2)).not.toHaveAttribute("data-run-session");
    expect(badge(2).className).not.toBe(badge(1).className);
    expect(within(rows[2]).getByText("template invalid")).toBeInTheDocument();

    // A session that started reads as the run's outcome alone.
    expect(badge(3)).toHaveTextContent("Started");
    expect(badge(3)).not.toHaveAttribute("data-run-session");

    // One whose turn ended on a limit started, and its error names the limit.
    expect(badge(4)).toHaveTextContent("Started");
    expect(within(rows[4]).getByTestId("run-session-cause")).toHaveTextContent(
      "The turn ran for as long as one may",
    );
  });

  it("pages with a cursor button only while more runs exist", async () => {
    const user = userEvent.setup();
    const loadMore = vi.fn(async () => undefined);
    const { rerender } = render(
      <RunHistoryCard runs={runs([run({})], { hasMore: true, loadMore })} />,
    );
    await user.click(screen.getByRole("button", { name: "Load more" }));
    expect(loadMore).toHaveBeenCalledTimes(1);
    rerender(<RunHistoryCard runs={runs([run({})], { hasMore: false })} />);
    expect(
      screen.queryByRole("button", { name: "Load more" }),
    ).not.toBeInTheDocument();
  });

  it("says so when there are no runs yet", () => {
    render(<RunHistoryCard runs={runs([])} />);
    expect(screen.getByText("No runs yet.")).toBeInTheDocument();
  });

  it("keeps the real header and shows bars while pending", () => {
    const { container } = render(<RunHistoryCard runs={null} />);
    expect(screen.getByText("Run history")).toBeInTheDocument();
    expect(
      screen.getAllByRole("columnheader").map((h) => h.textContent),
    ).toEqual(["Fire time", "Outcome", "Session", "Missed", "Error"]);
    expect(
      container.querySelectorAll('[data-skeleton-region="run-row"]'),
    ).toHaveLength(3);
  });

  it("offers Retry when the history fails to load", async () => {
    const user = userEvent.setup();
    const refetch = vi.fn();
    render(
      <RunHistoryCard runs={runs([], { error: new Error("boom"), refetch })} />,
    );
    await user.click(screen.getByRole("button", { name: "Retry" }));
    expect(refetch).toHaveBeenCalled();
  });
});
