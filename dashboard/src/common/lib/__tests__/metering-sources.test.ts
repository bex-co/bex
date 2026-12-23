import { beforeAll, describe, expect, it } from "vitest";
import i18n, { ensureLanguage } from "@/i18n/init";
import { SUPPORTED_LANGUAGES } from "@/i18n/config";
import { goStringConstantsWithPrefix, readRepoText } from "@/test/go-source";
import {
  METERING_SOURCE_LABEL_KEYS,
  meteringSourceNames,
} from "@/common/lib/metering-sources";

describe("metering source names", () => {
  beforeAll(async () => {
    for (const lang of SUPPORTED_LANGUAGES) await ensureLanguage(lang);
  }, 60_000);

  it("cover every source bex-api can report, and no other", () => {
    // The rest of the prefix is a source's health, which no client is sent.
    const usage = goStringConstantsWithPrefix(
      "lego/backend/internal/store/usage.go",
      "UsageSource(?!Healthy|Degraded|Unavailable)",
    );
    // The bandwidth reads send the egress query's own source names.
    const egress = [
      ...readRepoText("lego/backend/internal/egressquery/query.go").matchAll(
        /^\s*\w+\s+Source\s*=\s*"([^"]*)"/gm,
      ),
    ].map(([, value]) => value);
    // A pattern that stopped matching would pass the check below on nothing.
    expect(usage.length).toBeGreaterThanOrEqual(10);
    expect(egress.length).toBeGreaterThanOrEqual(5);
    expect(Object.keys(METERING_SOURCE_LABEL_KEYS).sort()).toEqual(
      [...new Set([...usage, ...egress, "other"])].sort(),
    );
  });

  it.each(SUPPORTED_LANGUAGES)("are words of their own in %s", (lang) => {
    // The language's own catalog, not the English one i18next falls back to.
    const names = Object.values(METERING_SOURCE_LABEL_KEYS).map(
      (key): unknown => i18n.getResource(lang, "translation", key),
    );
    for (const name of names) expect(name).toEqual(expect.stringMatching(/\S/));
    expect(new Set(names).size).toBe(names.length);
  });

  it.each(SUPPORTED_LANGUAGES)(
    "say each source once, and newer ones as one name, in %s",
    (lang) => {
      const t = i18n.getFixedT(lang);
      expect(
        meteringSourceNames(
          ["toString", "key_value", "future_source", "direct", "direct"],
          t,
        ),
      ).toBe(
        [
          t("metrics.trafficSourceNat"),
          t("common.meteringSourceKeyValue"),
          t("common.meteringSourceOther"),
        ].join(", "),
      );
    },
  );
});
