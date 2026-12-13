import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ServiceLogsPage } from "@/routes/services.$serviceId.logs";
import type { LogLine } from "../../types";
import { setupVirtualGeometry } from "@/test/virtual-geometry";

// SSH into instance on the service Logs tab (w3/m528): offered only on a
// service whose Shell can open (`sshAddress`, as the Shell page decides), and
// the running instances are read only then.

const line = (instance: string): LogLine => ({
  key: `id:${instance}`,
  timestamp: new Date(Date.now() - 60_000).toISOString(),
  instance,
  message: `from ${instance}`,
  spans: null,
  resource: "",
  type: "app",
  level: "",
  method: "",
  statusCode: "",
  host: "",
  path: "",
});

const server = vi.hoisted(() => ({
  service: { id: "srv-web", type: "web_service", sshAddress: "" as string },
}));
const instancesSpy = vi.hoisted(() => vi.fn());
vi.mock("@/features/services/hooks/use-server", () => ({
  useServer: () => ({ service: server.service, loading: false }),
}));
vi.mock("@/features/services/hooks/use-service-instances", () => ({
  useServiceInstances: (...args: unknown[]) => {
    instancesSpy(...args);
    return {
      instances: [{ id: "srv-web-up", createdAt: "" }],
      loading: false,
      refetch: () => undefined,
    };
  },
}));
vi.mock("@/features/logs/hooks/use-log-history", () => ({
  useLogHistory: () => ({
    lines: [line("srv-web-up"), line("srv-web-gone")],
    loading: false,
    error: undefined,
    storeUnavailable: false,
    hasMore: false,
    loadingOlder: false,
    loadOlder: () => undefined,
    resources: undefined,
  }),
}));
vi.mock("@/features/logs/hooks/use-live-logs", () => ({
  useLiveLogs: () => ({ lines: [], status: "idle" }),
  useNewLogsWatch: () => ({ available: false, dismiss: () => undefined }),
}));
vi.mock("@/features/logs/hooks/use-log-retention", () => ({
  useLogRetentionBound: () => undefined,
  useRequestLogsLocked: () => false,
}));
vi.mock("@/features/logs/hooks/use-log-label-values", () => ({
  useLogLabelDiscovery: () => ({ values: [], resolved: false }),
  useLogLabelValues: () => [],
}));
vi.mock("@/features/logs/hooks/use-verified-domains", () => ({
  useVerifiedDomains: () => undefined,
}));

setupVirtualGeometry();

beforeEach(() => {
  instancesSpy.mockReset();
  server.service = { id: "srv-web", type: "web_service", sshAddress: "" };
});

async function sshItem(index: number) {
  const user = userEvent.setup();
  fireEvent.pointerEnter(document.querySelector(`[data-index="${index}"]`)!);
  await user.click(screen.getByRole("button", { name: "Log line options" }));
  return screen.queryByRole("menuitem", { name: "SSH into instance" });
}

describe("ServiceLogsPage SSH into instance (w3/m528)", () => {
  it("links a running instance's line to the Shell on it, and disables a gone one's", async () => {
    server.service.sshAddress = "srv-web@ssh.bex.co";
    render(<ServiceLogsPage serviceId="srv-web" />);
    expect(instancesSpy).toHaveBeenLastCalledWith("srv-web", { skip: false });
    expect(await sshItem(0)).toHaveAttribute(
      "href",
      "/services/srv-web/shell/up",
    );
    await userEvent.keyboard("{Escape}");
    expect(await sshItem(1)).toHaveAttribute("aria-disabled", "true");
  });

  it("offers none on a service whose Shell cannot open, and reads no instances", async () => {
    server.service.sshAddress = "";
    render(<ServiceLogsPage serviceId="srv-web" />);
    expect(instancesSpy).toHaveBeenLastCalledWith("srv-web", { skip: true });
    expect(await sshItem(0)).toBeNull();
  });
});

// w35/m935: Render's CronJobLogs passes `shouldDisplayInstanceId: false`, so a
// cron job's Logs page shows no `[instance]` tag and offers `level:` alone (no
// `instance:` filter), while a web service keeps both.
describe("ServiceLogsPage cron instance visibility (w35/m935)", () => {
  it("hides [instance] tags and the instance: filter on a cron job, and keeps instance: as search text", async () => {
    const user = userEvent.setup();
    server.service = { id: "srv-cron", type: "cron_job", sshAddress: "" };
    render(<ServiceLogsPage serviceId="srv-cron" />);

    // Lines still render, with no [srv-web-up] or [srv-web-gone] instance tags.
    expect(screen.getByText("from srv-web-up")).toBeInTheDocument();
    expect(screen.queryByText("[srv-web-up]")).not.toBeInTheDocument();
    expect(screen.queryByText("[srv-web-gone]")).not.toBeInTheDocument();

    // Add a filter offers level: only, never instance:.
    const search = screen.getByPlaceholderText("Search logs");
    await user.click(search);
    expect(screen.getByRole("option", { name: /^level:/ })).toBeInTheDocument();
    expect(
      screen.queryByRole("option", { name: /^instance:/ }),
    ).not.toBeInTheDocument();

    // Typing instance:abc stays plain search text instead of turning into a chip.
    fireEvent.change(search, { target: { value: "instance:up" } });
    await act(() => new Promise((resolve) => setTimeout(resolve, 350)));
    expect(search).toHaveValue("instance:up");
    expect(
      screen.queryByRole("button", { name: /^instance:/ }),
    ).not.toBeInTheDocument();

    // Filters popover omits the Instance dropdown too.
    await user.click(screen.getByRole("button", { name: /Filters/ }));
    expect(screen.getByRole("combobox", { name: "Level" })).toBeInTheDocument();
    expect(
      screen.queryByRole("combobox", { name: "Instance" }),
    ).not.toBeInTheDocument();
  });

  it("keeps [instance] tags and the instance: filter on a web service", async () => {
    const user = userEvent.setup();
    server.service = { id: "srv-web", type: "web_service", sshAddress: "" };
    render(<ServiceLogsPage serviceId="srv-web" />);

    expect(screen.getByText("[srv-web-up]")).toBeInTheDocument();
    expect(screen.getByText("[srv-web-gone]")).toBeInTheDocument();

    const search = screen.getByPlaceholderText("Search logs");
    await user.click(search);
    expect(
      screen.getByRole("option", { name: /^instance:/ }),
    ).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /Filters/ }));
    expect(
      screen.getByRole("combobox", { name: "Instance" }),
    ).toBeInTheDocument();
  });
});
