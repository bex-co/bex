import { flushSync } from "react-dom";
import { FileUp, Plus, Trash2, WandSparkles } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { Input } from "@/common/components/ui/input";
import { AutoTextarea } from "@/common/components/ui/auto-textarea";
import { Label } from "@/common/components/ui/label";
import { Textarea } from "@/common/components/ui/textarea";
import { LabelError } from "@/common/components/label-error";
import { isInvalidLabel } from "@/common/lib/utils/resource-label";
import { useTranslations } from "@/common/hooks/use-translations";
import { isValidEnvGroupName } from "@/features/env-groups/lib/validation";
import { EnvImportDialog } from "@/features/services/components/env-import-dialog";
import { takeDotenvPaste } from "@/features/services/lib/dotenv-import";
import {
  envKeyRuleError,
  envValueError,
  secretFileNameRuleError,
} from "@/features/services/lib/environment-draft";
import {
  ENV_KEY_MESSAGES,
  ENV_VALUE_MESSAGES,
  SECRET_FILE_NAME_MESSAGES,
} from "@/features/services/lib/environment-rule-messages";
import { generateEnvValue } from "@/features/services/lib/generate-env-value";
import {
  blankEnvVar,
  blankEnvVarRefused,
  blankSecretFile,
  type EnvGroupContentsDraft,
} from "@/features/env-groups/hooks/use-env-group-contents-draft";

/**
 * The group's name, its Environment Variables and its Secret Files, with the
 * .env import, as one block both create surfaces draw.
 */
export function EnvGroupContentsFields({
  draft,
}: {
  draft: EnvGroupContentsDraft;
}) {
  const { t } = useTranslations();
  const {
    name,
    setName,
    envVars,
    setEnvVars,
    secretFiles,
    setSecretFiles,
    invalid,
    setInvalid,
    importOpen,
    setImportOpen,
    repeatedKeys,
    repeatedFiles,
    addEnvVar,
    addSecretFile,
    importEnvVars,
    pasteEnvVars,
  } = draft;
  // Render's page goes on in the row it adds, after a press by mouse too.
  function addRow(add: () => number, field: "var-key" | "file-name") {
    const id = flushSync(add);
    document.getElementById(`env-group-${field}-${id}`)?.focus();
  }
  return (
    <>
      <div className="space-y-2">
        <Label htmlFor="env-group-name">{t("envGroups.nameLabel")}</Label>
        <Input
          id="env-group-name"
          value={name}
          onChange={(event) => {
            setName(event.target.value);
            setInvalid(false);
          }}
          placeholder={t("envGroups.namePlaceholder")}
          aria-invalid={
            (invalid && !isValidEnvGroupName(name)) || isInvalidLabel(name)
          }
          aria-describedby={
            isInvalidLabel(name)
              ? "env-group-name-label-error"
              : invalid && !isValidEnvGroupName(name)
                ? "env-group-name-invalid"
                : undefined
          }
          autoComplete="off"
        />
        {isInvalidLabel(name) ? (
          <LabelError id="env-group-name-label-error" value={name} />
        ) : invalid && !isValidEnvGroupName(name) ? (
          <p id="env-group-name-invalid" className="text-destructive text-sm">
            {t("envGroups.invalidName")}
          </p>
        ) : null}
      </div>

      <section className="space-y-3 rounded-md border p-4">
        <div>
          <h2 className="font-medium">{t("envGroups.createVarsTitle")}</h2>
          <p className="text-sm text-muted-foreground">
            {t("envGroups.createVarsDescription")}
          </p>
        </div>
        {envVars.map((variable, index) => {
          const key = variable.key.trim();
          // A rule breaks as it is typed, as in the create wizard; a lone
          // blank row is left out of the create, so it breaks none. A blank
          // key on a row with a value is Required, in Render's words
          // (w4/771), and so, once the create was refused, is a blank row
          // beside others (w4/776).
          const keyRule = envKeyRuleError(key);
          const keyError =
            key === ""
              ? blankEnvVar(variable) &&
                !(invalid && blankEnvVarRefused(variable, envVars))
                ? null
                : t("services.environmentNameRequired")
              : keyRule
                ? t(ENV_KEY_MESSAGES[keyRule])
                : repeatedKeys.has(variable)
                  ? t("services.environmentDuplicateKey", { key })
                  : null;
          const valueRule =
            key === "" ? null : envValueError(key, variable.value);
          const keyErrorId = `env-group-var-key-${variable.id}-error`;
          const valueErrorId = `env-group-var-value-${variable.id}-error`;
          return (
            <div
              key={variable.id}
              className="grid gap-2 sm:grid-cols-[1fr_1fr_auto_auto]"
            >
              <div className="space-y-1">
                <Label htmlFor={`env-group-var-key-${variable.id}`}>
                  {t("envGroups.varKeyLabel")}
                </Label>
                <Input
                  id={`env-group-var-key-${variable.id}`}
                  value={variable.key}
                  onChange={(event) => {
                    const key = event.target.value;
                    setEnvVars((current) =>
                      current.map((row) =>
                        row.id === variable.id ? { ...row, key } : row,
                      ),
                    );
                    setInvalid(false);
                  }}
                  // A .env pasted here becomes its variables' rows in place of
                  // this one, as on Render (w4/m739).
                  onPaste={(event) => {
                    const entries = takeDotenvPaste(event);
                    if (entries.length > 0) {
                      pasteEnvVars(variable.id, entries);
                      setInvalid(false);
                    }
                  }}
                  // Named by its row as Remove is (w4/544); the visible label
                  // stays the column's, and the name keeps its word.
                  aria-label={t("services.envRowKey", { n: String(index + 1) })}
                  aria-invalid={keyError !== null}
                  aria-describedby={keyError ? keyErrorId : undefined}
                  placeholder={t("envGroups.varKeyPlaceholder")}
                />
                {keyError ? (
                  <p
                    id={keyErrorId}
                    role="alert"
                    className="text-destructive text-sm"
                  >
                    {keyError}
                  </p>
                ) : null}
              </div>
              <div className="space-y-1">
                <Label htmlFor={`env-group-var-value-${variable.id}`}>
                  {t("envGroups.varValueLabel")}
                </Label>
                <AutoTextarea
                  id={`env-group-var-value-${variable.id}`}
                  masked
                  value={variable.value}
                  onChange={(event) => {
                    const value = event.target.value;
                    setEnvVars((current) =>
                      current.map((row) =>
                        row.id === variable.id ? { ...row, value } : row,
                      ),
                    );
                  }}
                  placeholder={t("envGroups.varValuePlaceholder")}
                  aria-label={t("services.envRowValue", {
                    n: String(index + 1),
                  })}
                  aria-invalid={valueRule ? true : undefined}
                  aria-describedby={valueRule ? valueErrorId : undefined}
                />
                {valueRule ? (
                  <p
                    id={valueErrorId}
                    role="alert"
                    className="text-destructive text-sm"
                  >
                    {t(ENV_VALUE_MESSAGES[valueRule])}
                  </p>
                ) : null}
              </div>
              <Button
                type="button"
                variant="outline"
                className="self-end"
                aria-label={t("services.envRowGenerate", {
                  n: String(index + 1),
                })}
                onClick={() => {
                  setEnvVars((current) =>
                    current.map((row) =>
                      row.id === variable.id
                        ? { ...row, value: generateEnvValue() }
                        : row,
                    ),
                  );
                  setInvalid(false);
                }}
              >
                <WandSparkles />
                {t("envGroups.generateValue")}
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="self-end"
                aria-label={t("services.envRowRemove", { n: index + 1 })}
                onClick={() =>
                  setEnvVars((current) =>
                    current.filter((row) => row.id !== variable.id),
                  )
                }
              >
                <Trash2 />
              </Button>
            </div>
          );
        })}
        <div className="flex flex-wrap gap-2">
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => addRow(addEnvVar, "var-key")}
          >
            <Plus />
            {t("envGroups.addInitialVar")}
          </Button>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => setImportOpen(true)}
          >
            <FileUp /> {t("envGroups.importEnv")}
          </Button>
        </div>
      </section>

      <section className="space-y-3 rounded-md border p-4">
        <div>
          <h2 className="font-medium">{t("envGroups.createFilesTitle")}</h2>
          <p className="text-sm text-muted-foreground">
            {t("envGroups.createFilesDescription")}
          </p>
        </div>
        {secretFiles.map((file, index) => {
          const fileName = file.name.trim();
          const nameRule = secretFileNameRuleError(fileName);
          const nameError =
            fileName === ""
              ? blankSecretFile(file)
                ? null
                : t("services.environmentNameRequired")
              : nameRule
                ? t(SECRET_FILE_NAME_MESSAGES[nameRule])
                : repeatedFiles.has(file)
                  ? t("services.environmentDuplicateKey", { key: fileName })
                  : null;
          const nameErrorId = `env-group-file-name-${file.id}-error`;
          return (
            <div
              key={file.id}
              className="grid gap-2 sm:grid-cols-[1fr_2fr_auto]"
            >
              <div className="space-y-1">
                <Label htmlFor={`env-group-file-name-${file.id}`}>
                  {t("envGroups.fileNameLabel")}
                </Label>
                <Input
                  id={`env-group-file-name-${file.id}`}
                  value={file.name}
                  onChange={(event) => {
                    const fileName = event.target.value;
                    setSecretFiles((current) =>
                      current.map((row) =>
                        row.id === file.id ? { ...row, name: fileName } : row,
                      ),
                    );
                    setInvalid(false);
                  }}
                  aria-label={t("services.fileRowName", {
                    n: String(index + 1),
                  })}
                  aria-invalid={nameError !== null}
                  aria-describedby={nameError ? nameErrorId : undefined}
                  placeholder={t("envGroups.fileNamePlaceholder")}
                />
                {nameError ? (
                  <p
                    id={nameErrorId}
                    role="alert"
                    className="text-destructive text-sm"
                  >
                    {nameError}
                  </p>
                ) : null}
              </div>
              <div className="space-y-1">
                <Label htmlFor={`env-group-file-content-${file.id}`}>
                  {t("envGroups.fileContentLabel")}
                </Label>
                <Textarea
                  id={`env-group-file-content-${file.id}`}
                  value={file.content}
                  onChange={(event) => {
                    const content = event.target.value;
                    setSecretFiles((current) =>
                      current.map((row) =>
                        row.id === file.id ? { ...row, content } : row,
                      ),
                    );
                  }}
                  placeholder={t("envGroups.fileContentPlaceholder")}
                  aria-label={t("services.fileRowContent", {
                    n: String(index + 1),
                  })}
                />
              </div>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="self-end"
                aria-label={t("services.fileRowRemove", { n: index + 1 })}
                onClick={() =>
                  setSecretFiles((current) =>
                    current.filter((row) => row.id !== file.id),
                  )
                }
              >
                <Trash2 />
              </Button>
            </div>
          );
        })}
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={() => addRow(addSecretFile, "file-name")}
        >
          <Plus />
          {t("envGroups.addInitialFile")}
        </Button>
      </section>

      <EnvImportDialog
        open={importOpen}
        onOpenChange={setImportOpen}
        onImport={importEnvVars}
      />
    </>
  );
}

/** Why a create was refused before it was sent: a variable or file name the
 *  server would refuse. */
export function EnvGroupContentsInvalid({
  draft,
}: {
  draft: EnvGroupContentsDraft;
}) {
  const { t } = useTranslations();
  const { invalid, contentsValid } = draft;
  return invalid && !contentsValid ? (
    <p className="text-destructive text-sm" role="alert">
      {t("envGroups.invalidInitialContents")}
    </p>
  ) : null;
}
