import {
  Boxes,
  Database,
  KeyRound,
  Layers,
  type LucideIcon,
} from "lucide-react";
import {
  SERVICE_TYPE_ICON,
  deriveServiceType,
} from "@/features/services/lib/service-type";
import type { ResourceKind, ResourceRow } from "@/features/projects/types";

const KIND_ICON: Record<Exclude<ResourceKind, "service">, LucideIcon> = {
  database: Database,
  keyvalue: KeyRound,
  envgroup: Layers,
  sandboxgroup: Boxes,
};

/** The icon of a resource's type; a service has its own type's. */
export function resourceIcon(row: ResourceRow): LucideIcon {
  return row.kind === "service"
    ? SERVICE_TYPE_ICON[deriveServiceType(row.service?.type ?? "")]
    : KIND_ICON[row.kind];
}
