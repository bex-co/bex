import {
  Bell,
  CirclePause,
  CirclePlay,
  FileText,
  Globe2,
  GitBranch,
  Hammer,
  ScrollText,
  HeartPulse,
  KeyRound,
  Network,
  Package,
  Plug,
  Rocket,
  Settings2,
  TriangleAlert,
  Webhook,
  Wrench,
  Zap,
  type LucideIcon,
} from "lucide-react";
import { SectionNavigation } from "@/common/components/section-navigation";
import { useTranslations } from "@/common/hooks/use-translations";
import type { ServiceSettingsSectionId } from "@/features/services/lib/settings-sections";
import { settingsSourceTitleKey } from "@/features/services/lib/settings-source";
import type { en } from "@/i18n";

interface SectionItem {
  labelKey: keyof typeof en;
  icon: LucideIcon;
}

const SECTION_ITEMS: Record<ServiceSettingsSectionId, SectionItem> = {
  general: {
    labelKey: "services.generalTitle",
    icon: Settings2,
  },
  // A cron job's compute plan (w3/m554), drawn like the datastores' Plan.
  compute: {
    labelKey: "services.computeTitle",
    icon: Package,
  },
  deploy: {
    labelKey: "services.deployTitle",
    icon: Rocket,
  },
  // The section holds both the Build and the Deploy cards; its entry names
  // both, as Render's does, so Deploy is reachable from the index.
  build: {
    labelKey: "services.buildDeployNav",
    icon: Hammer,
  },
  source: {
    labelKey: "services.buildTitle",
    icon: GitBranch,
  },
  "static-site": {
    labelKey: "services.staticTitle",
    icon: FileText,
  },
  domains: {
    labelKey: "services.domainsTitle",
    icon: Globe2,
  },
  networking: {
    labelKey: "services.networkingTitle",
    icon: Network,
  },
  "registry-credential": {
    labelKey: "services.registryCredentialSettingsTitle",
    icon: KeyRound,
  },
  notifications: {
    labelKey: "services.settingsNotificationsTitle",
    icon: Bell,
  },
  port: {
    labelKey: "services.settingsPortTitle",
    icon: Plug,
  },
  "health-checks": {
    labelKey: "services.settingsHealthChecksTitle",
    icon: HeartPulse,
  },
  "edge-caching": {
    labelKey: "services.edgeCachingTitle",
    icon: Zap,
  },
  maintenance: {
    labelKey: "services.maintenanceModeTitle",
    icon: Wrench,
  },
  "deploy-hook": {
    labelKey: "services.deployHookTitle",
    icon: Webhook,
  },
  "service-log-stream": {
    labelKey: "observability.serviceTitle",
    icon: ScrollText,
  },
  suspend: {
    labelKey: "services.suspendCardTitle",
    icon: CirclePause,
  },
  "danger-zone": {
    labelKey: "services.dangerZoneTitle",
    icon: TriangleAlert,
  },
};

// A suspended service's card offers Resume, under the Suspend anchor.
const RESUME_ITEM: SectionItem = {
  labelKey: "services.resumeCardTitle",
  icon: CirclePlay,
};

export function ServiceSettingsNavigation({
  sections,
  suspended,
  imageSource,
  className,
}: {
  sections: ServiceSettingsSectionId[];
  suspended: boolean;
  imageSource: boolean;
  className?: string;
}) {
  const { t } = useTranslations();
  // A cron job's Deploy is a section of its own, so its Build section holds
  // the Build card alone and is named by its heading: no label twice.
  const separateDeploy = sections.includes("deploy");
  const items = sections.map((section) => {
    const item =
      section === "suspend" && suspended ? RESUME_ITEM : SECTION_ITEMS[section];
    const label =
      section === "source"
        ? settingsSourceTitleKey(imageSource)
        : section === "build" && separateDeploy
          ? "services.buildTitle"
          : item.labelKey;
    return { href: `#${section}`, label: t(label), icon: item.icon };
  });

  return (
    <SectionNavigation
      ariaLabel={t("services.settingsNavigation")}
      items={items}
      className={className}
    />
  );
}
