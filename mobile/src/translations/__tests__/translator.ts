import { I18n } from "i18n-js";
import type { Translate } from "../../common/vocabulary";
import { de } from "../de";
import { en } from "../en";
import { es } from "../es";
import { ja } from "../ja";
import { ko } from "../ko";
import { pt } from "../pt";
import { ru } from "../ru";
import { zh } from "../zh";

export const CATALOGS = { en, zh, ko, ja, es, pt, ru, de };

/** The app's `t` in one language, for tests of code that takes it. */
export function translator(language: keyof typeof CATALOGS): Translate {
  const i18n = new I18n(CATALOGS);
  i18n.locale = language;
  return (key, options) => i18n.t(key, options);
}
