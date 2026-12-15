import { dashboardLanguage } from "@/common/lib/format/language";
import { DEFAULT_LANGUAGE } from "@/i18n/config";

/** The legal pages bex.co publishes, each in every dashboard language. */
export type BexLegalPage = "terms-of-service" | "privacy-policy";

/** A bex.co legal page in the reader's language. */
export function bexLegalUrl(
  language: string | undefined,
  page: BexLegalPage,
): string {
  const lang = dashboardLanguage(language);
  const prefix = lang === DEFAULT_LANGUAGE ? "" : `/${lang}`;
  return `https://bex.co${prefix}/${page}`;
}

/**
 * The agent model section of the bex.co Terms of Service (ADR091 D8), in the
 * reader's language.
 */
export function agentModelTermsUrl(language: string | undefined): string {
  return `${bexLegalUrl(language, "terms-of-service")}#agent-model`;
}

export const AGENT_MODEL_TERMS_URL = agentModelTermsUrl(DEFAULT_LANGUAGE);
