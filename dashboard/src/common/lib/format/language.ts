import {
  asSupportedLanguage,
  DEFAULT_LANGUAGE,
  LANGUAGE_TAGS,
  type SupportedLanguage,
} from "@/i18n/config";

/**
 * The dashboard language an i18n language string names — "zh", "zh-CN" and
 * "pt-BR" resolve to their base language; anything unsupported reads as en.
 */
export function dashboardLanguage(
  language: string | undefined,
): SupportedLanguage {
  return (
    asSupportedLanguage(language?.toLowerCase().split("-")[0]) ??
    DEFAULT_LANGUAGE
  );
}

/** "A, B and C" in the dashboard language an i18n language string names. */
export function conjunctionList(language: string | undefined): Intl.ListFormat {
  return new Intl.ListFormat(LANGUAGE_TAGS[dashboardLanguage(language)], {
    type: "conjunction",
  });
}

/** "A, B or C" in the dashboard language an i18n language string names. */
export function disjunctionList(language: string | undefined): Intl.ListFormat {
  return new Intl.ListFormat(LANGUAGE_TAGS[dashboardLanguage(language)], {
    type: "disjunction",
  });
}

/**
 * One cached Intl.DateTimeFormat per dashboard language for `options`, built
 * on first use. en reads exactly `options`; zh gets a 12-hour clock (上午/下午)
 * wherever the en reading has AM/PM, which zh-CN's own default would render
 * 24-hour. Every other language reads its own clock convention — 24-hour in
 * ja/es/pt/ru/de, 오전/오후 in ko — since en's explicit `hour12` is Render's
 * English reading, not theirs.
 */
export function perLanguage(options: Intl.DateTimeFormatOptions) {
  const formats = new Map<SupportedLanguage, Intl.DateTimeFormat>();
  return (language: string | undefined) => {
    const lang = dashboardLanguage(language);
    let format = formats.get(lang);
    if (!format) {
      format = new Intl.DateTimeFormat(
        LANGUAGE_TAGS[lang],
        languageOptions(lang, options),
      );
      formats.set(lang, format);
    }
    return format;
  };
}

/** `options` as `perLanguage` reads them in `lang` (see there). */
export function languageOptions(
  lang: SupportedLanguage,
  options: Intl.DateTimeFormatOptions,
): Intl.DateTimeFormatOptions {
  if (lang === "en") return options;
  const hasClock = Boolean(options.hour || options.timeStyle);
  if (lang === "zh") return hasClock ? { ...options, hour12: true } : options;
  const native = { ...options };
  delete native.hour12;
  return native;
}

/** Whether the runtime knows `zone` as an IANA time zone. */
export function isValidTimeZone(zone: string): boolean {
  try {
    new Intl.DateTimeFormat("en-US", { timeZone: zone });
    return true;
  } catch {
    return false;
  }
}
