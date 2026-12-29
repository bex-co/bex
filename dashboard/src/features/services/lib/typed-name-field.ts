import type { Translate } from "@/common/hooks/use-translations";

/** EditableFieldRow's rule for a service's, a Postgres's or a Key Value's
 *  name: saved as typed, and only an empty one is refused (w6/465). */
export function typedNameField(t: Translate) {
  return {
    normalize: (draft: string) => draft,
    validate: (draft: string) =>
      draft === "" ? t("common.nameRequired") : null,
  };
}
