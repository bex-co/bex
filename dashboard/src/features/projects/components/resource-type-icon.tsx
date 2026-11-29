import type { ReactNode } from "react";
import {
  Boxes,
  Database,
  Globe2,
  KeyRound,
  Layers,
  ListEnd,
  Lock,
  PanelsTopLeft,
  Server,
  Timer,
} from "lucide-react";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/common/components/ui/tooltip";
import { useTranslations } from "@/common/hooks/use-translations";
import { deriveServiceType } from "@/features/services/lib/service-type";
import { resourceTypeLabelKey } from "@/features/projects/lib/resource-sort";
import type { ResourceRow } from "@/features/projects/types";

const ICON_CLASS = "size-4 shrink-0";

function renderIcon(row: ResourceRow): ReactNode {
  if (row.kind === "service" && row.service) {
    switch (deriveServiceType(row.service.type)) {
      case "web":
        return <Globe2 aria-hidden="true" className={ICON_CLASS} />;
      case "private":
        return <Lock aria-hidden="true" className={ICON_CLASS} />;
      case "worker":
        return <ListEnd aria-hidden="true" className={ICON_CLASS} />;
      case "cron":
        return <Timer aria-hidden="true" className={ICON_CLASS} />;
      case "static":
        return <PanelsTopLeft aria-hidden="true" className={ICON_CLASS} />;
      case "unknown":
        return <Server aria-hidden="true" className={ICON_CLASS} />;
    }
  }
  switch (row.kind) {
    case "service":
      return <Server aria-hidden="true" className={ICON_CLASS} />;
    case "database":
      return <Database aria-hidden="true" className={ICON_CLASS} />;
    case "keyvalue":
      return <KeyRound aria-hidden="true" className={ICON_CLASS} />;
    case "sandboxgroup":
      return <Boxes aria-hidden="true" className={ICON_CLASS} />;
    case "envgroup":
      return <Layers aria-hidden="true" className={ICON_CLASS} />;
  }
}

/**
 * Render's `ServicesTable` leading icon cell: shows the resource/service
 * type's icon with its localized type name as both tooltip and accessible name.
 */
export function ResourceTypeIcon({ row }: { row: ResourceRow }) {
  const { t } = useTranslations();
  const label = t(resourceTypeLabelKey(row));
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span
          role="img"
          aria-label={label}
          className="inline-flex size-6 items-center justify-center rounded-sm text-muted-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          // eslint-disable-next-line jsx-a11y-x/no-noninteractive-tabindex -- focusable tooltip trigger so keyboard users can read the resource type
          tabIndex={0}
        >
          {renderIcon(row)}
        </span>
      </TooltipTrigger>
      <TooltipContent>{label}</TooltipContent>
    </Tooltip>
  );
}
