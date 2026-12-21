// An environment variable name and a secret file name are both a Kubernetes
// Secret key: letters, digits, "-", "_" and ".", at most 253 characters, never
// "." or starting with "..". Render's own templates use dotted variable names
// (w5/m150). bex-api applies Kubernetes' own check (IsConfigMapKey), and
// lego/backend/internal/core/testdata/config-key-vectors.json pins both sides to
// the same answers (w5/m118).
export const VALID_ENV_KEY = /^(?!\.\.)(?!\.$)[-._a-zA-Z0-9]{1,253}$/;

const VALID_SECRET_FILE_NAME = /^[-._a-zA-Z0-9]{1,253}$/;

// Render's editor holds names to its own rules on top (the yup schema in its
// dashboard chunk `VariablesActionButtons-*.js`, read 2026-12-01; quoted in
// docs/render-artifacts/service-environment-page.md): a key does not start
// with a digit and is not a lone "_" or "."; a secret file name starts with a
// letter or ".". A name that passes them must still be a Kubernetes Secret
// key, or bex-api would refuse it (w4/m739).
const RENDER_ENV_KEY = /^[-._a-zA-Z][-._a-zA-Z0-9]*$/;
const RENDER_SECRET_FILE_NAME = /^[.a-zA-Z][-._a-zA-Z0-9]*$/;

/**
 * Why a name is refused: Render's character rule (`invalid`), a lone "_" or
 * "." as a key (`single`), or only the platform's bounds of 253 characters,
 * never "." and never starting with ".." (`platform`). Each has its own
 * message. Callers pass the name as it will be sent.
 */
export type NameRuleError = "invalid" | "single" | "platform";

export function envKeyRuleError(key: string): NameRuleError | null {
  if (!RENDER_ENV_KEY.test(key)) return "invalid";
  if (key === "_" || key === ".") return "single";
  return VALID_ENV_KEY.test(key) ? null : "platform";
}

export function isValidEnvKey(key: string): boolean {
  return envKeyRuleError(key) === null;
}

export function secretFileNameRuleError(
  name: string,
): Exclude<NameRuleError, "single"> | null {
  if (!RENDER_SECRET_FILE_NAME.test(name)) return "invalid";
  return isPlatformSecretFileName(name) ? null : "platform";
}

export function isValidSecretFileName(name: string): boolean {
  return secretFileNameRuleError(name) === null;
}

/** The Kubernetes Secret-key rule alone, which bex-api applies to a file name. */
export function isPlatformSecretFileName(name: string): boolean {
  return (
    VALID_SECRET_FILE_NAME.test(name) && name !== "." && !name.startsWith("..")
  );
}
/**
 * bex-api's per-service (and per-environment-group) quotas
 * (`lego/backend/internal/secrets/service.go`, ADR066 #6): 500 entries in
 * each map (`maxEnvKeys` / `maxSecretFiles`); environment variables at most
 * 512 KiB of names plus values (`maxSecretMapBytes`); secret files Render's
 * "combined size … cannot exceed 1 MB", 1 MiB of contents with names not
 * counted (`maxSecretFilesBytes`, w4/m363). All in UTF-8 bytes. The draft
 * checks what it can see; values the editor never revealed are opaque here,
 * so the server remains the authority (w1/m147).
 */
export const MAX_ENVIRONMENT_ENTRIES = 500;
export const MAX_ENVIRONMENT_MAP_BYTES = 512 * 1024;
export const MAX_SECRET_FILES_TOTAL_BYTES = 1024 * 1024;

/**
 * The upload path's read guard: a file larger than this is never read into
 * memory. Render's Upload files adds a file of any size and leaves it to the
 * save, so the editor adds it too, as a row holding no contents and counting
 * the file's size (`unreadBytes`), which the limit rule marks (w4/804). A
 * smaller one over the 1 MiB limit is read and marked the same way (w4/800).
 */
export const MAX_SECRET_FILE_READ_BYTES = 10 * 1024 * 1024;

export interface EnvDraftRow {
  id: string;
  originalKey: string | null;
  key: string;
  value: string | null;
  valueChanged: boolean;
  /**
   * The service's Blueprint declares this variable with a value. The row is
   * edited like any other, as on Render, and says that the next Blueprint
   * sync writes the file's value back (w4/m741).
   */
  blueprintManaged?: boolean;
  deleted: boolean;
}

export interface SecretFileDraftRow {
  id: string;
  originalName: string | null;
  name: string;
  content: string | null;
  contentChanged: boolean;
  deleted: boolean;
  /**
   * The size of an uploaded file too large to read (MAX_SECRET_FILE_READ_BYTES):
   * the row's `content` is empty because its contents were never read, and the
   * limit rule counts these bytes, so Save waits until the row is removed or
   * its contents are replaced (w4/804).
   */
  unreadBytes?: number;
}

/**
 * One card's draft of environment variables. `baseRevision` is the opaque
 * revision the draft was opened from for a revision-aware resource (an
 * environment group, w4/m161): captured once at Edit and sent as
 * `expectedRevision`. Polls never move an open draft's base; only a sibling
 * card's own CAS-verified save advancing from that exact revision may hand
 * its resulting revision forward (w35/m1085).
 */
export interface EnvVarsDraft {
  rows: EnvDraftRow[];
  baseRevision?: string;
}

/** One card's draft of secret files, independent of the variables card. */
export interface SecretFilesDraft {
  rows: SecretFileDraftRow[];
  baseRevision?: string;
}

/**
 * Per-card drafts persisted to sessionStorage across a reload or reauth
 * redirect (w3/m80 t005, w35/m1085). Only cards with unsaved edits are stored,
 * and loaded-only values are stripped before writing.
 */
export interface StoredEnvironmentDrafts {
  envVars?: EnvVarsDraft | null;
  secretFiles?: SecretFilesDraft | null;
}

/** True for a row added in this draft — one with no counterpart on the server. */
export function isNewDraftRow(row: EnvDraftRow | SecretFileDraftRow): boolean {
  return ("originalKey" in row ? row.originalKey : row.originalName) == null;
}

/**
 * A row Render's editor calls empty (`S` in `evcommon-*.js`): never saved,
 * with nothing but whitespace in its name and its value. Import from .env
 * clears such rows away before it adds (w4/772), and Delete removes one
 * outright where it strikes any other through with Restore (w4/776).
 */
export function isEmptyNewRow(row: EnvDraftRow | SecretFileDraftRow): boolean {
  const [name, value] =
    "originalKey" in row ? [row.key, row.value] : [row.name, row.content];
  return (
    isNewDraftRow(row) &&
    name.trim() === "" &&
    (value ?? "").trim() === "" &&
    !("unreadBytes" in row && row.unreadBytes != null)
  );
}

/** The mask standing in for an unrevealed value, shared by every row renderer. */
export const MASKED_VALUE = "••••••••••••";

export interface EnvironmentPatchInput {
  envVars: Array<{
    key: string;
    fromKey?: string;
    value?: string;
    generateValue?: boolean;
    delete?: boolean;
  }>;
  secretFiles: Array<{
    name: string;
    fromName?: string;
    content?: string;
    delete?: boolean;
  }>;
}

export type EnvVarsValidation = Record<
  string,
  NameRuleError | "duplicate" | "value" | "limit" | EnvValueError
>;

export type SecretFilesValidation = Record<
  string,
  Exclude<NameRuleError, "single"> | "duplicate" | "content" | "limit"
>;

function reidentifyRows<R extends { id: string }>(
  rows: readonly R[],
  prefix: string,
  allocate: () => number,
): R[] {
  return rows.map((row) => ({ ...row, id: `${prefix}:${allocate()}` }));
}

function parseCardDraft<R>(
  raw: unknown,
): { rows: R[]; baseRevision?: string } | null {
  if (!raw || typeof raw !== "object") return null;
  const candidate = raw as { rows?: unknown; baseRevision?: unknown };
  if (!Array.isArray(candidate.rows)) return null;
  return {
    rows: candidate.rows as R[],
    ...(typeof candidate.baseRevision === "string"
      ? { baseRevision: candidate.baseRevision }
      : {}),
  };
}

/**
 * Re-key a restored card draft's rows through the live editor's allocator so
 * newly added rows cannot collide with ids from a previous mount (w4/139).
 * Every non-id field — including `baseRevision` (w4/m161) — carries through.
 */
export function reidentifyEnvVarsDraft(
  draft: EnvVarsDraft,
  allocate: () => number,
): EnvVarsDraft {
  return {
    ...draft,
    rows: reidentifyRows(draft.rows, "restored-env", allocate),
  };
}

export function reidentifySecretFilesDraft(
  draft: SecretFilesDraft,
  allocate: () => number,
): SecretFilesDraft {
  return {
    ...draft,
    rows: reidentifyRows(draft.rows, "restored-file", allocate),
  };
}

/**
 * Reads a persisted reauth payload from either the per-card format (w35/m1085)
 * or the pre-split combined format (`{ envVars: EnvDraftRow[], secretFiles:
 * SecretFileDraftRow[], baseRevision? }`), opening only cards that held
 * unsaved edits so a pre-split draft restores cleanly without reopening an
 * untouched card.
 */
export function parseStoredEnvironmentDrafts(
  stored: unknown,
): StoredEnvironmentDrafts {
  if (!stored || typeof stored !== "object") return {};
  const record = stored as Record<string, unknown>;
  // Legacy combined EnvironmentDraft shape: arrays directly on the root object.
  if (Array.isArray(record.envVars) || Array.isArray(record.secretFiles)) {
    const baseRevision =
      typeof record.baseRevision === "string" ? record.baseRevision : undefined;
    const legacyEnv = Array.isArray(record.envVars)
      ? (record.envVars as EnvDraftRow[])
      : [];
    const legacyFiles = Array.isArray(record.secretFiles)
      ? (record.secretFiles as SecretFileDraftRow[])
      : [];
    return {
      envVars:
        envVarsDraftPatch(legacyEnv).length > 0
          ? { rows: legacyEnv, ...(baseRevision ? { baseRevision } : {}) }
          : null,
      secretFiles:
        secretFilesDraftPatch(legacyFiles).length > 0
          ? { rows: legacyFiles, ...(baseRevision ? { baseRevision } : {}) }
          : null,
    };
  }
  return {
    envVars: parseCardDraft<EnvDraftRow>(record.envVars),
    secretFiles: parseCardDraft<SecretFileDraftRow>(record.secretFiles),
  };
}

/**
 * The Variables draft Edit opens. A saved value starts unloaded (`null`),
 * unless the read view already shows it (`revealed`): Render's form keeps what
 * its Show loaded when the card turns to Edit (w1/207).
 */
export function createEnvVarsDraft(
  envKeys: readonly string[],
  blueprintManagedKeys: ReadonlySet<string> = new Set(),
  revealed: (key: string) => string | null = () => null,
): EnvVarsDraft {
  return {
    rows: envKeys.map((key) => ({
      id: `env:${key}`,
      originalKey: key,
      key,
      value: revealed(key),
      valueChanged: false,
      blueprintManaged: blueprintManagedKeys.has(key),
      deleted: false,
    })),
  };
}

/**
 * The Secret Files draft Edit opens. A saved file's contents start unloaded
 * (`null`), unless the read view already shows them (`revealedFile`, w1/255).
 */
export function createSecretFilesDraft(
  fileNames: readonly string[],
  revealedFile: (name: string) => string | null = () => null,
): SecretFilesDraft {
  return {
    rows: fileNames.map((name) => ({
      id: `file:${name}`,
      originalName: name,
      name,
      content: revealedFile(name),
      contentChanged: false,
      deleted: false,
    })),
  };
}

/**
 * Puts a saved value its row loaded into the Variables draft, as Render's `z`
 * does: only into a value still unloaded, so one the user has typed is never
 * replaced (w1/207). The value stays unchanged, so the save leaves it out.
 */
export function withLoadedValue(
  draft: EnvVarsDraft,
  rowID: string,
  value: string,
): EnvVarsDraft {
  return {
    ...draft,
    rows: draft.rows.map((row) =>
      row.id === rowID && row.value == null ? { ...row, value } : row,
    ),
  };
}

/** The same for a saved secret file's contents (w1/255). */
export function withLoadedContent(
  draft: SecretFilesDraft,
  rowID: string,
  content: string,
): SecretFilesDraft {
  return {
    ...draft,
    rows: draft.rows.map((row) =>
      row.id === rowID && row.content == null ? { ...row, content } : row,
    ),
  };
}

/**
 * The Variables draft without saved values it holds only because they were
 * loaded to be shown, not changed (w1/207). Used for sessionStorage and when
 * sensitive-read capability is revoked (w6/m144).
 */
export function withoutLoadedEnvValues(draft: EnvVarsDraft): EnvVarsDraft {
  return {
    ...draft,
    rows: draft.rows.map((row) =>
      row.originalKey != null && !row.valueChanged && row.value != null
        ? { ...row, value: null }
        : row,
    ),
  };
}

/** The same for the Secret Files draft (w1/255). */
export function withoutLoadedFileContents(
  draft: SecretFilesDraft,
): SecretFilesDraft {
  return {
    ...draft,
    rows: draft.rows.map((row) =>
      row.originalName != null && !row.contentChanged && row.content != null
        ? { ...row, content: null }
        : row,
    ),
  };
}

// Env vars and secret files are the same row algorithm under two field names
// (key/value/valueChanged vs name/content/contentChanged). A lens names the
// four members once per kind so validation and patch derivation are written
// once — the two spellings had drifted apart before only by luck.
interface RowLens<R> {
  original: (row: R) => string | null;
  name: (row: R) => string;
  value: (row: R) => string | null;
  changed: (row: R) => boolean;
  /** Bytes the row holds but the draft never read (w4/804). */
  unreadBytes?: (row: R) => number | undefined;
}

const ENV_LENS: RowLens<EnvDraftRow> = {
  original: (row) => row.originalKey,
  name: (row) => row.key,
  value: (row) => row.value,
  changed: (row) => row.valueChanged,
};

const FILE_LENS: RowLens<SecretFileDraftRow> = {
  original: (row) => row.originalName,
  name: (row) => row.name,
  value: (row) => row.content,
  changed: (row) => row.contentChanged,
  unreadBytes: (row) => row.unreadBytes,
};

/**
 * The rows whose trimmed, non-empty name an earlier row already holds. These
 * are the repeats Render's `no-dup-keys` test marks `Duplicate key "<key>" is
 * not allowed.`, and the first row with the name is left unmarked (w4/772).
 * The create forms and the Edit editors share this one comparison (w21/015).
 */
export function repeatedRows<R>(
  rows: readonly R[],
  nameOf: (row: R) => string,
): Set<R> {
  const seen = new Set<string>();
  const repeats = new Set<R>();
  for (const row of rows) {
    const name = nameOf(row).trim();
    if (name === "") continue;
    if (seen.has(name)) repeats.add(row);
    else seen.add(name);
  }
  return repeats;
}

// Every live row's name is checked, a saved one too, as Render's form checks
// every row. A row's own name rule comes before its being a repeat, as in
// Render's form, where each row's errors are listed ahead of the list's.
function validateRows<
  R extends { id: string; deleted: boolean },
  N extends string,
  E extends string,
>(
  rows: readonly R[],
  lens: RowLens<R>,
  nameError: (name: string) => N | null,
  missingValue: E,
): Record<string, N | E | "duplicate"> {
  const errors: Record<string, N | E | "duplicate"> = {};
  const live = rows.filter((row) => !row.deleted);
  const repeats = repeatedRows(live, lens.name);
  for (const row of live) {
    const problem = nameError(lens.name(row).trim());
    if (problem) errors[row.id] = problem;
    else if (repeats.has(row)) errors[row.id] = "duplicate";
    if (lens.original(row) == null && lens.value(row) == null) {
      errors[row.id] = missingValue;
    }
  }
  return errors;
}

/**
 * The bytes `text` takes as UTF-8, exactly as `TextEncoder` counts them (a
 * lone surrogate encodes as U+FFFD's three bytes), without encoding it: the
 * quota and entry checks run over every row on each keystroke.
 */
export function utf8ByteLength(text: string): number {
  let bytes = 0;
  for (let i = 0; i < text.length; i++) {
    const code = text.charCodeAt(i);
    if (code < 0x80) bytes += 1;
    else if (code < 0x800) bytes += 2;
    else if (
      code >= 0xd800 &&
      code <= 0xdbff &&
      (text.charCodeAt(i + 1) & 0xfc00) === 0xdc00
    ) {
      // A surrogate pair: one code point beyond the BMP.
      bytes += 4;
      i++;
    } else bytes += 3;
  }
  return bytes;
}

// flagOverLimit marks the rows that push a map past the quota, without
// replacing a more specific error. Only rows this draft adds or rewrites are
// flagged: they are what the save would grow the map by. An already-saved
// opaque row is never flagged, so a map that is over quota today can still be
// shrunk (deleting frees room, ADR066 #6). The quota says how bytes count:
// env vars count names and values, secret files their contents only.
interface MapQuota {
  maxBytes: number;
  countsNames: boolean;
}

const ENV_QUOTA: MapQuota = {
  maxBytes: MAX_ENVIRONMENT_MAP_BYTES,
  countsNames: true,
};
const FILES_QUOTA: MapQuota = {
  maxBytes: MAX_SECRET_FILES_TOTAL_BYTES,
  countsNames: false,
};

// quotaBreach measures entries against quota: too many entries, or too many
// bytes among the values it can see (a null value is opaque and not counted)
// and the files an upload added without reading them (w4/804).
function quotaBreach(
  entries: readonly {
    name: string;
    value: string | null;
    unreadBytes?: number;
  }[],
  quota: MapQuota,
): { tooMany: boolean; tooLarge: boolean } {
  const knownBytes = entries.reduce((total, { name, value, unreadBytes }) => {
    if (value == null) return total;
    const counted = quota.countsNames ? name.trim() + value : value;
    return total + utf8ByteLength(counted) + (unreadBytes ?? 0);
  }, 0);
  return {
    tooMany: entries.length > MAX_ENVIRONMENT_ENTRIES,
    tooLarge: knownBytes > quota.maxBytes,
  };
}

/**
 * True when a create's secret files break the quota the Environment editor
 * checks: more than 500 files, or more than 1 MiB of contents (w4/658).
 */
export function secretFilesOverLimit(
  files: readonly { name: string; content: string }[],
): boolean {
  const { tooMany, tooLarge } = quotaBreach(
    files.map((file) => ({ name: file.name, value: file.content })),
    FILES_QUOTA,
  );
  return tooMany || tooLarge;
}

function flagOverLimit<R extends { id: string; deleted: boolean }>(
  rows: readonly R[],
  lens: RowLens<R>,
  quota: MapQuota,
  errors: Record<string, string>,
): void {
  const live = rows.filter((row) => !row.deleted);
  const { tooMany, tooLarge } = quotaBreach(
    live.map((row) => ({
      name: lens.name(row),
      value: lens.value(row),
      unreadBytes: lens.unreadBytes?.(row),
    })),
    quota,
  );
  if (!tooMany && !tooLarge) return;
  for (const row of live) {
    if (errors[row.id]) continue;
    const added = lens.original(row) == null;
    const rewritten = lens.value(row) != null && lens.changed(row);
    if ((tooMany && added) || (tooLarge && rewritten)) {
      errors[row.id] = "limit";
    }
  }
}

/**
 * A process cannot start with one KEY=value string, terminator included, over
 * this many bytes (Linux MAX_ARG_STRLEN; core.MaxEnvEntryBytes, w4/422).
 */
export const MAX_ENV_ENTRY_BYTES = 131072;

/**
 * The ports the platform reserves, which the operator refuses as a service's
 * PORT (`appv1alpha1.IsReservedImagePort`). The Go test
 * `TestEnvValueRulesVectors` and this module's test pin the same list.
 */
export const RESERVED_PLATFORM_PORTS = [18012, 18013, 19099] as const;

/**
 * A PORT value the operator will serve on: an integer 1-65535 that is not
 * reserved. Go's `strconv.Atoi` takes an optional sign and no surrounding
 * space, so the check does too (core.ValidPortValue, w8/170).
 */
export function isValidPortValue(value: string): boolean {
  if (!/^[+-]?\d+$/.test(value)) return false;
  const port = Number.parseInt(value, 10);
  return (
    port >= 1 &&
    port <= 65535 &&
    !(RESERVED_PLATFORM_PORTS as readonly number[]).includes(port)
  );
}

/** Why a value is refused; each has its own message. */
export type EnvValueError = "whitespace" | "nul" | "tooLarge" | "portInvalid";

/**
 * The rules a value the editor supplies is held to: Render's editor refuses a
 * value of only whitespace (an empty one is fine), then bex-api's own rules
 * (`envValueRuleError`). The Edit editors and the create forms share it.
 */
export function envValueError(
  key: string,
  value: string,
): EnvValueError | null {
  if (value !== "" && value.trim() === "") return "whitespace";
  return envValueRuleError(key, value);
}

/**
 * The value rules bex-api applies to an environment variable a save or a create
 * newly supplies (core.CheckEnvValue): no NUL byte, one KEY=value entry within
 * the process limit, and a PORT the operator will serve on, in that order, as
 * the server checks them. Render's editor refuses a NUL byte too. The shared
 * validation corpus pins these to the server's answers (w21/047, w21/050).
 */
export function envValueRuleError(
  rawKey: string,
  value: string,
): Exclude<EnvValueError, "whitespace"> | null {
  const key = rawKey.trim();
  if (value.includes("\0")) return "nul";
  if (
    utf8ByteLength(key) + 1 + utf8ByteLength(value) + 1 >
    MAX_ENV_ENTRY_BYTES
  ) {
    return "tooLarge";
  }
  if (key === "PORT" && !isValidPortValue(value)) return "portInvalid";
  return null;
}

/**
 * The same rules for an Edit row. A row whose value the editor never revealed,
 * or did not change, is not supplied by the save, so it is not checked (a legacy
 * stored value stays replaceable and deletable).
 */
function valueRuleError(row: EnvDraftRow): EnvValueError | null {
  const value = row.value;
  if (value == null || (row.originalKey != null && !row.valueChanged)) {
    return null;
  }
  return envValueError(row.key, value);
}

export function validateEnvVarsDraft(
  rows: readonly EnvDraftRow[],
): EnvVarsValidation {
  const env: EnvVarsValidation = validateRows(
    rows,
    ENV_LENS,
    envKeyRuleError,
    "value",
  );
  // A value rule beats the limit mark (set below), but never a bad or
  // duplicate key, which is the row's first problem. A row missing its value
  // has none to break a rule.
  for (const row of rows) {
    if (row.deleted || env[row.id]) continue;
    const rule = valueRuleError(row);
    if (rule) env[row.id] = rule;
  }
  flagOverLimit(rows, ENV_LENS, ENV_QUOTA, env);
  return env;
}

export function validateSecretFilesDraft(
  rows: readonly SecretFileDraftRow[],
): SecretFilesValidation {
  const files: SecretFilesValidation = validateRows(
    rows,
    FILE_LENS,
    secretFileNameRuleError,
    "content",
  );
  flagOverLimit(rows, FILE_LENS, FILES_QUOTA, files);
  return files;
}

export function isValidationClear(
  validation: Record<string, unknown>,
): boolean {
  return Object.keys(validation).length === 0;
}

// One patch operation in the neutral vocabulary the two kinds share; each call
// site below renames the two members to its own wire keys.
interface RowPatch {
  name: string;
  from?: string;
  value?: string;
  delete?: boolean;
}

function patchRows<R extends { deleted: boolean }>(
  rows: readonly R[],
  lens: RowLens<R>,
): RowPatch[] {
  // Three phases, whatever the stored row order: removals free their names,
  // then opaque renames move values (into a freed name, w4/m195), then writes
  // land (into a name a rename vacated, w4/234). The API applies operations
  // in order and refuses a rename onto an occupied name or a move of a name
  // the batch already wrote.
  const removals: RowPatch[] = [];
  const moves: RowPatch[] = [];
  const writes: RowPatch[] = [];
  for (const row of rows) {
    const original = lens.original(row);
    if (row.deleted) {
      if (original) removals.push({ name: original, delete: true });
      continue;
    }
    const name = lens.name(row).trim();

    // Keep an existing value opaque, moving it server-side only on rename.
    if (original && !lens.changed(row)) {
      if (name !== original) moves.push({ name, from: original });
      continue;
    }

    // New values and replacements write the same shape. Replacing a renamed
    // row must remove its old name first.
    if (original && name !== original) {
      removals.push({ name: original, delete: true });
    }
    writes.push({ name, value: lens.value(row) ?? "" });
  }
  // A direct write replaces whatever its name holds, so removing that same
  // name first is redundant — and the API refuses a write after an explicit
  // delete of its name. Deleting a stored row and re-adding it under the same
  // name therefore sends just the write (w4/243). A removal paired with an
  // opaque rename into its name stays: a move does not overwrite (w4/m195).
  const written = new Set(writes.map((write) => write.name));
  return [
    ...removals.filter((removal) => !written.has(removal.name)),
    ...moves,
    ...writes,
  ];
}

export function envVarsDraftPatch(
  rows: readonly EnvDraftRow[],
): EnvironmentPatchInput["envVars"] {
  return patchRows(rows, ENV_LENS).map(
    ({ name, from, value, delete: deleted }) => ({
      key: name,
      ...(from !== undefined && { fromKey: from }),
      ...(value !== undefined && { value }),
      ...(deleted !== undefined && { delete: deleted }),
    }),
  );
}

export function secretFilesDraftPatch(
  rows: readonly SecretFileDraftRow[],
): EnvironmentPatchInput["secretFiles"] {
  return patchRows(rows, FILE_LENS).map(
    ({ name, from, value, delete: deleted }) => ({
      name,
      ...(from !== undefined && { fromName: from }),
      ...(value !== undefined && { content: value }),
      ...(deleted !== undefined && { delete: deleted }),
    }),
  );
}

/**
 * One card's draft together with its edit session counter. `session` moves
 * whenever that card's edit starts or ends, so async work (reveals, file
 * uploads) begun in an earlier edit can tell it no longer applies without
 * disturbing the other card's in-flight work.
 */
export interface CardEditState<D> {
  draft: D | null;
  session: number;
}

export function noCardEdit<D>(): CardEditState<D> {
  return { draft: null, session: 0 };
}

export function startCardEdit<D>(
  state: CardEditState<D>,
  draft: D,
): CardEditState<D> {
  return { draft, session: state.session + 1 };
}

export function endCardEdit<D>(state: CardEditState<D>): CardEditState<D> {
  return { ...state, draft: null, session: state.session + 1 };
}

/** Changes the card's open draft; the edit it belongs to stays the same one. */
export function editCardDraft<D>(
  state: CardEditState<D>,
  update: (draft: D | null) => D | null,
): CardEditState<D> {
  const draft = update(state.draft);
  return draft === state.draft ? state : { ...state, draft };
}

/**
 * Adds decoded uploads to the Secret Files draft of the edit that started
 * them, as Render's Upload files adds a row for every file: a name the draft
 * already holds or the name rule refuses, and a file too large to read, are
 * rows the rules mark until they are renamed or removed (w4/776, w4/792,
 * w4/804; w4/628 skipped them), and contents that are not UTF-8 text are added
 * as decoded (w4/808). Reads overlap, so each selection lands when its reads
 * finish, and one that finishes after this card's edit ended is dropped
 * (w4/m205).
 */
export function admitUploadedFiles(
  state: CardEditState<SecretFilesDraft>,
  session: number,
  files: readonly SecretFileDraftRow[],
): CardEditState<SecretFilesDraft> {
  if (!state.draft || state.session !== session || !files.length) {
    return state;
  }
  return {
    ...state,
    draft: {
      ...state.draft,
      // Drop untouched blank rows (e.g. an empty row staged by Add secret
      // file) just as Import from .env drops empty new variables, so
      // uploading into an empty card is immediately saveable.
      rows: [
        ...state.draft.rows.filter((row) => !isEmptyNewRow(row)),
        ...files,
      ],
    },
  };
}
