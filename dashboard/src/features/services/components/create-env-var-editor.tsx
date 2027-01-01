import { useId, useState } from "react";
import { flushSync } from "react-dom";
import { FileUp, Plus, Trash2, Sparkles } from "lucide-react";
import { useTranslations } from "@/common/hooks/use-translations";
import { Button } from "@/common/components/ui/button";
import { Input } from "@/common/components/ui/input";
import { AutoTextarea } from "@/common/components/ui/auto-textarea";
import { CreateSection } from "@/common/components/create-form";
import { EnvImportDialog } from "@/features/services/components/env-import-dialog";
import {
  takeDotenvPaste,
  type DotenvEntry,
} from "@/features/services/lib/dotenv-import";
import {
  envKeyRuleError,
  repeatedRows,
  envValueError,
} from "@/features/services/lib/environment-draft";
import {
  ENV_KEY_MESSAGES,
  ENV_VALUE_MESSAGES,
} from "@/features/services/lib/environment-rule-messages";
import { generateEnvValue } from "@/features/services/lib/generate-env-value";
import { removeRow, updateRow } from "@/features/services/lib/row-editor";
import type { EnvVarEntry } from "@/features/services/hooks/use-create-service";

const EMPTY_ROW: EnvVarEntry = { key: "", value: "" };

/**
 * Inline key-value editor for create-time env vars (Render parity, w5/m19):
 * Render's Environment Variables card, which opens on one empty KEY / VALUE
 * row and adds rows or a pasted `.env` below it. The empty row is drawn, not
 * stored, so an untouched card submits nothing. Import from .env and a `.env`
 * pasted into a Key field add a row for every variable, a key the card
 * already holds included, as on Render (w4/772).
 */
export function CreateEnvVarEditor({
  id,
  rows,
  onChange,
  showRequired = false,
}: {
  /** Row `i`'s Key field is `${id}-${i}-key`, for the page to focus. */
  id?: string;
  rows: EnvVarEntry[];
  onChange: (rows: EnvVarEntry[]) => void;
  /**
   * The create was submitted: a blank key beside other rows reads Required,
   * as Render's form says once submitted (w4/776).
   */
  showRequired?: boolean;
}) {
  const { t } = useTranslations();

  const generatedId = useId();
  const baseId = id ?? generatedId;
  const [importOpen, setImportOpen] = useState(false);
  const shown = rows.length > 0 ? rows : [EMPTY_ROW];
  const repeats = repeatedRows(rows, (row) => row.key);

  // Render's focuses the Key of the row it adds, after a press by mouse too.
  function addRow() {
    flushSync(() => onChange([...shown, { key: "", value: "" }]));
    document.getElementById(`${baseId}-${shown.length}-key`)?.focus();
  }

  function patchRow(i: number, patch: Partial<EnvVarEntry>) {
    onChange(updateRow(shown, i, patch));
  }

  // Render's import first drops the rows nothing was typed into (its `Z`); a
  // paste only takes the place of the row it was pasted into.
  function importEntries(entries: DotenvEntry[]) {
    onChange([
      ...rows.filter((row) => row.key.trim() !== "" || row.value.trim() !== ""),
      ...entries,
    ]);
  }

  function pasteEntries(i: number, entries: DotenvEntry[]) {
    onChange([...removeRow(shown, i), ...entries]);
  }

  return (
    <CreateSection
      title={t("services.createFieldEnvVarsTitle")}
      description={t("services.createEnvVarsDescription")}
      ownEnter
    >
      {/* From @2xl the header and every row share one grid (rows are
          `contents`), so the headings sit over their columns whatever the
          buttons' widths in the active language. */}
      <div className="space-y-1.5 @2xl:grid @2xl:grid-cols-[1fr_1fr_auto_auto] @2xl:gap-x-2 @2xl:gap-y-1.5 @2xl:space-y-0">
        <span className="hidden px-0.5 text-xs text-muted-foreground @2xl:block">
          {t("services.createFieldEnvVarsKey")}
        </span>
        <span className="hidden px-0.5 text-xs text-muted-foreground @2xl:block">
          {t("services.createFieldEnvVarsValue")}
        </span>
        <span className="hidden @2xl:block" />
        <span className="hidden @2xl:block" />
        {shown.map((row, i) => {
          // Render's create form asks for a key once its row has a value
          // (its `key-required` test), so a typed value is never dropped
          // from the create unsaid (w4/772), and, once submitted, for a
          // blank key beside other rows (w4/776).
          const keyRequired =
            row.key === "" &&
            (row.value !== "" || (showRequired && shown.length > 1));
          const keyRule = row.key === "" ? null : envKeyRuleError(row.key);
          const keyInvalid =
            keyRequired || keyRule !== null || repeats.has(row);
          // The value rules (only whitespace, a NUL, an entry over the process
          // limit, a bad PORT) mark the value, as in the Edit editor (w21/050).
          const valueRule =
            row.key === "" ? null : envValueError(row.key, row.value);
          return (
            <div
              key={i}
              className="space-y-1 border-b pb-3 last:border-b-0 last:pb-0 @2xl:contents @2xl:space-y-0"
            >
              <div className="grid grid-cols-[minmax(0,1fr)_auto_auto] gap-2 @2xl:contents">
                <Input
                  id={`${baseId}-${i}-key`}
                  value={row.key}
                  onChange={(e) => patchRow(i, { key: e.target.value })}
                  onPaste={(event) => {
                    const entries = takeDotenvPaste(event);
                    if (entries.length > 0) pasteEntries(i, entries);
                  }}
                  placeholder={t("services.createFieldEnvVarsKeyPlaceholder")}
                  // Named by row so three rows don't read alike (w4/544).
                  aria-label={t("services.envRowKey", { n: String(i + 1) })}
                  aria-invalid={keyInvalid}
                  aria-describedby={
                    keyInvalid ? `${baseId}-${i}-error` : undefined
                  }
                  className="col-span-3 h-11 font-mono text-sm sm:h-9 @2xl:col-span-1"
                />
                <AutoTextarea
                  value={row.value}
                  onChange={(e) => patchRow(i, { value: e.target.value })}
                  placeholder={t("services.createFieldEnvVarsValuePlaceholder")}
                  aria-label={t("services.envRowValue", {
                    n: String(i + 1),
                  })}
                  aria-invalid={valueRule ? true : undefined}
                  aria-describedby={
                    valueRule ? `${baseId}-${i}-value-error` : undefined
                  }
                  className="min-h-11 py-2.5 font-mono text-sm sm:min-h-9 sm:py-1.5"
                />
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  className="h-11 min-w-11 sm:h-9 sm:min-w-9"
                  onClick={() => patchRow(i, { value: generateEnvValue() })}
                  aria-label={t("services.envRowGenerate", {
                    n: String(i + 1),
                  })}
                >
                  <Sparkles className="size-3.5" />
                  <span className="sr-only @md:not-sr-only">
                    {t("services.envGenerate")}
                  </span>
                </Button>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  className="size-11 sm:size-9"
                  onClick={() => onChange(removeRow(shown, i))}
                  aria-label={t("services.envRowRemove", {
                    n: String(i + 1),
                  })}
                >
                  <Trash2 className="size-3.5" />
                </Button>
              </div>
              {valueRule && (
                <p
                  id={`${baseId}-${i}-value-error`}
                  role="alert"
                  className="text-xs text-destructive @2xl:col-span-4"
                >
                  {t(ENV_VALUE_MESSAGES[valueRule])}
                </p>
              )}
              {keyInvalid && (
                <p
                  id={`${baseId}-${i}-error`}
                  role="alert"
                  className="text-xs text-destructive @2xl:col-span-4"
                >
                  {keyRequired
                    ? t("services.environmentNameRequired")
                    : keyRule
                      ? t(ENV_KEY_MESSAGES[keyRule])
                      : t("services.environmentDuplicateKey", {
                          key: row.key.trim(),
                        })}
                </p>
              )}
            </div>
          );
        })}
      </div>
      <div className="flex flex-wrap gap-2">
        <Button
          type="button"
          variant="outline"
          className="h-11 sm:h-9"
          onClick={addRow}
        >
          <Plus className="size-3.5" />
          {t("services.createFieldEnvVarsAdd")}
        </Button>
        <Button
          type="button"
          variant="outline"
          className="h-11 sm:h-9"
          onClick={() => setImportOpen(true)}
        >
          <FileUp className="size-3.5" />
          {t("services.envImport")}
        </Button>
      </div>
      <EnvImportDialog
        open={importOpen}
        onOpenChange={setImportOpen}
        onImport={importEntries}
      />
    </CreateSection>
  );
}
