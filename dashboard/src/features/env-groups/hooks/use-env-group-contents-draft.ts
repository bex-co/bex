import { useRef, useState } from "react";
import {
  isValidEnvGroupName,
  isValidEnvVarKey,
  isValidSecretFileName,
} from "@/features/env-groups/lib/validation";
import {
  duplicateNames,
  envValueError,
} from "@/features/services/lib/environment-draft";
import {
  upsertDotenvEntries,
  type DotenvEntry,
} from "@/features/services/lib/dotenv-import";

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
function blankEnvVar(row: EnvVarRow): boolean {
  return row.key.trim() === "" && row.value === "" && !row.generateValue;
}

function blankSecretFile(row: SecretFileRow): boolean {
  return row.name.trim() === "" && row.content === "";
}

export type EnvGroupContentsDraft = ReturnType<typeof useEnvGroupContentsDraft>;

/**
 * A new env group's name, environment variables and secret files, as the
 * create dialog and Render's New Environment Group page edit them (w1/m684).
 * `contents()` is what the create mutation takes for them; blank rows are
 * left out.
 */
export function useEnvGroupContentsDraft({
  blankRow = false,
  initialEnvVars = [],
}: {
  /** Open with one empty variable row, as Render's page does. */
  blankRow?: boolean;
  /**
   * Open with these variables instead, as Render's page does when a
   * service's Export → Create environment group opened it (w4/m739).
   */
  initialEnvVars?: readonly DotenvEntry[];
} = {}) {
  const [name, setName] = useState("");
  const [envVars, setEnvVars] = useState<EnvVarRow[]>(() =>
    initialEnvVars.length > 0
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
  // The first render's rows took ids 0…n-1.
  const nextRowId = useRef(envVars.length);
  const [secretFiles, setSecretFiles] = useState<SecretFileRow[]>([]);
  const [invalid, setInvalid] = useState(false);
  const [importOpen, setImportOpen] = useState(false);
  const filledVars = envVars.filter((row) => !blankEnvVar(row));
  const filledFiles = secretFiles.filter((row) => !blankSecretFile(row));
  const duplicateKeys = duplicateNames(
    filledVars.map((variable) => variable.key),
  );
  const duplicateFiles = duplicateNames(filledFiles.map((file) => file.name));
  const contentsDistinct =
    duplicateKeys.size === 0 && duplicateFiles.size === 0;
  const contentsValid =
    filledVars.every(
      (variable) =>
        isValidEnvVarKey(variable.key) &&
        (variable.generateValue ||
          envValueError(variable.key.trim(), variable.value) === null),
    ) &&
    filledFiles.every((file) => isValidSecretFileName(file.name)) &&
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

  // `replacing`: the row a `.env` was pasted into, which its variables take
  // the place of, as on Render.
  function importEnvVars(entries: DotenvEntry[], replacing?: number) {
    setEnvVars((current) =>
      upsertDotenvEntries(
        current.filter((row) => row.id !== replacing && !blankEnvVar(row)),
        entries,
        (row) => row.key,
        (row, entry) => ({
          ...row,
          value: entry.value,
          generateValue: false,
        }),
        (entry) => ({
          id: nextRowId.current++,
          key: entry.key,
          value: entry.value,
          generateValue: false,
        }),
      ),
    );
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
    duplicateKeys,
    duplicateFiles,
    contentsDistinct,
    contentsValid,
    addEnvVar,
    addSecretFile,
    importEnvVars,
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
