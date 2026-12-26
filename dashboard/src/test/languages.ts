import { beforeAll } from "vitest";
import { SUPPORTED_LANGUAGES } from "@/i18n/config";
import { ensureLanguage } from "@/i18n/init";

/**
 * Loads these languages' catalogs, every one by default, in a `beforeAll` of
 * the surrounding `describe`.
 *
 * The hook gets 60 s. Each catalog is hundreds of modules through vite's
 * transform: all eight took about 9 s on their own on an arm64 dev host, so
 * vitest's 10 s hook default timed the load out whenever the host was busy
 * (w37/035's gate). `src/test/__tests__/language-loads.test.ts` holds every
 * hook that loads languages in a loop to the same budget.
 */
export function loadLanguagesBeforeAll(
  languages: readonly string[] = SUPPORTED_LANGUAGES,
): void {
  beforeAll(async () => {
    for (const lang of languages) await ensureLanguage(lang);
  }, 60_000);
}
