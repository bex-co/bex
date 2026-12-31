import type { Translate } from "@/common/hooks/use-translations";
import type { EnvListKind } from "@/features/services/hooks/use-compact-env-lists";

/**
 * The rows an Environment card draws while its list is not known yet: two
 * variables and one secret file. A list already read, or one Apollo's cache
 * holds after an earlier visit, draws its own count (w1/211).
 */
export const REPRESENTATIVE_ENV_ROWS: Record<EnvListKind, number> = {
  env: 2,
  files: 1,
};

/** An Environment editor's own words where it is not a service's; each one
 *  left out keeps the service's. */
export interface EnvironmentEditorCopy {
  envTitle?: string;
  envDescription?: string;
  envEmptyTitle?: string;
  envEmptyBody?: string;
  /** A refused list's sentence, unless `refusalBody` gives the reason. */
  envForbiddenBody?: string;
  secretFilesTitle?: string;
  secretFilesDescription?: string;
  secretFilesEmptyTitle?: string;
  secretFilesEmptyBody?: string;
  secretFilesForbiddenBody?: string;
  /** Each card's title when its list is refused or hidden ("forbidden"). */
  envForbiddenTitle?: string;
  secretFilesForbiddenTitle?: string;
  /** The secret-file dialog's sentence on where the file is available. */
  secretFileDialogDescription?: string;
}

/** The two cards' words: `copy`'s, else a service's. The editor and its
 *  loading frame both read them here. */
export function environmentCardCopy(
  t: Translate,
  copy: EnvironmentEditorCopy = {},
) {
  return {
    envTitle: copy.envTitle ?? t("services.envTitle"),
    envDescription: copy.envDescription ?? t("services.envDescription"),
    envEmptyTitle: copy.envEmptyTitle ?? t("services.envEmptyTitle"),
    envEmptyBody: copy.envEmptyBody ?? t("services.envEmptyBody"),
    secretFilesTitle: copy.secretFilesTitle ?? t("services.secretFilesTitle"),
    secretFilesDescription:
      copy.secretFilesDescription ?? t("services.secretFilesDescription"),
    secretFilesEmptyTitle:
      copy.secretFilesEmptyTitle ?? t("services.secretFilesEmptyTitle"),
    secretFilesEmptyBody:
      copy.secretFilesEmptyBody ?? t("services.secretFilesEmptyBody"),
  };
}
