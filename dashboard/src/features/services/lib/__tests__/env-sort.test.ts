import { describe, expect, it } from "vitest";
import { compareEnvName } from "../env-sort";

describe("compareEnvName", () => {
  it("orders numeric suffixes by value and underscores before letters, matching Render's collator", () => {
    expect(
      ["DBX", "DB_URL", "KEY_10", "KEY_2", "KEY_1"].sort(compareEnvName),
    ).toEqual(["DB_URL", "DBX", "KEY_1", "KEY_2", "KEY_10"]);
  });

  it("applies the same natural order to secret-file names (case-insensitively before case tiebreak)", () => {
    expect(
      ["DBX.pem", "DB_URL.pem", "cert_10.pem", "cert_2.pem"].sort(
        compareEnvName,
      ),
    ).toEqual(["cert_2.pem", "cert_10.pem", "DB_URL.pem", "DBX.pem"]);
  });
});
