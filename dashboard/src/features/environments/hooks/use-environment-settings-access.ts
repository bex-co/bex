import { useTranslations } from "@/common/hooks/use-translations";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import type { EnvironmentView } from "@/features/environments/hooks/use-environments";
import {
  aclBearing,
  protectedEnvironment,
} from "@/features/environments/lib/placement";
import {
  environmentSettingsSections,
  isolationGated,
  protectionGated,
  type EnvironmentSettingsSection,
} from "@/features/environments/lib/settings";
import { useWorkspace } from "@/features/workspaces/context";
import { inboundIpRulesPlan } from "@/features/workspaces/types";

export interface EnvironmentSettingsAccess {
  sections: EnvironmentSettingsSection[];
  /** Why the caller may not change or create anything here, when they may not. */
  createReason?: string;
  /** Why the caller may not rename the environment, when they may not. */
  renameReason?: string;
  /** Why the caller may not delete the environment, when they may not. */
  deleteReason?: string;
  /** The Permissions card shows Render's plan gate in place of Edit. */
  permissionsGated: boolean;
  /** The Connections card shows Render's plan gate in place of Edit. */
  connectionsGated: boolean;
  /** The Networking card offers only the reset to allow all. */
  belowScale: boolean;
}

/**
 * What the caller's role and the workspace's plan make of an environment's
 * settings page: which sections it has, and which of them are gated or
 * refused. The page and its loading frame both decide it here, so the frame
 * cannot preview a card the page then draws otherwise. With no environment
 * (the frame, when nothing has read it yet) it is neither isolated nor
 * protected, as most are.
 */
export function useEnvironmentSettingsAccess(
  environment: EnvironmentView | undefined,
): EnvironmentSettingsAccess {
  const { t } = useTranslations();
  const capabilities = useCapabilities();
  const { currentWorkspace } = useWorkspace();
  const adminDenied = capabilities.denied("can_manage");
  const createReasonKey = capabilities.reasonKey("can_create");
  const createReason = createReasonKey ? t(createReasonKey) : undefined;
  const plan = currentWorkspace?.plan;
  return {
    sections: environmentSettingsSections(adminDenied),
    createReason,
    renameReason:
      createReason ??
      (adminDenied && protectedEnvironment(environment)
        ? t("capabilities.actionAdminOnly")
        : undefined),
    deleteReason:
      createReason ??
      (adminDenied && environment !== undefined && aclBearing(environment)
        ? t("environments.protectedDeleteAdminOnly")
        : undefined),
    permissionsGated: protectionGated(plan, protectedEnvironment(environment)),
    connectionsGated: isolationGated(
      plan,
      environment?.networkIsolationEnabled ?? false,
    ),
    belowScale: !inboundIpRulesPlan(plan),
  };
}
