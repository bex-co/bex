import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import i18n, { switchLanguage } from "@/i18n/init";
import { CREATE_REASON, mockCapabilities } from "@/test/mocks/capabilities";
import type { DeployResults } from "@/features/build-sources/lib/linked-services";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import type { DeployView } from "@/features/deploys/hooks/use-deploy";
import type { ServiceView } from "@/features/services/types";
import { ServiceBaseProvider } from "@/features/services/lib/service-base";
import { usePipelineMinutesExceeded } from "@/features/usage/hooks/use-pipeline-minutes-exceeded";
import { stubGravatar } from "@/test/gravatar";
import {
  DeployNotices,
  FREE_PLANS_URL,
  HEALTH_CHECK_DOCS_URL,
  TROUBLESHOOT_DOCS_URL,
} from "../deploy-notices";

// The deploy page's Notices (w1/m659), Render's words and links as
// docs/render-artifacts/deploy-detail-page.md § Notices records them.

vi.mock("@/config/config", () => ({
  config: { apiBaseUrl: "https://api.bex.test" },
}));

const navigate = vi.hoisted(() => vi.fn());
const viewer = { email: "me@example.com" };
vi.mock("@tanstack/react-router", () => ({
  useNavigate: () => navigate,
  useRouteContext: () => ({
    session: { identity: { traits: { email: viewer.email } } },
  }),
  Link: ({
    to,
    params,
    hash,
    children,
    ...rest
  }: {
    to: string;
    params?: Record<string, string>;
    hash?: string;
    children?: React.ReactNode;
    [key: string]: unknown;
  }) => {
    const path = Object.entries(params ?? {}).reduce(
      (acc, [key, value]) => acc.replace(`$${key}`, value),
      to,
    );
    return (
      <a href={hash ? `${path}#${hash}` : path} {...rest}>
        {children}
      </a>
    );
  },
}));

const queryData: Record<string, unknown> = {};
const queryOptions: Record<string, { skip?: boolean; variables?: unknown }> =
  {};
vi.mock("@apollo/client/react", () => ({
  useQuery: vi.fn(
    (
      doc: { definitions?: Array<{ name?: { value?: string } }> },
      options: { skip?: boolean; variables?: unknown },
    ) => {
      const name = doc.definitions?.[0]?.name?.value ?? "";
      queryOptions[name] = options;
      return { data: options.skip ? undefined : queryData[name] };
    },
  ),
}));

// The Rebuild and deploy dialog (w3/177) has its own test; here it is the
// props the entry gives it, and the close the entry answers.
const dialog = vi.hoisted(() => ({
  props: null as null | {
    open: boolean;
    buildSourceId: string;
    buildSourceName: string;
    ownerId: string | null;
    currentServiceId: string;
    onClose: (results: DeployResults) => void;
  },
}));
vi.mock(
  "@/features/build-sources/components/rebuild-and-deploy-dialog",
  () => ({
    RebuildAndDeployDialog: (props: NonNullable<typeof dialog.props>) => {
      dialog.props = props;
      return props.open ? <div role="dialog" aria-label="stub" /> : null;
    },
  }),
);

afterEach(() => {
  for (const key of Object.keys(queryData)) delete queryData[key];
  for (const key of Object.keys(queryOptions)) delete queryOptions[key];
  dialog.props = null;
  vi.clearAllMocks();
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  vi.mocked(usePipelineMinutesExceeded).mockReturnValue(false);
});

function deploy(over: Partial<DeployView> = {}): DeployView {
  return {
    id: "dep-1",
    status: "live",
    trigger: "manual",
    image: "",
    imageSha: "",
    rollbackOf: "",
    buildAvailable: null,
    runtimeChanged: null,
    settingsAvailable: null,
    commitId: "",
    commitMessage: "",
    commitCreatedAt: null,
    createdAt: "2026-11-26T00:00:00Z",
    updatedAt: "2026-11-26T00:01:00Z",
    startedAt: null,
    finishedAt: "2026-11-26T00:01:00Z",
    preDeployStatus: "",
    initialDeployHookStatus: "",
    initialDeployHookFinishedAt: null,
    failureReason: "",
    cancelReason: "",
    stallReason: "",
    failureReasonTemplate: null,
    stallReasonTemplate: null,
    cancelReasonTemplate: null,
    ...over,
  };
}

const service = (over: Partial<ServiceView> = {}) =>
  ({
    plan: "starter",
    healthCheckPath: null,
    port: 10000,
    ...over,
  }) as ServiceView;

function renderNotices(
  d: DeployView,
  svc: ServiceView = service(),
  base: "/services" | "/static" = "/services",
) {
  return render(
    <ServiceBaseProvider value={base}>
      <DeployNotices
        serviceId="srv-1"
        deploy={d}
        service={svc}
        ownerId="tea-1"
      />
    </ServiceBaseProvider>,
  );
}

const notices = () =>
  within(screen.getByRole("region", { name: "Notices" }))
    .getAllByRole("listitem")
    .map((li) => li.textContent);

describe("DeployNotices", () => {
  it("renders no section for a deploy with nothing to say, or while it loads", () => {
    const { container } = renderNotices(deploy());
    expect(container).toBeEmptyDOMElement();
    const loading = render(
      <DeployNotices serviceId="srv-1" deploy={null} service={service()} />,
    );
    expect(loading.container).toBeEmptyDOMElement();
  });

  it("says a deploy cleared the build cache, was a rollback, or moved to the free plan", () => {
    renderNotices(
      deploy({
        clearCache: true,
        isTransitionToFreeTier: true,
        rollbackOf: "dep-target",
      }),
      service(),
      "/static",
    );
    expect(notices()).toEqual([
      "Build cache cleared",
      "Updated to a free compute plan",
      "Rolled back to dep-target",
    ]);
    expect(screen.getByRole("link", { name: "dep-target" })).toHaveAttribute(
      "href",
      "/static/srv-1/deploys/dep-target",
    );
  });

  it("links a Blueprint sync's deploy to its Blueprint", () => {
    renderNotices(
      deploy({
        trigger: "blueprint",
        blueprintId: "exs-abc123",
        blueprintSyncId: "exe-def456",
      }),
    );
    expect(notices()).toEqual(["Synced from exs-abc123"]);
    expect(screen.getByRole("link", { name: "exs-abc123" })).toHaveAttribute(
      "href",
      "/blueprints/exs-abc123",
    );
  });

  it("puts the failure reason first, with bex's troubleshooting docs", () => {
    renderNotices(
      deploy({
        status: "update_failed",
        failureReason:
          "The deploy did not become healthy within the health-gate window; check the service logs",
        failureReasonTemplate: {
          code: "health_timed_out",
          params: {},
          parts: [],
          remainder: "",
        },
        clearCache: true,
      }),
    );
    expect(notices()).toEqual([
      "The deploy did not become healthy within the health-gate window; check the service logs" +
        "Read our docs for common ways to troubleshoot your deploy.",
      "Build cache cleared",
    ]);
    expect(screen.getByRole("link", { name: "docs" })).toHaveAttribute(
      "href",
      TROUBLESHOOT_DOCS_URL,
    );
  });

  it("says a past deploy cannot be rolled back to once its build is gone", () => {
    renderNotices(deploy({ status: "deactivated", buildAvailable: false }));
    expect(notices()).toEqual([
      "Rollback is not available because this build no longer exists.",
    ]);
  });

  it("says a past deploy cannot be rolled back to once its settings are gone", () => {
    renderNotices(deploy({ status: "deactivated", settingsAvailable: false }));
    expect(notices()).toEqual([
      "Rollback is not available because this deploy's environment variables, secret files and commands are no longer stored.",
    ]);
  });

  it("links a queued deploy to the deploy in progress, and the policy only under Wait", () => {
    queryData.Deploys = {
      deploys: [
        { id: "dep-1", status: "queued" },
        { id: "dep-ahead", status: "build_in_progress" },
      ],
    };
    queryData.WorkspaceOverlappingDeployPolicy = {
      workspace: { id: "tea-1", overlappingDeployPolicy: "wait" },
    };
    const { unmount } = renderNotices(deploy({ status: "queued" }));
    expect(notices()).toEqual([
      "Another deploy is in progress" +
        "To avoid queuing deploys, adjust your overlapping deploy policy.",
    ]);
    expect(
      screen.getByRole("link", { name: "Another deploy" }),
    ).toHaveAttribute("href", "/services/srv-1/deploys/dep-ahead");
    expect(
      screen.getByRole("link", { name: "overlapping deploy policy." }),
    ).toHaveAttribute("href", "/workspace/settings#overlapping-deploy-policy");
    expect(queryOptions.WorkspaceOverlappingDeployPolicy?.variables).toEqual({
      id: "tea-1",
    });
    unmount();

    queryData.WorkspaceOverlappingDeployPolicy = {
      workspace: { id: "tea-1", overlappingDeployPolicy: "override" },
    };
    renderNotices(deploy({ status: "queued" }));
    expect(notices()).toEqual(["Another deploy is in progress"]);
  });

  it("reads neither the deploys nor the policy for a deploy that is not waiting", () => {
    renderNotices(deploy({ clearCache: true }));
    expect(queryOptions.Deploys?.skip).toBe(true);
    expect(queryOptions.WorkspaceOverlappingDeployPolicy?.skip).toBe(true);
  });

  it("keeps a canceled deploy's own reason, with the policy under Override for a supersede", () => {
    queryData.WorkspaceOverlappingDeployPolicy = {
      workspace: { id: "tea-1", overlappingDeployPolicy: "override" },
    };
    renderNotices(
      deploy({
        status: "canceled",
        cancelReason: "Superseded by dep-d4newer",
        cancelReasonTemplate: {
          code: "superseded_by",
          params: { deploy: "dep-d4newer" },
          parts: [],
          remainder: "",
        },
      }),
    );
    expect(notices()).toEqual([
      "Superseded by dep-d4newer" +
        "To avoid canceling active deploys when new ones are triggered, adjust your overlapping deploy policy.",
    ]);
  });

  // w4/591: a zh owner read "Superseded by dep-…" in English.
  it("words a supersede cancel in zh, keeping the deploy id", async () => {
    await i18n.changeLanguage("zh");
    try {
      renderNotices(
        deploy({
          status: "canceled",
          cancelReason: "Superseded by dep-d4newer",
          cancelReasonTemplate: {
            code: "superseded_by",
            params: { deploy: "dep-d4newer" },
            parts: [],
            remainder: "",
          },
        }),
      );
      expect(screen.getByRole("heading", { name: "通知" })).toBeInTheDocument();
      expect(screen.getByText("已被 dep-d4newer 取代")).toBeInTheDocument();
      expect(
        screen.queryByText("Superseded by dep-d4newer"),
      ).not.toBeInTheDocument();
    } finally {
      await i18n.changeLanguage("en");
    }
  });

  // w1/232: Render's CancelReasonText reads "Canceled when the service was
  // suspended", in the shape of "Canceled by you"; a row stored before reads
  // "Canceled: the service was suspended" and parses as the same code.
  it("words a suspend's cancel in Render's shape in every language, an old row included", async () => {
    const words = {
      en: "Canceled when the service was suspended",
      de: "Abgebrochen, als der Service pausiert wurde",
      es: "Cancelado cuando se suspendió el servicio",
      ja: "サービスが一時停止されたときにキャンセル",
      ko: "서비스가 일시 중지되었을 때 취소됨",
      pt: "Cancelado quando o serviço foi suspenso",
      ru: "Отменён при приостановке сервиса",
      zh: "已在服务暂停时取消",
    };
    queryData.WorkspaceOverlappingDeployPolicy = {
      workspace: { id: "tea-1", overlappingDeployPolicy: "override" },
    };
    try {
      for (const [lang, sentence] of Object.entries(words)) {
        await switchLanguage(lang);
        for (const stored of [
          "Canceled when the service was suspended",
          "Canceled: the service was suspended",
        ]) {
          renderNotices(
            deploy({
              status: "canceled",
              cancelReason: stored,
              cancelReasonTemplate: {
                code: "canceled_suspended",
                params: {},
                parts: [],
                remainder: "",
              },
            }),
          );
          // The section's own name is in the viewer's language too.
          const entries = within(screen.getByRole("region"))
            .getAllByRole("listitem")
            .map((li) => li.textContent);
          expect(entries, `${lang} ${stored}`).toEqual([sentence]);
          cleanup();
        }
      }
    } finally {
      await i18n.changeLanguage("en");
    }
  });

  // w4/m112: a rollout gated on a failing health check used to show a bare
  // "In Progress" for the full 900s budget.
  it("names the health check a rollout waits on, and what the operator found", () => {
    const stall =
      "The container is running but its readiness health check has not " +
      "succeeded, so the rollout is waiting: GET /qa-bogus-health on port 3000.";
    renderNotices(
      deploy({ status: "update_in_progress", stallReason: stall }),
      service({ healthCheckPath: "/qa-bogus-health", port: 3000 }),
    );
    expect(notices()).toEqual([
      "Waiting for internal health check to return a successful response code at: 0.0.0.0:3000/qa-bogus-health",
      stall,
    ]);
    expect(screen.getByRole("link", { name: "health check" })).toHaveAttribute(
      "href",
      HEALTH_CHECK_DOCS_URL,
    );
  });

  // w1/171: each notice is a sentence of its own, so the health-check
  // reason opens with a capital in en, waiting and failed alike, even for a
  // reason stored in lower case before then, which bex-api reads by its code.
  it("opens the health-check reason as a sentence, waiting and failed", () => {
    const template = (code: string) => ({
      code,
      params: {
        kind: "startup",
        path: "/healthz",
        port: "8080",
        restarts: "0",
        hint: "",
      },
      parts: [],
      remainder: "",
    });
    const head = "the container is running but its startup health check ";
    const waiting = `${head}has not succeeded, so the rollout is waiting: GET /healthz on port 8080. Check that the path returns a 2xx or 3xx status on the service's own port.`;
    const failed = `${head}never succeeded within the rollout window, so the deploy failed: GET /healthz on port 8080. Check that the path returns a 2xx or 3xx status on the service's own port.`;
    const { unmount } = renderNotices(
      deploy({
        status: "update_in_progress",
        stallReason: waiting,
        stallReasonTemplate: template("probe_http_waiting"),
      }),
      service({ healthCheckPath: "/healthz", port: 8080 }),
    );
    expect(notices()[1]).toBe("T" + waiting.slice(1));
    unmount();
    renderNotices(
      deploy({
        status: "update_failed",
        failureReason: failed,
        failureReasonTemplate: template("probe_http_failed"),
      }),
    );
    expect(notices()[0]).toBe(
      "T" +
        failed.slice(1) +
        "Read our docs for common ways to troubleshoot your deploy.",
    );
  });

  it("says a deploy timed out waiting for its health check", () => {
    renderNotices(
      deploy({ status: "update_failed", timedOutSeconds: 900 }),
      service({ healthCheckPath: "/healthz", port: 8080 }),
    );
    expect(notices()).toEqual([
      "Timed out after waiting for internal health check to return a successful response code at: 0.0.0.0:8080/healthz",
    ]);
  });

  it("warns a free service that serves HTTP on a reserved port, as Render does", () => {
    renderNotices(
      deploy({ status: "update_in_progress", reservedPort: 18012 }),
      service({ plan: "free" }),
    );
    const warning = screen.getByTestId("deploy-reserved-port-warning");
    expect(warning).toHaveTextContent(
      "It looks like your service might be listening on port 18012, which is a reserved port for free compute plans. " +
        "Please configure your service to listen on a port that is not part of our reserved ports: 18012, 18013, 19099.",
    );
    expect(
      within(warning).getByRole("link", { name: "free compute plans." }),
    ).toHaveAttribute("href", FREE_PLANS_URL);
    expect(screen.queryByRole("region", { name: "Notices" })).toBeNull();
  });

  it("does not warn a paid service, or a deploy that went live", () => {
    const paid = renderNotices(
      deploy({ status: "update_failed", reservedPort: 18012 }),
      service({ plan: "starter" }),
    );
    expect(paid.container).toBeEmptyDOMElement();
    paid.unmount();
    const live = renderNotices(
      deploy({ status: "live", reservedPort: 18012 }),
      service({ plan: "free" }),
    );
    expect(live.container).toBeEmptyDOMElement();
  });
});

// w3/177: Render's "Rebuild and deploy" entry on the page of a failed, latest
// deploy whose failed build came from the Build Source the service still
// builds from (its `useDeployDetails`).
describe("the Rebuild and deploy entry", () => {
  const SOURCE = { id: "bds-1", name: "shared-api" };
  const failed = (over: Partial<DeployView> = {}) =>
    deploy({
      id: "dep-9",
      status: "build_failed",
      buildId: "bld-9",
      failureReason: "build bld-9 failed",
      ...over,
    });
  const linked = (over: Partial<ServiceView> = {}) =>
    service({ buildSourceId: "bds-1", ...over });
  const answers = (
    over: { latest?: string; buildStatus?: string; buildSource?: string } = {},
  ) => {
    queryData.Deploys = { deploys: [{ id: over.latest ?? "dep-9" }] };
    queryData.BuildSourceBuild = {
      build: {
        id: "bld-9",
        buildSourceId: over.buildSource ?? "bds-1",
        buildRun: { id: "dep-b9", status: over.buildStatus ?? "failed" },
      },
    };
  };
  const view = (
    d: DeployView,
    svc: ServiceView,
    base: "/services" | "/static" = "/services",
  ) => (
    <ServiceBaseProvider value={base}>
      <DeployNotices
        serviceId="srv-1"
        deploy={d}
        service={svc}
        ownerId="tea-1"
        buildSource={SOURCE}
      />
    </ServiceBaseProvider>
  );
  const button = () =>
    screen.getByRole("button", { name: "Rebuild and deploy" });

  it("stands under the failure reason, naming the Build Source and offering the rebuild", () => {
    answers();
    render(view(failed({ clearCache: true }), linked()));
    expect(notices()).toEqual([
      "build bld-9 failed" +
        "Read our docs for common ways to troubleshoot your deploy.",
      "This deploy's build came from the Build Source shared-api." +
        "Rebuild the latest commit and deploy it to this service and the other linked services." +
        "Rebuild and deploy",
      "Build cache cleared",
    ]);
    expect(screen.getByRole("link", { name: "shared-api" })).toHaveAttribute(
      "href",
      "/build-sources/bds-1",
    );
    expect(button()).toBeEnabled();
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("reads the deploy's build from the service's Build Source, and its latest deploy", () => {
    answers();
    render(view(failed(), linked()));
    expect(queryOptions.BuildSourceBuild).toMatchObject({
      skip: false,
      variables: { buildSourceId: "bds-1", id: "bld-9" },
    });
    // The read the service header polls: one cache entry, followed here.
    expect(queryOptions.Deploys).toMatchObject({
      skip: false,
      variables: { serviceId: "srv-1", limit: 1 },
      fetchPolicy: "cache-first",
    });
  });

  it("reads neither for a deploy that did not fail or ran no Build Source build", () => {
    answers();
    const live = render(view(failed({ status: "live" }), linked()));
    expect(queryOptions.BuildSourceBuild?.skip).toBe(true);
    expect(queryOptions.Deploys?.skip).toBe(true);
    live.unmount();
    render(view(failed(), service()));
    expect(queryOptions.BuildSourceBuild?.skip).toBe(true);
    expect(
      screen.queryByRole("button", { name: "Rebuild and deploy" }),
    ).toBeNull();
  });

  it.each([
    ["a newer deploy exists", { latest: "dep-10" }],
    ["the build did not fail", { buildStatus: "succeeded" }],
    ["the build is another Build Source's", { buildSource: "bds-2" }],
  ])("offers nothing when %s", (_why, over) => {
    answers(over);
    render(view(failed(), linked()));
    expect(notices()).toEqual([
      "build bld-9 failed" +
        "Read our docs for common ways to troubleshoot your deploy.",
    ]);
  });

  it("offers nothing until the Build Source and the build have been read", () => {
    queryData.Deploys = { deploys: [{ id: "dep-9" }] };
    render(view(failed(), linked()));
    expect(
      screen.queryByRole("button", { name: "Rebuild and deploy" }),
    ).toBeNull();
    answers();
    render(
      <ServiceBaseProvider value="/services">
        <DeployNotices
          serviceId="srv-1"
          deploy={failed()}
          service={linked()}
          ownerId="tea-1"
          buildSource={null}
        />
      </ServiceBaseProvider>,
    );
    expect(
      screen.queryByRole("button", { name: "Rebuild and deploy" }),
    ).toBeNull();
  });

  it("disables the button with the role's reason for a member who may not trigger builds", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "VIEWER", canCreate: false }),
    );
    answers();
    const user = userEvent.setup();
    render(view(failed(), linked()));
    expect(button()).toBeDisabled();
    await user.hover(button().parentElement!);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(CREATE_REASON);
    await user.click(button());
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("disables the button with the pipeline-minutes notice while the minutes are spent", async () => {
    vi.mocked(usePipelineMinutesExceeded).mockReturnValue(true);
    answers();
    const user = userEvent.setup();
    render(view(failed(), linked()));
    expect(button()).toBeDisabled();
    await user.hover(button().parentElement!);
    const notice = await screen.findByRole("tooltip");
    expect(notice).toHaveTextContent(
      "You’ve used up the maximum number of pipeline minutes specified by your spend limit.Learn more.",
    );
    expect(
      within(notice).getByRole("link", { name: "pipeline minutes" }),
    ).toHaveAttribute("href", "/workspace/settings#build-pipeline");
  });

  it("opens the dialog for the Build Source, from this service", async () => {
    answers();
    const user = userEvent.setup();
    render(view(failed(), linked()));
    expect(dialog.props).toMatchObject({ open: false });
    await user.click(button());
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    expect(dialog.props).toMatchObject({
      open: true,
      buildSourceId: "bds-1",
      buildSourceName: "shared-api",
      ownerId: "tea-1",
      currentServiceId: "srv-1",
    });
  });

  it("follows this service's new deploy when the dialog closes", async () => {
    answers();
    const user = userEvent.setup();
    render(view(failed(), linked()));
    await user.click(button());
    act(() =>
      dialog.props!.onClose({
        "srv-1": { status: "started", deployId: "dep-10" },
        "srv-2": { status: "notStarted", reason: "suspended" },
      }),
    );
    expect(navigate).toHaveBeenCalledWith({
      to: "/services/$serviceId/deploys/$deployId",
      params: { serviceId: "srv-1", deployId: "dep-10" },
    });
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("stays on the page when this service's deploy did not start", async () => {
    answers();
    const user = userEvent.setup();
    render(view(failed(), linked()));
    await user.click(button());
    act(() =>
      dialog.props!.onClose({
        "srv-1": { status: "notStarted", reason: "unknown" },
        "srv-2": { status: "started", deployId: "dep-11" },
      }),
    );
    expect(navigate).not.toHaveBeenCalled();
    expect(screen.queryByRole("dialog")).toBeNull();
    // Still the latest failed deploy: the entry is there to try again.
    expect(button()).toBeEnabled();
  });

  it("keeps the entry and its dialog while the dialog is open, though a newer deploy has started", async () => {
    answers();
    const user = userEvent.setup();
    const page = render(view(failed(), linked()));
    await user.click(button());
    // The run opened this service's next deploy: this one is no longer latest.
    answers({ latest: "dep-10" });
    page.rerender(view(failed(), linked()));
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    expect(dialog.props).toMatchObject({ open: true, buildSourceId: "bds-1" });

    act(() => dialog.props!.onClose({}));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(
      screen.queryByRole("button", { name: "Rebuild and deploy" }),
    ).toBeNull();
    expect(navigate).not.toHaveBeenCalled();
  });

  it("does not carry an open dialog over to another deploy's page", async () => {
    answers();
    const user = userEvent.setup();
    const page = render(view(failed(), linked()));
    await user.click(button());
    // The same component now shows an older failed deploy of the service.
    page.rerender(view(failed({ id: "dep-8" }), linked()));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(
      screen.queryByRole("button", { name: "Rebuild and deploy" }),
    ).toBeNull();
  });

  it("follows a static site's deploy under its own base", async () => {
    answers();
    const user = userEvent.setup();
    render(view(failed(), linked(), "/static"));
    await user.click(button());
    act(() =>
      dialog.props!.onClose({
        "srv-1": { status: "started", deployId: "dep-10" },
      }),
    );
    expect(navigate).toHaveBeenCalledWith({
      to: "/static/$serviceId/deploys/$deployId",
      params: { serviceId: "srv-1", deployId: "dep-10" },
    });
  });

  it("reads in Chinese", async () => {
    await i18n.changeLanguage("zh");
    try {
      answers();
      render(view(failed(), linked()));
      const list = within(screen.getByRole("region"));
      expect(list.getAllByRole("listitem")[1]).toHaveTextContent(
        "此部署的构建来自构建源 shared-api。" +
          "重新构建最新提交，并将其部署到此服务和其他关联服务。" +
          "重新构建并部署",
      );
    } finally {
      await i18n.changeLanguage("en");
    }
  });
});

// w1/m762: a deploy a person canceled says who, in Render's forms: "Canceled
// by you" to that person, their avatar and email to anyone else, "via API"
// for a key.
describe("the canceler entry", () => {
  const gravatar = stubGravatar();
  const bob = { email: "bob@example.com", avatarURL: null };
  const canceled = (over: Partial<DeployView> = {}) =>
    deploy({ status: "canceled", ...over });
  const monogram = (container: HTMLElement) =>
    container.querySelector('[data-slot="monogram"]');
  // Each entry as it reads: the monogram's letter is decoration.
  const entries = () =>
    screen.getAllByRole("listitem").map((li) => {
      const read = li.cloneNode(true) as Element;
      read.querySelectorAll('[aria-hidden="true"]').forEach((n) => n.remove());
      return read.textContent;
    });

  it("says 'Canceled by you' to the person who canceled it, with no avatar", () => {
    const { container } = renderNotices(
      canceled({ canceledBy: { email: "Me@Example.com", avatarURL: null } }),
    );
    expect(entries()).toEqual(["Canceled by you"]);
    expect(monogram(container)).toBeNull();
    expect(gravatar.probes).toEqual([]);
  });

  it("adds 'via API' when the person used an API key", () => {
    renderNotices(
      canceled({
        canceledBy: { email: "me@example.com", avatarURL: null },
        canceledWithApiKey: true,
      }),
    );
    expect(entries()).toEqual(["Canceled by you via API"]);
    cleanup();
    renderNotices(canceled({ canceledBy: bob, canceledWithApiKey: true }));
    expect(entries()).toEqual(["Canceled by bob@example.com via API"]);
  });

  it("shows another member's upload and email", () => {
    const { container } = renderNotices(
      canceled({
        canceledBy: { email: "bob@example.com", avatarURL: "/v1/avatars/b1" },
      }),
    );
    expect(entries()).toEqual(["Canceled by bob@example.com"]);
    const img = screen.getByRole("img", {
      name: "User-uploaded Avatar for bob@example.com",
    });
    expect(img).toHaveAttribute("src", "https://api.bex.test/v1/avatars/b1");
    expect(gravatar.probes).toEqual([]);
    expect(monogram(container)).toBeNull();
    const user = screen.getByTestId("deploy-canceled-by-user");
    expect(within(user).getByText("bob@example.com")).toHaveAttribute(
      "title",
      "bob@example.com",
    );
  });

  it("shows their Gravatar when the email has one", async () => {
    gravatar.answer(true);
    renderNotices(canceled({ canceledBy: bob }));
    expect(
      await screen.findByRole("img", { name: "Gravatar for bob@example.com" }),
    ).toBeInTheDocument();
    expect(gravatar.probes).toHaveLength(1);
  });

  it("shows their monogram when they have no Gravatar, at 20 px", async () => {
    const { container } = renderNotices(canceled({ canceledBy: bob }));
    await act(async () => {});
    expect(gravatar.probes).toHaveLength(1);
    expect(monogram(container)).toHaveTextContent("B");
    expect(monogram(container)).toHaveClass("size-5");
  });

  it("has no entry for a cancel that names nobody, and keeps a supersede's", () => {
    const { container } = renderNotices(canceled({ canceledWithApiKey: true }));
    expect(container).toBeEmptyDOMElement();
    cleanup();
    renderNotices(
      canceled({
        cancelReason: "Superseded by dep-d4newer",
        cancelReasonTemplate: {
          code: "superseded_by",
          params: { deploy: "dep-d4newer" },
          parts: [],
          remainder: "",
        },
      }),
    );
    expect(entries()).toEqual(["Superseded by dep-d4newer"]);
  });

  it("puts the person where Render does, after the sync the deploy came from", () => {
    renderNotices(
      canceled({ trigger: "blueprint", blueprintId: "exs-a", canceledBy: bob }),
    );
    expect(entries()).toEqual([
      "Synced from exs-a",
      "Canceled by bob@example.com",
    ]);
  });

  it("words each form in every language, the person where the language puts them", async () => {
    const want: Record<string, [string, string]> = {
      de: [
        "Von dir abgebrochen",
        "Abgebrochen von bob@example.com über die API",
      ],
      es: ["Cancelado por ti", "Cancelado por bob@example.com mediante la API"],
      ja: ["あなたがキャンセル", "bob@example.com が API 経由でキャンセル"],
      ko: ["내가 취소함", "bob@example.com님이 API로 취소함"],
      pt: ["Cancelado por você", "Cancelado por bob@example.com via API"],
      ru: ["Отменён вами", "Отменён пользователем bob@example.com через API"],
      zh: ["已由你取消", "已由 bob@example.com 通过 API 取消"],
    };
    try {
      for (const [lang, [you, other]] of Object.entries(want)) {
        await switchLanguage(lang);
        renderNotices(
          canceled({ canceledBy: { email: viewer.email, avatarURL: null } }),
        );
        renderNotices(canceled({ canceledBy: bob, canceledWithApiKey: true }));
        expect(entries()).toEqual([you, other]);
        cleanup();
      }
    } finally {
      await i18n.changeLanguage("en");
    }
  });
});
