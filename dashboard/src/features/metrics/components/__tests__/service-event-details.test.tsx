import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  act,
  cleanup,
  render,
  renderHook,
  screen,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import i18n from "@/i18n/init";
import { useTranslations } from "@/common/hooks/use-translations";
import type { ServiceEventView } from "@/features/events/hooks/use-service-events";
import type { ServiceBase } from "@/features/services/lib/service-base";
import type { ServiceView } from "@/features/services/types";
import {
  AutoscalingDirection,
  AutoscalingResource,
} from "@/graphql/definitions";
import { SUPPORTED_LANGUAGES } from "@/i18n/config";
import { EventTimelinePanel } from "../event-timeline-panel";
import { serviceEventDetails } from "../service-event-details";
import {
  useSelectedDeploy,
  type SelectedDeployState,
  type SelectedDeployView,
} from "../../hooks/use-selected-deploy";
import type { ChartEventMarker } from "../../lib/chart-events";

const mockUseQuery = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useQuery: (...args: unknown[]) => mockUseQuery(...args),
}));

vi.mock("@/common/hooks/use-viewer-email", async (importOriginal) => {
  const actual =
    await importOriginal<typeof import("@/common/hooks/use-viewer-email")>();
  return { ...actual, useViewerEmail: () => "me@example.com" };
});

vi.mock("@tanstack/react-router", async (importOriginal) => {
  const actual =
    await importOriginal<typeof import("@tanstack/react-router")>();
  const { PlainLink } = await import("@/test/mocks/router-link");
  return {
    ...actual,
    Link: ({
      search,
      to,
      params,
      hash,
      ...rest
    }: {
      to: string;
      params?: Record<string, string>;
      hash?: string;
      search?: Record<string, unknown>;
      [key: string]: unknown;
    }) => {
      if (search && typeof search === "object") {
        const qs = new URLSearchParams(
          Object.entries(search)
            .filter(([, v]) => v != null)
            .map(([k, v]) => [k, String(v)]),
        ).toString();
        const path = Object.entries(params ?? {}).reduce(
          (built, [key, value]) => built.replace(`$${key}`, value),
          to,
        );
        const href = `${path}${qs ? `?${qs}` : ""}${hash ? `#${hash}` : ""}`;
        return <a {...rest} href={href} />;
      }
      return <PlainLink to={to} params={params} hash={hash} {...rest} />;
    },
  };
});

const AT = "2026-12-12T10:30:00.000Z";
const SKIP_PHRASE_DOCS_URL =
  "https://bex.co/docs/platform/github-integration#deploy-and-enable-automatic-updates";
const WEB_SERVICE = {
  type: "web_service",
  slug: "my-web",
  plan: "standard",
  repo: "https://github.com/acme/web",
} as Pick<ServiceView, "type" | "slug" | "plan" | "repo">;

const PLANS: Record<string, string> = {
  starter: "Starter",
  standard: "Standard",
  pro: "Pro",
};

function makeEvent(
  type: string,
  details: Partial<NonNullable<ServiceEventView["details"]>> = {},
): ServiceEventView {
  return {
    __typename: "ServiceEvent",
    id: `evt-${type}`,
    type,
    timestamp: AT,
    cursor: null,
    details: {
      __typename: "ServiceEventDetails",
      ...details,
    } as ServiceEventView["details"],
  };
}

function makeDeploy(
  overrides: Partial<SelectedDeployView> = {},
): SelectedDeployView {
  return {
    __typename: "Deploy",
    id: "dep-1",
    status: "live",
    trigger: "manual",
    image: null,
    imageSha: null,
    rollbackOf: null,
    buildAvailable: true,
    runtimeChanged: false,
    settingsAvailable: true,
    buildId: null,
    commitId: "abcdef1234567890",
    commitMessage: "Fix health check timeout",
    commitCreatedAt: null,
    createdAt: AT,
    updatedAt: AT,
    startedAt: AT,
    finishedAt: AT,
    preDeployStatus: null,
    initialDeployHookStatus: null,
    initialDeployHookFinishedAt: null,
    failureReason: null,
    cancelReason: null,
    stallReason: null,
    clearCache: false,
    isTransitionToFreeTier: false,
    blueprintId: null,
    blueprintSyncId: null,
    timedOutSeconds: null,
    reservedPort: null,
    triggerDetails: null,
    canceledBy: null,
    canceledWithApiKey: false,
    failureReasonTemplate: null,
    stallReasonTemplate: null,
    cancelReasonTemplate: null,
    ...overrides,
  } as SelectedDeployView;
}

function SelectedEventHost({
  event,
  service = WEB_SERVICE,
  base = "/services",
  viewerEmail = "me@example.com",
  deployState,
}: {
  event: ServiceEventView;
  service?: Pick<ServiceView, "type" | "slug" | "plan" | "repo"> | null;
  base?: ServiceBase;
  viewerEmail?: string | null;
  deployState?: SelectedDeployState;
}) {
  const { t, i18n: activeI18n } = useTranslations();
  const marker: ChartEventMarker = {
    id: event.id,
    time: Date.parse(event.timestamp ?? AT),
    kind: "info",
    labelKey: "metrics.eventsChanged",
  };
  return (
    <EventTimelinePanel
      markers={[marker]}
      loading={false}
      quiet="quiet"
      selectedTime={marker.time}
      onSelect={() => {}}
      details={() =>
        serviceEventDetails(event, {
          t,
          language: activeI18n.language,
          serviceId: "srv-1",
          base,
          service,
          viewerEmail,
          deployState,
          planName: (id) => PLANS[id] ?? id,
        })
      }
    />
  );
}

beforeEach(() => {
  mockUseQuery.mockReset();
});

afterEach(async () => {
  cleanup();
  if (i18n.language !== "en") {
    await i18n.changeLanguage("en");
  }
});

describe("serviceEventDetails", () => {
  describe("deploy_started and deploy_ended", () => {
    it("renders Live badge, hides Rollback, shows commit link+message and copyable Deploy ID", async () => {
      const writeText = vi.fn().mockResolvedValue(undefined);
      Object.defineProperty(navigator, "clipboard", {
        value: { writeText },
        configurable: true,
      });

      const event = makeEvent("deploy_ended", {
        deployId: "dep-1",
        deployStatus: "succeeded",
      });
      render(
        <SelectedEventHost
          event={event}
          deployState={{
            state: "loaded",
            deploy: makeDeploy({ status: "live" }),
          }}
        />,
      );

      expect(screen.getByText("Live")).toBeVisible();
      expect(
        screen.getByRole("link", { name: "View deploy logs" }),
      ).toHaveAttribute("href", "/services/srv-1/deploys/dep-1");
      expect(screen.queryByRole("link", { name: "Rollback" })).toBeNull();
      expect(screen.queryByRole("button", { name: "Rollback" })).toBeNull();

      const commitLink = screen.getByRole("link", { name: "abcdef1" });
      expect(commitLink).toHaveAttribute(
        "href",
        "https://github.com/acme/web/commit/abcdef1234567890",
      );
      expect(screen.getByText("Fix health check timeout")).toBeVisible();

      expect(screen.getByText("dep-1")).toBeVisible();
      await userEvent.click(
        screen.getByRole("button", { name: "Copy deploy ID" }),
      );
      expect(writeText).toHaveBeenCalledWith("dep-1");
    });

    it("renders Previously live with enabled Rollback link (including /static base) and disables Rollback when buildAvailable is false", () => {
      const event = makeEvent("deploy_ended", {
        deployId: "dep-2",
        deployStatus: "succeeded",
      });
      const { rerender } = render(
        <SelectedEventHost
          event={event}
          base="/static"
          service={{ ...WEB_SERVICE, type: "static_site" }}
          deployState={{
            state: "loaded",
            deploy: makeDeploy({
              id: "dep-2",
              status: "deactivated",
              buildAvailable: true,
            }),
          }}
        />,
      );

      expect(screen.getByText("Previously live")).toBeVisible();
      const rollback = screen.getByRole("link", { name: "Rollback" });
      expect(rollback).toHaveAttribute(
        "href",
        "/static/srv-1/deploys/dep-2/rollback",
      );
      expect(rollback).toHaveAttribute("target", "_blank");

      rerender(
        <SelectedEventHost
          event={event}
          deployState={{
            state: "loaded",
            deploy: makeDeploy({
              id: "dep-2",
              status: "deactivated",
              buildAvailable: false,
            }),
          }}
        />,
      );
      expect(screen.getByRole("button", { name: "Rollback" })).toBeDisabled();

      // A deploy built for another runtime, as Render's events page disables
      // Rollback for ROLLBACK_UNSUPPORTED_RUNTIME_CHANGE (w41/m5).
      rerender(
        <SelectedEventHost
          event={event}
          deployState={{
            state: "loaded",
            deploy: makeDeploy({
              id: "dep-2",
              status: "deactivated",
              buildAvailable: true,
              runtimeChanged: true,
            }),
          }}
        />,
      );
      expect(screen.getByRole("button", { name: "Rollback" })).toBeDisabled();
      expect(screen.queryByRole("link", { name: "Rollback" })).toBeNull();

      // Cron jobs never offer Rollback.
      rerender(
        <SelectedEventHost
          event={event}
          service={{ ...WEB_SERVICE, type: "cron_job" }}
          deployState={{
            state: "loaded",
            deploy: makeDeploy({
              id: "dep-2",
              status: "deactivated",
              buildAvailable: true,
            }),
          }}
        />,
      );
      expect(screen.queryByRole("link", { name: "Rollback" })).toBeNull();
      expect(screen.queryByRole("button", { name: "Rollback" })).toBeNull();
    });

    it("renders Failed badge, disabled Rollback, failure reason, and external image SHA source", () => {
      const event = makeEvent("deploy_ended", {
        deployId: "dep-fail",
        deployStatus: "failed",
        fullDeployStatus: "update_failed",
      });
      render(
        <SelectedEventHost
          event={event}
          deployState={{
            state: "loaded",
            deploy: makeDeploy({
              id: "dep-fail",
              status: "update_failed",
              commitId: null,
              commitMessage: null,
              image: "ghcr.io/acme/web:v1.2.3",
              imageSha: "sha256:9f86d081884c7d659a2feaa0c55ad015",
              failureReason: "Port scan timed out",
            }),
          }}
        />,
      );

      expect(screen.getByText("Failed")).toBeVisible();
      expect(screen.getByRole("button", { name: "Rollback" })).toBeDisabled();
      expect(screen.getByText("Port scan timed out")).toBeVisible();
      expect(screen.getByText("9f86d08")).toHaveAttribute(
        "title",
        "sha256:9f86d081884c7d659a2feaa0c55ad015",
      );
      expect(screen.getByText("v1.2.3")).toBeVisible();
    });

    it("falls back to structured reason.failure when failureReason text is absent", () => {
      const event = makeEvent("deploy_ended", {
        deployId: "dep-oom",
        deployStatus: "failed",
        reason: {
          __typename: "BuildDeployEndReason",
          buildFailed: null,
          newBuild: null,
          newDeploy: null,
          canceledBy: null,
          canceledWithApiKey: false,
          failure: {
            __typename: "FailureReason",
            earlyExit: null,
            evicted: null,
            evictionReason: null,
            nonZeroExit: null,
            timedOutSeconds: 600,
            oomKilled: null,
          },
        },
      });
      render(
        <SelectedEventHost event={event} deployState={{ state: "idle" }} />,
      );
      expect(screen.getByText("Timed out after 600 seconds.")).toBeVisible();
    });

    it("names a rollout's non-zero exit, which reads no earlyExit as on Render (w37/058)", () => {
      const event = makeEvent("deploy_ended", {
        deployId: "dep-crash",
        deployStatus: "failed",
        reason: {
          __typename: "BuildDeployEndReason",
          buildFailed: null,
          newBuild: null,
          newDeploy: null,
          canceledBy: null,
          canceledWithApiKey: false,
          failure: {
            __typename: "FailureReason",
            earlyExit: null,
            evicted: false,
            evictionReason: null,
            nonZeroExit: 1,
            timedOutSeconds: null,
            oomKilled: null,
          },
        },
      });
      render(
        <SelectedEventHost event={event} deployState={{ state: "idle" }} />,
      );
      expect(
        screen.getByText(
          "The instance's process exited with status 1 and was restarted.",
        ),
      ).toBeVisible();
      expect(screen.queryByText(/expected to keep running/)).toBeNull();
    });

    it("words a build-failed deploy's fallback by its build's exit, not an instance's (w6/396)", () => {
      const reason = (nonZeroExit: number | null, id: string) => ({
        __typename: "BuildDeployEndReason" as const,
        buildFailed: { __typename: "BuildDeployEndReasonId" as const, id },
        newBuild: null,
        newDeploy: null,
        canceledBy: null,
        canceledWithApiKey: false,
        failure: {
          __typename: "FailureReason" as const,
          earlyExit: null,
          evicted: false,
          evictionReason: null,
          nonZeroExit,
          timedOutSeconds: null,
          oomKilled: null,
        },
      });
      const exited = makeEvent("deploy_ended", {
        deployId: "dep-build",
        deployStatus: "failed",
        reason: reason(1, "Exited with status 1"),
      });
      const { rerender } = render(
        <SelectedEventHost event={exited} deployState={{ state: "idle" }} />,
      );
      expect(
        screen.getByText("Exited with status 1 while building your code."),
      ).toBeVisible();
      expect(screen.queryByText(/instance's process/)).toBeNull();

      const unknown = makeEvent("deploy_ended", {
        deployId: "dep-build",
        deployStatus: "failed",
        reason: reason(null, "Cause of failure could not be determined"),
      });
      rerender(
        <SelectedEventHost event={unknown} deployState={{ state: "idle" }} />,
      );
      expect(
        screen.getByText(
          "The build failed, and the cause of failure could not be determined.",
        ),
      ).toBeVisible();
    });

    it("renders Canceled badge, disabled Rollback, and cancel reasons (user/API, superseded deploy, newBuild)", () => {
      const canceledByUser = makeEvent("deploy_ended", {
        deployId: "dep-c1",
        deployStatus: "canceled",
      });
      const { rerender } = render(
        <SelectedEventHost
          event={canceledByUser}
          deployState={{
            state: "loaded",
            deploy: makeDeploy({
              id: "dep-c1",
              status: "canceled",
              canceledBy: {
                __typename: "EventUser",
                id: "usr-2",
                email: "alice@example.com",
                avatarDownload: null,
              },
              canceledWithApiKey: true,
            }),
          }}
        />,
      );
      expect(screen.getByText("Canceled")).toBeVisible();
      expect(screen.getByRole("button", { name: "Rollback" })).toBeDisabled();
      expect(screen.getByText(/alice@example\.com/)).toBeVisible();

      // Superseded by a newer deploy via structured reason.newDeploy.
      const superseded = makeEvent("deploy_ended", {
        deployId: "dep-c2",
        deployStatus: "canceled",
        reason: {
          __typename: "BuildDeployEndReason",
          buildFailed: null,
          newBuild: null,
          newDeploy: { __typename: "BuildDeployEndReasonId", id: "dep-new" },
          failure: null,
          canceledBy: null,
          canceledWithApiKey: false,
        },
      });
      rerender(
        <SelectedEventHost
          event={superseded}
          deployState={{
            state: "loaded",
            deploy: makeDeploy({ id: "dep-c2", status: "canceled" }),
          }}
        />,
      );
      expect(screen.getByRole("link", { name: "dep-new" })).toHaveAttribute(
        "href",
        "/services/srv-1/deploys/dep-new",
      );

      // Superseded by a new build.
      const supersededBuild = makeEvent("deploy_ended", {
        deployId: "dep-c3",
        deployStatus: "canceled",
        reason: {
          __typename: "BuildDeployEndReason",
          buildFailed: null,
          newBuild: { __typename: "BuildDeployEndReasonId", id: "bld-9" },
          newDeploy: null,
          failure: null,
          canceledBy: null,
          canceledWithApiKey: false,
        },
      });
      rerender(
        <SelectedEventHost
          event={supersededBuild}
          deployState={{
            state: "loaded",
            deploy: makeDeploy({ id: "dep-c3", status: "canceled" }),
          }}
        />,
      );
      expect(screen.getByText("bld-9")).toBeVisible();
    });

    it("renders In-progress badge on open deploy_started, all trigger variants with (build cache cleared), and deploy load error notice", () => {
      const manual = makeEvent("deploy_started", {
        deployId: "dep-open",
        trigger: {
          __typename: "DeployTrigger",
          firstBuild: false,
          envUpdated: false,
          manual: true,
          deployedByRender: false,
          clearCache: true,
          rollback: false,
          rollbackTargetDeployId: null,
          newCommit: null,
          updatedProperty: null,
          deployHook: false,
          withApiKey: false,
          userAgent: null,
          user: {
            __typename: "EventUser",
            id: "usr-me",
            email: "me@example.com",
            avatarDownload: null,
          },
        },
      });
      const { rerender } = render(
        <SelectedEventHost
          event={manual}
          deployState={{
            state: "loaded",
            deploy: makeDeploy({ id: "dep-open", status: "build_in_progress" }),
          }}
        />,
      );
      expect(screen.getByText("In-progress")).toBeVisible();
      expect(screen.getByRole("button", { name: "Rollback" })).toBeDisabled();
      expect(
        screen.getByText("Manually triggered by you via Dashboard"),
      ).toBeVisible();
      expect(screen.getByText("(build cache cleared)")).toBeVisible();

      // Rollback trigger + error notice on failed deploy hydration.
      const rollback = makeEvent("deploy_started", {
        deployId: "dep-rb",
        trigger: {
          __typename: "DeployTrigger",
          firstBuild: false,
          envUpdated: false,
          manual: false,
          deployedByRender: false,
          clearCache: false,
          rollback: true,
          rollbackTargetDeployId: "dep-prev",
          newCommit: null,
          updatedProperty: null,
          deployHook: false,
          withApiKey: false,
          userAgent: null,
          user: null,
        },
      });
      rerender(
        <SelectedEventHost event={rollback} deployState={{ state: "error" }} />,
      );
      expect(screen.getByRole("link", { name: "dep-prev" })).toHaveAttribute(
        "href",
        "/services/srv-1/deploys/dep-prev",
      );
      expect(
        screen.getByText(
          "Couldn't load the commit, trigger, and reason for this deploy.",
        ),
      ).toBeVisible();

      // System trigger (firstBuild) reads "Deploy started".
      const first = makeEvent("deploy_started", {
        deployId: "dep-1st",
        trigger: {
          __typename: "DeployTrigger",
          firstBuild: true,
          envUpdated: false,
          manual: false,
          deployedByRender: false,
          clearCache: false,
          rollback: false,
          rollbackTargetDeployId: null,
          newCommit: null,
          updatedProperty: null,
          deployHook: false,
          withApiKey: false,
          userAgent: null,
          user: null,
        },
      });
      rerender(
        <SelectedEventHost event={first} deployState={{ state: "idle" }} />,
      );
      expect(screen.getByText("Deploy started")).toBeVisible();
    });
  });

  describe("runtime, maintenance, scaling, git, suspender, and disk events", () => {
    it("renders server_available About text", () => {
      render(<SelectedEventHost event={makeEvent("server_available")} />);
      expect(screen.getByText("About")).toBeVisible();
      expect(
        screen.getByText(
          "Recently failed instances are now reporting healthy.",
        ),
      ).toBeVisible();
    });

    it("renders server_failed View app logs, Filter metrics, unlabelled reason, and OOM 15s sampling note", () => {
      const oom = makeEvent("server_failed", {
        instanceId: "srv-1-abcde",
        reasonCode: "oom_killed",
        memoryLimit: "512Mi",
      });
      const { rerender } = render(<SelectedEventHost event={oom} />);

      const logs = screen.getByRole("link", { name: "View app logs" });
      expect(logs).toHaveAttribute("target", "_blank");
      expect(logs.getAttribute("href")).toContain("/services/srv-1/logs?");
      expect(logs.getAttribute("href")).toContain("instance=srv-1-abcde");
      expect(logs.getAttribute("href")).toContain(
        "rangeStart=2026-12-12T09%3A30%3A00.000Z",
      );
      expect(logs.getAttribute("href")).toContain(
        "rangeEnd=2026-12-12T10%3A31%3A00.000Z",
      );

      const metrics = screen.getByRole("link", { name: "Filter metrics" });
      expect(metrics).toHaveAttribute("target", "_blank");
      expect(metrics.getAttribute("href")).toContain(
        "/services/srv-1/metrics?",
      );
      expect(metrics.getAttribute("href")).toContain("i=my-web-abcde");
      expect(metrics.getAttribute("href")).toContain(
        "rangeEnd=2026-12-12T10%3A45%3A00.000Z",
      );

      expect(
        screen.getByText(/Our charts sample data every 15 seconds\./),
      ).toBeVisible();
      // Unlabelled: no <dt> element in the details area.
      expect(document.querySelector("dt")).toBeNull();

      // Absent or service-level instanceId omits per-instance debug links and non-OOM omits the sampling note.
      const evicted = makeEvent("server_failed", {
        instanceId: "srv-1",
        reasonCode: "evicted",
        evictionReason:
          "Size of ephemeral filesystem exceeded the limit of 1GB.",
      });
      rerender(<SelectedEventHost event={evicted} />);
      expect(screen.queryByRole("link", { name: "View app logs" })).toBeNull();
      expect(screen.queryByRole("link", { name: "Filter metrics" })).toBeNull();
      expect(
        screen.getByText(
          /Size of ephemeral filesystem exceeded the limit of 1GB\./,
        ),
      ).toBeVisible();
      expect(
        screen.queryByText(/Our charts sample data every 15 seconds\./),
      ).toBeNull();
    });

    it.each(["zero_downtime_redeploy_started", "zero_downtime_redeploy_ended"])(
      "renders %s About text with bex branding",
      (type) => {
        render(<SelectedEventHost event={makeEvent(type)} />);
        expect(screen.getByText("About")).toBeVisible();
        expect(
          screen.getByText(
            "bex periodically runs zero-downtime maintenance to ensure platform reliability.",
          ),
        ).toBeVisible();
      },
    );

    it("renders plan_changed From/To names and shows Update compute plan only when matching current plan", () => {
      const matched = makeEvent("plan_changed", {
        planFrom: "starter",
        planTo: "standard",
      });
      const { rerender } = render(<SelectedEventHost event={matched} />);
      expect(screen.getByText("Starter")).toBeVisible();
      expect(screen.getByText("Standard")).toBeVisible();
      const update = screen.getByRole("link", { name: "Update compute plan" });
      expect(update).toHaveAttribute("href", "/services/srv-1/compute");
      expect(update).toHaveAttribute("target", "_blank");

      const older = makeEvent("plan_changed", {
        planFrom: "starter",
        planTo: "pro",
      });
      rerender(<SelectedEventHost event={older} />);
      expect(screen.getByText("Pro")).toBeVisible();
      expect(
        screen.queryByRole("link", { name: "Update compute plan" }),
      ).toBeNull();
    });

    it("renders commit_ignored Skipped Commit link and an About that links skip phrase to the docs", () => {
      const event = makeEvent("commit_ignored", {
        commitId: "deadbeef123456",
        commitUrl: "https://github.com/acme/web/commit/deadbeef123456",
      });
      render(<SelectedEventHost event={event} />);
      expect(screen.getByText("Skipped Commit")).toBeVisible();
      expect(screen.getByRole("link", { name: "deadbee" })).toHaveAttribute(
        "href",
        "https://github.com/acme/web/commit/deadbeef123456",
      );
      const skipPhrase = screen.getByRole("link", { name: "skip phrase" });
      expect(skipPhrase).toHaveAttribute("href", SKIP_PHRASE_DOCS_URL);
      expect(skipPhrase).toHaveAttribute("target", "_blank");
      expect(skipPhrase.parentElement).toHaveTextContent(
        "A skip phrase was found in the commit message, so this commit was not deployed.",
      );
    });

    it.each(SUPPORTED_LANGUAGES)(
      "links commit_ignored's skip phrase to the docs inside the %s sentence (w2/147)",
      async (language) => {
        await i18n.changeLanguage(language);
        render(<SelectedEventHost event={makeEvent("commit_ignored")} />);
        const words = i18n.t("metrics.eventDetailCommitIgnoredSkipPhrase");
        const skipPhrase = screen.getByRole("link", { name: words });
        expect(skipPhrase).toHaveAttribute("href", SKIP_PHRASE_DOCS_URL);
        expect(skipPhrase.parentElement).toHaveTextContent(
          i18n.t("metrics.eventDetailCommitIgnoredAbout", { link: words }),
        );
        expect(skipPhrase.parentElement!.textContent).not.toMatch(/[{}]/);
      },
    );

    it("renders maintenance_mode_uri_updated and maintenance_mode_enabled with #maintenance links", () => {
      const uriEvent = makeEvent("maintenance_mode_uri_updated", {
        fromURI: "https://status.example.com/old",
        toURI: "https://status.example.com/new",
      });
      const { rerender } = render(<SelectedEventHost event={uriEvent} />);
      const manage = screen.getByRole("link", { name: "Manage settings" });
      expect(manage).toHaveAttribute(
        "href",
        "/services/srv-1/settings#maintenance",
      );
      expect(
        screen.getByRole("link", { name: "https://status.example.com/old" }),
      ).toHaveAttribute("target", "_blank");
      expect(
        screen.getByRole("link", { name: "https://status.example.com/new" }),
      ).toHaveAttribute("target", "_blank");

      rerender(
        <SelectedEventHost
          event={makeEvent("maintenance_mode_enabled", {
            maintenanceEnabled: true,
          })}
        />,
      );
      expect(
        screen.getByRole("link", { name: "Manage settings" }),
      ).toHaveAttribute("href", "/services/srv-1/settings#maintenance");
      expect(document.querySelector("dt")).toBeNull();
    });

    it("renders autoscaling_started and autoscaling_ended with CPU/memory/below-target reasons", () => {
      const cpuUp = makeEvent("autoscaling_started", {
        fromInstances: 1,
        toInstances: 3,
        currentCPU: 92,
        targetCPU: 80,
      });
      const { rerender } = render(<SelectedEventHost event={cpuUp} />);
      expect(
        screen.getByRole("link", { name: "Manage settings" }),
      ).toHaveAttribute("href", "/services/srv-1/compute#autoscaling");
      expect(screen.getByText("1 instance")).toBeVisible();
      expect(screen.getByText("3 instances")).toBeVisible();
      expect(screen.getByText("CPU above target")).toBeVisible();

      rerender(
        <SelectedEventHost
          event={makeEvent("autoscaling_started", {
            fromInstances: 2,
            toInstances: 4,
            currentMemory: 88,
            targetMemory: 75,
          })}
        />,
      );
      expect(screen.getByText("Memory above target")).toBeVisible();

      rerender(
        <SelectedEventHost
          event={makeEvent("autoscaling_started", {
            fromInstances: 3,
            toInstances: 1,
            currentCPU: 20,
            targetCPU: 80,
            currentMemory: 30,
            targetMemory: 75,
          })}
        />,
      );
      expect(screen.getByText("All metrics below target")).toBeVisible();

      // autoscaling_ended with Render's typed autoscalingReason renders Reason
      // for CPU above target, Memory above target, and All metrics below target
      // (w37/034), without needing currentCPU/targetCPU on autoscaling_ended.
      rerender(
        <SelectedEventHost
          event={makeEvent("autoscaling_ended", {
            fromInstances: 1,
            toInstances: 3,
            autoscalingReason: {
              __typename: "AutoscalingReason",
              direction: AutoscalingDirection.AboveTarget,
              resource: AutoscalingResource.Cpu,
            },
          })}
        />,
      );
      expect(screen.getByText("Reason")).toBeVisible();
      expect(screen.getByText("CPU above target")).toBeVisible();
      expect(screen.getByText("1 instance")).toBeVisible();
      expect(screen.getByText("3 instances")).toBeVisible();

      rerender(
        <SelectedEventHost
          event={makeEvent("autoscaling_ended", {
            fromInstances: 2,
            toInstances: 4,
            autoscalingReason: {
              __typename: "AutoscalingReason",
              direction: AutoscalingDirection.AboveTarget,
              resource: AutoscalingResource.Memory,
            },
          })}
        />,
      );
      expect(screen.getByText("Reason")).toBeVisible();
      expect(screen.getByText("Memory above target")).toBeVisible();

      rerender(
        <SelectedEventHost
          event={makeEvent("autoscaling_ended", {
            fromInstances: 3,
            toInstances: 1,
            autoscalingReason: {
              __typename: "AutoscalingReason",
              direction: AutoscalingDirection.BelowTarget,
              resource: AutoscalingResource.AllMetrics,
            },
          })}
        />,
      );
      expect(screen.getByText("Reason")).toBeVisible();
      expect(screen.getByText("All metrics below target")).toBeVisible();

      // Explicit UNKNOWN / unmapped autoscalingReason omits Reason without
      // falling back to raw utilization fields.
      rerender(
        <SelectedEventHost
          event={makeEvent("autoscaling_ended", {
            fromInstances: 1,
            toInstances: 3,
            currentCPU: 95,
            targetCPU: 80,
            autoscalingReason: {
              __typename: "AutoscalingReason",
              direction: AutoscalingDirection.Unknown,
              resource: AutoscalingResource.Unknown,
            },
          })}
        />,
      );
      expect(screen.queryByText("Reason")).toBeNull();

      // autoscaling_started prefers autoscalingReason when present.
      rerender(
        <SelectedEventHost
          event={makeEvent("autoscaling_started", {
            fromInstances: 1,
            toInstances: 3,
            currentCPU: 95,
            targetCPU: 80,
            autoscalingReason: {
              __typename: "AutoscalingReason",
              direction: AutoscalingDirection.AboveTarget,
              resource: AutoscalingResource.Memory,
            },
          })}
        />,
      );
      expect(screen.getByText("Memory above target")).toBeVisible();

      // autoscaling_ended without recorded reason or targets omits Reason cleanly.
      rerender(
        <SelectedEventHost
          event={makeEvent("autoscaling_ended", {
            fromInstances: 1,
            toInstances: 3,
          })}
        />,
      );
      expect(screen.queryByText("Reason")).toBeNull();
      expect(screen.getByText("1 instance")).toBeVisible();
      expect(screen.getByText("3 instances")).toBeVisible();
    });

    it("renders autoscaling_config_changed enabled targets/bounds vs disabled empty details", () => {
      const enabled = makeEvent("autoscaling_config_changed", {
        autoscalingMinTo: 2,
        autoscalingMaxTo: 6,
        autoscalingCPUTo: 80,
        autoscalingMemoryTo: 70,
      });
      const { rerender } = render(<SelectedEventHost event={enabled} />);
      expect(
        screen.getByRole("link", { name: "Manage settings" }),
      ).toHaveAttribute("href", "/services/srv-1/compute#autoscaling");
      expect(screen.getByRole("link", { name: "View docs" })).toHaveAttribute(
        "href",
        "https://bex.co/docs/platform/scaling#enable-autoscaling",
      );
      expect(screen.getByText("Target CPU utilization")).toBeVisible();
      expect(screen.getByText("80%")).toBeVisible();
      expect(screen.getByText("Target memory utilization")).toBeVisible();
      expect(screen.getByText("70%")).toBeVisible();
      expect(screen.getByText("Min instances")).toBeVisible();
      expect(screen.getByText("2")).toBeVisible();
      expect(screen.getByText("Max instances")).toBeVisible();
      expect(screen.getByText("6")).toBeVisible();

      rerender(
        <SelectedEventHost
          event={makeEvent("autoscaling_config_changed", {
            autoscalingMinTo: null,
            autoscalingMaxTo: null,
          })}
        />,
      );
      expect(
        screen.getByRole("link", { name: "Manage settings" }),
      ).toBeVisible();
      expect(screen.getByRole("link", { name: "View docs" })).toBeVisible();
      expect(screen.queryByText("Min instances")).toBeNull();
    });

    it("renders branch_deleted New branch, Deleted branch, and About sentence", () => {
      render(
        <SelectedEventHost
          event={makeEvent("branch_deleted", {
            branchFrom: "feature-old",
            branchTo: "main",
          })}
        />,
      );
      expect(screen.getByText("New branch")).toBeVisible();
      expect(screen.getByText("Deleted branch")).toBeVisible();
      expect(screen.getByText("feature-old")).toBeVisible();
      expect(
        screen.getByText(/The branch this service was tracking was deleted\./),
      ).toBeVisible();
      expect(screen.getAllByText("main").length).toBeGreaterThanOrEqual(2);
    });

    it("renders instance_count_changed with #manual-scaling and total counts without +1 offset", () => {
      render(
        <SelectedEventHost
          event={makeEvent("instance_count_changed", {
            fromInstances: 1,
            toInstances: 3,
          })}
        />,
      );
      expect(
        screen.getByRole("link", { name: "Manage settings" }),
      ).toHaveAttribute("href", "/services/srv-1/compute#manual-scaling");
      expect(screen.getByText("1 instance")).toBeVisible();
      expect(screen.getByText("3 instances")).toBeVisible();
    });

    it.each(["initial_deploy_hook_started", "initial_deploy_hook_ended"])(
      "renders %s View deploy logs action with no detail rows",
      (type) => {
        render(
          <SelectedEventHost
            event={makeEvent(type, { deployId: "dep-init" })}
          />,
        );
        expect(
          screen.getByRole("link", { name: "View deploy logs" }),
        ).toHaveAttribute("href", "/services/srv-1/deploys/dep-init");
        expect(document.querySelector("dt")).toBeNull();
      },
    );

    it("renders suspender_added and suspender_removed Trigger rows for every actor and user", () => {
      // Multiple triggers at once (billing + user) emit two Trigger rows cleanly.
      const combined = makeEvent("suspender_added", {
        actor: "billing",
        suspendedByUser: {
          __typename: "EventUser",
          id: "usr-me",
          email: "me@example.com",
          avatarDownload: null,
        },
      });
      const { rerender } = render(<SelectedEventHost event={combined} />);
      expect(screen.getAllByText("Trigger")).toHaveLength(2);
      expect(screen.getByText("Billing")).toBeVisible();
      // Even when the actor is the viewer, Render names them by email.
      expect(screen.getByText(/Manually suspended by/)).toBeVisible();
      expect(screen.getByText("me@example.com")).toBeVisible();

      rerender(
        <SelectedEventHost
          event={makeEvent("suspender_added", { actor: "stuck_crashlooping" })}
        />,
      );
      expect(
        screen.getByText(
          /This service reported multiple startup failures over a 24-hour period\./,
        ),
      ).toBeVisible();

      rerender(
        <SelectedEventHost
          event={makeEvent("suspender_added", { actor: "parent_service" })}
        />,
      );
      expect(screen.getByText("Parent service")).toBeVisible();

      rerender(
        <SelectedEventHost
          event={makeEvent("suspender_added", {
            actor: "monthly_quota_exceeded",
          })}
        />,
      );
      expect(screen.getByText("Monthly quota exceeded")).toBeVisible();

      rerender(
        <SelectedEventHost
          event={makeEvent("suspender_added", {
            actor: "free_tier_high_egress",
          })}
        />,
      );
      expect(screen.getByText("Free tier usage exceeded")).toBeVisible();

      rerender(
        <SelectedEventHost
          event={makeEvent("suspender_added", { actor: "admin" })}
        />,
      );
      expect(screen.queryByText("Trigger")).toBeNull();

      rerender(
        <SelectedEventHost
          event={makeEvent("suspender_removed", {
            actor: "billing",
            resumedByUser: {
              __typename: "EventUser",
              id: "usr-2",
              email: "bob@example.com",
              avatarDownload: null,
            },
          })}
        />,
      );
      expect(screen.getAllByText("Trigger")).toHaveLength(2);
      expect(screen.getByText("Billing Suspension Resolved")).toBeVisible();
      expect(screen.getByText("bob@example.com")).toBeVisible();
    });

    it("renders disk_snapshot_restored View disk, Trigger (you vs teammate), Snapshot, and omits service-level Instance", () => {
      const byViewer = makeEvent("disk_snapshot_restored", {
        user: {
          __typename: "EventUser",
          id: "usr-me",
          email: "me@example.com",
          avatarDownload: null,
        },
        snapshotCreatedAt: "2026-12-10T08:00:00.000Z",
        instanceId: "srv-1",
      });
      const { rerender } = render(<SelectedEventHost event={byViewer} />);
      expect(screen.getByRole("link", { name: "View disk" })).toHaveAttribute(
        "href",
        "/services/srv-1/disk",
      );
      expect(screen.getByText("Restored by you")).toBeVisible();
      expect(screen.getByText("Snapshot")).toBeVisible();
      expect(screen.getByText(/^Taken /)).toBeVisible();
      expect(screen.queryByText("Instance")).toBeNull();

      const byTeammate = makeEvent("disk_snapshot_restored", {
        user: {
          __typename: "EventUser",
          id: "usr-2",
          email: "teammate@example.com",
          avatarDownload: null,
        },
        snapshotCreatedAt: "2026-12-10T08:00:00.000Z",
        instanceId: "srv-1-inst1",
      });
      rerender(<SelectedEventHost event={byTeammate} />);
      expect(screen.getByText("teammate@example.com")).toBeVisible();
      expect(screen.getByText("Instance")).toBeVisible();
      expect(screen.getByText("srv-1-inst1")).toBeVisible();
    });

    it("leaves events with no Render detail specification empty and translates cleanly into Chinese", async () => {
      const { rerender } = render(
        <SelectedEventHost event={makeEvent("env_vars_changed")} />,
      );
      const panel = screen.getByRole("region", { name: "Event timeline" });
      expect(within(panel).queryByRole("link")).toBeNull();
      expect(panel.querySelector("dt")).toBeNull();

      await act(async () => {
        await i18n.changeLanguage("zh");
      });
      rerender(
        <SelectedEventHost
          event={makeEvent("autoscaling_started", {
            fromInstances: 1,
            toInstances: 3,
            currentCPU: 95,
            targetCPU: 80,
          })}
        />,
      );
      expect(screen.getByText("CPU 高于目标值")).toBeVisible();
      expect(screen.getByText("1 个实例")).toBeVisible();
      expect(screen.getByText("3 个实例")).toBeVisible();
      expect(screen.getByRole("link", { name: "管理设置" })).toBeVisible();

      rerender(
        <SelectedEventHost
          event={makeEvent("autoscaling_ended", {
            fromInstances: 3,
            toInstances: 1,
            autoscalingReason: {
              __typename: "AutoscalingReason",
              direction: AutoscalingDirection.BelowTarget,
              resource: AutoscalingResource.AllMetrics,
            },
          })}
        />,
      );
      expect(screen.getByText("所有指标均低于目标值")).toBeVisible();
    });
  });
});

describe("useSelectedDeploy", () => {
  it("skips when deployId is empty and maps loading, loaded, and error states", () => {
    mockUseQuery.mockReturnValue({
      data: undefined,
      loading: false,
      error: undefined,
    });
    const { result, rerender } = renderHook(
      ({ deployId }: { deployId?: string }) =>
        useSelectedDeploy("srv-1", deployId),
      { initialProps: { deployId: undefined as string | undefined } },
    );
    expect(result.current).toEqual({ state: "idle" });
    expect(mockUseQuery.mock.calls[0]?.[1]).toMatchObject({ skip: true });

    mockUseQuery.mockReturnValue({
      data: undefined,
      loading: true,
      error: undefined,
    });
    rerender({ deployId: "dep-1" });
    expect(result.current).toEqual({ state: "loading" });

    const deploy = makeDeploy({ id: "dep-1", status: "deactivated" });
    mockUseQuery.mockReturnValue({
      data: { deploy },
      loading: false,
      error: undefined,
    });
    rerender({ deployId: "dep-1" });
    expect(result.current).toEqual({ state: "loaded", deploy });

    mockUseQuery.mockReturnValue({
      data: undefined,
      loading: false,
      error: new Error("network"),
    });
    rerender({ deployId: "dep-1" });
    expect(result.current).toEqual({ state: "error" });
  });
});
