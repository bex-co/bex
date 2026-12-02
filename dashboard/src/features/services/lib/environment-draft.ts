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
 * The upload path's read guard: a file this large is never read into memory.
 * One file can be no larger than the whole set's limit.
 */
export const MAX_SECRET_FILE_BYTES = MAX_SECRET_FILES_TOTAL_BYTES;

export interface EnvDraftRow {
  id: string;
  originalKey: string | null;
  key: string;
  value: string | null;
  valueChanged: boolean;
  /** Server-side generation intent; the literal value remains absent. */
  generateValue?: boolean;
  /**
   * The row's value belongs to someone other than the dashboard — today a
   * blueprint's `render.yaml` manifest (w4/m120). A read-only row is rendered
   * without edit/rename/delete controls *and* contributes no operation to the
   * patch, so no code path can send a write bex-api would refuse with
   * `ENV_VAR_MANIFEST_MANAGED`.
   */
  readOnly?: boolean;
  deleted: boolean;
}

export interface SecretFileDraftRow {
  id: string;
  originalName: string | null;
  name: string;
  content: string | null;
  contentChanged: boolean;
  deleted: boolean;
}

export interface EnvironmentDraft {
  envVars: EnvDraftRow[];
  secretFiles: SecretFileDraftRow[];
  /**
   * The opaque revision the draft was opened from, for a revision-aware
   * resource (an environment group, w4/m161). It is captured once at Edit and
   * is what the save sends as `expectedRevision`: a poll that brings a newer
   * revision must never become this draft's base, or a concurrent editor's
   * saved value is silently overwritten. Absent for a service draft and for a
   * group draft stored before this field existed — the group save refuses the
   * latter rather than attaching today's revision to yesterday's edits.
   */
  baseRevision?: string;
}

/** True for a row added in this draft — one with no counterpart on the server. */
export function isNewDraftRow(row: EnvDraftRow | SecretFileDraftRow): boolean {
  return ("originalKey" in row ? row.originalKey : row.originalName) == null;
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

export interface DraftValidation {
  env: Record<
    string,
    NameRuleError | "duplicate" | "value" | "limit" | EnvValueError
  >;
  files: Record<
    string,
    Exclude<NameRuleError, "single"> | "duplicate" | "content" | "limit"
  >;
}

/**
 * Re-key a restored draft's rows through the live editor's allocator.
 *
 * Row ids are **local identities only** — `environmentDraftPatch` never
 * serializes them, and `isNewDraftRow` reads `originalKey`/`originalName`, not
 * the id prefix — but the editor leans on them hard: `updateRow` mutates every
 * row whose id matches, JSX uses them as React keys, validation keys its error
 * map by them, and the file-content dialog selects its row by id.
 *
 * Restoring a stranded draft reinstated its stored ids while the allocator
 * counter restarted at 0 on the fresh mount, so the next added row could be
 * handed an id a restored row already held. Two rows then shared one identity:
 * editing one key rewrote both, typing one value rewrote both, and deleting one
 * removed both — with duplicate-name validation blocking Save on top (w4/139).
 *
 * Every non-id field is carried through untouched: `originalKey`/`originalName`
 * (which decide new-vs-existing), values and content, the changed and deleted
 * flags, generation intent, manifest read-only ownership, and the draft's
 * `baseRevision` (w4/m161). For an
 * already-corrupted stored draft this gives the collided rows distinct
 * identities so ordinary validation can guide correction; it cannot recover
 * text that was overwritten before the draft was stored.
 */
export function reidentifyDraft(
  draft: EnvironmentDraft,
  allocate: () => number,
): EnvironmentDraft {
  return {
    ...draft,
    envVars: draft.envVars.map((row) => ({
      ...row,
      id: `restored-env:${allocate()}`,
    })),
    secretFiles: draft.secretFiles.map((row) => ({
      ...row,
      id: `restored-file:${allocate()}`,
    })),
  };
}

export function createEnvironmentDraft(
  envKeys: readonly string[],
  fileNames: readonly string[],
  readOnlyEnvKeys: ReadonlySet<string> = new Set(),
): EnvironmentDraft {
  return {
    envVars: envKeys.map((key) => ({
      id: `env:${key}`,
      originalKey: key,
      key,
      value: null,
      valueChanged: false,
      generateValue: false,
      readOnly: readOnlyEnvKeys.has(key),
      deleted: false,
    })),
    secretFiles: fileNames.map((name) => ({
      id: `file:${name}`,
      originalName: name,
      name,
      content: null,
      contentChanged: false,
      deleted: false,
    })),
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
  generated: (row: R) => boolean;
  /** True when no write may be derived from this row at all. */
  readOnly: (row: R) => boolean;
}

const ENV_LENS: RowLens<EnvDraftRow> = {
  original: (row) => row.originalKey,
  name: (row) => row.key,
  value: (row) => row.value,
  changed: (row) => row.valueChanged,
  generated: (row) => row.generateValue === true,
  readOnly: (row) => row.readOnly === true,
};

const FILE_LENS: RowLens<SecretFileDraftRow> = {
  original: (row) => row.originalName,
  name: (row) => row.name,
  value: (row) => row.content,
  changed: (row) => row.contentChanged,
  generated: () => false,
  readOnly: () => false,
};

/**
 * The trimmed non-empty names that appear on more than one row. The create
 * forms and the Edit editors share this one comparison (w21/015).
 */
export function duplicateNames(names: readonly string[]): Set<string> {
  const seen = new Set<string>();
  const duplicates = new Set<string>();
  for (const raw of names) {
    const name = raw.trim();
    if (name === "") continue;
    if (seen.has(name)) duplicates.add(name);
    else seen.add(name);
  }
  return duplicates;
}

// Every live row's name is checked, a saved one too, as Render's form checks
// every row; a read-only row has no name field to fix, so it is left alone.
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
  const seen = new Map<string, string>();
  for (const row of rows.filter((row) => !row.deleted)) {
    const name = lens.name(row).trim();
    const problem = lens.readOnly(row) ? null : nameError(name);
    if (problem) errors[row.id] = problem;
    const prior = seen.get(name);
    if (prior) {
      errors[prior] = "duplicate";
      errors[row.id] = "duplicate";
    } else seen.set(name, row.id);
    if (
      lens.original(row) == null &&
      lens.value(row) == null &&
      !lens.generated(row)
    ) {
      errors[row.id] = missingValue;
    }
  }
  return errors;
}

const utf8 = new TextEncoder();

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
// bytes among the values it can see (a null value is opaque and not counted).
function quotaBreach(
  entries: readonly { name: string; value: string | null }[],
  quota: MapQuota,
): { tooMany: boolean; tooLarge: boolean } {
  const knownBytes = entries.reduce((total, { name, value }) => {
    if (value == null) return total;
    const counted = quota.countsNames ? name.trim() + value : value;
    return total + utf8.encode(counted).length;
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
    live.map((row) => ({ name: lens.name(row), value: lens.value(row) })),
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
    utf8.encode(key).length + 1 + utf8.encode(value).length + 1 >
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

export function validateEnvironmentDraft(
  draft: EnvironmentDraft,
): DraftValidation {
  const env: DraftValidation["env"] = validateRows(
    draft.envVars,
    ENV_LENS,
    envKeyRuleError,
    "value",
  );
  const files: DraftValidation["files"] = validateRows(
    draft.secretFiles,
    FILE_LENS,
    secretFileNameRuleError,
    "content",
  );
  // A value rule beats the limit mark (set below), but never a bad or
  // duplicate key, which is the row's first problem. A row missing its value
  // has none to break a rule.
  for (const row of draft.envVars) {
    if (row.deleted || row.readOnly || env[row.id]) continue;
    const rule = valueRuleError(row);
    if (rule) env[row.id] = rule;
  }
  flagOverLimit(draft.envVars, ENV_LENS, ENV_QUOTA, env);
  flagOverLimit(draft.secretFiles, FILE_LENS, FILES_QUOTA, files);
  return { env, files };
}

export function isDraftValid(validation: DraftValidation): boolean {
  return (
    Object.keys(validation.env).length === 0 &&
    Object.keys(validation.files).length === 0
  );
}

// One patch operation in the neutral vocabulary the two kinds share; each call
// site below renames the two members to its own wire keys.
interface RowPatch {
  name: string;
  from?: string;
  value?: string;
  generateValue?: boolean;
  delete?: boolean;
}

function patchRows<R extends { deleted: boolean }>(
  rows: readonly R[],
  lens: RowLens<R>,
): RowPatch[] {
  // A value the dashboard does not own contributes nothing — not a set, not
  // a delete, not the delete half of a rename. This is the enforcement the
  // hidden controls are only the visible half of (w4/m120).
  const owned = rows.filter((row) => !lens.readOnly(row));
  // Three phases, whatever the stored row order: removals free their names,
  // then opaque renames move values (into a freed name, w4/m195), then writes
  // land (into a name a rename vacated, w4/234). The API applies operations
  // in order and refuses a rename onto an occupied name or a move of a name
  // the batch already wrote.
  const removals: RowPatch[] = [];
  const moves: RowPatch[] = [];
  const writes: RowPatch[] = [];
  for (const row of owned) {
    const original = lens.original(row);
    if (row.deleted) {
      if (original) removals.push({ name: original, delete: true });
      continue;
    }
    const name = lens.name(row).trim();
    const generateValue = lens.generated(row);

    // Keep an existing value opaque, moving it server-side only on rename.
    if (original && !lens.changed(row) && !generateValue) {
      if (name !== original) moves.push({ name, from: original });
      continue;
    }

    // New values, replacements, and generated values all write the same
    // shape. Replacing a renamed row must remove its old name first.
    if (original && name !== original) {
      removals.push({ name: original, delete: true });
    }
    writes.push({
      name,
      ...(generateValue
        ? { generateValue: true }
        : { value: lens.value(row) ?? "" }),
    });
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

export function environmentDraftPatch(
  draft: EnvironmentDraft,
): EnvironmentPatchInput {
  return {
    envVars: patchRows(draft.envVars, ENV_LENS).map(
      ({ name, from, value, generateValue, delete: deleted }) => ({
        key: name,
        ...(from !== undefined && { fromKey: from }),
        ...(value !== undefined && { value }),
        ...(generateValue !== undefined && { generateValue }),
        ...(deleted !== undefined && { delete: deleted }),
      }),
    ),
    secretFiles: patchRows(draft.secretFiles, FILE_LENS).map(
      ({ name, from, value, delete: deleted }) => ({
        name,
        ...(from !== undefined && { fromName: from }),
        ...(value !== undefined && { content: value }),
        ...(deleted !== undefined && { delete: deleted }),
      }),
    ),
  };
}

/**
 * The editor's draft together with the state that must change in the same
 * step as it. `session` names one Edit: it moves whenever an edit starts or
 * ends, so work begun in an earlier edit can tell it no longer applies.
 */
/**
 * Why an upload left a selected file out (w4/628): a name outside the allowed
 * characters, a file over the 1 MiB limit, content that is not UTF-8 text (a
 * NUL byte included), or a name already in the draft.
 */
export type UploadSkipReason = "name" | "size" | "encoding" | "duplicate";

export interface SkippedUpload {
  fileName: string;
  reason: UploadSkipReason;
}

export interface EnvironmentEditState {
  draft: EnvironmentDraft | null;
  session: number;
  /** The files the last upload left out, each with its reason. */
  uploadSkipped: readonly SkippedUpload[];
}

export const NO_ENVIRONMENT_EDIT: EnvironmentEditState = {
  draft: null,
  session: 0,
  uploadSkipped: [],
};

export function startEdit(
  state: EnvironmentEditState,
  draft: EnvironmentDraft,
): EnvironmentEditState {
  return { draft, session: state.session + 1, uploadSkipped: [] };
}

export function endEdit(state: EnvironmentEditState): EnvironmentEditState {
  return { ...state, draft: null, session: state.session + 1 };
}

/** Changes the open draft; the edit it belongs to stays the same one. */
export function editDraft(
  state: EnvironmentEditState,
  update: (draft: EnvironmentDraft | null) => EnvironmentDraft | null,
): EnvironmentEditState {
  const draft = update(state.draft);
  return draft === state.draft ? state : { ...state, draft };
}

/**
 * Adds decoded uploads to the draft of the edit that started them. Whether a
 * name is taken is decided here, against the draft as it is now: file reads
 * overlap, so a selection made while another was still decoding must not
 * judge names by the draft it started from (w4/m205). A file already in the
 * draft keeps its contents and the arriving one is skipped.
 */
export function admitUploadedFiles(
  state: EnvironmentEditState,
  session: number,
  files: readonly SecretFileDraftRow[],
  skipped: readonly SkippedUpload[],
): EnvironmentEditState {
  if (!state.draft || state.session !== session) return state;
  const names = new Set(
    state.draft.secretFiles
      .filter((row) => !row.deleted)
      .map((row) => row.name.trim()),
  );
  const duplicates: SkippedUpload[] = [];
  const admitted = files.filter((file) => {
    if (names.has(file.name)) {
      duplicates.push({ fileName: file.name, reason: "duplicate" });
      return false;
    }
    names.add(file.name);
    return true;
  });
  return {
    ...state,
    draft: admitted.length
      ? {
          ...state.draft,
          secretFiles: [...state.draft.secretFiles, ...admitted],
        }
      : state.draft,
    uploadSkipped: [...skipped, ...duplicates],
  };
}
