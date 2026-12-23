import { describe, expect, it } from "vitest";
import en from "@/i18n/resources-en";
import {
  goReasonConstants,
  goReasonSentences,
  goStringConstant,
} from "@/test/go-source";
import {
  STORAGE_FULL_REASON,
  STORAGE_FULL_UNAVAILABLE_REASON,
  statusReasonLabel,
} from "@/features/databases/lib/labels";

// w5/079: an unavailable database's statusReasonCode is the operator's Ready
// reason, and bex-api explains each one it knows with a sentence. Both lists
// are read from the Go source, so a reason added there without a translation
// here fails instead of quietly showing English to every other language.
describe("database status reason vocabulary", () => {
  it("translates every reason bex-api explains, with its sentence as the en copy", () => {
    const constants = goReasonConstants();
    const explained = goReasonSentences(
      "lego/backend/internal/postgres/service.go",
      "unavailableReasons",
    );
    expect(explained.size).toBeGreaterThan(8);
    for (const [name, sentence] of explained) {
      const code = constants.get(name);
      expect(code, `${name} is not a lego/types constant`).toBeDefined();
      const key = statusReasonLabel(code);
      expect(key, `no translation for ${code}`).toBeDefined();
      expect(en[key!], code).toBe(sentence);
    }
  });

  // bex-api passes the operator's own message through for this one, with the
  // sizes in it, so its copy is the dashboard's own.
  it("translates the storage shrink refusal", () => {
    expect(goReasonConstants().get("ReasonStorageShrinkRejected")).toBe(
      "StorageShrinkRejected",
    );
    expect(statusReasonLabel("StorageShrinkRejected")).toBeDefined();
  });

  // w6/m730: a database suspended because its storage was full.
  it("translates the full-storage suspension, with bex-api's sentence as the en copy", () => {
    const lifecycle = "lego/backend/internal/postgres/lifecycle.go";
    expect(goStringConstant(lifecycle, "reasonCodeStorageFull")).toBe(
      STORAGE_FULL_REASON,
    );
    const key = statusReasonLabel(STORAGE_FULL_REASON);
    expect(key).toBeDefined();
    expect(en[key!]).toBe(goStringConstant(lifecycle, "storageFullReason"));
  });

  // t005: a running database that is down because its storage is full.
  it("translates the full-storage outage, with bex-api's sentence as the en copy", () => {
    const lifecycle = "lego/backend/internal/postgres/lifecycle.go";
    expect(
      goStringConstant(lifecycle, "reasonCodeStorageFullUnavailable"),
    ).toBe(STORAGE_FULL_UNAVAILABLE_REASON);
    const key = statusReasonLabel(STORAGE_FULL_UNAVAILABLE_REASON);
    expect(key).toBeDefined();
    expect(en[key!]).toBe(
      goStringConstant(lifecycle, "storageFullUnavailableReason"),
    );
  });

  it("knows no code from an object's prototype", () => {
    expect(statusReasonLabel("toString")).toBeUndefined();
  });
});
