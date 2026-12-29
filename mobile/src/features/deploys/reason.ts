import type { Translate } from "../../common/vocabulary";
import { en } from "../../translations/en";

type Params = readonly { name: string; value: string }[];

/** bex-api's DeployReason: the sentence that it wrote, by its code. */
export type DeployReasonTemplate = {
  code: string;
  params: Params;
  /** The sentences of its hint or cause, in order. */
  parts: readonly { code: string; params: Params; text: string }[];
  /** The rest of that hint or cause, which has no code. */
  remainder: string;
};

const SENTENCES: Record<string, string> = en.deploys.reasons;
/** The values that are words themselves, such as a check's "startup". */
const WORDS: Record<string, Record<string, string>> = en.deploys.reasonParams;

/** One sentence, or null when a newer server's has no words here, or leaves
 * out a value that the words need. */
function sentence(code: string, params: Params, t: Translate): string | null {
  if (!Object.hasOwn(SENTENCES, code)) return null;
  const values = Object.fromEntries(
    params.map(({ name, value }) => [
      name,
      WORDS[name]?.[value] ? t(`deploys.reasonParams.${name}.${value}`) : value,
    ]),
  );
  const needed = [...SENTENCES[code].matchAll(/%\{(\w+)\}/g)];
  return needed.every(([, name]) => name in values)
    ? t(`deploys.reasons.${code}`, values)
    : null;
}

/**
 * Why a deploy failed, in the dashboard's words (`deployReasonText` in
 * dashboard/src/features/deploys/lib/deploy-reason.ts): a sentence without
 * words here is shown as the server wrote it, in English.
 */
export function deployFailure(
  source: {
    failureReason?: string | null;
    failureReasonTemplate?: DeployReasonTemplate | null;
  } | null,
  t: Translate,
): string | null {
  const text = source?.failureReason || null;
  const template = source?.failureReasonTemplate;
  if (!text || !template) return text;
  const tail =
    template.parts
      .map((part) => sentence(part.code, part.params, t) ?? part.text)
      .join("") + template.remainder;
  const params = template.params.map(({ name, value }) => ({
    name,
    value: name === "hint" || name === "cause" ? tail || value : value,
  }));
  return sentence(template.code, params, t) ?? text;
}
