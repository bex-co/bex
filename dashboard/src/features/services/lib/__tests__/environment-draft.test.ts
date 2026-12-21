import { describe, expect, it, vi } from "vitest";
import {
  MAX_ENVIRONMENT_ENTRIES,
  MAX_ENVIRONMENT_MAP_BYTES,
  MAX_ENV_ENTRY_BYTES,
  MAX_SECRET_FILES_TOTAL_BYTES,
  MAX_SECRET_FILE_READ_BYTES,
  RESERVED_PLATFORM_PORTS,
  isValidPortValue,
  admitUploadedFiles,
  createEnvVarsDraft,
  createSecretFilesDraft,
  envVarsDraftPatch,
  isEmptyNewRow,
  isValidationClear,
  noCardEdit,
  parseStoredEnvironmentDrafts,
  reidentifyEnvVarsDraft,
  reidentifySecretFilesDraft,
  secretFilesDraftPatch,
  startCardEdit,
  validateEnvVarsDraft,
  validateSecretFilesDraft,
  VALID_ENV_KEY,
  envKeyRuleError,
  envValueError,
  isPlatformSecretFileName,
  secretFileNameRuleError,
  utf8ByteLength,
  type EnvVarsDraft,
  type SecretFilesDraft,
} from "../environment-draft";
import { readRepoVectors, repeated } from "@/test/repo-vectors";

function addFile(draft: SecretFilesDraft, name: string, content: string) {
  draft.rows.push({
    id: `new:${name}`,
    originalName: null,
    name,
    content,
    contentChanged: true,
    deleted: false,
  });
}

function addVar(draft: EnvVarsDraft, key: string, value: string) {
  draft.rows.push({
    id: `new:${key}`,
    originalKey: null,
    key,
    value,
    valueChanged: true,
    deleted: false,
  });
}

const names = (prefix: string, n: number) =>
  Array.from({ length: n }, (_, i) => `${prefix}${i}`);

describe("environment draft", () => {
  it("preserves unchanged opaque values and models opaque renames", () => {
    const vars = createEnvVarsDraft(["KEEP", "RENAME"]);
    const files = createSecretFilesDraft(["keep.pem"]);
    vars.rows[1].key = "RENAMED";
    files.rows[0].name = "renamed.pem";
    expect(envVarsDraftPatch(vars.rows)).toEqual([
      { key: "RENAMED", fromKey: "RENAME" },
    ]);
    expect(secretFilesDraftPatch(files.rows)).toEqual([
      { name: "renamed.pem", fromName: "keep.pem" },
    ]);
  });

  it("derives mixed add/update/delete operations without unchanged values", () => {
    const vars = createEnvVarsDraft(["KEEP", "DROP"]);
    const files = createSecretFilesDraft(["drop.pem"]);
    vars.rows[0].value = "replacement";
    vars.rows[0].valueChanged = true;
    vars.rows[1].deleted = true;
    vars.rows.push({
      id: "new",
      originalKey: null,
      key: "ADDED",
      value: "new",
      valueChanged: true,
      deleted: false,
    });
    files.rows[0].deleted = true;
    expect(envVarsDraftPatch(vars.rows)).toEqual([
      { key: "DROP", delete: true },
      { key: "KEEP", value: "replacement" },
      { key: "ADDED", value: "new" },
    ]);
    expect(secretFilesDraftPatch(files.rows)).toEqual([
      { name: "drop.pem", delete: true },
    ]);
  });

  it.each([
    {
      description: "renames a revealed value without rewriting it",
      changes: { key: " AFTER ", value: "revealed" },
      expected: [{ key: "AFTER", fromKey: "BEFORE" }],
    },
    {
      description: "deletes the old key before renaming with a replacement",
      changes: { key: "AFTER", value: "replacement", valueChanged: true },
      expected: [
        { key: "BEFORE", delete: true },
        { key: "AFTER", value: "replacement" },
      ],
    },
    {
      description: "keeps an explicit empty replacement on rename",
      changes: { key: "AFTER", valueChanged: true },
      expected: [
        { key: "BEFORE", delete: true },
        { key: "AFTER", value: "" },
      ],
    },
    {
      description: "deletes the original key despite later draft edits",
      changes: { key: "AFTER", valueChanged: true, deleted: true },
      expected: [{ key: "BEFORE", delete: true }],
    },
    {
      description: "omits a new row deleted before saving",
      changes: { originalKey: null, deleted: true },
      expected: [],
    },
    {
      description: "treats an empty original key as a new row",
      changes: { originalKey: "", value: "new" },
      expected: [{ key: "BEFORE", value: "new" }],
    },
  ])("$description", ({ changes, expected }) => {
    const draft = createEnvVarsDraft(["BEFORE"]);
    Object.assign(draft.rows[0], changes);
    expect(envVarsDraftPatch(draft.rows)).toEqual(expected);
  });

  it("orders secret-file removals, then renames, then writes", () => {
    const draft = createSecretFilesDraft(["opaque.pem", "replace.pem"]);
    draft.rows[0].name = " moved.pem ";
    draft.rows[0].content = "revealed";
    draft.rows[1].name = "renamed.pem";
    draft.rows[1].contentChanged = true;
    addFile(draft, "removed.pem", "temporary");
    draft.rows[2].deleted = true;
    addFile(draft, "added.pem", "new");
    expect(secretFilesDraftPatch(draft.rows)).toEqual([
      { name: "replace.pem", delete: true },
      { name: "moved.pem", fromName: "opaque.pem" },
      { name: "renamed.pem", content: "" },
      { name: "added.pem", content: "new" },
    ]);
  });

  // w4/m195: deleting a stored name and renaming another opaque value into it
  // must free the name first, whichever row the store happens to list first.
  it.each([
    { order: "source before destination", stored: ["NEW", "RIGHT"] },
    { order: "destination before source", stored: ["RIGHT", "NEW"] },
  ])(
    "deletes a destination before an opaque rename into it ($order)",
    ({ stored }) => {
      const files = createSecretFilesDraft(
        stored.map((name) => name.toLowerCase()),
      );
      const vars = createEnvVarsDraft(stored);
      const at = stored.indexOf("RIGHT");
      const from = stored.indexOf("NEW");
      vars.rows[at].deleted = true;
      vars.rows[from].key = "RIGHT";
      files.rows[at].deleted = true;
      files.rows[from].name = "right";
      expect(isValidationClear(validateEnvVarsDraft(vars.rows))).toBe(true);
      expect(isValidationClear(validateSecretFilesDraft(files.rows))).toBe(
        true,
      );
      expect(envVarsDraftPatch(vars.rows)).toEqual([
        { key: "RIGHT", delete: true },
        { key: "RIGHT", fromKey: "NEW" },
      ]);
      expect(secretFilesDraftPatch(files.rows)).toEqual([
        { name: "right", delete: true },
        { name: "right", fromName: "new" },
      ]);
    },
  );

  // w4/243: Delete a stored row, then Add one under the same name. The final
  // draft names it once, so the save is one write — the API refuses a write
  // after an explicit delete of its name, which stranded every such draft.
  it.each([
    {
      kind: "literal",
      replace: (draft: EnvVarsDraft) =>
        addVar(draft, "QA_A118_RENAMED", "qa-a118-readd-literal"),
      envVars: [{ key: "QA_A118_RENAMED", value: "qa-a118-readd-literal" }],
    },
    {
      kind: "empty literal",
      replace: (draft: EnvVarsDraft) => addVar(draft, "QA_A118_RENAMED", ""),
      envVars: [{ key: "QA_A118_RENAMED", value: "" }],
    },
  ])(
    "re-adding a deleted variable sends one write ($kind)",
    ({ replace, envVars }) => {
      const draft = createEnvVarsDraft(["QA_A118_RENAMED", "KEEP"]);
      draft.rows[0].deleted = true;
      replace(draft);
      expect(isValidationClear(validateEnvVarsDraft(draft.rows))).toBe(true);
      expect(envVarsDraftPatch(draft.rows)).toEqual(envVars);
    },
  );

  it.each([
    { kind: "empty", content: "" },
    { kind: "nonempty", content: "qa-a165-file-v2\nnew β\n" },
  ])(
    "re-adding a deleted secret file sends one write ($kind)",
    ({ content }) => {
      const draft = createSecretFilesDraft(["qa-a165-renamed.txt"]);
      draft.rows[0].deleted = true;
      addFile(draft, "qa-a165-renamed.txt", content);
      expect(isValidationClear(validateSecretFilesDraft(draft.rows))).toBe(
        true,
      );
      expect(secretFilesDraftPatch(draft.rows)).toEqual([
        { name: "qa-a165-renamed.txt", content },
      ]);
    },
  );

  it("keeps unrelated deletions and renames while coalescing re-added names", () => {
    const vars = createEnvVarsDraft(["A", "B", "GONE", "MOVE"]);
    const files = createSecretFilesDraft(["a.pem", "b.pem", "gone.pem"]);
    for (const row of [...vars.rows.slice(0, 3), ...files.rows]) {
      row.deleted = true;
    }
    vars.rows[3].key = "MOVED";
    addVar(vars, "B", "b2");
    addVar(vars, "A", "a2");
    addFile(files, "a.pem", "a2");
    addFile(files, "b.pem", "");
    expect(isValidationClear(validateEnvVarsDraft(vars.rows))).toBe(true);
    expect(isValidationClear(validateSecretFilesDraft(files.rows))).toBe(true);
    expect(envVarsDraftPatch(vars.rows)).toEqual([
      { key: "GONE", delete: true },
      { key: "MOVED", fromKey: "MOVE" },
      { key: "B", value: "b2" },
      { key: "A", value: "a2" },
    ]);
    expect(secretFilesDraftPatch(files.rows)).toEqual([
      { name: "gone.pem", delete: true },
      { name: "a.pem", content: "a2" },
      { name: "b.pem", content: "" },
    ]);
  });

  // A renamed row whose value changed still removes its old name — unless a
  // new row writes that old name, which then replaces it in place.
  it("drops a replaced row's old-name removal only when that name is rewritten", () => {
    const draft = createEnvVarsDraft(["OLD"]);
    draft.rows[0].key = "NEW";
    draft.rows[0].value = "v2";
    draft.rows[0].valueChanged = true;
    expect(envVarsDraftPatch(draft.rows)).toEqual([
      { key: "OLD", delete: true },
      { key: "NEW", value: "v2" },
    ]);
    addVar(draft, "OLD", "fresh");
    expect(envVarsDraftPatch(draft.rows)).toEqual([
      { key: "NEW", value: "v2" },
      { key: "OLD", value: "fresh" },
    ]);
  });

  // w4/234: moving a stored value away and uploading a new one at its old
  // name sends the move before the write, even when the new row is listed
  // first, so the name is vacant when the write lands.
  it.each([
    { order: "upload after the moved row", first: false },
    { order: "upload before the moved row", first: true },
  ])("moves a value away before writing its old name ($order)", ({ first }) => {
    const vars = createEnvVarsDraft(["OLD"]);
    const files = createSecretFilesDraft(["original.txt"]);
    vars.rows[0].key = "MOVED";
    files.rows[0].name = "renamed.txt";
    addVar(vars, "OLD", "fresh");
    addFile(files, "original.txt", "replacement\r\n");
    addFile(files, "empty.txt", "");
    if (first) {
      vars.rows.reverse();
      files.rows.unshift(files.rows.splice(1, 1)[0]);
    }
    expect(isValidationClear(validateEnvVarsDraft(vars.rows))).toBe(true);
    expect(isValidationClear(validateSecretFilesDraft(files.rows))).toBe(true);
    expect(envVarsDraftPatch(vars.rows)).toEqual([
      { key: "MOVED", fromKey: "OLD" },
      { key: "OLD", value: "fresh" },
    ]);
    expect(secretFilesDraftPatch(files.rows)).toEqual([
      { name: "renamed.txt", fromName: "original.txt" },
      { name: "original.txt", content: "replacement\r\n" },
      { name: "empty.txt", content: "" },
    ]);
  });

  // w4/772: Render's no-dup-keys test marks each repeat, never the first row
  // with the name, and a deleted row repeats nothing.
  it("blocks a repeated name on the repeats only", () => {
    const vars = createEnvVarsDraft(["ONE", "TWO", "THREE"]);
    const files = createSecretFilesDraft(["a.txt"]);
    vars.rows[0].key = "DUP";
    vars.rows[1].key = " DUP ";
    vars.rows[2].key = "DUP";
    files.rows.push({
      id: "new-file:1",
      originalName: null,
      name: "a.txt",
      content: "x",
      contentChanged: true,
      deleted: false,
    });
    const envVal = validateEnvVarsDraft(vars.rows);
    const filesVal = validateSecretFilesDraft(files.rows);
    expect(isValidationClear(envVal)).toBe(false);
    expect(isValidationClear(filesVal)).toBe(false);
    expect(envVal).toEqual({
      "env:TWO": "duplicate",
      "env:THREE": "duplicate",
    });
    expect(filesVal).toEqual({ "new-file:1": "duplicate" });

    vars.rows[0].deleted = true;
    files.rows[0].deleted = true;
    expect(validateEnvVarsDraft(vars.rows)).toEqual({
      "env:THREE": "duplicate",
    });
    expect(validateSecretFilesDraft(files.rows)).toEqual({});
  });

  // w1/m147: bex-api caps each map at 500 entries. w4/m363: secret files hold
  // Render's 1 MB combined — 1 MiB of contents, names not counted — while env
  // vars keep 512 KiB of names plus values.
  describe("quota", () => {
    it("is 1 MiB of secret-file contents and 512 KiB of env vars", () => {
      expect(MAX_SECRET_FILES_TOTAL_BYTES).toBe(1024 * 1024);
      expect(MAX_ENVIRONMENT_MAP_BYTES).toBe(512 * 1024);
    });

    it("admits run sf13's 614,400-byte upload beside a saved file", () => {
      const draft = createSecretFilesDraft(["existing.pem"]);
      addFile(draft, "cert600k.txt", "x".repeat(614_400));
      const validation = validateSecretFilesDraft(draft.rows);
      expect(validation).toEqual({});
      expect(isValidationClear(validation)).toBe(true);
    });

    it("allows files whose contents are exactly 1 MiB, however long their names", () => {
      const draft = createSecretFilesDraft([]);
      addFile(draft, "a".repeat(253), "x".repeat(614_400));
      addFile(
        draft,
        "b".repeat(253),
        "y".repeat(MAX_SECRET_FILES_TOTAL_BYTES - 614_400),
      );
      expect(isValidationClear(validateSecretFilesDraft(draft.rows))).toBe(
        true,
      );
    });

    it("flags the file that takes the contents one byte past 1 MiB", () => {
      const draft = createSecretFilesDraft([]);
      addFile(draft, "a.pem", "x".repeat(614_400));
      addFile(
        draft,
        "b.pem",
        "y".repeat(MAX_SECRET_FILES_TOTAL_BYTES - 614_400 + 1),
      );
      const validation = validateSecretFilesDraft(draft.rows);
      expect(validation).toEqual({
        "new:a.pem": "limit",
        "new:b.pem": "limit",
      });
      expect(isValidationClear(validation)).toBe(false);
    });

    it("measures UTF-8 bytes, not characters", () => {
      const draft = createSecretFilesDraft([]);
      // "é" is two bytes: half as many characters fill the map, one more passes it.
      addFile(draft, "a", "é".repeat(MAX_SECRET_FILES_TOTAL_BYTES / 2));
      expect(isValidationClear(validateSecretFilesDraft(draft.rows))).toBe(
        true,
      );
      addFile(draft, "b", "x");
      expect(validateSecretFilesDraft(draft.rows)).toEqual({
        "new:a": "limit",
        "new:b": "limit",
      });
    });

    it("still counts env var names toward their 512 KiB", () => {
      const draft = createEnvVarsDraft([]);
      // Five values under the per-entry limit: 5 × 104,857 bytes plus the five
      // names pass 512 KiB only because names count.
      for (let i = 0; i < 5; i++)
        addVar(draft, `NAME_${i}`, "x".repeat(104_857));
      expect(104_857 * 5).toBeLessThan(MAX_ENVIRONMENT_MAP_BYTES);
      expect(Object.keys(validateEnvVarsDraft(draft.rows))).toHaveLength(5);
    });

    it("allows the 500th file and flags the 501st", () => {
      const draft = createSecretFilesDraft(
        names("f", MAX_ENVIRONMENT_ENTRIES - 1),
      );
      addFile(draft, "last.pem", "x");
      expect(isValidationClear(validateSecretFilesDraft(draft.rows))).toBe(
        true,
      );

      addFile(draft, "over.pem", "x");
      const validation = validateSecretFilesDraft(draft.rows);
      expect(validation["new:over.pem"]).toBe("limit");
      expect(isValidationClear(validation)).toBe(false);
    });

    it("flags the 501st environment variable and oversized values", () => {
      const counted = createEnvVarsDraft(
        names("KEY_", MAX_ENVIRONMENT_ENTRIES),
      );
      addVar(counted, "ONE_MORE", "x");
      expect(validateEnvVarsDraft(counted.rows)).toEqual({
        "new:ONE_MORE": "limit",
      });

      // Five entries under the per-entry limit that together pass the map's.
      const sized = createEnvVarsDraft([]);
      for (let i = 0; i < 5; i++) addVar(sized, `BIG_${i}`, "x".repeat(110000));
      expect(validateEnvVarsDraft(sized.rows)).toEqual(
        Object.fromEntries(
          Array.from({ length: 5 }, (_, i) => [`new:BIG_${i}`, "limit"]),
        ),
      );
      expect(110000 * 5).toBeGreaterThan(MAX_ENVIRONMENT_MAP_BYTES);

      // One entry over the process limit is that rule's, which is the more
      // specific answer (w21/047).
      const single = createEnvVarsDraft([]);
      addVar(single, "BIG", "x".repeat(MAX_ENVIRONMENT_MAP_BYTES));
      expect(validateEnvVarsDraft(single.rows)).toEqual({
        "new:BIG": "tooLarge",
      });
    });

    it("never flags saved rows, so an over-quota map can still be shrunk", () => {
      const draft = createSecretFilesDraft(
        names("f", MAX_ENVIRONMENT_ENTRIES + 3),
      );
      draft.rows[0].deleted = true;
      expect(isValidationClear(validateSecretFilesDraft(draft.rows))).toBe(
        true,
      );
    });

    it("keeps a more specific error ahead of the limit", () => {
      const draft = createSecretFilesDraft(names("f", MAX_ENVIRONMENT_ENTRIES));
      addFile(draft, "bad name", "x");
      expect(validateSecretFilesDraft(draft.rows)).toEqual({
        "new:bad name": "invalid",
      });
    });

    // w4/804: an upload too large to read is a row with no contents that
    // counts its size, so the limit rule marks it until it goes.
    it("counts an unread upload's size, and frees it once the row is deleted", () => {
      const draft = createSecretFilesDraft(["saved.pem"]);
      addFile(draft, "small.txt", "small");
      addFile(draft, "large.txt", "");
      draft.rows[2].unreadBytes = MAX_SECRET_FILE_READ_BYTES + 1;
      expect(validateSecretFilesDraft(draft.rows)).toEqual({
        "new:small.txt": "limit",
        "new:large.txt": "limit",
      });

      draft.rows[2].deleted = true;
      expect(isValidationClear(validateSecretFilesDraft(draft.rows))).toBe(
        true,
      );
      expect(secretFilesDraftPatch(draft.rows)).toEqual([
        { name: "small.txt", content: "small" },
      ]);
    });

    it("never calls an unread upload an empty row, even with its name cleared", () => {
      const draft = createSecretFilesDraft([]);
      addFile(draft, "", "");
      expect(isEmptyNewRow(draft.rows[0])).toBe(true);
      draft.rows[0].unreadBytes = MAX_SECRET_FILE_READ_BYTES + 1;
      expect(isEmptyNewRow(draft.rows[0])).toBe(false);
    });
  });
});

// w4/m161: an environment-group draft's base revision is state, not identity.
// Re-keying a restored draft must keep it — dropping it would leave the save
// with no base, and the old code borrowed whatever revision the page polled.
// w4/776: Render's `S` (evcommon) decides which rows its Delete removes
// outright; it strikes any other through with Restore.
describe("isEmptyNewRow", () => {
  const vars = createEnvVarsDraft(["TOKEN"]);
  const files = createSecretFilesDraft(["cert.pem"]);
  const [savedVar] = vars.rows;
  const [savedFile] = files.rows;
  const newVar = { ...savedVar, id: "new", originalKey: null };
  const newFile = { ...savedFile, id: "new-file", originalName: null };

  it.each([
    [
      "a new variable with nothing in it",
      { ...newVar, key: " ", value: "" },
      true,
    ],
    [
      "a new variable with only a key",
      { ...newVar, key: "A", value: "" },
      false,
    ],
    [
      "a new variable with only a value",
      { ...newVar, key: "", value: "x" },
      false,
    ],
    [
      "a saved variable cleared out",
      { ...savedVar, key: "", value: "" },
      false,
    ],
    [
      "a new file with nothing in it",
      { ...newFile, name: "", content: " " },
      true,
    ],
    ["a new file with contents", { ...newFile, name: "", content: "x" }, false],
    ["a saved file", { ...savedFile, name: "" }, false],
  ])("%s: %s", (_label, row, empty) => {
    expect(isEmptyNewRow(row)).toBe(empty);
  });
});

// w4/776: Render's Upload files adds every file, so a name the draft holds is
// admitted and the duplicate rule marks the repeat; w4/628 skipped it.
describe("admitUploadedFiles", () => {
  const upload = (name: string, content: string) => ({
    id: `upload:${name}:${content}`,
    originalName: null,
    name,
    content,
    contentChanged: true,
    deleted: false,
  });

  it("admits a name the draft holds and leaves the repeat to validation", () => {
    const state = startCardEdit(
      noCardEdit<SecretFilesDraft>(),
      createSecretFilesDraft(["cert.pem"]),
    );
    const next = admitUploadedFiles(state, state.session, [
      upload("cert.pem", "new"),
      upload("key.pem", "k"),
    ]);
    expect(next.draft!.rows.map((row) => row.name)).toEqual([
      "cert.pem",
      "cert.pem",
      "key.pem",
    ]);
    expect(validateSecretFilesDraft(next.draft!.rows)).toEqual({
      "upload:cert.pem:new": "duplicate",
    });
  });

  it("drops an untouched empty new row when uploads arrive", () => {
    const draft = createSecretFilesDraft([]);
    addFile(draft, "", "");
    addFile(draft, "typed.txt", "keep");
    const state = startCardEdit(noCardEdit<SecretFilesDraft>(), draft);
    const next = admitUploadedFiles(state, state.session, [
      upload("cert.pem", "pem"),
    ]);
    expect(next.draft!.rows.map((row) => row.name)).toEqual([
      "typed.txt",
      "cert.pem",
    ]);
  });

  it("drops a selection whose edit has ended", () => {
    const state = startCardEdit(
      noCardEdit<SecretFilesDraft>(),
      createSecretFilesDraft([]),
    );
    expect(
      admitUploadedFiles(state, state.session - 1, [upload("a.txt", "a")]),
    ).toBe(state);
  });
});

describe("reidentifyEnvVarsDraft & reidentifySecretFilesDraft", () => {
  it("re-keys rows but keeps each card draft's base revision", () => {
    const vars: EnvVarsDraft = {
      ...createEnvVarsDraft(["TOKEN"]),
      baseRevision: "egr1_base",
    };
    const files: SecretFilesDraft = {
      ...createSecretFilesDraft(["cert.pem"]),
      baseRevision: "egr1_files",
    };
    let next = 0;
    const restoredVars = reidentifyEnvVarsDraft(vars, () => next++);
    const restoredFiles = reidentifySecretFilesDraft(files, () => next++);
    expect(restoredVars.baseRevision).toBe("egr1_base");
    expect(restoredVars.rows.map((row) => row.id)).toEqual(["restored-env:0"]);
    expect(restoredFiles.baseRevision).toBe("egr1_files");
    expect(restoredFiles.rows.map((row) => row.id)).toEqual([
      "restored-file:1",
    ]);
  });

  it("does not invent a base for a draft stored without one", () => {
    const restored = reidentifyEnvVarsDraft(
      createEnvVarsDraft(["TOKEN"]),
      () => 0,
    );
    expect(restored).not.toHaveProperty("baseRevision");
  });
});

describe("parseStoredEnvironmentDrafts", () => {
  it("reads per-card stored drafts independently", () => {
    const envVars: EnvVarsDraft = {
      ...createEnvVarsDraft(["FOO"]),
      baseRevision: "egr1_A",
    };
    expect(
      parseStoredEnvironmentDrafts({ envVars, secretFiles: null }),
    ).toEqual({ envVars, secretFiles: null });
  });

  it("migrates a pre-split combined draft into only the cards that held changes", () => {
    const vars = createEnvVarsDraft(["FOO"]);
    vars.rows[0].value = "edited";
    vars.rows[0].valueChanged = true;
    const untouchedFiles = createSecretFilesDraft(["cert.pem"]);
    const parsed = parseStoredEnvironmentDrafts({
      envVars: vars.rows,
      secretFiles: untouchedFiles.rows,
      baseRevision: "egr1_old",
    });
    expect(parsed.envVars).toEqual({
      rows: vars.rows,
      baseRevision: "egr1_old",
    });
    expect(parsed.secretFiles).toBeNull();
  });
});

// The one table of environment variable and secret-file names. bex-api's
// ValidEnvKey and ValidSecretFileName are tested against the same file
// (lego/backend/internal/core/environmentpatch_test.go), and its answers, which
// are Kubernetes' own Secret-key rule, are the source of truth (w5/m118) for
// the platform's bounds. Render's editor rules sit on top (w4/m739).
const CONFIG_KEY_VECTORS = readRepoVectors<{
  key: string;
  repeat?: number;
  envVar: boolean;
  secretFile: boolean;
}>("lego/backend/internal/core/testdata/config-key-vectors.json");

describe("the shared config-key vectors", () => {
  it.each(
    CONFIG_KEY_VECTORS.map(
      (v) => [repeated(v.key, v.repeat), v.envVar, v.secretFile] as const,
    ),
  )("%j is an env key: %s, a secret file name: %s", (key, envVar, file) => {
    expect(VALID_ENV_KEY.test(key)).toBe(envVar);
    expect(isPlatformSecretFileName(key)).toBe(file);
    // A name the platform refuses is refused by the editors too.
    if (!envVar) expect(envKeyRuleError(key)).not.toBeNull();
    if (!file) expect(secretFileNameRuleError(key)).not.toBeNull();
  });
});

// Render's editor rules, from the yup schema in its chunk
// `VariablesActionButtons-*.js` (2026-12-01, w4/m739).
describe("Render's name and value rules", () => {
  it.each([
    ["1FOO", "invalid"],
    ["9", "invalid"],
    ["BAD KEY", "invalid"],
    ["KEY$", "invalid"],
    ["", "invalid"],
    ["_", "single"],
    [".", "single"],
    ["..hidden", "platform"],
    ["K".repeat(254), "platform"],
    ["FOO", null],
    ["_private", null],
    ["-dash", null],
    ["app.config.key", null],
    ["__", null],
    ["K".repeat(253), null],
  ] as const)("the key %j is %s", (key, expected) => {
    expect(envKeyRuleError(key)).toBe(expected);
  });

  it.each([
    ["1.txt", "invalid"],
    ["_x", "invalid"],
    ["-x", "invalid"],
    ["bad name", "invalid"],
    [".", "platform"],
    ["..x", "platform"],
    ["f".repeat(254), "platform"],
    ["cert.pem", null],
    [".env", null],
    ["Config-1_2", null],
  ] as const)("the file name %j is %s", (name, expected) => {
    expect(secretFileNameRuleError(name)).toBe(expected);
  });

  it.each([
    [" ", "whitespace"],
    ["   \t\n", "whitespace"],
    ["", null],
    [" x ", null],
    ["a\u0000b", "nul"],
  ] as const)("the value %j is %s", (value, expected) => {
    expect(envValueError("FOO", value)).toBe(expected);
  });

  it("blocks Save on each rule with its own mark, and saves dotted keys", () => {
    const vars = createEnvVarsDraft([]);
    const files = createSecretFilesDraft([]);
    addVar(vars, "1FOO", "x");
    addVar(vars, "_", "x");
    addVar(vars, "SPACES", "   ");
    addVar(vars, "app.config", "x");
    addFile(files, "1.txt", "x");
    const envVal = validateEnvVarsDraft(vars.rows);
    const filesVal = validateSecretFilesDraft(files.rows);
    expect(envVal).toEqual({
      "new:1FOO": "invalid",
      "new:_": "single",
      "new:SPACES": "whitespace",
    });
    expect(filesVal).toEqual({ "new:1.txt": "invalid" });
    expect(isValidationClear(envVal)).toBe(false);
    expect(isValidationClear(filesVal)).toBe(false);
  });

  it("checks a saved row's key too, as Render's form checks every row", () => {
    const draft = createEnvVarsDraft(["1FOO", "OK"]);
    expect(validateEnvVarsDraft(draft.rows)).toEqual({
      "env:1FOO": "invalid",
    });
    // Deleting it, or renaming it, clears the mark.
    draft.rows[0].deleted = true;
    expect(isValidationClear(validateEnvVarsDraft(draft.rows))).toBe(true);
    draft.rows[0].deleted = false;
    draft.rows[0].key = "FOO_1";
    expect(isValidationClear(validateEnvVarsDraft(draft.rows))).toBe(true);
  });

  // w4/m741: a variable the service's Blueprint declares is edited like any
  // other, so its key is checked and its edits reach the patch.
  it("checks a Blueprint-declared row's key and patches its edits like any other", () => {
    const draft = createEnvVarsDraft(
      ["1FOO", "MESSAGE"],
      new Set(["1FOO", "MESSAGE"]),
    );
    expect(draft.rows.map((row) => row.blueprintManaged)).toEqual([true, true]);
    expect(validateEnvVarsDraft(draft.rows)).toEqual({
      "env:1FOO": "invalid",
    });
    draft.rows[0].deleted = true;
    draft.rows[1].value = "changed";
    draft.rows[1].valueChanged = true;
    expect(envVarsDraftPatch(draft.rows)).toEqual([
      { key: "1FOO", delete: true },
      { key: "MESSAGE", value: "changed" },
    ]);
  });
});

// w4/m168: names cap at 253 characters, Kubernetes' Secret-key limit and
// bex-api's — a longer name used to be stored and then fail the projection.
describe("name length cap", () => {
  it("blocks Save on a 254-character file name and keeps 253", () => {
    const tooLong = createSecretFilesDraft([]);
    addFile(tooLong, "f".repeat(254), "x");
    expect(isValidationClear(validateSecretFilesDraft(tooLong.rows))).toBe(
      false,
    );

    const atLimit = createSecretFilesDraft([]);
    addFile(atLimit, "f".repeat(253), "x");
    expect(isValidationClear(validateSecretFilesDraft(atLimit.rows))).toBe(
      true,
    );
  });
});

// w21/047: the value rules bex-api applies to a variable a save newly supplies
// (core.CheckEnvValue), marked in the row before Save. core's
// TestEnvValueRulesVectors pins the same numbers.
describe("environment value rules (w21/047)", () => {
  const rowError = (draft: EnvVarsDraft, key: string) =>
    validateEnvVarsDraft(draft.rows)[`new:${key}`];

  it.each([
    ["8080", true],
    ["1", true],
    ["65535", true],
    ["00080", true],
    // strconv.Atoi takes a sign and no surrounding space.
    ["+80", true],
    ["abc", false],
    ["", false],
    ["0", false],
    ["65536", false],
    ["-1", false],
    ["80 ", false],
    [" 80", false],
    ["8.0", false],
    ["99999999999999999999", false],
    ["18012", false],
    ["18013", false],
    // Render does not reserve 18014; the edge-cache sidecar left it (w21/076).
    ["18014", true],
    ["19099", false],
  ])("PORT=%j is %s", (value, ok) => {
    expect(isValidPortValue(value)).toBe(ok);
    const draft = createEnvVarsDraft([]);
    addVar(draft, "PORT", value);
    expect(rowError(draft, "PORT")).toBe(ok ? undefined : "portInvalid");
  });

  it("pins the reserved ports against the Go list", () => {
    expect([...RESERVED_PLATFORM_PORTS]).toEqual([18012, 18013, 19099]);
  });

  it("applies the PORT rule to the exact key only", () => {
    const draft = createEnvVarsDraft([]);
    addVar(draft, "PORTAL", "abc");
    addVar(draft, "port", "abc");
    expect(rowError(draft, "PORTAL")).toBeUndefined();
    expect(rowError(draft, "port")).toBeUndefined();
  });

  it("counts KEY=value plus its terminator in UTF-8 bytes, as the server does", () => {
    // len(key)+1+len(value)+1 must not exceed 131072.
    const atLimit = "a".repeat(MAX_ENV_ENTRY_BYTES - "QA_BIG".length - 2);
    const draft = createEnvVarsDraft([]);
    addVar(draft, "QA_BIG", atLimit);
    expect(rowError(draft, "QA_BIG")).toBeUndefined();
    const over = createEnvVarsDraft([]);
    addVar(over, "QA_BIG", atLimit + "a");
    expect(rowError(over, "QA_BIG")).toBe("tooLarge");
    // 43,690 Chinese characters are 131,070 bytes, and the key, "=" and the
    // terminator make 131,073: under 131,072 characters, over 131,072 bytes.
    const chinese = createEnvVarsDraft([]);
    addVar(chinese, "K", "中".repeat(43690));
    expect(rowError(chinese, "K")).toBe("tooLarge");
    const fits = createEnvVarsDraft([]);
    addVar(fits, "K", "中".repeat(43689));
    expect(rowError(fits, "K")).toBeUndefined();
    // The 140000-character value of the live probe.
    const big = createEnvVarsDraft([]);
    addVar(big, "QA_BIG", "a".repeat(140000));
    expect(rowError(big, "QA_BIG")).toBe("tooLarge");
  });

  it("refuses a NUL byte, before the other value rules", () => {
    const draft = createEnvVarsDraft([]);
    addVar(draft, "PORT", "8\u00000");
    expect(rowError(draft, "PORT")).toBe("nul");
    const big = createEnvVarsDraft([]);
    addVar(big, "K", "a".repeat(140000) + "\u0000");
    expect(rowError(big, "K")).toBe("nul");
  });

  it("checks only a value the save newly supplies", () => {
    const draft = createEnvVarsDraft(["PORT", "KEEP"]);
    // An opaque stored value, or one the user did not change, is not sent.
    expect(validateEnvVarsDraft(draft.rows)).toEqual({});
    Object.assign(draft.rows[0], { value: "abc", valueChanged: false });
    expect(validateEnvVarsDraft(draft.rows)).toEqual({});
    // An edited value is.
    Object.assign(draft.rows[0], { valueChanged: true });
    expect(validateEnvVarsDraft(draft.rows)[draft.rows[0].id]).toBe(
      "portInvalid",
    );
    // A deleted row sends nothing.
    draft.rows[0].deleted = true;
    expect(validateEnvVarsDraft(draft.rows)).toEqual({});
  });

  it("keeps a bad or duplicate key as the row's first problem", () => {
    const draft = createEnvVarsDraft([]);
    addVar(draft, "BAD KEY", "a".repeat(140000));
    expect(validateEnvVarsDraft(draft.rows)["new:BAD KEY"]).toBe("invalid");
    const dup = createEnvVarsDraft([]);
    addVar(dup, "PORT", "abc");
    dup.rows.push({ ...dup.rows[0], id: "new:PORT-2" });
    const env = validateEnvVarsDraft(dup.rows);
    expect(env["new:PORT"]).toBe("portInvalid");
    expect(env["new:PORT-2"]).toBe("duplicate");
  });

  // Render lists each row's own errors ahead of its list's, so a repeated key
  // that breaks the key rule reads the rule (w4/772).
  it("gives a repeat that breaks the key rule the rule, not the duplicate", () => {
    const draft = createEnvVarsDraft([]);
    addVar(draft, "1FOO", "a");
    draft.rows.push({ ...draft.rows[0], id: "new:1FOO-2" });
    expect(validateEnvVarsDraft(draft.rows)).toEqual({
      "new:1FOO": "invalid",
      "new:1FOO-2": "invalid",
    });
  });

  it("holds Save for a marked value", () => {
    const draft = createEnvVarsDraft([]);
    addVar(draft, "PORT", "abc");
    expect(isValidationClear(validateEnvVarsDraft(draft.rows))).toBe(false);
    draft.rows[0].value = "8080";
    expect(isValidationClear(validateEnvVarsDraft(draft.rows))).toBe(true);
  });
});

describe("utf8ByteLength", () => {
  const encoder = new TextEncoder();
  it.each([
    ["empty", ""],
    ["ASCII", "DATABASE_URL=postgres://u:p@h:5432/db"],
    ["two-byte BMP", "café é ß"],
    ["three-byte BMP", "中文 €"],
    ["an astral emoji (a surrogate pair)", "🔑🚀"],
    ["a lone high surrogate", "a\uD83Db"],
    ["a lone high surrogate at the end", "key\uD83D"],
    ["a lone low surrogate", "a\uDE80b"],
    ["a reversed pair", "\uDE80\uD83D"],
    ["U+FFFF and U+0800 bounds", "\u07FF\u0800\uFFFF\u007F\u0080"],
    ["mixed", "x=é中🔑\uD800\n\t\0"],
  ])("counts %s as TextEncoder encodes it", (_name, text) => {
    expect(utf8ByteLength(text)).toBe(encoder.encode(text).length);
  });

  it("encodes nothing to count", () => {
    const encode = vi.spyOn(TextEncoder.prototype, "encode");
    try {
      validateEnvVarsDraft(
        Array.from({ length: 50 }, (_, i) => ({
          id: `new:${i}`,
          originalKey: null,
          key: `KEY_${i}`,
          value: "é".repeat(i),
          valueChanged: true,
          deleted: false,
        })),
      );
      expect(encode).not.toHaveBeenCalled();
    } finally {
      encode.mockRestore();
    }
  });
});
