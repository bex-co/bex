import { Clock, Hammer, Rocket, type LucideIcon } from "lucide-react";
import { DeployMode } from "@/graphql/schema-types";

/**
 * Render's icon beside each save, link and unlink choice (`Mt`'s `IconLeft`
 * in `VariablesActionButtons`, read 2026-12-05, w1/209): one per mode, so a
 * rebuild, a deploy of the served build and a change that waits for the next
 * deploy are told apart at a glance. Render's own are a build going out, a
 * deploy arrow and a clock; these are the dashboard's build and deploy icons
 * and the same clock.
 */
const ICONS: Record<DeployMode, LucideIcon> = {
  [DeployMode.BuildAndDeploy]: Hammer,
  [DeployMode.DeployOnly]: Rocket,
  [DeployMode.NoDeploy]: Clock,
};

/** The menu item's icon for a choice's mode; its label names the choice. */
export function DeployChoiceIcon({ mode }: { mode: DeployMode }) {
  const Icon = ICONS[mode];
  return <Icon aria-hidden="true" />;
}
