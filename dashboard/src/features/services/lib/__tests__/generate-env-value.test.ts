import { describe, expect, it, vi } from "vitest";
import { generateEnvValue } from "@/features/services/lib/generate-env-value";

describe("generateEnvValue", () => {
  it("returns fresh 32-character lowercase hex values", () => {
    const first = generateEnvValue();
    const second = generateEnvValue();
    expect(first).toMatch(/^[0-9a-f]{32}$/);
    expect(second).toMatch(/^[0-9a-f]{32}$/);
    expect(second).not.toBe(first);
  });

  it("zero-pads bytes under 0x10 and formats lowercase hex from 16 random bytes", () => {
    const spy = vi
      .spyOn(globalThis.crypto, "getRandomValues")
      .mockImplementation((array) => {
        const view = new Uint8Array(
          array.buffer,
          array.byteOffset,
          array.byteLength,
        );
        view.set([
          0x00, 0x01, 0x09, 0x0a, 0x0f, 0x10, 0x1a, 0x2b, 0x3c, 0x4d, 0x5e,
          0x6f, 0x70, 0x89, 0xab, 0xff,
        ]);
        return array;
      });
    try {
      expect(generateEnvValue()).toBe("0001090a0f101a2b3c4d5e6f7089abff");
    } finally {
      spy.mockRestore();
    }
  });
});
