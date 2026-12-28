import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ServiceRowActions } from "@/features/services/components/service-row-actions";
import { SuspendServiceRow } from "@/features/services/components/suspend-service-row";
import type { ServiceView } from "@/features/services/types";
import { toResourceSnapshot } from "@/features/capabilities/lib/resource-actions";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { CREATE_REASON, mockCapabilities } from "@/test/mocks/capabilities";
import type { ProtectedActionResult } from "@/features/services/lib/protected-confirmation";
import i18n from "@/i18n/init";

// Generate Blueprint opens the Create Blueprint page (w3/m681), and Metrics /
// Settings link straight to the service's pages (w3/m721).
const navigate = vi.hoisted(() => vi.fn());
vi.mock("@tanstack/react-router", async (importOriginal) => {
  const { PlainLink } = await import("@/test/mocks/router-link");
  return {
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: PlainLink,
    useNavigate: () => navigate,
  };
});

// A workspace with no project: the row's Move (w1/m764) is left out.
vi.mock("@/features/environments/hooks/use-workspace-placement", () => ({
  useWorkspacePlacement: () => ({
    placement: { projects: [], environments: [] },
    error: undefined,
    refetch: async () => undefined,
  }),
}));

const apolloQuery = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useApolloClient: () => ({ query: apolloQuery }),
  useQuery: vi.fn(),
  useMutation: vi.fn(() => [vi.fn(), { loading: false }]),
}));

let workspaceId = "tea-test";
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: workspaceId }),
}));

const allowedServer = toResourceSnapshot("tea-test", "app", [
  { action: "suspend", outcome: "allowed", reason: null, precondition: null },
  { action: "resume", outcome: "allowed", reason: null, precondition: null },
  { action: "restart", outcome: "allowed", reason: null, precondition: null },
]);
const allowedDeploy = toResourceSnapshot("tea-test", "app", [
  { action: "deploy", outcome: "allowed", reason: null, precondition: null },
  {
    action: "cancel_deploy",
    outcome: "allowed",
    reason: null,
    precondition: null,
  },
  { action: "rollback", outcome: "allowed", reason: null, precondition: null },
]);
const deniedOperate = toResourceSnapshot("tea-test", "app", [
  {
    action: "suspend",
    outcome: "denied",
    reason: "insufficient_permission",
    precondition: null,
  },
  {
    action: "resume",
    outcome: "denied",
    reason: "insufficient_permission",
    precondition: null,
  },
  {
    action: "restart",
    outcome: "denied",
    reason: "insufficient_permission",
    precondition: null,
  },
]);
const deniedDeploy = toResourceSnapshot("tea-test", "app", [
  {
    action: "deploy",
    outcome: "denied",
    reason: "insufficient_permission",
    precondition: null,
  },
]);

let serverState = {
  status: "ready" as const,
  snapshot: allowedServer,
  refresh: vi.fn().mockResolvedValue(undefined),
};
let deployState = {
  status: "ready" as const,
  snapshot: allowedDeploy,
  refresh: vi.fn().mockResolvedValue(undefined),
};

vi.mock("@/features/capabilities/hooks/use-resource-actions", () => ({
  useServerActions: () => serverState,
  useDeployActions: () => deployState,
}));

const service = {
  id: "app",
  name: "app",
  type: "web_service",
  suspended: false,
  phase: "Running",
  url: null,
  createdAt: null,
  replicas: 1,
  revision: "r1",
} as ServiceView;

beforeEach(() => {
  const receivedAt = Date.now();
  for (const snapshot of [
    allowedServer,
    allowedDeploy,
    deniedOperate,
    deniedDeploy,
  ]) {
    snapshot.receivedAt = receivedAt;
  }
  workspaceId = "tea-test";
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  apolloQuery.mockReset();
  serverState = {
    status: "ready",
    snapshot: allowedServer,
    refresh: vi.fn().mockResolvedValue(undefined),
  };
  deployState = {
    status: "ready",
    snapshot: allowedDeploy,
    refresh: vi.fn().mockResolvedValue(undefined),
  };
  apolloQuery.mockResolvedValue({
    data: {
      serverActions: Object.values(allowedServer.decisions),
      deployActions: Object.values(allowedDeploy.decisions),
    },
  });
});

// Both surfaces open one Suspend <Type> dialog, which asks for the server's
// phrase in place of Render's (w1/m1200, w1/292).
describe.each([
  ["resource list", ServiceRowActions],
  ["settings", SuspendServiceRow],
] as const)("%s protected confirmation freshness", (surface, Component) => {
  const suspendLabel = "Suspend Web Service";

  /** Open Suspend's confirmation. */
  async function openSuspendDialog(user: ReturnType<typeof userEvent.setup>) {
    if (surface === "resource list") {
      await user.click(
        screen.getByRole("button", { name: `Actions for ${service.name}` }),
      );
      await user.click(screen.getByRole("menuitem", { name: "Suspend" }));
    } else {
      await user.click(screen.getByRole("button", { name: suspendLabel }));
    }
    return screen.findByRole("alertdialog");
  }

  /** Open Suspend's confirmation, type Render's phrase and confirm. */
  async function openSuspend(user: ReturnType<typeof userEvent.setup>) {
    const confirm = await openSuspendDialog(user);
    await user.type(
      within(confirm).getByLabelText("Sudo Command"),
      "sudo suspend web service app",
    );
    await user.click(
      within(confirm).getByRole("button", { name: suspendLabel }),
    );
  }

  async function openProtectedConfirmation() {
    const onRun = vi.fn().mockResolvedValue({
      status: "confirmation_required",
      confirmation: "sudo suspend service app",
    });
    const user = userEvent.setup();
    const view = render(
      <Component service={service} pending={null} onRun={onRun} />,
    );
    await openSuspend(user);
    const dialog = await screen.findByRole("alertdialog");
    expect(onRun).toHaveBeenCalledExactlyOnceWith("suspend", service);
    const field = within(dialog).getByLabelText("Sudo Command");
    // The dialog clears what was typed for Render's phrase and asks for the
    // server's in its place.
    expect(field).toHaveValue("");
    expect(dialog).toHaveTextContent("sudo suspend service app");
    await user.type(field, "sudo suspend service app");
    return { user, onRun, dialog, ...view };
  }

  it.each(["denied", "unavailable"])(
    "does not retry when the fresh permission check is %s",
    async (outcome) => {
      const { user, onRun, dialog } = await openProtectedConfirmation();
      if (outcome === "unavailable") {
        apolloQuery.mockRejectedValue(new Error("permission request failed"));
      } else {
        apolloQuery.mockResolvedValue({
          data: { serverActions: Object.values(deniedOperate.decisions) },
        });
      }
      await user.click(
        within(dialog).getByRole("button", { name: suspendLabel }),
      );
      expect(onRun).toHaveBeenCalledTimes(1);
      await waitFor(() =>
        expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument(),
      );
    },
  );

  // The field is focused on open, so a phrase left in it would let Enter
  // alone suspend.
  it("asks for the phrase again after a refused check closed the dialog", async () => {
    apolloQuery.mockResolvedValue({
      data: { serverActions: Object.values(deniedOperate.decisions) },
    });
    const onRun = vi.fn();
    const user = userEvent.setup();
    render(<Component service={service} pending={null} onRun={onRun} />);
    await openSuspend(user);
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
    expect(apolloQuery).toHaveBeenCalledTimes(1);

    const field = within(await openSuspendDialog(user)).getByLabelText(
      "Sudo Command",
    );
    expect(field).toHaveFocus();
    expect(field).toHaveValue("");
    await user.keyboard("{Enter}");
    expect(apolloQuery).toHaveBeenCalledTimes(1);
    expect(onRun).not.toHaveBeenCalled();
  });

  it.each(["workspace", "resource", "generation"])(
    "discards the server-issued phrase after the %s changes",
    async (change) => {
      const { onRun, rerender } = await openProtectedConfirmation();
      if (change === "workspace") workspaceId = "tea-second";
      if (change === "generation") {
        vi.mocked(useCapabilities).mockReturnValue(
          mockCapabilities({ generation: 2 }),
        );
      }
      rerender(
        <Component
          service={
            change === "resource"
              ? { ...service, id: "other", name: "other" }
              : service
          }
          pending={null}
          onRun={onRun}
        />,
      );
      expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
      expect(onRun).toHaveBeenCalledTimes(1);
    },
  );

  it("ignores a protected-confirmation response that arrives after access changes", async () => {
    let finish!: (result: ProtectedActionResult) => void;
    const onRun = vi.fn(
      () =>
        new Promise<ProtectedActionResult>((resolve) => {
          finish = resolve;
        }),
    );
    const user = userEvent.setup();
    const { rerender } = render(
      <Component service={service} pending={null} onRun={onRun} />,
    );
    await openSuspend(user);
    await waitFor(() => expect(onRun).toHaveBeenCalledTimes(1));
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ generation: 2 }),
    );
    rerender(<Component service={service} pending={null} onRun={onRun} />);
    await act(async () => {
      finish({
        status: "confirmation_required",
        confirmation: "sudo suspend service app",
      });
    });
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(onRun).toHaveBeenCalledTimes(1);
  });

  it.each(["denied", "unavailable"])(
    "does not resume when the fresh permission check is %s",
    async (outcome) => {
      if (outcome === "unavailable") {
        apolloQuery.mockRejectedValue(new Error("permission request failed"));
      } else {
        apolloQuery.mockResolvedValue({
          data: { serverActions: Object.values(deniedOperate.decisions) },
        });
      }
      const onRun = vi.fn().mockResolvedValue({ status: "success" });
      const user = userEvent.setup();
      render(
        <Component
          service={{ ...service, suspended: true }}
          pending={null}
          onRun={onRun}
        />,
      );
      if (surface === "resource list") {
        await user.click(screen.getByRole("button", { name: /^Actions for / }));
        await user.click(screen.getByRole("menuitem", { name: "Resume" }));
      } else {
        await user.click(
          screen.getByRole("button", { name: "Resume Web Service" }),
        );
      }
      // The fresh check ran and refused: nothing was dispatched.
      await waitFor(() => expect(apolloQuery).toHaveBeenCalled());
      expect(onRun).not.toHaveBeenCalled();
    },
  );
});

describe("ServiceRowActions", () => {
  it("retries suspend only after the exact protected-environment phrase", async () => {
    const onRun = vi
      .fn()
      .mockResolvedValueOnce({
        status: "confirmation_required",
        confirmation: "sudo suspend service app",
      })
      .mockResolvedValueOnce({ status: "success" });
    const user = userEvent.setup();
    render(
      <ServiceRowActions service={service} pending={null} onRun={onRun} />,
    );

    await user.click(screen.getByRole("button", { name: /^Actions for / }));
    await user.click(screen.getByRole("menuitem", { name: "Suspend" }));
    const dialog = await screen.findByRole("alertdialog");
    const input = within(dialog).getByLabelText("Sudo Command");
    const retry = within(dialog).getByRole("button", {
      name: "Suspend Web Service",
    });
    await user.type(input, "sudo suspend web service app");
    await user.click(retry);

    expect(onRun).toHaveBeenNthCalledWith(1, "suspend", service);
    expect(
      await within(dialog).findByText("sudo suspend service app"),
    ).toBeInTheDocument();
    expect(retry).toBeDisabled();
    await user.type(input, "sudo suspend service ap");
    expect(retry).toBeDisabled();
    await user.type(input, "p");
    expect(retry).toBeEnabled();
    await user.click(retry);

    expect(onRun).toHaveBeenNthCalledWith(
      2,
      "suspend",
      service,
      "sudo suspend service app",
    );
  });

  it("dispatches zero forbidden lifecycle mutations for a viewer", async () => {
    serverState = {
      status: "ready",
      snapshot: deniedOperate,
      refresh: vi.fn().mockResolvedValue(undefined),
    };
    deployState = {
      status: "ready",
      snapshot: deniedDeploy,
      refresh: vi.fn().mockResolvedValue(undefined),
    };
    const onRun = vi.fn();
    const user = userEvent.setup();
    render(
      <ServiceRowActions service={service} pending={null} onRun={onRun} />,
    );

    await user.click(screen.getByRole("button", { name: /^Actions for / }));
    const suspend = screen.getByRole("menuitem", { name: "Suspend" });
    expect(suspend).toHaveAttribute("aria-disabled", "true");
    await user.click(suspend);
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(onRun).not.toHaveBeenCalled();
  });

  // w5/206: Render's row menu (`yxe`) reads the holders, not the state. It
  // offers Resume only when a user holds the suspension and Suspend otherwise,
  // and disables either while a billing hold has no crash loop beside it.
  describe("by the suspension's holders", () => {
    const held = (holders: Partial<ServiceView>): ServiceView => ({
      ...service,
      suspended: true,
      ...holders,
    });

    async function openMenu(svc: ServiceView, onRun = vi.fn()) {
      const user = userEvent.setup();
      render(<ServiceRowActions service={svc} pending={null} onRun={onRun} />);
      await user.click(screen.getByRole("button", { name: /^Actions for / }));
      return { user, onRun };
    }

    it("offers Suspend on a service only a crash loop holds, and suspends it", async () => {
      const looping = held({ crashLoopSuspended: true });
      const { user, onRun } = await openMenu(
        looping,
        vi.fn().mockResolvedValue({ status: "success" }),
      );

      expect(screen.queryByRole("menuitem", { name: "Resume" })).toBeNull();
      await user.click(screen.getByRole("menuitem", { name: "Suspend" }));
      const confirm = await screen.findByRole("alertdialog");
      await user.type(
        within(confirm).getByLabelText("Sudo Command"),
        "sudo suspend web service app",
      );
      await user.click(
        within(confirm).getByRole("button", { name: "Suspend Web Service" }),
      );
      expect(onRun).toHaveBeenCalledExactlyOnceWith("suspend", looping);
    });

    it.each([
      ["billing alone", { billingSuspended: true }, "Suspend"],
      [
        "a user beside billing",
        { manuallySuspended: true, billingSuspended: true },
        "Resume",
      ],
    ])(
      "disables the item while %s holds it, though the projection allows it, with no copy of its own",
      async (_, holders, name) => {
        const { user, onRun } = await openMenu(held(holders));

        const item = screen.getByRole("menuitem", { name });
        expect(item).toHaveAttribute("data-disabled");
        await user.hover(item);
        expect(screen.queryByRole("tooltip")).toBeNull();
        await user.click(item);
        expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
        expect(onRun).not.toHaveBeenCalled();
      },
    );

    it.each([
      ["a user", { manuallySuspended: true }],
      [
        "a user beside a crash loop",
        { manuallySuspended: true, crashLoopSuspended: true },
      ],
      [
        "a user beside billing and a crash loop",
        {
          manuallySuspended: true,
          billingSuspended: true,
          crashLoopSuspended: true,
        },
      ],
      ["no named holder (a legacy owner's suspension)", {}],
    ])("resumes a service %s holds", async (_, holders) => {
      const svc = held(holders);
      const { user, onRun } = await openMenu(
        svc,
        vi.fn().mockResolvedValue({ status: "success" }),
      );

      expect(screen.queryByRole("menuitem", { name: "Suspend" })).toBeNull();
      await user.click(screen.getByRole("menuitem", { name: "Resume" }));
      await waitFor(() =>
        expect(onRun).toHaveBeenCalledExactlyOnceWith("resume", svc),
      );
    });
  });

  // Render's Settings draws neither button while billing holds the service with
  // no crash loop beside it (w1/294).
  it.each([
    ["billing alone", { billingSuspended: true }, null],
    [
      "a user beside billing",
      { manuallySuspended: true, billingSuspended: true },
      null,
    ],
    ["a crash loop", { crashLoopSuspended: true }, "Resume Web Service"],
    [
      "a crash loop beside billing",
      { billingSuspended: true, crashLoopSuspended: true },
      "Resume Web Service",
    ],
    ["a user", { manuallySuspended: true }, "Resume Web Service"],
  ])("draws Settings' button by its holders: %s", (_, holders, name) => {
    render(
      <SuspendServiceRow
        service={{ ...service, suspended: true, ...holders }}
        pending={null}
        onRun={vi.fn()}
      />,
    );
    expect(
      screen.queryAllByRole("button").map((button) => button.textContent),
    ).toEqual(name ? [name] : []);
    expect(document.getElementById("suspend") !== null).toBe(name !== null);
  });

  // w4/m578: in a protected environment only an Admin may suspend or resume.
  // A Developer reads Render's reason before the click, never a 403 after it,
  // while Restart (a deploy, which Render leaves open there) stays enabled.
  it("shows Render's admin-only reason on Suspend in a protected environment and sends nothing", async () => {
    serverState = {
      status: "ready",
      snapshot: toResourceSnapshot("tea-test", "app", [
        {
          action: "suspend",
          outcome: "denied",
          reason: "protected_environment_admin_required",
          precondition: null,
        },
      ]),
      refresh: vi.fn().mockResolvedValue(undefined),
    };
    const onRun = vi.fn();
    const user = userEvent.setup();
    render(
      <ServiceRowActions service={service} pending={null} onRun={onRun} />,
    );

    await user.click(screen.getByRole("button", { name: /^Actions for / }));
    const suspend = screen.getByRole("menuitem", { name: "Suspend" });
    expect(suspend).toHaveAttribute("aria-disabled", "true");
    await user.hover(suspend);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "This action is limited to admins.",
    );
    await user.click(suspend);
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(onRun).not.toHaveBeenCalled();
    expect(apolloQuery).not.toHaveBeenCalled();
  });

  // The live replay of w4/m578: a successful Suspend flips the row's state,
  // which re-asks the projection while the lifecycle hook still waits for the
  // service to converge. The open dialog must not then read the new answer
  // ("suspended") as a reason the call in flight cannot run.
  // In Settings a service that reads suspended swaps Suspend <Type> for
  // Resume <Type> (w1/m1200), so the race there is the projection answering
  // for the new state before the service read does.
  it.each([
    ["resource list", ServiceRowActions],
    ["settings", SuspendServiceRow],
  ] as const)(
    "%s: a dispatched Suspend's dialog reads no reason from the state it caused",
    async (surface, Component) => {
      const settings = surface === "settings";
      const label = "Suspend Web Service";
      const after = settings ? service : { ...service, suspended: true };
      const onRun = vi.fn(() => new Promise<ProtectedActionResult>(() => {}));
      const user = userEvent.setup();
      const { rerender } = render(
        <Component service={service} pending={null} onRun={onRun} />,
      );
      if (surface === "resource list") {
        await user.click(screen.getByRole("button", { name: /^Actions for / }));
        await user.click(screen.getByRole("menuitem", { name: "Suspend" }));
      } else {
        await user.click(screen.getByRole("button", { name: label }));
      }
      const dialog = await screen.findByRole("alertdialog");
      await user.type(
        within(dialog).getByLabelText("Sudo Command"),
        "sudo suspend web service app",
      );
      await user.click(within(dialog).getByRole("button", { name: label }));
      await waitFor(() => expect(onRun).toHaveBeenCalledTimes(1));

      // First the re-ask is in flight, then it answers for the new state.
      serverState = {
        status: "checking",
        refresh: vi.fn().mockResolvedValue(undefined),
      } as never;
      rerender(<Component service={after} pending="suspend" onRun={onRun} />);
      expect(
        screen.queryByText("Checking whether you can perform this action…"),
      ).not.toBeInTheDocument();
      serverState = {
        status: "ready",
        snapshot: toResourceSnapshot("tea-test", "app", [
          {
            action: "suspend",
            outcome: "allowed",
            reason: null,
            precondition: "suspended",
          },
          {
            action: "resume",
            outcome: "allowed",
            reason: null,
            precondition: null,
          },
        ]),
        refresh: vi.fn().mockResolvedValue(undefined),
      };
      rerender(<Component service={after} pending="suspend" onRun={onRun} />);
      expect(
        screen.queryByText(
          "Unavailable while the service is suspended. Resume it first.",
        ),
      ).not.toBeInTheDocument();
      // The dialog is still the one in flight, not a vacuous pass.
      expect(screen.getByRole("alertdialog")).toBeVisible();
    },
  );

  it.each([
    ["Suspend Web Service", false],
    ["Resume Web Service", true],
  ])(
    "shows Render's admin-only reason on Settings' %s in a protected environment",
    async (name, suspended) => {
      serverState = {
        status: "ready",
        snapshot: toResourceSnapshot(
          "tea-test",
          "app",
          ["suspend", "resume"].map((action) => ({
            action,
            outcome: "denied",
            reason: "protected_environment_admin_required",
            precondition: null,
          })),
        ),
        refresh: vi.fn().mockResolvedValue(undefined),
      };
      const onRun = vi.fn();
      const user = userEvent.setup();
      render(
        <SuspendServiceRow
          service={{ ...service, suspended }}
          pending={null}
          onRun={onRun}
        />,
      );

      const control = screen.getByRole("button", { name });
      expect(control).toBeDisabled();
      await user.hover(control.parentElement!);
      expect(await screen.findByRole("tooltip")).toHaveTextContent(
        "This action is limited to admins.",
      );
      await user.click(control);
      expect(onRun).not.toHaveBeenCalled();
    },
  );

  it("lists Metrics and Settings first, then Generate Blueprint and Suspend (no Restart)", async () => {
    const user = userEvent.setup();
    render(
      <ServiceRowActions service={service} pending={null} onRun={vi.fn()} />,
    );

    await user.click(screen.getByRole("button", { name: /^Actions for / }));
    const items = screen.getAllByRole("menuitem");
    expect(items.map((el) => el.textContent?.trim())).toEqual([
      "Metrics",
      "Settings",
      "Move",
      "Generate Blueprint",
      "Suspend",
    ]);
    expect(items[0]).toHaveAttribute("href", "/services/app/metrics");
    expect(items[1]).toHaveAttribute("href", "/services/app/settings");
    expect(screen.queryByRole("menuitem", { name: "Restart" })).toBeNull();
  });

  it("links static sites to /static/<id>/metrics and /static/<id>/settings", async () => {
    const user = userEvent.setup();
    render(
      <ServiceRowActions
        service={{ ...service, id: "srv-docs", type: "static_site" }}
        pending={null}
        onRun={vi.fn()}
      />,
    );

    await user.click(screen.getByRole("button", { name: /^Actions for / }));
    expect(screen.getByRole("menuitem", { name: "Metrics" })).toHaveAttribute(
      "href",
      "/static/srv-docs/metrics",
    );
    expect(screen.getByRole("menuitem", { name: "Settings" })).toHaveAttribute(
      "href",
      "/static/srv-docs/settings",
    );
  });
});

// Settings' Delete or suspend group draws Render's Suspend <Type> and Resume
// <Type> with no sentences (w1/m1200), and the services list's row menu says
// Suspend or Resume (w1/292). Either Suspend opens Render's one dialog, held
// until its sudo phrase is typed, and Resume runs on the click.
describe.each([
  {
    language: "en",
    types: {
      web_service: "Web Service",
      static_site: "Static Site",
      private_service: "Private Service",
      background_worker: "Background Worker",
      cron_job: "Cron Job",
    },
    suspend: (type: string) => `Suspend ${type}`,
    resume: (type: string) => `Resume ${type}`,
    body: "Please confirm you would like to suspend app.",
    sudo: "Sudo Command",
    menu: /^Actions for /,
    rowSuspend: "Suspend",
    rowResume: "Resume",
  },
  {
    language: "zh",
    types: {
      web_service: "Web 服务",
      static_site: "静态站点",
      private_service: "私有服务",
      background_worker: "后台工作进程",
      cron_job: "定时任务",
    },
    suspend: (type: string) => `暂停${type}`,
    resume: (type: string) => `恢复${type}`,
    body: "请确认要暂停 app。",
    sudo: "Sudo 命令",
    menu: /的操作$/,
    rowSuspend: "暂停",
    rowResume: "恢复",
  },
])("Suspend <Type> ($language)", (copy) => {
  beforeEach(async () => {
    await i18n.changeLanguage(copy.language);
  });

  afterEach(async () => {
    await i18n.changeLanguage("en");
  });

  // The phrase keeps Render's English type words in every language.
  const TYPES = [
    ["web_service", "web service"],
    ["static_site", "static site"],
    ["private_service", "private service"],
    ["background_worker", "background worker"],
    ["cron_job", "cron job"],
  ] as const;

  async function suspendsOnlyOnThePhrase(
    user: ReturnType<typeof userEvent.setup>,
    onRun: ReturnType<typeof vi.fn>,
    target: ServiceView,
    label: string,
    words: string,
  ) {
    const dialog = await screen.findByRole("alertdialog");
    expect(within(dialog).getByRole("heading")).toHaveTextContent(label);
    expect(dialog).toHaveTextContent(copy.body);
    expect(within(dialog).getByText("app", { selector: "strong" }));
    expect(dialog).toHaveTextContent(`sudo suspend ${words} app`);

    const confirm = within(dialog).getByRole("button", { name: label });
    const field = within(dialog).getByLabelText(copy.sudo);
    expect(confirm).toBeDisabled();
    await user.type(field, "sudo suspend app");
    expect(confirm).toBeDisabled();
    await user.clear(field);
    // Extra spaces are set aside, as Render's dialog does (w1/294).
    await user.type(field, ` sudo  suspend ${words} app `);
    expect(confirm).toBeEnabled();
    expect(onRun).not.toHaveBeenCalled();
    await user.click(confirm);
    await waitFor(() =>
      expect(onRun).toHaveBeenCalledExactlyOnceWith("suspend", target),
    );
  }

  it.each(TYPES)(
    "names a %s's Settings button and dialog by its type and holds the confirm until `sudo suspend %s app`",
    async (type, words) => {
      const target = { ...service, type };
      const label = copy.suspend(copy.types[type]);
      const onRun = vi.fn().mockResolvedValue({ status: "success" });
      const user = userEvent.setup();
      render(
        <SuspendServiceRow service={target} pending={null} onRun={onRun} />,
      );

      // No sentence beside the button: the group is the button alone.
      const row = document.getElementById("suspend")!;
      expect(row).toHaveTextContent(new RegExp(`^${label}$`));
      await user.click(screen.getByRole("button", { name: label }));
      await suspendsOnlyOnThePhrase(user, onRun, target, label, words);
    },
  );

  it.each(TYPES)(
    "opens the same dialog from a %s's row menu and holds the confirm until `sudo suspend %s app`",
    async (type, words) => {
      const target = { ...service, type };
      const label = copy.suspend(copy.types[type]);
      const onRun = vi.fn().mockResolvedValue({ status: "success" });
      const user = userEvent.setup();
      render(
        <ServiceRowActions service={target} pending={null} onRun={onRun} />,
      );

      await user.click(screen.getByRole("button", { name: copy.menu }));
      await user.click(screen.getByRole("menuitem", { name: copy.rowSuspend }));
      await suspendsOnlyOnThePhrase(user, onRun, target, label, words);
    },
  );

  it("focuses the phrase field from the row menu, and gives focus back to the menu's button on Cancel", async () => {
    const user = userEvent.setup();
    render(
      <ServiceRowActions service={service} pending={null} onRun={vi.fn()} />,
    );
    const trigger = screen.getByRole("button", { name: copy.menu });
    await user.click(trigger);
    await user.click(screen.getByRole("menuitem", { name: copy.rowSuspend }));
    const dialog = await screen.findByRole("alertdialog");
    expect(within(dialog).getByLabelText(copy.sudo)).toHaveFocus();
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(trigger).toHaveFocus();
  });

  it("resumes a suspended service from its row menu on the click, with no dialog", async () => {
    const held = { ...service, suspended: true, manuallySuspended: true };
    const onRun = vi.fn().mockResolvedValue({ status: "success" });
    const user = userEvent.setup();
    render(<ServiceRowActions service={held} pending={null} onRun={onRun} />);

    await user.click(screen.getByRole("button", { name: copy.menu }));
    await user.click(screen.getByRole("menuitem", { name: copy.rowResume }));
    await waitFor(() =>
      expect(onRun).toHaveBeenCalledExactlyOnceWith("resume", held),
    );
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
  });

  it("resumes a suspended cron job from Settings on the click, with no dialog and no sentence", async () => {
    const cron = { ...service, type: "cron_job", suspended: true };
    const label = copy.resume(copy.types.cron_job);
    const onRun = vi.fn().mockResolvedValue({ status: "success" });
    const user = userEvent.setup();
    render(<SuspendServiceRow service={cron} pending={null} onRun={onRun} />);

    expect(document.getElementById("suspend")).toHaveTextContent(
      new RegExp(`^${label}$`),
    );
    await user.click(screen.getByRole("button", { name: label }));
    await waitFor(() =>
      expect(onRun).toHaveBeenCalledExactlyOnceWith("resume", cron),
    );
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
  });
});

describe("ServiceRowActions Generate Blueprint (w3/m681)", () => {
  beforeEach(() => navigate.mockReset());

  it("opens the Create Blueprint page with this service, as Render's row menu does", async () => {
    const user = userEvent.setup();
    render(
      <ServiceRowActions service={service} pending={null} onRun={vi.fn()} />,
    );
    await user.click(screen.getByRole("button", { name: /^Actions for / }));
    await user.click(
      screen.getByRole("menuitem", { name: "Generate Blueprint" }),
    );
    expect(navigate).toHaveBeenCalledWith({
      to: "/blueprint/generate",
      state: {
        blueprintExport: {
          account: "usr-test",
          resources: [{ kind: "service", id: "app", name: "app" }],
          source: "table row menu",
        },
      },
    });
  });

  it("keeps it focusable with the role's reason for a Viewer, and opens nothing", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "VIEWER", canCreate: false, canOperate: false }),
    );
    const user = userEvent.setup();
    render(
      <ServiceRowActions service={service} pending={null} onRun={vi.fn()} />,
    );
    await user.click(screen.getByRole("button", { name: /^Actions for / }));
    const item = screen.getByRole("menuitem", { name: "Generate Blueprint" });
    expect(item).toHaveAttribute("aria-disabled", "true");
    await user.hover(item);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(CREATE_REASON);
    await user.click(item);
    expect(navigate).not.toHaveBeenCalled();
  });
});
