import type { en } from "@/i18n";
import type { Translate } from "@/common/hooks/use-translations";
import type { OfferedDocument } from "@/features/documents/hooks/use-documents";

type Key = keyof typeof en;

/**
 * bex-api's names and descriptions are in English. A document listed here is
 * named in the dashboard's language; another shows what the API says of it.
 */
const COPY: Readonly<Record<string, { name: Key; description: Key }>> = {
  "gdpr-dpa": {
    name: "documents.gdprDpaName",
    description: "documents.gdprDpaDescription",
  },
};

export function documentCopy(
  document: OfferedDocument,
  t: Translate,
): { name: string; description: string } {
  const keys = COPY[document.id];
  return keys
    ? { name: t(keys.name), description: t(keys.description) }
    : { name: document.name, description: document.description };
}
