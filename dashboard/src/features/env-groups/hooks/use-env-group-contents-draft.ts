import { useRef, useState } from "react";
import {
  isValidEnvGroupName,
  isValidEnvVarKey,
  isValidSecretFileName,
} from "@/features/env-groups/lib/validation";
import {
  envValueError,
  repeatedRows,
} from "@/features/services/lib/environment-draft";
import type { DotenvEntry } from "@/features/services/lib/dotenv-import";

interface EnvVarRow {
  id: number;
  key: string;
  value: string;
  generateValue: boolean;
}

interface SecretFileRow {
  id: number;
  name: string;
  content: string;
}

/** A row nothing was typed into, which a create leaves out: Render's page
 *  opens with one, and it must not block the create (w1/m684). */
export function blankEnvVar(row: EnvVarRow): boolean {
  return row.key.trim() === "" && row.value === "" && !row.generateValue;
}

/** A blank row beside other rows, whose key Render's create form says is
 *  Required once submitted (its `key-required` test, w4/776). */
export function blankEnvVarRefused(
  row: EnvVarRow,
  rows: readonly EnvVarRow[],
): boolean {
  return rows.length > 1 && blankEnvVar(row);
}

export function blankSecretFile(row: SecretFileRow): boolean {
  return row.name.trim() === "" && row.content === "";
}

export type EnvGroupContentsDraft = ReturnType<typeof useEnvGroupContentsDraft>;

/**
 * A new env group's name, environment variables and secret files, as
 * Render's New Environment Group page edits them (w1/m684).
 * `contents()` is what the create mutation takes for them; blank rows are
 * left out.
 */
export function useEnvGroupContentsDraft({
  blankRow = false,
  initialEnvVars = [],
  initialSecretFiles = [],
}: {
  /** Open with one empty variable row, as Render's page does. */
  blankRow?: boolean;
  /**
   * Open with these variables and files instead, as Render's page does when
   * a service's Create environment group opened it (w4/m739, w6/211).
   */
  initialEnvVars?: readonly DotenvEntry[];
  initialSecretFiles?: readonly { name: string; content: string }[];
} = {}) {
  const handed = initialEnvVars.length > 0 || initialSecretFiles.length > 0;
  const [name, setName] = useState("");
  const [envVars, setEnvVars] = useState<EnvVarRow[]>(() =>
    handed
      ? initialEnvVars.map(({ key, value }, id) => ({
          id,
          key,
          value,
          generateValue: false,
        }))
      : blankRow
        ? [{ id: 0, key: "", value: "", generateValue: false }]
        : [],
  );
  const [secretFiles, setSecretFiles] = useState<SecretFileRow[]>(() =>
    initialSecretFiles.map(({ name, content }, index) => ({
      id: envVars.length + index,
      name,
      content,
    })),
  );
  // The first render's rows took ids 0…n-1.
  const nextRowId = useRef(envVars.length + secretFiles.length);
  const [invalid, setInvalid] = useState(false);
  const [importOpen, setImportOpen] = useState(false);
  const filledVars = envVars.filter((row) => !blankEnvVar(row));
  const filledFiles = secretFiles.filter((row) => !blankSecretFile(row));
  // The rows a name repeats on, after its first (w4/772).
  const repeatedKeys = repeatedRows(envVars, (variable) => variable.key);
  const repeatedFiles = repeatedRows(secretFiles, (file) => file.name);
  const contentsDistinct = repeatedKeys.size === 0 && repeatedFiles.size === 0;
  const contentsValid =
    filledVars.every(
      (variable) =>
        isValidEnvVarKey(variable.key) &&
        (variable.generateValue ||
          envValueError(variable.key.trim(), variable.value) === null),
    ) &&
    filledFiles.every((file) => isValidSecretFileName(file.name)) &&
    !envVars.some((variable) => blankEnvVarRefused(variable, envVars)) &&
    contentsDistinct;

  function addEnvVar() {
    setEnvVars((current) => [
      ...current,
      { id: nextRowId.current++, key: "", value: "", generateValue: false },
    ]);
  }

  function addSecretFile() {
    setSecretFiles((current) => [
      ...current,
      { id: nextRowId.current++, name: "", content: "" },
    ]);
  }

  // Every variable becomes a row of its own, a key the page already holds
  // included, as Render's page adds them (w4/772).
  function envVarRows(entries: readonly DotenvEntry[]): EnvVarRow[] {
    return entries.map(({ key, value }) => ({
      id: nextRowId.current++,
      key,
      value,
      generateValue: false,
    }));
  }

  // Render's import first drops the rows nothing was typed into (its `Z`).
  function importEnvVars(entries: DotenvEntry[]) {
    setEnvVars((current) => [
      ...current.filter(
        (row) =>
          row.key.trim() !== "" || row.value.trim() !== "" || row.generateValue,
      ),
      ...envVarRows(entries),
    ]);
  }

  // A `.env` pasted into a Key field: its variables take the place of the row
  // it was pasted into, as on Render.
  function pasteEnvVars(replacing: number, entries: DotenvEntry[]) {
    setEnvVars((current) => [
      ...current.filter((row) => row.id !== replacing),
      ...envVarRows(entries),
    ]);
  }

  return {
    name,
    setName,
    nameValid: isValidEnvGroupName(name),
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
    contentsDistinct,
    contentsValid,
    addEnvVar,
    addSecretFile,
    importEnvVars,
    pasteEnvVars,
    contents: () => ({
      name: name.trim(),
      envVars: filledVars.map((variable) => ({
        key: variable.key.trim(),
        value: variable.generateValue ? undefined : variable.value,
        generateValue: variable.generateValue || undefined,
      })),
      secretFiles: filledFiles.map((file) => ({
        name: file.name.trim(),
        content: file.content,
      })),
    }),
  };
}
