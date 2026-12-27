import type { Translate } from "@/common/hooks/use-translations";
import type { EnvironmentEditorCopy } from "@/features/services/lib/env-lists";

/** The Environment Variables and Secret Files cards' words on a group's page,
 *  for the cards and their loading frame. */
export function envGroupEditorCopy(t: Translate): EnvironmentEditorCopy {
  return {
    envTitle: t("envGroups.varsTitle"),
    envDescription: t("envGroups.varsDescription"),
    envEmptyTitle: t("envGroups.varsEmptyTitle"),
    envEmptyBody: t("envGroups.varsEmptyBody"),
    secretFilesTitle: t("envGroups.filesTitle"),
    secretFilesDescription: t("envGroups.filesDescription"),
    secretFilesEmptyTitle: t("envGroups.filesEmptyTitle"),
    secretFilesEmptyBody: t("envGroups.filesEmptyBody"),
    envForbiddenTitle: t("envGroups.varsHiddenTitle"),
    secretFilesForbiddenTitle: t("envGroups.filesHiddenTitle"),
  };
}
