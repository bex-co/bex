import {
  Bell,
  FileText,
  Globe2,
  GitBranch,
  Hammer,
  ScrollText,
  HeartPulse,
  Network,
  Package,
  Plug,
  Rocket,
  Settings2,
  TriangleAlert,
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
  build: {
    labelKey: "services.buildTitle",
    icon: Hammer,
  },
  deploy: {
    labelKey: "services.deployTitle",
    icon: Rocket,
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
  "service-log-stream": {
    labelKey: "observability.serviceTitle",
    icon: ScrollText,
  },
  "delete-or-suspend": {
    labelKey: "services.deleteOrSuspendTitle",
    icon: TriangleAlert,
  },
};

export function ServiceSettingsNavigation({
  sections,
  imageSource,
  className,
}: {
  sections: ServiceSettingsSectionId[];
  imageSource: boolean;
  className?: string;
}) {
  const { t } = useTranslations();
  const items = sections.map((section) => {
    const item = SECTION_ITEMS[section];
    const label =
      section === "source"
        ? settingsSourceTitleKey(imageSource)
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
