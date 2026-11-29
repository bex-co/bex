import { Boxes, type LucideIcon } from "lucide-react";
import { CREATE_TYPE_ITEMS } from "@/common/components/dashboard-layout/create-type-items";
import type { EnvironmentCreateKind } from "@/features/environments/lib/environment-create-links";

export interface ChooserCard {
  kind: EnvironmentCreateKind;
  icon: LucideIcon;
  /** The type's name, as the heading takes it on hover. */
  typeKey: string;
  /** Its link, the type's create page's heading ("New Static Site"). */
  buttonKey: string;
  beta?: boolean;
}

/** Render's chooser cards, in its order: the service types, the datastores,
 *  then Sandbox Group (Beta). Workflows are a non-goal (DO_NOT_DO). */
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

/** The chooser's layout, shared by the page and its pending frame. */
export const CHOOSER_CLASS = {
  grid: "grid grid-cols-1 gap-6 @xl:grid-cols-2 @3xl:grid-cols-3 @5xl:grid-cols-4",
  card: "bg-card text-card-foreground flex flex-1 flex-col justify-between gap-3 rounded-xl border p-5 shadow-sm",
  title: "flex items-start gap-2",
  description: "text-sm text-muted-foreground",
  link: "inline-flex w-fit items-center gap-1 rounded-sm text-sm font-medium",
} as const;
