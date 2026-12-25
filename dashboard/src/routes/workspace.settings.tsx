import { useEffect } from "react";
import {
  createFileRoute,
  redirect,
  useLocation,
  useNavigate,
} from "@tanstack/react-router";
import { requireAuth } from "@/common/lib/auth/auth";
import { translatedTitleHead } from "@/common/lib/document-head";
import { prefetchInParallel } from "@/common/lib/prefetch";
import { DashboardLayout } from "@/common/components/dashboard-layout";
import { useScrollToHashedCard } from "@/common/hooks/use-scroll-to-hashed-card";
import { useTranslations } from "@/common/hooks/use-translations";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { WorkspaceDetailsCard } from "@/features/workspaces/components/workspace-details-card";
import { WorkspaceLoginRequirementCard } from "@/features/workspaces/components/workspace-login-requirement-card";
import { WorkspacePrivacyCard } from "@/features/workspaces/components/workspace-privacy-card";
import { BuildPipelineCard } from "@/features/usage/components/build-pipeline-card";
import { OverlappingDeployPolicyCard } from "@/features/workspaces/components/overlapping-deploy-policy-card";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { DeleteWorkspaceCard } from "@/features/workspaces/components/delete-workspace-card";
import { WorkspaceSettingsNavigation } from "@/features/workspaces/components/workspace-settings-navigation";
import { TeamPanel } from "@/features/team/components/team-panel";
import { AgentEnvironmentCard } from "@/features/agent-environment/components/agent-environment-card";
import { AgentSecretsCard } from "@/features/agent-environment/components/agent-secrets-card";
import { AgentRepoEnvironmentsCard } from "@/features/agent-environment/components/agent-repo-environments-card";
import { AgentSkillsCard } from "@/features/agent-environment/components/agent-skills-card";
import { WorkspaceNotificationsCard } from "@/features/notifications/components/workspace-notifications-card";
import { NotificationOverridesCard } from "@/features/notifications/components/notification-overrides-card";
import {
  WorkspaceSettingsPageSkeleton,
  WorkspaceSettingsSectionsSkeleton,
} from "@/features/workspaces/components/workspace-settings-skeleton";
import { WorkspacePrivacyCardSkeleton } from "@/features/workspaces/components/workspace-privacy-card-skeleton";
import { BuildPipelineCardSkeleton } from "@/features/usage/components/build-pipeline-card-skeleton";
import { useWorkspaceSettingsSections } from "@/features/workspaces/hooks/use-workspace-settings-sections";
import { RegistryCredentialsPanel } from "@/features/registry-credentials/components/registry-credentials-panel";
import { AuditLogPanel } from "@/features/audit/components/audit-log-panel";
import { useAuditLog } from "@/features/audit/hooks/use-audit-log";
import { PageFrame, PageHeader } from "@/common/components/page-frame";
import { PageSections } from "@/common/components/page-sections";
import {
  AFTER_PLAN_UPDATE_BILLING,
  updatePlanSearch,
} from "@/features/workspaces/lib/update-plan";
import type { WorkspacePlanId } from "@/features/workspaces/types";

export const Route = createFileRoute("/workspace/settings")({
  staticData: { chrome: true },
  component: WorkspaceSettingsPage,
  pendingComponent: WorkspaceSettingsPageSkeleton,
  // `?plan=change` opened the change-plan dialog here until Render's plan
  // page replaced it (w3/m708): a link that still carries it lands on
  // `/billing/update-plan`, which returns to Billing, as Render's Update Plan
  // link from Workspace Settings does. No-arg requireAuth (w1/m45) first, so
  // `next` keeps the full href through the SSR login bounce.
  beforeLoad: (args) => {
    requireAuth()(args);
    if (args.search.plan === "change") {
      throw redirect({
        to: "/billing/update-plan",
        state: AFTER_PLAN_UPDATE_BILLING,
        replace: true,
      });
    }
    // Workspace inbound IP rules moved to Render's `/network-access` page
    // (w3/155); client navigations to the old `#inbound-ip-rules` anchor land
    // there directly (full SSR loads repeat the redirect client-side below).
    if (args.location.hash === "inbound-ip-rules") {
      throw redirect({
        to: "/network-access",
        replace: true,
      });
    }
  },
  // Typed optional (`plan?:`) so a navigation to this route (the switcher's
  // included) needn't pass `search`; the value always carries the key.
  // `slack` and `slack_error` are Connect Slack's result (w6/m1034): bex-api's
  // callback redirects here with `slack=connected` or one fixed failure code.
  // Only those literals pass, so a hand-typed value shows nothing.
  validateSearch: (
    search: Record<string, unknown>,
  ): { plan?: "change"; slack?: "connected"; slack_error?: string } => ({
    plan: search.plan === "change" ? "change" : undefined,
    slack: search.slack === "connected" ? "connected" : undefined,
    slack_error:
      typeof search.slack_error === "string" &&
      /^[a-z_]{1,32}$/.test(search.slack_error)
        ? search.slack_error
        : undefined,
  }),
  // The workspace list and the cards every role may read
  // (prefetchWorkspaceSettings), so the page opens with them drawn.
  loader: (args) =>
    prefetchInParallel([
      () =>
        import("@/features/workspaces/lib/workspace-settings-loader").then(
          ({ prefetchWorkspaceSettings }) => prefetchWorkspaceSettings(args),
        ),
    ]),
  head: ({ match }) =>
    translatedTitleHead("workspaces.switcherSettings", match),
});

/**
 * Render's Workspace Settings anchors whose names differ from bex's section ids
 * (w3/147): Render builds `/w/<id>/settings` with `#team-members`,
 * `#invite-team-members`, `#deploy-policy` and `#security`, while bex's
 * sections are `#team`, `#overlapping-deploy-policy` and `#two-factor`
 * (followed immediately by `#google-login`). `#build-pipeline`,
 * `#registry-credentials` and `#audit-logs` already match bex's ids.
 */
const WORKSPACE_SETTINGS_HASH_ALIASES: Readonly<Record<string, string>> = {
  "deploy-policy": "overlapping-deploy-policy",
  "invite-team-members": "team",
  security: "two-factor",
  "team-members": "team",
};

/**
 * Workspace settings (w6/m3/t003-t004): the currently selected workspace's
 * rename/plan/metadata card plus its delete danger zone — distinct from
 * `/settings` (account settings, Kratos-backed) since a workspace and a user
 * account are different objects with different owners.
 */
function WorkspaceSettingsPage() {
  const { t } = useTranslations();
  const { currentWorkspace, loading } = useWorkspace();
  const navigate = useNavigate();
  const search = Route.useSearch();
  const slackResult =
    search.slack_error ?? (search.slack === "connected" ? "connected" : null);
  const audit = useAuditLog();
  const capabilities = useCapabilities();
  const frame = useWorkspaceSettingsSections();
  // The audit log's own 403 drops its section too.
  const sections = audit.forbidden
    ? frame.sections.filter((id) => id !== "audit-logs")
    : frame.sections;
  const pending = !currentWorkspace && loading;
  const hash = useLocation({ select: (location) => location.hash });
  // On a full SSR load the fragment never reaches `beforeLoad`, so a link to
  // the old `#inbound-ip-rules` card redirects here on hydration (w3/155).
  const movedToNetworkAccess = hash === "inbound-ip-rules";
  useEffect(() => {
    if (!movedToNetworkAccess) return;
    void navigate({
      to: "/network-access",
      replace: true,
    });
  }, [movedToNetworkAccess, navigate]);
  useScrollToHashedCard(
    "/workspace/settings",
    Boolean(currentWorkspace) && !movedToNetworkAccess,
    WORKSPACE_SETTINGS_HASH_ALIASES,
  );

  // A plan-gated card's Change plan opens Render's plan page on the plan that
  // allows it, and comes back here (Render's
  // `/billing/update-plan?plan=…&next=<page>`).
  function changePlanTo(plan: WorkspacePlanId, section: string) {
    void navigate({
      to: "/billing/update-plan",
      search: updatePlanSearch(plan, `/workspace/settings#${section}`),
    });
  }

  return (
    <DashboardLayout>
      <PageFrame
        header={
          <PageHeader
            title={t("workspaces.settingsTitle")}
            description={t("workspaces.settingsDescription")}
          />
        }
        navigation={<WorkspaceSettingsNavigation sections={sections} />}
      >
        {pending ? (
          <WorkspaceSettingsSectionsSkeleton frame={{ ...frame, sections }} />
        ) : !currentWorkspace ? (
          <p className="text-muted-foreground text-sm">
            {t("workspaces.settingsEmpty")}
          </p>
        ) : (
          <PageSections
            anchors
            sections={sections}
            draw={{
              general: <WorkspaceDetailsCard workspace={currentWorkspace} />,
              // Until the role is known, a card it decides holds its place
              // and reads nothing.
              privacy: capabilities.canManage ? (
                <WorkspacePrivacyCard workspace={currentWorkspace} />
              ) : (
                <WorkspacePrivacyCardSkeleton />
              ),
              "build-pipeline": capabilities.canViewBilling ? (
                <BuildPipelineCard workspaceId={currentWorkspace.id} />
              ) : (
                <BuildPipelineCardSkeleton />
              ),
              "overlapping-deploy-policy": (
                <OverlappingDeployPolicyCard
                  workspaceId={currentWorkspace.id}
                />
              ),
              "two-factor": (
                <WorkspaceLoginRequirementCard
                  requirement="twoFactor"
                  workspace={currentWorkspace}
                  onChangePlan={() => changePlanTo("pro", "two-factor")}
                />
              ),
              "google-login": (
                <WorkspaceLoginRequirementCard
                  requirement="googleLogin"
                  workspace={currentWorkspace}
                  onChangePlan={() => changePlanTo("pro", "google-login")}
                />
              ),
              team: <TeamPanel />,
              notifications: (
                <div className="space-y-6">
                  <WorkspaceNotificationsCard
                    ownerId={currentWorkspace.id}
                    slackResult={slackResult}
                    onSlackResultSeen={() =>
                      void navigate({
                        to: "/workspace/settings",
                        search: { slack: undefined, slack_error: undefined },
                        hash: "notifications",
                        replace: true,
                      })
                    }
                  />
                  <NotificationOverridesCard ownerId={currentWorkspace.id} />
                </div>
              ),
              agents: (
                <div className="space-y-6">
                  <AgentEnvironmentCard ownerId={currentWorkspace.id} />
                  {/* Workspace agent secrets (ADR098 D8): names only. */}
                  <AgentSecretsCard ownerId={currentWorkspace.id} />
                  {/* Repository environments (ADR109): per repository, the
                      setup steps run before the agent and the checks it runs
                      before delivering. */}
                  <AgentRepoEnvironmentsCard ownerId={currentWorkspace.id} />
                  {/* Workspace skills (ADR099 D6): SKILL.md documents every
                      agent session receives. */}
                  <AgentSkillsCard ownerId={currentWorkspace.id} />
                </div>
              ),
              "registry-credentials": <RegistryCredentialsPanel />,
              "audit-logs": (
                <AuditLogPanel state={audit} ownerId={currentWorkspace.id} />
              ),
              "danger-zone": (
                <DeleteWorkspaceCard workspace={currentWorkspace} />
              ),
            }}
          />
        )}
      </PageFrame>
    </DashboardLayout>
  );
}
