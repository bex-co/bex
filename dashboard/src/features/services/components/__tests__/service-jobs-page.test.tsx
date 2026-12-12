import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ServiceJobsPage } from "@/features/services/components/service-jobs-page";
import type { ServiceJobView } from "@/features/services/lib/service-jobs";

// The page's parts that need a server or a router are stood in for: the jobs
// list, the service's type and plan, the upgrade dialog and the Logs explorer.
let jobs: ServiceJobView[] = [];
let loading = false;
let failed = false;
let service: { type: string; plan: string } | null = null;

vi.mock("@/features/services/hooks/use-service-jobs", () => ({
  useServiceJobs: () => ({ jobs, loading, failed }),
}));
vi.mock("@/features/services/hooks/use-server", () => ({
  useServer: () => ({ service }),
}));
vi.mock("@/features/services/components/service-upgrade-dialog", () => ({
  ServiceUpgradeDialog: ({ feature }: { feature: string }) => (
    <div role="dialog">upgrade:{feature}</div>
  ),
}));
vi.mock("@/features/logs/components/log-viewer", () => ({
  LogViewer: ({
    resource,
    range,
    servesRequests,
  }: {
    resource: string;
    range: { id: string };
    servesRequests: boolean;
  }) => (
    <div data-testid="logs">
      {resource}|{range.id}|{String(servesRequests)}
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
    // A finished job reads the minute around it, and offers no request logs.
    expect(screen.getByTestId("logs")).toHaveTextContent("job-a|custom|false");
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
    expect(screen.queryByTestId("logs")).toBeNull();
    await user.click(screen.getByRole("button", { name: /job-new/ }));
    expect(screen.getByTestId("logs")).toHaveTextContent("job-new|custom");
  });

  it("tails a job that has not finished", async () => {
    const user = userEvent.setup();
    jobs = [job({ id: "job-r", finishedAt: null })];
    render(<ServiceJobsPage serviceId="srv-1" />);
    await user.click(screen.getByRole("button", { name: /job-r/ }));
    expect(screen.getByTestId("logs")).toHaveTextContent("job-r|live|false");
    expect(screen.queryByText("Finished")).toBeNull();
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
});
