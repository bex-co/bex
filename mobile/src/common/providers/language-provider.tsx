import {
  createContext,
  useEffect,
  useMemo,
  useState,
  useSyncExternalStore,
  type ReactNode,
} from "react";
import { AppState } from "react-native";
import { getCalendars, useLocales } from "expo-localization";
import { I18n } from "i18n-js";
import { en } from "@/translations/en";
import { zh } from "@/translations/zh";
import { ko } from "@/translations/ko";
import { ja } from "@/translations/ja";
import { es } from "@/translations/es";
import { pt } from "@/translations/pt";
import { ru } from "@/translations/ru";
import { de } from "@/translations/de";
import { timeFormats } from "@/common/format-util";
import {
  loadLanguage,
  resolveDeviceLanguage,
  saveLanguage,
  type SupportedLanguage,
} from "@/common/preferences/preferences";

export type { SupportedLanguage };

type LanguageContextValue = {
  language: SupportedLanguage;
  setLanguage: (language: SupportedLanguage) => void;
  t: (key: string, options?: Record<string, unknown>) => string;
} & ReturnType<typeof timeFormats>;

export const LanguageContext = createContext<LanguageContextValue>({
  language: "en" as SupportedLanguage,
  setLanguage: () => {},
  t: (key: string) => key,
  formatTime: String,
  formatLogTime: String,
});

const CATALOGS = { en, zh, ko, ja, es, pt, ru, de } satisfies Record<
  SupportedLanguage,
  unknown
>;

/**
 * Android tells an open app of no new time zone or 24-hour setting, and keeps
 * the app for days: they are read whenever it comes to the front.
 */
const watchClock = (read: () => void) => {
  const subscription = AppState.addEventListener("change", read);
  return () => subscription.remove();
};
const timeZoneNow = () => getCalendars()[0].timeZone;
const uses24hourClockNow = () => getCalendars()[0].uses24hourClock;

export function LanguageProvider({ children }: { children: ReactNode }) {
  // The phone's own language when the app speaks it, else English. It is read
  // in the first render, so the first frame is already in it, and again when it
  // changes: Android does not start an open app again for a new language.
  const phoneLanguage = resolveDeviceLanguage(useLocales()) ?? "en";
  // Chosen in Settings; it always wins over the phone's.
  const [chosen, setChosen] = useState<SupportedLanguage | null>(null);
  const language = chosen ?? phoneLanguage;
  const timeZone = useSyncExternalStore(watchClock, timeZoneNow);
  const uses24hourClock = useSyncExternalStore(watchClock, uses24hourClockNow);

  // Unset or corrupt storage chooses nothing.
  useEffect(() => {
    let active = true;
    void loadLanguage().then((stored) => {
      if (active && stored) setChosen(stored);
    });
    return () => {
      active = false;
    };
  }, []);

  const value = useMemo(() => {
    const i18n = new I18n(CATALOGS);
    i18n.enableFallback = true;
    i18n.defaultLocale = "en";
    i18n.locale = language;
    const setLanguage = (next: SupportedLanguage) => {
      setChosen(next);
      void saveLanguage(next);
    };
    return {
      language,
      setLanguage,
      t: (key: string, options?: Record<string, unknown>) =>
        i18n.t(key, options),
      ...timeFormats(language, { timeZone, uses24hourClock }),
    };
  }, [language, timeZone, uses24hourClock]);

  return (
    <LanguageContext.Provider value={value}>
      {children}
    </LanguageContext.Provider>
  );
}
