import type { Translate } from "@/common/hooks/use-translations";
import type { EnvironmentEditorCopy } from "@/features/services/lib/env-lists";
import { SECRET_FILES_DESCRIPTION } from "@/features/services/lib/service-type";

/**
 * The Environment Variables and Secret Files cards' words on a Build Source's
 * page, for the cards and their loading frame. Its builds read the values and
 * no service does, so each sentence that names a service has its own here.
 */
export function buildSourceEditorCopy(
  t: Translate,
  dockerBuild = false,
): EnvironmentEditorCopy {
  return {
    envDescription: t("buildSources.envVarsDescription"),
    envEmptyBody: t("buildSources.envVarsEmptyBody"),
    envForbiddenBody: t("buildSources.envVarsForbiddenBody"),
    // Render's card for a build source: "during builds" (w4/m738).
    secretFilesDescription: t(SECRET_FILES_DESCRIPTION["build-time-only"]),
    secretFilesEmptyBody: t("buildSources.secretFilesEmptyBody"),
    secretFilesForbiddenBody: t("buildSources.secretFilesForbiddenBody"),
    secretFileDialogDescription: t(
      dockerBuild
        ? "buildSources.secretFileDialogDescriptionDocker"
        : "buildSources.secretFileDialogDescription",
    ),
  };
}
