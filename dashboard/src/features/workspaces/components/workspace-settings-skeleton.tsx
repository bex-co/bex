import { PageFrame, PageHeader } from "@/common/components/page-frame";
import { PageSectionsSkeleton } from "@/common/components/page-sections";
import { useTranslations } from "@/common/hooks/use-translations";
import { AgentEnvironmentCardSkeleton } from "@/features/agent-environment/components/agent-environment-card-skeleton";
import { AgentRepoEnvironmentsCardSkeleton } from "@/features/agent-environment/components/agent-repo-environments-card-skeleton";
import { AgentSecretsCardSkeleton } from "@/features/agent-environment/components/agent-secrets-card-skeleton";
import { AgentSkillsCardSkeleton } from "@/features/agent-environment/components/agent-skills-card-skeleton";
import { AuditLogPanelSkeleton } from "@/features/audit/components/audit-log-panel-skeleton";
import { NotificationOverridesCardSkeleton } from "@/features/notifications/components/notification-overrides-card-skeleton";
import { WorkspaceNotificationsCardSkeleton } from "@/features/notifications/components/workspace-notifications-card-skeleton";
import { RegistryCredentialsPanelSkeleton } from "@/features/registry-credentials/components/registry-credentials-panel-skeleton";
import { TeamPanelSkeleton } from "@/features/team/components/team-panel-skeleton";
import { BuildPipelineCardSkeleton } from "@/features/usage/components/build-pipeline-card-skeleton";
import { DeleteWorkspaceCardSkeleton } from "@/features/workspaces/components/delete-workspace-card-skeleton";
import { OverlappingDeployPolicyCardSkeleton } from "@/features/workspaces/components/overlapping-deploy-policy-card-skeleton";
import { WorkspaceDetailsCardSkeleton } from "@/features/workspaces/components/workspace-details-card-skeleton";
import { WorkspaceLoginRequirementCardSkeleton } from "@/features/workspaces/components/workspace-login-requirement-card-skeleton";
import { WorkspacePrivacyCardSkeleton } from "@/features/workspaces/components/workspace-privacy-card-skeleton";
import { WorkspaceSettingsNavigation } from "@/features/workspaces/components/workspace-settings-navigation";
import {
  useWorkspaceSettingsSections,
  type WorkspaceSettingsFrame,
} from "@/features/workspaces/hooks/use-workspace-settings-sections";

/** Workspace Settings' sections while the page or its workspace loads: the
 *  route's pending frame and the page's own inline skeleton draw this one
 *  body, so the two cannot drift apart. */
export function WorkspaceSettingsSectionsSkeleton({
  frame,
}: {
  frame: WorkspaceSettingsFrame;
}) {
  // A known non-admin's cards are drawn as the ready page draws them for
  // that caller (w7/094); an admin and an unknown role keep the Admin's.
  const canManage = frame.canManage ?? true;
  const readOnly = frame.canManage === false;
  return (
    <PageSectionsSkeleton
      sections={frame.sections}
      draw={{
        general: <WorkspaceDetailsCardSkeleton planOwner={frame.planOwner} />,
        privacy: <WorkspacePrivacyCardSkeleton />,
        "build-pipeline": <BuildPipelineCardSkeleton />,
        "overlapping-deploy-policy": (
          <OverlappingDeployPolicyCardSkeleton canManage={canManage} />
        ),
        "two-factor": (
          <WorkspaceLoginRequirementCardSkeleton
            requirement="twoFactor"
            status={frame.loginRequirementStatus?.twoFactor}
            belowPro={frame.belowPro}
            organization={frame.organization}
            notice={frame.loginRequirementNotice.twoFactor}
          />
        ),
        "google-login": (
          <WorkspaceLoginRequirementCardSkeleton
            requirement="googleLogin"
            status={frame.loginRequirementStatus?.googleLogin}
            belowPro={frame.belowPro}
            organization={frame.organization}
            organizationLoginMethods={frame.organizationLoginMethods}
            notice={frame.loginRequirementNotice.googleLogin}
          />
        ),
        team: (
          <TeamPanelSkeleton canManage={canManage} hobbyWall={frame.belowPro} />
        ),
        notifications: (
          <div className="space-y-6">
            <WorkspaceNotificationsCardSkeleton readOnly={readOnly} />
            <NotificationOverridesCardSkeleton />
          </div>
        ),
        agents: (
          <div className="space-y-6">
            <AgentEnvironmentCardSkeleton
              readOnly={readOnly}
              billingDenied={frame.billingDenied}
            />
            <AgentSecretsCardSkeleton canManage={frame.canManage} />
            <AgentRepoEnvironmentsCardSkeleton canManage={frame.canManage} />
            <AgentSkillsCardSkeleton canManage={frame.canManage} />
          </div>
        ),
        "registry-credentials": <RegistryCredentialsPanelSkeleton />,
        "audit-logs": <AuditLogPanelSkeleton />,
        "danger-zone": (
          <DeleteWorkspaceCardSkeleton workspaceName={frame.workspaceName} />
        ),
      }}
    />
  );
}

export function WorkspaceSettingsPageSkeleton() {
  const { t } = useTranslations();
  const frame = useWorkspaceSettingsSections();
  return (
    <PageFrame
      pending="workspace-settings"
      header={
        <PageHeader
          title={t("workspaces.settingsTitle")}
          description={t("workspaces.settingsDescription")}
        />
      }
      navigation={<WorkspaceSettingsNavigation sections={frame.sections} />}
    >
      <WorkspaceSettingsSectionsSkeleton frame={frame} />
    </PageFrame>
  );
}
