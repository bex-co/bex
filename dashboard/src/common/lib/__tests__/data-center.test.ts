import { beforeAll, describe, expect, it } from "vitest";
import { ensureLanguage } from "@/i18n/init";
import { translator } from "@/test/translator";
import { dataCenterLabel, toDataCenterRef } from "@/common/lib/data-center";

// w10/m1021: the dashboard shows a resource's data center where it showed a
// Render region (ADR128). The API names a data center in English; the
// dashboard names the ones it knows in its own language and shows any other
// as the API names it, so a new catalog row needs no dashboard release.
describe("dataCenterLabel", () => {
  beforeAll(async () => {
    await ensureLanguage("ja");
    await ensureLanguage("de");
  });

  it("names fsn1 through common.dataCenterFsn1, never as the API names it", () => {
    const asked: string[] = [];
    const t = (key: string) => {
      asked.push(key);
      return `<${key}>`;
    };
    expect(
      dataCenterLabel({ id: "fsn1", name: "Falkenstein, Germany" }, t),
    ).toBe("<common.dataCenterFsn1>");
    expect(asked).toEqual(["common.dataCenterFsn1"]);
  });

  it("names fsn1 in the dashboard language", () => {
    const fsn1 = { id: "fsn1", name: "Falkenstein, Germany" };
    expect(dataCenterLabel(fsn1, translator("en"))).toBe(
      "Falkenstein, Germany",
    );
    expect(dataCenterLabel(fsn1, translator("de"))).toBe(
      "Falkenstein, Deutschland",
    );
    expect(dataCenterLabel(fsn1, translator("ja"))).toBe(
      "ファルケンシュタイン（ドイツ）",
    );
  });

  it("shows the API's name for an id it does not know", () => {
    const t = translator("ja");
    expect(dataCenterLabel({ id: "xyz9", name: "Elsewhere, Mars" }, t)).toBe(
      "Elsewhere, Mars",
    );
    // An id that is an inherited object key is still unknown.
    expect(
      dataCenterLabel({ id: "constructor", name: "Proto, Nowhere" }, t),
    ).toBe("Proto, Nowhere");
  });
});

describe("toDataCenterRef", () => {
  it("is null when the API answers no data center", () => {
    expect(toDataCenterRef(null)).toBeNull();
    expect(toDataCenterRef(undefined)).toBeNull();
  });

  it("keeps the id and name, without the wire's __typename", () => {
    const wire = {
      __typename: "DataCenter" as const,
      id: "fsn1",
      name: "Falkenstein, Germany",
    };
    expect(toDataCenterRef(wire)).toStrictEqual({
      id: "fsn1",
      name: "Falkenstein, Germany",
    });
  });
});
