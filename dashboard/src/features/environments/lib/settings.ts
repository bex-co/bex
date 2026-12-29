import { LockKeyhole, ShieldOff, type LucideIcon } from "lucide-react";
import type { Translate } from "@/common/hooks/use-translations";
import { proFeaturesPlan } from "@/features/workspaces/types";

/**
 * bex's page on projects and environments, Render's `/docs/projects`: what a
 * protected or isolated environment is.
 */
export const ENVIRONMENTS_DOCS_URL =
  "https://bex.co/docs/platform/projects-environments";

/** The environment settings page's sections in Render's order; each is its anchor. */
export type EnvironmentSettingsSection =
  | "name"
  | "permissions"
  | "cross-environment-connections"
  | "environment-groups"
  | "networking"
  | "delete-environment";

/**
 * The sections a caller sees: Render shows Permissions, Connections and
 * Networking only to a member who may change them. The first two are an Admin's
 * (`adminDenied`: not one); Networking is also a Developer's on an environment
 * that is not protected (`networkingDenied`, w6/m1175). While the role is
 * unknown every section shows, and the server refuses a change it does not
 * allow.
 */
export function environmentSettingsSections({
  adminDenied,
  networkingDenied,
}: {
  adminDenied: boolean;
  networkingDenied: boolean;
}): EnvironmentSettingsSection[] {
  const sections: EnvironmentSettingsSection[] = ["name"];
  if (!adminDenied) {
    sections.push("permissions", "cross-environment-connections");
  }
  sections.push("environment-groups");
  if (!networkingDenied) sections.push("networking");
  sections.push("delete-environment");
  return sections;
}

/**
 * Whether blocking cross-environment connections is behind Render's plan
 * gate: below Pro (ADR030), unless the environment is already isolated, which
 * bex always lets turn off.
 */
export function isolationGated(
  plan: string | null | undefined,
  isolated: boolean,
): boolean {
  return !isolated && !proFeaturesPlan(plan);
}

/**
 * Whether protecting the environment is behind Render's plan gate: below Pro
 * (w41/m3, Render's update-environment), unless it is already protected,
 * which bex always lets turn off.
 */
export function protectionGated(
  plan: string | null | undefined,
  isProtected: boolean,
): boolean {
  return !isProtected && !proFeaturesPlan(plan);
}

/** The environment settings page's route, which the chrome recognizes it by. */
export const ENVIRONMENT_SETTINGS_ROUTE_ID =
  "/project/$projectId/environment/$environmentId/settings";

type TranslationKey = Parameters<Translate>[0];

export type Protection = "unprotected" | "protected";
export type Connections = "allowed" | "blocked";

export interface ChoiceOptionCopy<T extends string> {
  value: T;
  titleKey: TranslationKey;
  hintKey: TranslationKey;
  icon?: LucideIcon;
}

/** Render's Permissions options, in its order. */
export const PROTECTION_OPTIONS: Array<ChoiceOptionCopy<Protection>> = [
  {
    value: "unprotected",
    titleKey: "environments.permissionsDefault",
    hintKey: "environments.permissionsDefaultHint",
  },
  {
    value: "protected",
    titleKey: "environments.permissionsProtected",
    hintKey: "environments.permissionsProtectedHint",
    icon: LockKeyhole,
  },
];

/** Render's Cross-Environment Connections options, in its order. */
export const CONNECTION_OPTIONS: Array<ChoiceOptionCopy<Connections>> = [
  {
    value: "allowed",
    titleKey: "environments.connectionsAllowed",
    hintKey: "environments.connectionsAllowedHint",
  },
  {
    value: "blocked",
    titleKey: "environments.connectionsBlocked",
    hintKey: "environments.connectionsBlockedHint",
    icon: ShieldOff,
  },
];
