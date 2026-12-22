import { en } from "../translations/en";
import { humanizeToken } from "./format-util";

type Vocabulary = keyof typeof en.vocabulary;
export type Translate = (
  key: string,
  options?: Record<string, unknown>,
) => string;

/** Whether the catalog translates a server token; `backend-vocabulary.test.ts`
 * holds it to the values the server can send. */
export function translatedToken(kind: Vocabulary, token: string): boolean {
  return Object.hasOwn(en.vocabulary[kind], token.toLowerCase());
}

/** A server token ("web_service", "Hibernated") in the chosen language. A token
 * of a newer server, and a word that is translated already, stay readable. */
export function tokenLabel(
  t: Translate,
  kind: Vocabulary,
  token: string,
): string {
  return translatedToken(kind, token)
    ? t(`vocabulary.${kind}.${token.toLowerCase()}`)
    : humanizeToken(token);
}
