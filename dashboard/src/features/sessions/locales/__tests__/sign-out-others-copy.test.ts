import { describe, expect, it } from "vitest";

import type { TranslationEntry } from "@/i18n";

/**
 * "Sign out other sessions" ends Kratos sessions, which only browsers hold.
 * Agents, the bex CLI and the desktop and mobile apps hold OAuth grants and
 * keep them, so the dialog must not claim every device, and must send someone
 * who lost a phone to the card that does end its access.
 */
const catalogs = import.meta.glob<{
  default: Record<string, string | TranslationEntry>;
}>("/src/features/{sessions,connected-agents}/locales/*.ts", { eager: true });

function message(feature: string, lang: string, key: string): string {
  const entry =
    catalogs[`/src/features/${feature}/locales/${lang}.ts`].default[key];
  return typeof entry === "string" ? entry : entry.message;
}

describe.each(["en", "de", "es", "ja", "ko", "pt", "ru", "zh"])(
  "the sign-out-others dialog in %s",
  (lang) => {
    const body = message(
      "sessions",
      lang,
      "activeSessions.signOutOthersConfirmBody",
    );

    it("sends the reader to Connected agents for what it does not end", () => {
      expect(body).toContain("CLI");
      expect(body).toContain(
        message("connected-agents", lang, "connectedAgents.title"),
      );
    });

    it("claims browsers, not devices", () => {
      const device =
        /devices?\b|Geräte|dispositivos?|デバイス|기기|устройств|设备/i;
      expect(body).not.toMatch(device);
      expect(
        message("sessions", lang, "activeSessions.description"),
      ).not.toMatch(device);
    });
  },
);
