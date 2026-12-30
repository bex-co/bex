import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ServiceJobsPage } from "@/features/services/components/service-jobs-page";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import type { LogRange } from "@/features/logs/lib/log-range";
import { LIVE_TAIL } from "@/features/logs/lib/log-range";
import { parseRangePreset } from "@/features/metrics/lib/range";
import type { ServiceJobView } from "@/features/services/lib/service-jobs";
import {
  ACTIVITY_REASON,
  billingCapabilities,
  mockCapabilities,
  viewerCapabilities,
} from "@/test/mocks/capabilities";

// The page's parts that need a server or a router are stood in for: the jobs
// list, the service's type and plan, the upgrade dialog and the Logs explorer.
let jobs: ServiceJobView[] = [];
let loading = false;
let failed = false;
let service: { type: string; plan: string } | null = null;
const useServiceJobsSpy = vi.fn();

vi.mock("@/features/services/hooks/use-service-jobs", () => ({
  useServiceJobs: (serviceId: string) => {
    useServiceJobsSpy(serviceId);
    return { jobs, loading, failed };
  },
}));
vi.mock("@tanstack/react-router", () => ({
  Link: ({
    to,
    hash,
    children,
  }: {
    to: string;
    hash?: string;
    children: React.ReactNode;
  }) => <a href={`${to}#${hash}`}>{children}</a>,
}));
vi.mock("@/features/services/hooks/use-server", () => ({
  useServer: () => ({ service }),
}));
vi.mock("@/features/services/components/service-upgrade-dialog", () => ({
  ServiceUpgradeDialog: ({ feature }: { feature: string }) => (
    <div role="dialog" aria-label={`upgrade:${feature}`}>
      upgrade:{feature}
    </div>
  ),
}));
const CUSTOM_RANGE: LogRange = {
  id: "custom",
  startTime: "2026-12-11T09:00:00.000Z",
  endTime: "2026-12-11T09:30:00.000Z",
  resolutionSeconds: 60,
};
vi.mock("@/features/logs/components/log-viewer", () => ({
  LogViewer: ({
    resource,
    range,
    onRangeChange,
    servesRequests,
    displayInstanceId = true,
  }: {
    resource: string;
    range: LogRange;
    onRangeChange?: (range: LogRange) => void;
    servesRequests: boolean;
    displayInstanceId?: boolean;
  }) => (
    <div
      data-testid="logs"
      data-display-instance-id={String(displayInstanceId)}
      data-range-start={range.id === "custom" ? range.startTime : ""}
      data-range-end={range.id === "custom" ? range.endTime : ""}
    >
      {resource}|{range.id}|{String(servesRequests)}|{String(displayInstanceId)}
      <button type="button" onClick={() => onRangeChange?.(CUSTOM_RANGE)}>
        pick-custom
      </button>
      <button
        type="button"
        onClick={() => onRangeChange?.(parseRangePreset("1h")!)}
      >
        pick-1h
      </button>
      <button type="button" onClick={() => onRangeChange?.(LIVE_TAIL)}>
        pick-live
      </button>
    </div>
  ),
}));
let retentionDays: number | undefined;
vi.mock("@/features/logs/hooks/use-log-retention", () => ({
  useLogRetention: () =>
    retentionDays === undefined ? undefined : { days: retentionDays },
}));
vi.mock("@/features/capabilities/components/logs-gate", () => ({
  LogsGate: ({ children }: { children: React.ReactNode }) => <>{children}</>,
}));

const job = (patch: Partial<ServiceJobView>): ServiceJobView => ({
  id: "job-1",
  startCommand: "echo hi",
  planId: "plan-starter",
  status: "succeeded",
  createdAt: "2026-12-11T10:00:00Z",
  startedAt: "2026-12-11T10:00:05Z",
  finishedAt: "2026-12-11T10:00:30Z",
  reason: "",
  ...patch,
});

beforeEach(() => {
  jobs = [];
  loading = false;
  failed = false;
  retentionDays = undefined;
  service = { type: "web_service", plan: "starter" };
  useServiceJobsSpy.mockClear();
});

// w6/m999: Render's One-Off Jobs page, docs/render-artifacts/one-off-jobs-page.md.
describe("ServiceJobsPage", () => {
  it("says there are none, in Render's words for the service's type", () => {
    service = { type: "cron_job", plan: "starter" };
    render(<ServiceJobsPage serviceId="crn-1" />);
    expect(screen.getByText("One-off jobs")).toBeVisible();
    expect(
      screen.getByText(/Run standalone actions using this service's latest/),
    ).toBeVisible();
    expect(
      screen.getByText("There are no one-off jobs for this cron job."),
    ).toBeVisible();
    expect(screen.getByRole("link", { name: "Learn more." })).toHaveAttribute(
      "href",
      expect.stringContaining("one-off-jobs"),
    );
  });

  it("warns when the list cannot be read", () => {
    failed = true;
    render(<ServiceJobsPage serviceId="srv-1" />);
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Something went wrong while loading one-off jobs for this Web Service.",
    );
  });

  it("holds a loading state until the first read answers", () => {
    loading = true;
    render(<ServiceJobsPage serviceId="srv-1" />);
    expect(screen.getByRole("status")).toHaveTextContent("Loading");
  });

  it("lists each job closed, with its id and its state", () => {
    jobs = [
      job({ id: "job-a", status: "failed" }),
      job({ id: "job-b", finishedAt: null }),
      job({ id: "job-c", startedAt: null, finishedAt: null }),
      job({ id: "job-d", status: "canceled" }),
    ];
    render(<ServiceJobsPage serviceId="srv-1" />);
    const states = screen
      .getAllByRole("listitem")
      .map((row) => [
        row.getAttribute("data-job-id"),
        within(row).getByText(/^(Failed|Running|Pending|Canceled|Succeeded)$/)
          .textContent,
      ]);
    expect(states).toEqual([
      ["job-a", "Failed"],
      ["job-b", "Running"],
      ["job-c", "Pending"],
      ["job-d", "Canceled"],
    ]);
    expect(screen.queryByTestId("logs")).toBeNull();
    expect(screen.queryByRole("button", { name: /^cancel$/i })).toBeNull();
  });

  it("opens a job onto its fields and its logs, filtered to the job", async () => {
    const user = userEvent.setup();
    jobs = [job({ id: "job-a" })];
    render(<ServiceJobsPage serviceId="srv-1" />);
    await user.click(screen.getByRole("button", { name: /job-a/ }));
    expect(screen.getByText("Start command")).toBeVisible();
    expect(screen.getByText("echo hi")).toBeVisible();
    expect(screen.getByText("plan-starter")).toBeVisible();
    // A finished job reads the minute around it, offers no request logs, and
    // hides instance filters/ids (w38/m1054).
    const logs = screen.getByTestId("logs");
    expect(logs).toHaveTextContent("job-a|custom|false|false");
    expect(logs).toHaveAttribute("data-display-instance-id", "false");
    expect(logs).toHaveAttribute(
      "data-range-start",
      "2026-12-11T09:59:00.000Z",
    );
    expect(logs).toHaveAttribute("data-range-end", "2026-12-11T10:01:30.000Z");
  });

  // w3-routine/324: the explorer sizes its panel to the window, so a box with a
  // height or a clip of its own cut off a job's last lines on a phone.
  it("puts a job's logs in no box that fixes their height or clips them", async () => {
    const user = userEvent.setup();
    jobs = [job({ id: "job-a" }), job({ id: "job-r", finishedAt: null })];
    render(<ServiceJobsPage serviceId="srv-1" />);
    for (const id of ["job-a", "job-r"]) {
      await user.click(screen.getByRole("button", { name: new RegExp(id) }));
    }
    const boxes = screen
      .getAllByTestId("logs")
      .map((logs) =>
        logs.closest('[class*="overflow-"], [class*="h-["], .h-full'),
      );
    expect(boxes).toEqual([null, null]);
  });

  // w6/265: Render's critical "Error" notice carries a failed job's reason.
  it("opens a failed job onto an Error notice with its reason, and no other job", async () => {
    const user = userEvent.setup();
    jobs = [
      job({
        id: "job-f",
        status: "failed",
        reason: "The command exited with status 1.",
      }),
      job({ id: "job-s" }),
    ];
    render(<ServiceJobsPage serviceId="srv-1" />);
    await user.click(screen.getByRole("button", { name: /job-f/ }));
    const notice = screen.getByRole("alert");
    expect(notice).toHaveTextContent("Error");
    expect(notice).toHaveTextContent("The command exited with status 1.");
    expect(screen.getByTestId("logs")).toBeVisible();
    await user.click(screen.getByRole("button", { name: /job-s/ }));
    expect(screen.getAllByRole("alert")).toHaveLength(1);
  });

  it("replaces the logs of a job older than the workspace keeps them with a notice", async () => {
    const user = userEvent.setup();
    retentionDays = 7;
    jobs = [
      job({
        id: "job-old",
        createdAt: new Date(Date.now() - 8 * 864e5).toISOString(),
      }),
      job({
        id: "job-new",
        createdAt: new Date(Date.now() - 864e5).toISOString(),
      }),
    ];
    render(<ServiceJobsPage serviceId="srv-1" />);
    await user.click(screen.getByRole("button", { name: /job-old/ }));
    expect(
      screen.getByText("Job logs are only retained for 7 days."),
    ).toBeVisible();
    // Render's second sentence, its link on the Log Streams section.
    expect(screen.getByRole("link", { name: "Log Streams" })).toHaveAttribute(
      "href",
      "/observability#log-streams",
    );
    expect(
      screen.getByText(/to ship logs in real time to your logging provider\./),
    ).toBeVisible();
    expect(screen.queryByTestId("logs")).toBeNull();
    await user.click(screen.getByRole("button", { name: /job-new/ }));
    expect(screen.getByTestId("logs")).toHaveTextContent("job-new|custom");
  });

  it("tails a job that has not finished and switches to [createdAt - 1m, finishedAt + 1m] once finishedAt arrives", async () => {
    const user = userEvent.setup();
    jobs = [job({ id: "job-r", finishedAt: null })];
    const { rerender } = render(<ServiceJobsPage serviceId="srv-1" />);
    await user.click(screen.getByRole("button", { name: /job-r/ }));
    expect(screen.getByTestId("logs")).toHaveTextContent(
      "job-r|live|false|false",
    );
    expect(screen.queryByText("Finished")).toBeNull();

    // Poll observes completion: leave LIVE_TAIL for [createdAt - 1m, finishedAt + 1m].
    jobs = [job({ id: "job-r", finishedAt: "2026-12-11T10:05:00Z" })];
    rerender(<ServiceJobsPage serviceId="srv-1" />);
    const logs = screen.getByTestId("logs");
    expect(logs).toHaveTextContent("job-r|custom|false|false");
    expect(logs).toHaveAttribute(
      "data-range-start",
      "2026-12-11T09:59:00.000Z",
    );
    expect(logs).toHaveAttribute("data-range-end", "2026-12-11T10:06:00.000Z");
  });

  it("preserves a user-selected custom range when job.finishedAt arrives", async () => {
    const user = userEvent.setup();
    jobs = [job({ id: "job-r", finishedAt: null })];
    const { rerender } = render(<ServiceJobsPage serviceId="srv-1" />);
    await user.click(screen.getByRole("button", { name: /job-r/ }));
    await user.click(screen.getByRole("button", { name: "pick-custom" }));
    expect(screen.getByTestId("logs")).toHaveAttribute(
      "data-range-start",
      CUSTOM_RANGE.startTime,
    );

    jobs = [job({ id: "job-r", finishedAt: "2026-12-11T10:05:00Z" })];
    rerender(<ServiceJobsPage serviceId="srv-1" />);
    const logs = screen.getByTestId("logs");
    expect(logs).toHaveAttribute("data-range-start", CUSTOM_RANGE.startTime);
    expect(logs).toHaveAttribute("data-range-end", CUSTOM_RANGE.endTime);
  });

  it("still transitions on completion after returning to Live tail while running, and honors explicit Live tail after completion", async () => {
    const user = userEvent.setup();
    jobs = [job({ id: "job-r", finishedAt: null })];
    const { rerender } = render(<ServiceJobsPage serviceId="srv-1" />);
    await user.click(screen.getByRole("button", { name: /job-r/ }));
    await user.click(screen.getByRole("button", { name: "pick-1h" }));
    expect(screen.getByTestId("logs")).toHaveTextContent(
      "job-r|1h|false|false",
    );
    await user.click(screen.getByRole("button", { name: "pick-live" }));
    expect(screen.getByTestId("logs")).toHaveTextContent(
      "job-r|live|false|false",
    );

    jobs = [job({ id: "job-r", finishedAt: "2026-12-11T10:05:00Z" })];
    rerender(<ServiceJobsPage serviceId="srv-1" />);
    expect(screen.getByTestId("logs")).toHaveTextContent(
      "job-r|custom|false|false",
    );

    // Explicitly switching a completed job back to Live tail stays on Live tail.
    await user.click(screen.getByRole("button", { name: "pick-live" }));
    expect(screen.getByTestId("logs")).toHaveTextContent(
      "job-r|live|false|false",
    );
  });

  it("points a full page of 100 to the API", () => {
    jobs = Array.from({ length: 100 }, (_, i) => job({ id: `job-${i}` }));
    render(<ServiceJobsPage serviceId="srv-1" />);
    expect(screen.getByText(/Want to see more one-off jobs\?/)).toBeVisible();
  });

  it("opens the upgrade dialog over a Free service's page, and not a paid one's", () => {
    service = { type: "web_service", plan: "free" };
    const { unmount } = render(<ServiceJobsPage serviceId="srv-1" />);
    expect(screen.getByRole("dialog")).toHaveTextContent("upgrade:jobs");
    unmount();
    service = { type: "web_service", plan: "starter" };
    render(<ServiceJobsPage serviceId="srv-1" />);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  // w38/m1054: Billing holds no can_view_activity (`viewServerJobs`), so the
  // page renders ActivityGate's permission state without querying jobs or
  // popping the Free upgrade dialog.
  it("renders ActivityGate denial for Billing without querying jobs or showing the Free upgrade dialog", () => {
    vi.mocked(useCapabilities).mockReturnValue(billingCapabilities());
    service = { type: "web_service", plan: "free" };
    failed = true;
    render(<ServiceJobsPage serviceId="srv-1" />);
    expect(screen.getByText("Not available to your role")).toBeVisible();
    expect(screen.getByText(ACTIVITY_REASON)).toBeVisible();
    expect(useServiceJobsSpy).not.toHaveBeenCalled();
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("holds the Free upgrade dialog while capabilities are checking, on a failed read, and while loading", () => {
    service = { type: "web_service", plan: "free" };

    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({
        loading: true,
        loaded: false,
        canViewActivity: false,
      }),
    );
    const { unmount: unmountChecking } = render(
      <ServiceJobsPage serviceId="srv-1" />,
    );
    expect(screen.queryByRole("dialog")).toBeNull();
    unmountChecking();

    vi.mocked(useCapabilities).mockReturnValue(viewerCapabilities());
    failed = true;
    const { unmount: unmountFailed } = render(
      <ServiceJobsPage serviceId="srv-1" />,
    );
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Something went wrong while loading one-off jobs for this Web Service.",
    );
    expect(screen.queryByRole("dialog")).toBeNull();
    unmountFailed();

    failed = false;
    loading = true;
    const { unmount: unmountLoading } = render(
      <ServiceJobsPage serviceId="srv-1" />,
    );
    expect(screen.getByRole("status")).toHaveTextContent("Loading");
    expect(screen.queryByRole("dialog")).toBeNull();
    unmountLoading();

    loading = false;
    render(<ServiceJobsPage serviceId="srv-1" />);
    expect(screen.getByRole("dialog")).toHaveTextContent("upgrade:jobs");
  });
});
