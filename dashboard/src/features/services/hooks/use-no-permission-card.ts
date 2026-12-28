import { useApolloClient } from "@apollo/client/react";
import { useTranslations } from "@/common/hooks/use-translations";
import type { ResourceActionsState } from "@/features/capabilities/hooks/use-resource-actions";
import { cachedProjection } from "@/features/capabilities/api/query-projection";
import { refusalReason } from "@/features/capabilities/lib/resource-actions";
import { useSettingsDenied } from "@/features/capabilities/hooks/use-settings-denied";
import {
  NO_PERMISSION_CARD_ACTIONS,
  noPermissionCardTitleKey,
  type ServiceSettingsSectionId,
  type SettingsSectionsService,
} from "@/features/services/lib/settings-sections";
import { useWorkspace } from "@/features/workspaces/context/hooks";

/**
 * Which sections of a service's Settings are Render's no-permission card, and
 * the card's title and reason: every section `noPermissionCardTitleKey` names
 * for a member whose role may not change settings (w1/293), and Networking and
 * Maintenance Mode where the service's own decision refuses them, as a
 * protected environment does a Developer (w1/302).
 *
 * The page passes its live `actions`. While they are checked, and in the
 * loading frame, which passes none, the last answer in the Apollo cache
 * stands in, so the frame, the page's first paint and each re-check draw the
 * same card. Only a settled refusal draws one: with no answer, or a check that
 * failed, the rows are drawn held.
 */
export function useNoPermissionCard(
  service: (SettingsSectionsService & { id?: string }) | null | undefined,
  {
    ownerId,
    actions,
  }: { ownerId?: string | null; actions?: ResourceActionsState } = {},
): (
  section: ServiceSettingsSectionId,
) => { title: string; reason?: string } | null {
  const { t } = useTranslations();
  const client = useApolloClient();
  const { currentWorkspaceId } = useWorkspace();
  const settingsDenied = useSettingsDenied();
  const serviceId = service?.id;
  const workspaceId = ownerId ?? currentWorkspaceId;

  function serviceRefusal(
    section: ServiceSettingsSectionId,
  ): string | undefined {
    const action = NO_PERMISSION_CARD_ACTIONS[section];
    if (!action || !serviceId || !workspaceId) return undefined;
    if (actions?.status === "unavailable") return undefined;
    const snapshot =
      actions?.status === "ready"
        ? actions.snapshot
        : cachedProjection(client, "serverActions", serviceId, workspaceId);
    return refusalReason(snapshot, workspaceId, serviceId, action, t);
  }

  return (section) => {
    if (!service) return null;
    const titleKey = noPermissionCardTitleKey(section, service);
    if (!titleKey) return null;
    if (settingsDenied.denied)
      return { title: t(titleKey), reason: settingsDenied.reason };
    const reason = serviceRefusal(section);
    return reason ? { title: t(titleKey), reason } : null;
  };
}
