import { useId } from "react";
import { flushSync } from "react-dom";
import { Plus, Trash2 } from "lucide-react";
import { useTranslations } from "@/common/hooks/use-translations";
import { Button } from "@/common/components/ui/button";
import { Input } from "@/common/components/ui/input";
import { CreateField } from "@/common/components/create-form";
import { Textarea } from "@/common/components/ui/textarea";
import {
  repeatedRows,
  secretFileNameRuleError,
  secretFilesOverLimit,
} from "@/features/services/lib/environment-draft";
import { SECRET_FILE_NAME_MESSAGES } from "@/features/services/lib/environment-rule-messages";
import { submittableSecretFiles } from "@/features/services/lib/create-service-input";
import { removeRow, updateRow } from "@/features/services/lib/row-editor";
import type { SecretFileEntry } from "@/features/services/hooks/use-create-service";
import {
  SECRET_FILES_DESCRIPTION,
  type SecretFilesAccess,
} from "@/features/services/lib/service-type";

/** Create-time files mounted read-only at /etc/secrets from first boot. */
export function CreateSecretFileEditor({
  rows,
  onChange,
  access,
}: {
  rows: SecretFileEntry[];
  onChange: (rows: SecretFileEntry[]) => void;
  /**
   * When what is being created has its files, as Render's create form tells
   * it under Secret Files (w4/m738).
   */
  access: SecretFilesAccess;
}) {
  const { t } = useTranslations();
  const baseId = useId();
  const repeats = repeatedRows(rows, (row) => row.name);
  // The Environment editor's quota, checked before Submit (w4/658).
  const overLimit = secretFilesOverLimit(submittableSecretFiles(rows));
  const limitId = `${baseId}-limit`;

  // Render's dialog for a new file opens on its Filename, by mouse too.
  function addRow() {
    flushSync(() => onChange([...rows, { name: "", content: "" }]));
    document.getElementById(`${baseId}-${rows.length}-name`)?.focus();
  }

  function patchRow(i: number, patch: Partial<SecretFileEntry>) {
    onChange(updateRow(rows, i, patch));
  }

  // A create row, as Render's Advanced lays out Secret Files: what they are
  // on the left, the files and the add button on the right.
  return (
    <CreateField
      label={t("services.createFieldSecretFilesTitle")}
      description={t(SECRET_FILES_DESCRIPTION[access])}
      ownEnter
    >
      {rows.map((row, i) => {
        // A file with contents needs its name, as Render's Secret File
        // dialog asks for one, so typed contents are never dropped from the
        // create unsaid (w4/772).
        const nameRequired = row.name === "" && row.content !== "";
        const nameRule =
          row.name === "" ? null : secretFileNameRuleError(row.name);
        const invalid = nameRequired || nameRule !== null || repeats.has(row);
        return (
          <div key={i} className="space-y-1 rounded-md border p-3">
            <div className="flex items-start gap-2">
              <div className="flex-1 space-y-2">
                <Input
                  id={`${baseId}-${i}-name`}
                  value={row.name}
                  onChange={(e) => patchRow(i, { name: e.target.value })}
                  placeholder={t(
                    "services.createFieldSecretFilesNamePlaceholder",
                  )}
                  // Named by row so two files don't read alike (w4/544).
                  aria-label={t("services.fileRowName", { n: String(i + 1) })}
                  aria-invalid={invalid}
                  aria-describedby={
                    invalid ? `${baseId}-${i}-error` : undefined
                  }
                  className="h-11 font-mono text-sm sm:h-9"
                />
                <Textarea
                  value={row.content}
                  onChange={(e) => patchRow(i, { content: e.target.value })}
                  placeholder={t(
                    "services.createFieldSecretFilesContentPlaceholder",
                  )}
                  aria-label={t("services.fileRowContent", {
                    n: String(i + 1),
                  })}
                  aria-invalid={overLimit && row.name !== ""}
                  aria-describedby={
                    overLimit && row.name !== "" ? limitId : undefined
                  }
                  className="min-h-20 font-mono text-sm"
                />
              </div>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="size-11 sm:size-9"
                onClick={() => onChange(removeRow(rows, i))}
                aria-label={t("services.fileRowRemove", { n: String(i + 1) })}
              >
                <Trash2 className="size-3.5" />
              </Button>
            </div>
            {invalid ? (
              <p
                id={`${baseId}-${i}-error`}
                role="alert"
                className="text-xs text-destructive"
              >
                {nameRequired
                  ? t("services.environmentNameRequired")
                  : nameRule
                    ? t(SECRET_FILE_NAME_MESSAGES[nameRule])
                    : t("services.environmentDuplicateKey", {
                        key: row.name.trim(),
                      })}
              </p>
            ) : null}
          </div>
        );
      })}
      {overLimit ? (
        <p id={limitId} role="alert" className="text-xs text-destructive">
          {t("services.secretFileLimit")}
        </p>
      ) : null}
      <Button
        type="button"
        variant="outline"
        className="h-11 sm:h-9"
        onClick={addRow}
      >
        <Plus className="size-3.5" />
        {t("services.createFieldSecretFilesAdd")}
      </Button>
    </CreateField>
  );
}
