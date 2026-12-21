import { getActiveI18n } from "@/i18n/request-scope";
import {
  asSupportedLanguage,
  DEFAULT_LANGUAGE,
  type SupportedLanguage,
} from "@/i18n/config";

/**
 * The language the document shell renders this pass. The root context's
 * `language` is authoritative, but it is transiently absent at runtime despite
 * its non-optional type: during a client-side navigation the router
 * republishes the root match with its pre-`beforeLoad` context (base router
 * context only) while the root's session fetch is in flight, and a
 * `pendingMs: 0` detail route offers pending matches inside exactly that
 * window. Fall back to the active instance's current language — what the UI is
 * still rendering — so `<html lang>` stays stable.
 */
export function resolveShellLanguage(
  contextLanguage: SupportedLanguage | undefined,
): SupportedLanguage {
  return (
    contextLanguage ??
    asSupportedLanguage(getActiveI18n().language) ??
    DEFAULT_LANGUAGE
  );
}
