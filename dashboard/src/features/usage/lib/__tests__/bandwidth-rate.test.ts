import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { BANDWIDTH_USD_PER_GB } from "@/features/usage/lib/bandwidth-rate";

// The bandwidth card quotes the rate bex-api bills, in the 2^30-byte GB it bills
// in. A pricing change that forgets the copy fails here.
describe("BANDWIDTH_USD_PER_GB", () => {
  it("is pricing.yaml's bandwidth.usdPerByte", () => {
    const pricing = readFileSync(
      `${process.cwd()}/../lego/backend/internal/pricing/pricing.yaml`,
      "utf8",
    );
    const perByte = /^bandwidth:\n\s+usdPerByte: ([\d.]+)/m.exec(pricing);
    expect(perByte).not.toBeNull();
    expect(Number(BANDWIDTH_USD_PER_GB)).toBe(Number(perByte![1]) * 2 ** 30);
  });
});
