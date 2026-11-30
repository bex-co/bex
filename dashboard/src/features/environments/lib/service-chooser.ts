import { Boxes, type LucideIcon } from "lucide-react";
import { CREATE_TYPE_ITEMS } from "@/common/components/dashboard-layout/create-type-items";
import {
  environmentCreateLink,
  type EnvironmentCreateKind,
} from "@/features/environments/lib/environment-create-links";
import type { EnvironmentScope } from "@/features/environments/lib/environment-path";

export type ServiceChooserKind = Exclude<EnvironmentCreateKind, "env-group">;

export interface ChooserCard {
  kind: ServiceChooserKind;
  icon: LucideIcon;
  /** The type's name, as the heading takes it on hover. */
  typeKey: string;
  /** Its link, the type's create page's heading ("New Static Site"). */
  buttonKey: string;
  beta?: boolean;
}

/**
 * Render's chooser cards (`NewResource` → `yz` in Render's dashboard bundle),
 * shared by `/new` (w3/154) and `/project/<id>/environment/<envId>/new`
 * (w1/m684): the service types, the datastores, then Sandbox Group (Beta).
 * Workflows are a non-goal (DO_NOT_DO).
 */
export const CHOOSER_CARDS: ChooserCard[] = [
  ...CREATE_TYPE_ITEMS.map((item) => ({
    kind: item.id,
    icon: item.icon,
    typeKey: item.labelKey,
    buttonKey: item.titleKey,
  })),
  {
    kind: "sandbox-group",
    icon: Boxes,
    typeKey: "common.createTypeSandboxGroup",
    buttonKey: "sandboxGroups.createTitle",
    beta: true,
  },
];

/**
 * Where a chooser card opens: in the environment when `scope` is set, else at
 * the workspace's own create URL (`/web/new`, `/new/database`, `/new/redis`,
 * or `/?new=sandbox-group`, w3/154).
 */
export function chooserCardLink(
  kind: ServiceChooserKind,
  scope: EnvironmentScope | null,
) {
  if (scope) return environmentCreateLink(kind, scope);
  if (kind === "sandbox-group") {
    return {
      to: "/" as const,
      search: { new: "sandbox-group" as const },
    };
  }
  const item = CREATE_TYPE_ITEMS.find((entry) => entry.id === kind);
  return { to: item?.to ?? ("/web/new" as const) };
}

/** The chooser's layout, shared by the page and its pending frame. */
export const CHOOSER_CLASS = {
  grid: "grid grid-cols-1 gap-6 @xl:grid-cols-2 @3xl:grid-cols-3 @5xl:grid-cols-4",
  card: "bg-card text-card-foreground flex flex-1 flex-col justify-between gap-3 rounded-xl border p-5 shadow-sm",
  title: "flex items-start gap-2",
  description: "text-sm text-muted-foreground",
  link: "inline-flex w-fit items-center gap-1 rounded-sm text-sm font-medium",
} as const;
