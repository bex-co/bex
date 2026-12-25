import {
  Bell,
  Bot,
  Hammer,
  KeyRound,
  Layers,
  Lock,
  LogIn,
  ScrollText,
  Settings2,
  ShieldCheck,
  TriangleAlert,
  Users,
  type LucideIcon,
} from "lucide-react";
import { SectionNavigation } from "@/common/components/section-navigation";
import { useTranslations } from "@/common/hooks/use-translations";
import type { WorkspaceSettingsSectionId } from "@/features/workspaces/lib/settings-sections";
import type { en } from "@/i18n";

const LINKS: Record<
  WorkspaceSettingsSectionId,
  { label: keyof typeof en; icon: LucideIcon }
> = {
  general: { label: "workspaces.generalTitle", icon: Settings2 },
  privacy: { label: "workspaces.privacyTitle", icon: Lock },
  "build-pipeline": { label: "usage.pipelineTitle", icon: Hammer },
  "overlapping-deploy-policy": {
    label: "workspaces.overlappingDeployPolicyTitle",
    icon: Layers,
  },
  "two-factor": { label: "workspaces.twoFactorTitle", icon: ShieldCheck },
  "google-login": { label: "workspaces.googleLoginTitle", icon: LogIn },
  team: { label: "team.title", icon: Users },
  notifications: { label: "notifications.workspaceTitle", icon: Bell },
  agents: { label: "agentEnvironment.title", icon: Bot },
  "registry-credentials": {
    label: "registryCredentials.title",
    icon: KeyRound,
  },
  "audit-logs": { label: "audit.title", icon: ScrollText },
  "danger-zone": { label: "workspaces.dangerZoneTitle", icon: TriangleAlert },
};

/**
 * In-page section navigation for the workspace settings page — same right-rail
 * quick nav as the service settings page. It links the sections the page
 * draws.
 */
export function WorkspaceSettingsNavigation({
  className,
  sections,
}: {
  className?: string;
  sections: readonly WorkspaceSettingsSectionId[];
}) {
  const { t } = useTranslations();
  return (
    <SectionNavigation
      ariaLabel={t("workspaces.settingsNavigation")}
      items={sections.map((id) => ({
        href: `#${id}`,
        label: t(LINKS[id].label),
        icon: LINKS[id].icon,
      }))}
      className={className}
    />
  );
}
