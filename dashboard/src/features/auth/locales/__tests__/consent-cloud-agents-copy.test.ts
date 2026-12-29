import { describe, expect, it } from "vitest";

import type { TranslationEntry } from "@/i18n";

/**
 * A session that an app approved for `bex.cloud_agents` alone starts gets the
 * workspace's agent secrets, as every session does (docs/ADR094-coding-agent-mcp.md
 * D9, user decision 2026-12-29). The consent line for that scope must say so,
 * in the name the Agent secrets card gives them, so that a person who approves
 * an app without `bex.sensitive` is not left to think its agents get none.
 */
const catalogs = import.meta.glob<{
  default: Record<string, string | TranslationEntry>;
}>("/src/features/{auth,agent-environment}/locales/*.ts", { eager: true });

function message(feature: string, lang: string, key: string): string {
  const entry =
    catalogs[`/src/features/${feature}/locales/${lang}.ts`].default[key];
  return typeof entry === "string" ? entry : entry.message;
}

describe.each(["en", "de", "es", "ja", "ko", "pt", "ru", "zh"])(
  "the bex.cloud_agents consent line in %s",
  (lang) => {
    it("says the agents use the workspace's agent secrets", () => {
      const line = message("auth", lang, "auth.consentScopeCloudAgents");
      const secrets = message(
        "agent-environment",
        lang,
        "agentEnvironment.secrets.title",
      );
      expect(line.toLocaleLowerCase(lang)).toContain(
        secrets.toLocaleLowerCase(lang),
      );
    });
  },
);
